package telegram

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultTimeout is the default per-request HTTP timeout (30 seconds),
	// matching PHP's Telegram::DEFAULT_TIMEOUT.
	DefaultTimeout = 30 * time.Second
	// DefaultConnectTimeout is the default TCP/TLS connection timeout (10 seconds),
	// matching PHP's Telegram::DEFAULT_CONNECT_TIMEOUT.
	DefaultConnectTimeout = 10 * time.Second
	// MaxRateLimitRetries is the maximum number of retries after an HTTP 429
	// response, matching PHP's Telegram::MAX_RATE_LIMIT_RETRIES.
	MaxRateLimitRetries = 1
	// MaxRetryAfter is the longest retry_after (in seconds) worth waiting for;
	// anything above fails fast without sleeping, matching PHP's Telegram::MAX_RETRY_AFTER.
	MaxRetryAfter = 60
	// ChunkDelay is the pause between consecutive chunked sendMessage requests,
	// matching PHP's sleep(1).
	ChunkDelay = 1 * time.Second
)

// SendResult holds the decoded Telegram Bot API reply (or replies for chunked
// messages) returned by [Sender.Send].
type SendResult struct {
	// Response is the decoded JSON object for a single send, or the last chunk's
	// decoded JSON object for a chunked send.
	Response map[string]any
	// Responses holds every decoded JSON object in send order (length 1 for
	// non-chunked sends, length N for N-chunk sends).
	Responses []map[string]any
	// Chunked reports whether the send used chunked delivery.
	Chunked bool
}

// Sender is the minimal sending interface implemented by [*Client] and
// [*telegramtest.Fake]. Applications and adapters program against Sender so
// tests can substitute an in-memory fake.
type Sender interface {
	Send(ctx context.Context, envelope Envelope) (SendResult, error)
	FinalizeDraft(ctx context.Context, draft RichMessageDraft) (map[string]any, error)
	FetchUpdates(ctx context.Context, updates Updates) (map[string]any, error)
}

// ClientOption configures a [*Client] constructed with [NewClient] or
// [NewClientWithToken].
type ClientOption func(*clientConfig) error

type clientConfig struct {
	endpoint       Endpoint
	timeout        time.Duration
	connectTimeout time.Duration
	httpClient     *http.Client
	sleeper        func(context.Context, time.Duration) error
}

// WithBaseURI sets and validates the Telegram Bot API base URI (default
// [DefaultBaseURI]).
func WithBaseURI(raw string) ClientOption {
	return func(c *clientConfig) error {
		ep, err := ParseEndpoint(raw)
		if err != nil {
			return err
		}
		c.endpoint = ep
		return nil
	}
}

// WithEndpoint sets a validated [Endpoint].
func WithEndpoint(ep Endpoint) ClientOption {
	return func(c *clientConfig) error {
		validated, err := ParseEndpoint(ep.BaseURI())
		if err != nil {
			return err
		}
		c.endpoint = validated
		return nil
	}
}

// WithTimeout sets the per-request HTTP timeout (default [DefaultTimeout]).
func WithTimeout(d time.Duration) ClientOption {
	return func(c *clientConfig) error {
		if d <= 0 {
			return errors.New("telegram: timeout must be above zero")
		}
		c.timeout = d
		return nil
	}
}

// WithConnectTimeout sets the dial timeout (default [DefaultConnectTimeout]).
func WithConnectTimeout(d time.Duration) ClientOption {
	return func(c *clientConfig) error {
		if d <= 0 {
			return errors.New("telegram: connect timeout must be above zero")
		}
		c.connectTimeout = d
		return nil
	}
}

// WithHTTPClient uses a shallow copy of hc (with redirects always disabled) for
// outbound Bot API requests. Useful in tests with httptest.NewTLSServer or
// custom http.RoundTripper doubles.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *clientConfig) error {
		if hc == nil {
			return errors.New("telegram: http client must not be nil")
		}
		c.httpClient = hc
		return nil
	}
}

// WithSleeper overrides the sleep function used for HTTP 429 retry_after waits
// and inter-chunk pauses. Useful in tests.
func WithSleeper(fn func(context.Context, time.Duration) error) ClientOption {
	return func(c *clientConfig) error {
		if fn == nil {
			return errors.New("telegram: sleeper must not be nil")
		}
		c.sleeper = fn
		return nil
	}
}

