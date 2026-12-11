package telegram

import (
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// MaxUploadBytes is the maximum local file or attachment upload size (50 MiB).
	MaxUploadBytes int64 = 50 << 20
	// MaxResponseBytes is the maximum Telegram API response body size (1 MiB).
	MaxResponseBytes int64 = 1 << 20
)

// KeyboardOption configures a reply keyboard button added via Keyboard.
type KeyboardOption func(*keyboardConfig)

type keyboardConfig struct {
	columns         int
	requestContact  bool
	requestLocation bool
}

// WithColumns sets the number of columns used to lay out keyboard buttons.
// Values below 1 are clamped to 1, matching PHP's max(1, $columns).
func WithColumns(columns int) KeyboardOption {
	return func(c *keyboardConfig) {
		c.columns = columns
	}
}

// WithRequestContact requests the user's phone number when the button is tapped.
func WithRequestContact(request bool) KeyboardOption {
	return func(c *keyboardConfig) {
		c.requestContact = request
	}
}

// WithRequestLocation requests the user's current location when the button is tapped.
func WithRequestLocation(request bool) KeyboardOption {
	return func(c *keyboardConfig) {
		c.requestLocation = request
	}
}

// ButtonOption configures an inline keyboard button added via Button,
// ButtonWithCallback, ButtonWithWebApp, or DisabledButton.
type ButtonOption func(*buttonConfig)

type buttonConfig struct {
	columns           int
	style             *string
	iconCustomEmojiID *string
}

// WithButtonColumns sets the number of columns used to lay out inline buttons.
// Values below 1 are clamped to 1, matching PHP's max(1, $columns).
func WithButtonColumns(columns int) ButtonOption {
	return func(c *buttonConfig) {
		c.columns = columns
	}
}

// WithButtonStyle sets the Telegram inline button style ("danger", "success",
// or "primary").
func WithButtonStyle(style string) ButtonOption {
	return func(c *buttonConfig) {
		s := style
		c.style = &s
	}
}

// WithButtonIconCustomEmojiID sets the custom emoji identifier shown on an
// inline button.
func WithButtonIconCustomEmojiID(id string) ButtonOption {
	return func(c *buttonConfig) {
		s := id
		c.iconCustomEmojiID = &s
	}
}

// MultipartPart represents one part in a Telegram Bot API multipart/form-data
// request.
//
// PHP equivalent: Guzzle multipart item array{name, contents, filename?}.
type MultipartPart struct {
	// Name is the form field name (such as "chat_id", "document", or "file0").
	Name string
	// Value holds the scalar or JSON-string field value for non-file parts.
	Value any
	// Bytes holds raw file bytes when IsFile is true.
	Bytes []byte
	// Filename is the optional upload filename for file parts.
	Filename string
	// IsFile reports whether this part carries binary file content in Bytes.
	IsFile bool
}

type uploadKind uint8

const (
	uploadNone uploadKind = iota
	uploadPath
	uploadBytes
)

type uploadSource struct {
	kind     uploadKind
	name     string
	filePath string
	rawBytes []byte
	filename string
}

func (u uploadSource) hasUpload() bool {
	return u.kind != uploadNone
}

func (u uploadSource) clone() uploadSource {
	u.rawBytes = slices.Clone(u.rawBytes)
	return u
}

func (u uploadSource) toMultipartPart() (MultipartPart, error) {
	switch u.kind {
	case uploadNone:
		return MultipartPart{}, nil
	case uploadPath:
		data, err := readLocalUploadFile(u.filePath)
		if err != nil {
			return MultipartPart{}, err
		}
		filename := u.filename
		if filename == "" {
			filename = filepath.Base(u.filePath)
		}
		return MultipartPart{
			Name:     u.name,
			Bytes:    data,
			Filename: filename,
			IsFile:   true,
		}, nil
	case uploadBytes:
		if int64(len(u.rawBytes)) > MaxUploadBytes {
			return MultipartPart{}, &ValidationError{
				Sentinel: ErrUploadTooLarge,
				Message:  fmt.Sprintf("upload exceeds %d bytes", MaxUploadBytes),
			}
		}
		return MultipartPart{
			Name:     u.name,
			Bytes:    slices.Clone(u.rawBytes),
			Filename: u.filename,
			IsFile:   true,
		}, nil
	default:
		return MultipartPart{}, &ValidationError{
			Sentinel: ErrInvalidFileIdentifier,
			Message:  "Invalid upload source",
		}
	}
}