// Client is an immutable, concurrency-safe Telegram Bot API HTTP client.
//
// PHP equivalent: NotificationChannels\Telegram\Telegram.
//
// Per-message token overrides passed via builder .Token(...) apply only to that
// single request and never mutate the shared Client. String, GoString, Format,
// and LogValue never print the bot token or custom endpoint paths.
type Client struct {
	get func() *clientState
}

func (c *Client) loadState() *clientState {
	if c == nil || c.get == nil {
		return nil
	}
	return c.get()
}

type clientState struct {
	token      BotToken
	endpoint   Endpoint
	httpClient *http.Client
	sleeper    func(context.Context, time.Duration) error
}

var _ Sender = (*Client)(nil)

// NewClient constructs a [*Client] with rawToken (which may be empty if every
// request will supply a per-message token override; non-empty tokens are
// validated immediately).
func NewClient(rawToken string, opts ...ClientOption) (*Client, error) {
	var tok BotToken
	if rawToken != "" {
		var err error
		tok, err = NewBotToken(rawToken)
		if err != nil {
			return nil, err
		}
	}
	return NewClientWithToken(tok, opts...)
}

// NewClientWithToken constructs a [*Client] with a pre-validated [BotToken]
// (which may be zero if per-message overrides will supply tokens).
func NewClientWithToken(token BotToken, opts ...ClientOption) (*Client, error) {
	cfg := clientConfig{
		endpoint:       DefaultEndpoint(),
		timeout:        DefaultTimeout,
		connectTimeout: DefaultConnectTimeout,
		sleeper:        defaultSleep,
	}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	var hc *http.Client
	if cfg.httpClient != nil {
		cp := *cfg.httpClient
		cp.CheckRedirect = refuseRedirects
		if cp.Timeout == 0 {
			cp.Timeout = cfg.timeout
		}
		hc = &cp
	} else {
		dialer := &net.Dialer{
			Timeout:   cfg.connectTimeout,
			KeepAlive: 30 * time.Second,
		}
		tr := &http.Transport{
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   cfg.connectTimeout,
			ExpectContinueTimeout: 1 * time.Second,
		}
		// Never allow ambient HTTP_PROXY variables to intercept cleartext
		// numeric loopback test servers.
		if cfg.endpoint.IsLoopbackHTTP() {
			tr.Proxy = nil
		} else {
			tr.Proxy = http.ProxyFromEnvironment
		}
		hc = &http.Client{
			Transport:     tr,
			Timeout:       cfg.timeout,
			CheckRedirect: refuseRedirects,
		}
	}

	st := &clientState{
		token:      token,
		endpoint:   cfg.endpoint,
		httpClient: hc,
		sleeper:    cfg.sleeper,
	}
	return &Client{
		get: func() *clientState { return st },
	}, nil
}

func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// BaseURI returns the canonical Bot API base URI without a trailing slash.
// PHP equivalent: Telegram::getApiBaseUri().
func (c *Client) BaseURI() string {
	st := c.loadState()
	if st == nil {
		return DefaultBaseURI
	}
	return st.endpoint.BaseURI()
}

// Endpoint returns the validated [Endpoint].
func (c *Client) Endpoint() Endpoint {
	st := c.loadState()
	if st == nil {
		return DefaultEndpoint()
	}
	return st.endpoint
}

// HasToken reports whether c has a default bot token configured.
func (c *Client) HasToken() bool {
	st := c.loadState()
	return st != nil && !st.token.IsZero()
}

// String returns a redacted summary without the bot token or custom endpoint path.
func (c *Client) String() string {
	if c == nil {
		return "telegram.Client(<nil>)"
	}
	st := c.loadState()
	if st == nil {
		return "telegram.Client(<uninitialized>)"
	}
	tokState := "unset"
	if !st.token.IsZero() {
		tokState = "set"
	}
	return fmt.Sprintf("telegram.Client{endpoint:%s, token:%s}", st.endpoint.String(), tokState)
}

// GoString returns a redacted summary for %#v formatting.
func (c *Client) GoString() string { return c.String() }

// Format writes the redacted summary for every fmt verb. Because Client stores
// its fields behind an unexported pointer, formatting a dereferenced value *c
// with %#v or %+v cannot expose the bot token or custom endpoint path either.
func (c *Client) Format(f fmt.State, _ rune) { formatSafe(f, c.String()) }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (c *Client) LogValue() slog.Value { return logValueSafe(c.String()) }

// Send delivers any builder wrapped in envelope, handling chunked text
// messages (with reply_markup on the final chunk only and 1s inter-chunk
// pauses), multipart file and media-group uploads, rich message draft ID
// validation, and per-message token overrides without mutating c.
func (c *Client) Send(ctx context.Context, envelope Envelope) (SendResult, error) {
	if st := c.loadState(); st == nil || st.httpClient == nil {
		return SendResult{}, &CommunicationError{Message: "client is not initialized: construct with NewClient"}
	}
	if envelope.IsZero() {
		return SendResult{}, &ValidationError{
			Sentinel: ErrInvalidResponse,
			Message:  "telegram: empty message envelope",
		}
	}
	if err := envelope.Validate(); err != nil {
		return SendResult{}, err
	}

	var tokenOverride *BotToken
	if tok, ok := envelope.tokenOverride(); ok {
		tokenOverride = &tok
	}
	switch envelope.kind {
	case KindMessage:
		msg := *envelope.message
		if msg.ShouldChunk() {
			return c.sendChunkedMessage(ctx, msg, tokenOverride)
		}
		resp, err := c.sendFormWithToken(ctx, "sendMessage", msg.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindFile:
		f := *envelope.file
		method := f.Type().MethodName()
		if f.HasFile() {
			parts, err := f.ToMultipart()
			if err != nil {
				return SendResult{}, err
			}
			resp, err := c.sendMultipartWithToken(ctx, method, parts, tokenOverride)
			if err != nil {
				return SendResult{}, err
			}
			return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil
		}
		resp, err := c.sendFormWithToken(ctx, method, f.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindLocation:
		resp, err := c.sendFormWithToken(ctx, "sendLocation", envelope.location.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindVenue:
		resp, err := c.sendFormWithToken(ctx, "sendVenue", envelope.venue.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindContact:
		resp, err := c.sendFormWithToken(ctx, "sendContact", envelope.contact.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindDice:
		resp, err := c.sendFormWithToken(ctx, "sendDice", envelope.dice.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindPoll:
		resp, err := c.sendFormWithToken(ctx, "sendPoll", envelope.poll.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindMediaGroup:
		g := *envelope.mediaGroup
		if g.HasAttachments() {
			parts, err := g.ToMultipart()
			if err != nil {
				return SendResult{}, err
			}
			resp, err := c.sendMultipartWithToken(ctx, "sendMediaGroup", parts, tokenOverride)
			if err != nil {
				return SendResult{}, err
			}
			return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil
		}
		resp, err := c.sendFormWithToken(ctx, "sendMediaGroup", g.ToPayload(), tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindRichMessage:
		payload, err := envelope.richMessage.checkedPayload()
		if err != nil {
			return SendResult{}, err
		}
		resp, err := c.sendFormWithToken(ctx, "sendRichMessage", payload, tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	case KindRichMessageDraft:
		payload, err := envelope.richMessageDraft.CheckedDraftPayload()
		if err != nil {
			return SendResult{}, err
		}
		resp, err := c.sendFormWithToken(ctx, "sendRichMessageDraft", payload, tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Response: resp, Responses: []map[string]any{resp}}, nil

	default:
		return SendResult{}, fmt.Errorf("telegram: unsupported envelope kind %q", envelope.kind)
	}
}

func (c *Client) sendChunkedMessage(ctx context.Context, msg Message, tokenOverride *BotToken) (SendResult, error) {
	base := msg.ToPayload()
	replyMarkup, hasReplyMarkup := base.Get("reply_markup")
	if hasReplyMarkup && replyMarkup != nil {
		base = base.Delete("reply_markup")
	}

	chunks := msg.Chunks()
	lastIdx := len(chunks) - 1
	responses := make([]map[string]any, 0, len(chunks))

	for i, chunk := range chunks {
		p := base.Set("text", chunk)
		if i == lastIdx && hasReplyMarkup && replyMarkup != nil {
			p = p.Set("reply_markup", replyMarkup)
		}
		resp, err := c.sendFormWithToken(ctx, "sendMessage", p, tokenOverride)
		if err != nil {
			return SendResult{}, err
		}
		responses = append(responses, resp)

		if i != lastIdx {
			sleepFn := c.loadState().sleeper
			if sleepFn == nil {
				sleepFn = defaultSleep
			}
			if err := sleepFn(ctx, ChunkDelay); err != nil {
				return SendResult{}, &CommunicationError{Message: sanitizeSleepError(err)}
			}
		}
	}

	return SendResult{
		Response:  responses[len(responses)-1],
		Responses: responses,
		Chunked:   true,
	}, nil
}

// FinalizeDraft sends draft as a permanent message via sendRichMessage,
// dropping draft_id, can_stop, and keep_on_stop while leaving draft untouched.
//
// PHP equivalent: TelegramRichMessageDraft::finalize().
func (c *Client) FinalizeDraft(ctx context.Context, draft RichMessageDraft) (map[string]any, error) {
	if st := c.loadState(); st == nil || st.httpClient == nil {
		return nil, &CommunicationError{Message: "client is not initialized: construct with NewClient"}
	}
	payload, err := draft.FinalizePayload()
	if err != nil {
		return nil, err
	}
	var tokenOverride *BotToken
	if !draft.inner.s.token.IsZero() {
		tok := draft.inner.s.token
		tokenOverride = &tok
	}
	return c.sendFormWithToken(ctx, "sendRichMessage", payload, tokenOverride)
}

// FetchUpdates calls getUpdates with the parameters built on updates.
// PHP equivalent: TelegramUpdates::get().
func (c *Client) FetchUpdates(ctx context.Context, updates Updates) (map[string]any, error) {
	return c.GetUpdates(ctx, updates.ToPayload())
}

// -----------------------------------------------------------------------------
// Low-level Bot API methods (all 19 PHP Telegram endpoints)
// -----------------------------------------------------------------------------

// SendMessage calls sendMessage. PHP equivalent: Telegram::sendMessage().
func (c *Client) SendMessage(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendMessage", params)
}

// SendFile calls send<StudlyType> with form parameters.
// PHP equivalent: Telegram::sendFile($params, $type, false).
func (c *Client) SendFile(ctx context.Context, params Payload, fileType FileType) (map[string]any, error) {
	if !fileType.Valid() {
		_, err := ParseFileType(string(fileType))
		return nil, err
	}
	return c.sendForm(ctx, fileType.MethodName(), params)
}

// SendFileByType calls send<StudlyType> using a raw file type string (for
// example "video_note" -> sendVideoNote).
func (c *Client) SendFileByType(ctx context.Context, params Payload, fileType string) (map[string]any, error) {
	method, err := StudlyFileMethod(fileType)
	if err != nil {
		return nil, err
	}
	return c.sendForm(ctx, method, params)
}

// SendFileMultipart calls send<StudlyType> with multipart/form-data parts.
// PHP equivalent: Telegram::sendFile($params, $type, true).
func (c *Client) SendFileMultipart(ctx context.Context, parts []MultipartPart, fileType FileType) (map[string]any, error) {
	if !fileType.Valid() {
		_, err := ParseFileType(string(fileType))
		return nil, err
	}
	return c.sendMultipart(ctx, fileType.MethodName(), parts)
}

// SendRichMessage calls sendRichMessage. PHP equivalent: Telegram::sendRichMessage().
func (c *Client) SendRichMessage(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendRichMessage", params)
}

// SendRichMessageDraft calls sendRichMessageDraft with raw parameters.
// Low-level raw payload methods forward parameters directly without typed
// draft_id validation; use [Client.Send] with a [RichMessageDraft] for
// validated draft delivery.
//
// PHP equivalent: Telegram::sendRichMessageDraft().
func (c *Client) SendRichMessageDraft(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendRichMessageDraft", params)
}

// SendPoll calls sendPoll. PHP equivalent: Telegram::sendPoll().
func (c *Client) SendPoll(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendPoll", params)
}

// SendContact calls sendContact. PHP equivalent: Telegram::sendContact().
func (c *Client) SendContact(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendContact", params)
}

// GetUpdates calls getUpdates. PHP equivalent: Telegram::getUpdates().
func (c *Client) GetUpdates(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "getUpdates", params)
}

// SendLocation calls sendLocation. PHP equivalent: Telegram::sendLocation().
func (c *Client) SendLocation(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendLocation", params)
}

// SendVenue calls sendVenue. PHP equivalent: Telegram::sendVenue().
func (c *Client) SendVenue(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendVenue", params)
}

// SendDice calls sendDice. PHP equivalent: Telegram::sendDice().
func (c *Client) SendDice(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendDice", params)
}

// SendMediaGroup calls sendMediaGroup with form parameters.
// PHP equivalent: Telegram::sendMediaGroup($params, false).
func (c *Client) SendMediaGroup(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendMediaGroup", params)
}

// SendMediaGroupMultipart calls sendMediaGroup with multipart/form-data parts.
// PHP equivalent: Telegram::sendMediaGroup($params, true).
func (c *Client) SendMediaGroupMultipart(ctx context.Context, parts []MultipartPart) (map[string]any, error) {
	return c.sendMultipart(ctx, "sendMediaGroup", parts)
}

// SendChatAction calls sendChatAction. PHP equivalent: Telegram::sendChatAction().
func (c *Client) SendChatAction(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "sendChatAction", params)
}

// EditMessageText calls editMessageText. PHP equivalent: Telegram::editMessageText().
func (c *Client) EditMessageText(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "editMessageText", params)
}

// EditMessageCaption calls editMessageCaption. PHP equivalent: Telegram::editMessageCaption().
func (c *Client) EditMessageCaption(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "editMessageCaption", params)
}

// EditMessageMedia calls editMessageMedia with form parameters.
// PHP equivalent: Telegram::editMessageMedia($params, false).
func (c *Client) EditMessageMedia(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "editMessageMedia", params)
}

// EditMessageMediaMultipart calls editMessageMedia with multipart/form-data parts.
// PHP equivalent: Telegram::editMessageMedia($params, true).
func (c *Client) EditMessageMediaMultipart(ctx context.Context, parts []MultipartPart) (map[string]any, error) {
	return c.sendMultipart(ctx, "editMessageMedia", parts)
}

// EditMessageReplyMarkup calls editMessageReplyMarkup.
// PHP equivalent: Telegram::editMessageReplyMarkup().
func (c *Client) EditMessageReplyMarkup(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "editMessageReplyMarkup", params)
}

// StopPoll calls stopPoll. PHP equivalent: Telegram::stopPoll().
func (c *Client) StopPoll(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "stopPoll", params)
}

// DeleteMessage calls deleteMessage. PHP equivalent: Telegram::deleteMessage().
func (c *Client) DeleteMessage(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "deleteMessage", params)
}

// DeleteMessages calls deleteMessages. PHP equivalent: Telegram::deleteMessages().
func (c *Client) DeleteMessages(ctx context.Context, params Payload) (map[string]any, error) {
	return c.sendForm(ctx, "deleteMessages", params)
}

func (c *Client) sendForm(ctx context.Context, method string, params Payload) (map[string]any, error) {
	return c.sendFormWithToken(ctx, method, params, nil)
}

func (c *Client) sendFormWithToken(ctx context.Context, method string, params Payload, tokenOverride *BotToken) (map[string]any, error) {
	body, err := EncodeFormParams(params)
	if err != nil {
		return nil, err
	}
	return c.execute(ctx, method, "application/x-www-form-urlencoded", body, tokenOverride)
}

func (c *Client) sendMultipart(ctx context.Context, method string, parts []MultipartPart) (map[string]any, error) {
	return c.sendMultipartWithToken(ctx, method, parts, nil)
}

func (c *Client) sendMultipartWithToken(ctx context.Context, method string, parts []MultipartPart, tokenOverride *BotToken) (map[string]any, error) {
	contentType, body, err := EncodeMultipart(parts)
	if err != nil {
		return nil, err
	}
	return c.execute(ctx, method, contentType, body, tokenOverride)
}

func (c *Client) execute(ctx context.Context, method, contentType string, body []byte, tokenOverride *BotToken) (map[string]any, error) {
	st := c.loadState()
	if st == nil || st.httpClient == nil {
		return nil, &CommunicationError{Message: "client is not initialized: construct with NewClient"}
	}
	tok := st.token
	if tokenOverride != nil && !tokenOverride.IsZero() {
		tok = *tokenOverride
	}
	targetURL, err := st.endpoint.MethodURL(tok, method)
	if err != nil {
		return nil, err
	}
	if !st.endpoint.MatchesURL(targetURL) {
		return nil, &EndpointError{Reason: "request URL does not match configured endpoint"}
	}
	rawToken := tok.ExposeSecret()
	sleepFn := st.sleeper
	if sleepFn == nil {
		sleepFn = defaultSleep
	}

	attempts := 0
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			return nil, &CommunicationError{Message: sanitizeTransportError(err)}
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Accept", "application/json")

		resp, err := st.httpClient.Do(req)
		if err != nil {
			return nil, &CommunicationError{Message: sanitizeTransportError(err)}
		}

		// Reject 3xx redirects and 1xx responses immediately without reading
		// an unbounded body, guaranteeing ErrCommunication for redirects.
		if resp.StatusCode < 200 || (resp.StatusCode >= 300 && resp.StatusCode < 400) {
			_ = resp.Body.Close()
			return nil, &CommunicationError{
				Message: fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode),
			}
		}

		respBody, tooLarge, readErr := readBoundedBody(resp.Body, MaxResponseBytes)
		_ = resp.Body.Close()
		if tooLarge {
			return nil, &ResponseError{
				Sentinel: ErrResponseTooLarge,
				Reason:   fmt.Sprintf("response body exceeds %d bytes", MaxResponseBytes),
			}
		}
		if readErr != nil {
			return nil, &CommunicationError{Message: sanitizeTransportError(readErr)}
		}

		if resp.StatusCode >= 400 {
			if delay, ok := ParseRetryAfter(resp.StatusCode, respBody); ok && attempts < MaxRateLimitRetries {
				attempts++
				if sleepErr := sleepFn(ctx, delay); sleepErr != nil {
					return nil, &CommunicationError{Message: sanitizeSleepError(sleepErr)}
				}
				continue
			}
			return nil, ParseAPIError(resp.StatusCode, respBody, rawToken)
		}

		decoded, err := DecodeResponse(respBody)
		if err != nil {
			return nil, err
		}
		if err := validateBotAPIEnvelope(decoded, resp.StatusCode, rawToken); err != nil {
			return nil, err
		}
		return decoded, nil
	}
}