// shared holds common state mirrored across every Telegram message builder.
// Every mutating helper returns a copy, keeping builders immutable value types.
type shared struct {
	payload             Payload
	keyboards           []Payload
	buttons             []Payload
	ephemeralParameters Payload
	replyMarkup         Payload
	hasReplyMarkup      bool
	forceReply          *bool
	sendCondition       *bool
	token               BotToken
	tokenRedacted       bool
	botName             string
	buildErr            error
}

type serializedShared struct {
	Payload             Payload   `json:"payload,omitempty"`
	Keyboards           []Payload `json:"keyboards,omitempty"`
	Buttons             []Payload `json:"buttons,omitempty"`
	EphemeralParameters Payload   `json:"ephemeral_parameters,omitempty"`
	ReplyMarkup         Payload   `json:"reply_markup_state,omitempty"`
	HasReplyMarkup      bool      `json:"has_reply_markup,omitempty"`
	ForceReply          *bool     `json:"force_reply,omitempty"`
	SendCondition       *bool     `json:"send_condition,omitempty"`
	BotName             string    `json:"bot,omitempty"`
	TokenRedacted       bool      `json:"token_redacted,omitempty"`
}

func (s shared) toSerialized() serializedShared {
	p := s.payload
	// Drop non-int/non-string chat_id values (such as float64 or bool set via
	// Options) before JSON encoding so queued deliveries resolve recipients
	// identically to synchronous sends instead of coercing float64(42) to int.
	if rawChatID, ok := p.Get("chat_id"); ok && rawChatID != nil {
		if _, valid := chatIDFromAny(rawChatID); !valid {
			p = p.Delete("chat_id")
		}
	}
	return serializedShared{
		Payload:             p,
		Keyboards:           slices.Clone(s.keyboards),
		Buttons:             slices.Clone(s.buttons),
		EphemeralParameters: s.ephemeralParameters,
		ReplyMarkup:         s.replyMarkup,
		HasReplyMarkup:      s.hasReplyMarkup,
		ForceReply:          cloneBoolPtr(s.forceReply),
		SendCondition:       cloneBoolPtr(s.sendCondition),
		BotName:             s.botName,
		TokenRedacted:       s.tokenRedacted || !s.token.IsZero(),
	}
}

func sharedFromSerialized(ser serializedShared) shared {
	return shared{
		payload:             ser.Payload,
		keyboards:           slices.Clone(ser.Keyboards),
		buttons:             slices.Clone(ser.Buttons),
		ephemeralParameters: ser.EphemeralParameters,
		replyMarkup:         ser.ReplyMarkup,
		hasReplyMarkup:      ser.HasReplyMarkup,
		forceReply:          cloneBoolPtr(ser.ForceReply),
		sendCondition:       cloneBoolPtr(ser.SendCondition),
		botName:             ser.BotName,
		tokenRedacted:       ser.TokenRedacted,
	}
}

func cloneBoolPtr(b *bool) *bool {
	if b == nil {
		return nil
	}
	v := *b
	return &v
}

func (s shared) recordErr(err error) shared {
	if s.buildErr == nil && err != nil {
		s.buildErr = err
	}
	return s
}

func (s shared) validate() error {
	if s.buildErr != nil {
		return s.buildErr
	}
	if s.tokenRedacted {
		return &ValidationError{
			Sentinel: ErrRedactedToken,
			Message:  "per-message raw token overrides cannot be serialized for queued delivery; configure a named bot instead",
		}
	}
	for _, e := range s.payload.Entries() {
		if _, _, err := formatFormValue(e.Value); err != nil {
			return &ValidationError{
				Sentinel: ErrInvalidResponse,
				Message:  fmt.Sprintf("telegram: invalid payload value for %q: %v", e.Key, err),
			}
		}
	}
	return nil
}

func (s shared) toInt(chatID int64) shared {
	s.payload = s.payload.Set("chat_id", chatID)
	return s
}

func (s shared) toString(chatID string) shared {
	s.payload = s.payload.Set("chat_id", chatID)
	return s
}

func (s shared) toChatID(chatID ChatID) shared {
	if !chatID.IsSet() {
		return s
	}
	s.payload = s.payload.Set("chat_id", chatID.Value())
	return s
}