func readBoundedBody(r io.Reader, limit int64) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return nil, true, nil
	}
	return data, false, nil
}

// DecodeResponse decodes a bounded Telegram Bot API JSON object response
// without echoing untrusted response bytes in error messages.
//
// PHP equivalent: Telegram::decodeResponse().
func DecodeResponse(body []byte) (map[string]any, error) {
	if int64(len(body)) > MaxResponseBytes {
		return nil, &ResponseError{
			Sentinel: ErrResponseTooLarge,
			Reason:   fmt.Sprintf("response body exceeds %d bytes", MaxResponseBytes),
		}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var decoded any
	if err := dec.Decode(&decoded); err != nil {
		return nil, &ResponseError{
			Sentinel: ErrInvalidResponse,
			Reason:   "response body is not valid JSON",
		}
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, &ResponseError{
			Sentinel: ErrInvalidResponse,
			Reason:   "response body contains trailing data",
		}
	}
	obj, ok := decoded.(map[string]any)
	if !ok {
		return nil, &ResponseError{
			Sentinel: ErrInvalidResponse,
			Reason:   "expected a JSON object response from Telegram",
		}
	}
	return normalizeDecodedMap(obj), nil
}

func normalizeDecodedMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeDecodedValue(v)
	}
	return out
}

func normalizeDecodedValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return normalizeDecodedMap(x)
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = normalizeDecodedValue(elem)
		}
		return out
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := x.Int64(); err == nil {
				return i
			}
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return s
	default:
		return x
	}
}