func (s shared) toNotGiven() bool {
	v, ok := s.payload.Get("chat_id")
	return !ok || v == nil
}

func (s shared) chatID() (ChatID, bool) {
	v, ok := s.payload.Get("chat_id")
	if !ok || v == nil {
		return ChatID{}, false
	}
	return chatIDFromAny(v)
}

func (s shared) parseMode(mode ParseMode) shared {
	s.payload = s.payload.Set("parse_mode", string(mode))
	return s
}

func (s shared) parseModeString(mode string) shared {
	s.payload = s.payload.Set("parse_mode", mode)
	return s
}

func (s shared) normal() shared {
	s.payload = s.payload.Delete("parse_mode")
	return s
}

func (s shared) keyboardMarkup(markup Payload) shared {
	s.replyMarkup = markup
	s.hasReplyMarkup = markup.Len() > 0

	encodedMarkup := markup
	if s.forceReply != nil {
		inlineVal, hasInline := markup.Get("inline_keyboard")
		kbdVal, hasKbd := markup.Get("keyboard")
		if (hasInline && inlineVal != nil) || (hasKbd && kbdVal != nil) {
			encodedMarkup = encodedMarkup.Set("force_reply", *s.forceReply)
		}
	}
	encoded, err := encodeJSONString(encodedMarkup)
	if err != nil {
		return s.recordErr(err)
	}
	s.payload = s.payload.Set("reply_markup", encoded)
	return s
}

func (s shared) keyboardMarkupMap(markup map[string]any) shared {
	return s.keyboardMarkup(PayloadFromMap(markup))
}

func (s shared) forceReplyOpt(force ...bool) shared {
	val := true
	if len(force) > 0 {
		val = force[0]
	}
	s.forceReply = &val
	if s.hasReplyMarkup {
		return s.keyboardMarkup(s.replyMarkup)
	}
	return s
}

func (s shared) keyboard(text string, opts ...KeyboardOption) shared {
	cfg := keyboardConfig{columns: 2}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	cols := max(1, cfg.columns)
	btn := NewPayload(
		Entry{Key: "text", Value: text},
		Entry{Key: "request_contact", Value: cfg.requestContact},
		Entry{Key: "request_location", Value: cfg.requestLocation},
	)
	nextKeyboards := make([]Payload, len(s.keyboards)+1)
	copy(nextKeyboards, s.keyboards)
	nextKeyboards[len(s.keyboards)] = btn
	s.keyboards = nextKeyboards

	rows := chunkPayloads(s.keyboards, cols)
	markup := NewPayload(
		Entry{Key: "keyboard", Value: rows},
		Entry{Key: "one_time_keyboard", Value: true},
		Entry{Key: "resize_keyboard", Value: true},
	)
	return s.keyboardMarkup(markup)
}

func (s shared) addInlineButton(btn Payload, opts ...ButtonOption) shared {
	cfg := buttonConfig{columns: 2}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.style != nil {
		btn = btn.Set("style", *cfg.style)
	}
	if cfg.iconCustomEmojiID != nil {
		btn = btn.Set("icon_custom_emoji_id", *cfg.iconCustomEmojiID)
	}
	cols := max(1, cfg.columns)

	nextButtons := make([]Payload, len(s.buttons)+1)
	copy(nextButtons, s.buttons)
	nextButtons[len(s.buttons)] = btn
	s.buttons = nextButtons

	rows := chunkPayloads(s.buttons, cols)
	markup := NewPayload(Entry{Key: "inline_keyboard", Value: rows})
	return s.keyboardMarkup(markup)
}

func (s shared) button(text, rawURL string, opts ...ButtonOption) shared {
	btn := NewPayload(
		Entry{Key: "text", Value: text},
		Entry{Key: "url", Value: rawURL},
	)
	return s.addInlineButton(btn, opts...)
}

func (s shared) buttonWithCallback(text, callbackData string, opts ...ButtonOption) shared {
	btn := NewPayload(
		Entry{Key: "text", Value: text},
		Entry{Key: "callback_data", Value: callbackData},
	)
	return s.addInlineButton(btn, opts...)
}

func (s shared) buttonWithWebApp(text, rawURL string, opts ...ButtonOption) shared {
	btn := NewPayload(
		Entry{Key: "text", Value: text},
		Entry{Key: "web_app", Value: NewPayload(Entry{Key: "url", Value: rawURL})},
	)
	return s.addInlineButton(btn, opts...)
}

func (s shared) disabledButton(text string, opts ...ButtonOption) shared {
	btn := NewPayload(
		Entry{Key: "text", Value: text},
		Entry{Key: "disabled", Value: Payload{}},
	)
	return s.addInlineButton(btn, opts...)
}

func (s shared) disableNotification(disable ...bool) shared {
	val := true
	if len(disable) > 0 {
		val = disable[0]
	}
	s.payload = s.payload.Set("disable_notification", val)
	return s
}

func (s shared) businessConnectionID(id string) shared {
	s.payload = s.payload.Set("business_connection_id", id)
	return s
}

func (s shared) messageThreadID(id int64) shared {
	s.payload = s.payload.Set("message_thread_id", id)
	return s
}

func (s shared) directMessagesTopicID(id int64) shared {
	s.payload = s.payload.Set("direct_messages_topic_id", id)
	return s
}

func (s shared) protectContent(protect ...bool) shared {
	val := true
	if len(protect) > 0 {
		val = protect[0]
	}
	s.payload = s.payload.Set("protect_content", val)
	return s
}

func (s shared) allowPaidBroadcast(allow ...bool) shared {
	val := true
	if len(allow) > 0 {
		val = allow[0]
	}
	s.payload = s.payload.Set("allow_paid_broadcast", val)
	return s
}

func (s shared) messageEffectID(id string) shared {
	s.payload = s.payload.Set("message_effect_id", id)
	return s
}

func (s shared) ephemeralMessageParameters(params Payload) shared {
	s.ephemeralParameters = s.ephemeralParameters.MergePayload(params)
	return s.jsonPayload("ephemeral_message_parameters", s.ephemeralParameters)
}

func (s shared) ephemeralMessageParametersMap(params map[string]any) shared {
	return s.ephemeralMessageParameters(PayloadFromMap(params))
}

func (s shared) receiverUserID(userID int64) shared {
	return s.ephemeralMessageParameters(NewPayload(Entry{Key: "receiver_user_id", Value: userID}))
}

func (s shared) callbackQueryID(id string) shared {
	return s.ephemeralMessageParameters(NewPayload(Entry{Key: "callback_query_id", Value: id}))
}

func (s shared) replaceCallbackQueryMessage(replace ...bool) shared {
	val := true
	if len(replace) > 0 {
		val = replace[0]
	}
	return s.ephemeralMessageParameters(NewPayload(Entry{Key: "replace_callback_query_message", Value: val}))
}

func (s shared) replyParameters(params map[string]any) shared {
	return s.jsonPayload("reply_parameters", PayloadFromMap(params))
}

func (s shared) suggestedPostParameters(params map[string]any) shared {
	return s.jsonPayload("suggested_post_parameters", PayloadFromMap(params))
}

func (s shared) withToken(raw string) shared {
	tok, err := NewBotToken(raw)
	if err != nil {
		return s.recordErr(err)
	}
	s.token = tok
	s.tokenRedacted = false
	return s
}

func (s shared) withBotToken(tok BotToken) shared {
	if tok.IsZero() {
		return s.recordErr(&ValidationError{
			Sentinel: ErrInvalidToken,
			Message:  "Telegram bot token must not be empty",
		})
	}
	s.token = tok
	s.tokenRedacted = false
	return s
}

func (s shared) hasToken() bool {
	return !s.token.IsZero() || s.tokenRedacted
}

func (s shared) withBot(name string) shared {
	s.botName = name
	return s
}

func (s shared) options(opts map[string]any) shared {
	s.payload = s.payload.Merge(opts)
	return s
}

func (s shared) optionsPayload(opts Payload) shared {
	s.payload = s.payload.MergePayload(opts)
	return s
}

func (s shared) sendWhen(cond bool) shared {
	v := cond
	s.sendCondition = &v
	return s
}

func (s shared) sendWhenFunc(fn func() bool) shared {
	v := false
	if fn != nil {
		v = fn()
	}
	s.sendCondition = &v
	return s
}

func (s shared) canSend() bool {
	if s.sendCondition == nil {
		return true
	}
	return *s.sendCondition
}