func validateBotAPIEnvelope(decoded map[string]any, statusCode int, activeToken string) error {
	rawOK, exists := decoded["ok"]
	if !exists {
		return &ResponseError{
			Sentinel: ErrInvalidResponse,
			Reason:   "Telegram response missing boolean ok field",
		}
	}
	okVal, isBool := rawOK.(bool)
	if !isBool {
		return &ResponseError{
			Sentinel: ErrInvalidResponse,
			Reason:   "Telegram response missing boolean ok field",
		}
	}
	if okVal {
		return nil
	}

	desc := "no description given"
	if rawDesc, ok := decoded["description"].(string); ok {
		desc = SanitizePeerDescription(rawDesc, activeToken)
	}
	retryAfter := extractRetryAfterFromMap(decoded)
	return &APIError{
		StatusCode:  statusCode,
		Description: desc,
		RetryAfter:  retryAfter,
	}
}

// ParseRetryAfter extracts the retry delay for an HTTP 429 response, matching
// PHP's Telegram::retryAfter().
//
// Returns (0, false) when status is not 429 or when parameters.retry_after is
// a positive integer greater than [MaxRetryAfter] (60 seconds), including
// integers overflowing int64. Defaults to 1 second when parameters.retry_after
// is absent, malformed, non-integer, or negative.
func ParseRetryAfter(status int, body []byte) (time.Duration, bool) {
	if status != http.StatusTooManyRequests {
		return 0, false
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return 1 * time.Second, true
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return 1 * time.Second, true
	}

	obj, ok := parsed.(map[string]any)
	if !ok {
		return 1 * time.Second, true
	}
	params, ok := obj["parameters"].(map[string]any)
	if !ok {
		return 1 * time.Second, true
	}
	rawDelay, exists := params["retry_after"]
	if !exists {
		return 1 * time.Second, true
	}

	num, ok := rawDelay.(json.Number)
	if !ok {
		return 1 * time.Second, true
	}
	s := num.String()
	// PHP checks is_int($retryAfter); JSON floats/scientific notation (such as
	// 61.0) are not ints and fall back to 1 second. Exact JSON integers above
	// MaxRetryAfter (including positive integers overflowing int64) fail fast.
	if strings.ContainsAny(s, ".eE") {
		return 1 * time.Second, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) && !strings.HasPrefix(s, "-") {
			return 0, false
		}
		return 1 * time.Second, true
	}
	if n < 0 {
		return 1 * time.Second, true
	}
	if n > MaxRetryAfter {
		return 0, false
	}
	return time.Duration(n) * time.Second, true
}