func (s shared) getPayloadValue(key string) (any, bool) {
	return s.payload.Get(key)
}

func (s shared) jsonPayload(key string, value any) shared {
	encoded, err := encodeJSONString(value)
	if err != nil {
		return s.recordErr(err)
	}
	s.payload = s.payload.Set(key, encoded)
	return s
}

func (s shared) safeSummary(typeName string) string {
	chat := "<unset>"
	if id, ok := s.chatID(); ok {
		chat = id.String()
	}
	tokenState := "default"
	switch {
	case s.tokenRedacted:
		tokenState = "redacted"
	case !s.token.IsZero():
		tokenState = "override([redacted])"
	case s.botName != "":
		tokenState = "bot:" + s.botName
	}
	return fmt.Sprintf("telegram.%s{chat_id:%s, token:%s, can_send:%t}", typeName, chat, tokenState, s.canSend())
}

func chunkPayloads(items []Payload, size int) [][]Payload {
	if len(items) == 0 {
		return nil
	}
	size = max(1, size)
	if size >= len(items) {
		row := make([]Payload, len(items))
		copy(row, items)
		return [][]Payload{row}
	}
	rowCount := len(items) / size
	if len(items)%size != 0 {
		rowCount++
	}
	rows := make([][]Payload, 0, rowCount)
	for start := 0; start < len(items); start += size {
		end := min(start+size, len(items))
		row := make([]Payload, end-start)
		copy(row, items[start:end])
		rows = append(rows, row)
	}
	return rows
}

func payloadToMultipartParts(p Payload) []MultipartPart {
	entries := p.Entries()
	parts := make([]MultipartPart, len(entries))
	for i, e := range entries {
		parts[i] = MultipartPart{
			Name:  e.Key,
			Value: e.Value,
		}
	}
	return parts
}

func isValidFileID(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func isValidFileURL(raw string) bool {
	if raw == "" {
		return false
	}
	for i := range len(raw) {
		if raw[i] <= 0x20 || raw[i] == 0x7f {
			return false
		}
	}
	if !strings.Contains(raw, "://") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme == "" || u.Host == "" || u.Hostname() == "" {
		return false
	}
	// Validate scheme characters per RFC 3986.
	for i := range len(u.Scheme) {
		c := u.Scheme[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

func isReadableLocalFile(path string) bool {
	if path == "" || strings.ContainsRune(path, 0) {
		return false
	}
	f, err := openRegularFileNonBlocking(path)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func isRemoteIdentifier(source, filename string) bool {
	if filename != "" || isReadableLocalFile(source) {
		return false
	}
	return isValidFileURL(source) || isValidFileID(source)
}

func readLocalUploadFile(path string) ([]byte, error) {
	if path == "" || strings.ContainsRune(path, 0) {
		return nil, &ValidationError{
			Sentinel: ErrFileAccess,
			Message:  fmt.Sprintf("Failed to open file: %s", path),
		}
	}
	f, err := openRegularFileNonBlocking(path)
	if err != nil {
		return nil, &ValidationError{
			Sentinel: ErrFileAccess,
			Message:  fmt.Sprintf("Failed to open file: %s", path),
		}
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, &ValidationError{
			Sentinel: ErrFileAccess,
			Message:  fmt.Sprintf("Failed to open file: %s", path),
		}
	}
	if info.Size() > MaxUploadBytes {
		return nil, &ValidationError{
			Sentinel: ErrUploadTooLarge,
			Message:  fmt.Sprintf("upload exceeds %d bytes", MaxUploadBytes),
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxUploadBytes+1))
	if err != nil {
		return nil, &ValidationError{
			Sentinel: ErrFileAccess,
			Message:  fmt.Sprintf("Failed to open file: %s", path),
		}
	}
	if int64(len(data)) > MaxUploadBytes {
		return nil, &ValidationError{
			Sentinel: ErrUploadTooLarge,
			Message:  fmt.Sprintf("upload exceeds %d bytes", MaxUploadBytes),
		}
	}
	return data, nil
}

func firstString(vals []string) string {
	if len(vals) > 0 {
		return vals[0]
	}
	return ""
}

// formatSafeHelper is shared by builder Format implementations.
func formatSafe(f fmt.State, summary string) {
	_, _ = f.Write([]byte(summary))
}

func logValueSafe(summary string) slog.Value {
	return slog.StringValue(summary)
}