// ParseAPIError parses a Telegram 4xx/5xx error response into an [*APIError],
// sanitizing the peer description fail-closed against activeToken.
func ParseAPIError(status int, body []byte, activeToken string) *APIError {
	desc := "no description given"
	var retryAfter *int64

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err == nil {
		if obj, ok := parsed.(map[string]any); ok {
			if rawDesc, ok := obj["description"].(string); ok {
				desc = SanitizePeerDescription(rawDesc, activeToken)
			}
			retryAfter = extractRetryAfterFromMap(obj)
		}
	}

	return &APIError{
		StatusCode:  status,
		Description: desc,
		RetryAfter:  retryAfter,
	}
}

func extractRetryAfterFromMap(obj map[string]any) *int64 {
	params, ok := obj["parameters"].(map[string]any)
	if !ok {
		return nil
	}
	switch v := params["retry_after"].(type) {
	case int64:
		if v >= 0 {
			cp := v
			return &cp
		}
	case json.Number:
		s := v.String()
		if !strings.ContainsAny(s, ".eE") {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil && n >= 0 {
				return &n
			}
		}
	}
	return nil
}

// sanitizeTransportError maps transport and network errors (including
// *url.Error, which carries the full request URL containing the bot token) to
// fixed local diagnostics that can never echo URLs, tokens, or caller-supplied
// error text.
func sanitizeTransportError(err error) string {
	if err == nil {
		return "transport error"
	}
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		err = urlErr.Err
	}

	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "request timed out"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "DNS lookup failed"
	}
	var x509Unknown x509.UnknownAuthorityError
	var x509Hostname x509.HostnameError
	var x509Invalid x509.CertificateInvalidError
	if errors.As(err, &x509Unknown) || errors.As(err, &x509Hostname) || errors.As(err, &x509Invalid) {
		return "TLS certificate verification failed"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		switch opErr.Op {
		case "dial", "read", "write":
			return "network " + opErr.Op + " failed"
		default:
			return "network error"
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "unexpected EOF from Telegram"
	}
	return "transport error"
}

func sanitizeSleepError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	return "retry sleep interrupted"
}
