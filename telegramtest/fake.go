package telegramtest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// Failure configures a scripted error returned by a [*Fake] for matching sends.
type Failure struct {
	apiErr  *telegram.APIError
	commErr *telegram.CommunicationError
}

// FailureAPI returns a scripted Telegram Bot API error with HTTP status and
// description.
func FailureAPI(status int, description string) Failure {
	return Failure{
		apiErr: &telegram.APIError{
			StatusCode:  status,
			Description: description,
		},
	}
}

// FailureChatNotFound returns a scripted 400 "chat not found" API error.
func FailureChatNotFound() Failure {
	return FailureAPI(400, "chat not found")
}

// FailureUnauthorized returns a scripted 401 "Unauthorized" API error.
func FailureUnauthorized() Failure {
	return FailureAPI(401, "Unauthorized")
}

// FailureForbidden returns a scripted 403 "Forbidden: bot was blocked by the user" API error.
func FailureForbidden() Failure {
	return FailureAPI(403, "Forbidden: bot was blocked by the user")
}

// FailureRateLimited returns a scripted 429 API error with RetryAfter set to
// retryAfter seconds.
func FailureRateLimited(retryAfter int64) Failure {
	ra := retryAfter
	return Failure{
		apiErr: &telegram.APIError{
			StatusCode:  429,
			Description: fmt.Sprintf("Too Many Requests: retry after %d", retryAfter),
			RetryAfter:  &ra,
		},
	}
}

// FailureCommunication returns a scripted transport/communication error.
func FailureCommunication(message string) Failure {
	return Failure{
		commErr: &telegram.CommunicationError{Message: message},
	}
}

// Error returns the error value produced by f.
func (f Failure) Error() error {
	if f.apiErr != nil {
		cp := *f.apiErr
		if f.apiErr.RetryAfter != nil {
			ra := *f.apiErr.RetryAfter
			cp.RetryAfter = &ra
		}
		return &cp
	}
	if f.commErr != nil {
		cp := *f.commErr
		return &cp
	}
	return &telegram.APIError{StatusCode: 400, Description: "scripted failure"}
}

// SentRecord records one Telegram Bot API call captured by a [*Fake].
// It never stores or exposes raw bot tokens.
type SentRecord struct {
	// Method is the Bot API method name (such as "sendMessage", "sendPhoto",
	// "sendRichMessageDraft", "sendRichMessage", or "getUpdates").
	Method string
	// Kind is the envelope kind for Send calls, or "" for FinalizeDraft / FetchUpdates.
	Kind telegram.EnvelopeKind
	// BotName is the named bot selector, or "" for the default bot.
	BotName string
	// ChatID is the target chat ID when present on the payload.
	ChatID telegram.ChatID
	// Payload is the sanitized request payload (never containing bot tokens).
	Payload telegram.Payload
	// HasTokenOverride reports whether the message carried a per-message token
	// override, without retaining the token value.
	HasTokenOverride bool
	// Finalized reports whether this record came from FinalizeDraft.
	Finalized bool
}

// Text returns the "text" field from r.Payload, or "" if absent.
func (r SentRecord) Text() string {
	if v, ok := r.Payload.Get("text"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// Caption returns the "caption" field from r.Payload, or "" if absent.
func (r SentRecord) Caption() string {
	if v, ok := r.Payload.Get("caption"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// Fake is a concurrency-safe in-memory [telegram.Sender] safe for use across
// goroutines and t.Parallel() tests.
type Fake struct {
	mu           sync.Mutex
	sent         []SentRecord
	nextMsgID    int64
	failAll      *Failure
	failByChat   map[telegram.ChatID]Failure
	updatesReply map[string]any
}

var _ telegram.Sender = (*Fake)(nil)

// New returns an empty [*Fake] that succeeds every valid send.
func New() *Fake {
	return &Fake{
		failByChat: make(map[telegram.ChatID]Failure),
	}
}

// IsTelegramTestFake marks Fake as test-only so laraveltelegram refuses to boot
// it in APP_ENV=production.
func (*Fake) IsTelegramTestFake() bool {
	return true
}

// FailChat configures f to fail sends targeting chatID with failure.
func (f *Fake) FailChat(chatID telegram.ChatID, failure Failure) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failByChat == nil {
		f.failByChat = make(map[telegram.ChatID]Failure)
	}
	f.failByChat[chatID] = failure
	return f
}

// FailChatInt configures f to fail sends targeting numeric chatID with failure.
func (f *Fake) FailChatInt(chatID int64, failure Failure) *Fake {
	return f.FailChat(telegram.ChatIDInt(chatID), failure)
}

// FailChatUsername configures f to fail sends targeting string chatID with failure.
func (f *Fake) FailChatUsername(username string, failure Failure) *Fake {
	return f.FailChat(telegram.ChatIDString(username), failure)
}

// FailAll configures f to fail every subsequent send, finalize, and getUpdates
// call with failure.
func (f *Fake) FailAll(failure Failure) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := failure
	f.failAll = &cp
	return f
}

// SetUpdatesResponse sets the decoded JSON response returned by FetchUpdates.
func (f *Fake) SetUpdatesResponse(resp map[string]any) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updatesReply = deepCloneMap(resp)
	return f
}

// Reset clears all recorded calls, scripted failures, and custom updates replies.
func (f *Fake) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = nil
	f.nextMsgID = 0
	f.failAll = nil
	f.failByChat = make(map[telegram.ChatID]Failure)
	f.updatesReply = nil
}

// Sent returns a defensive copy of all recorded calls in order.
func (f *Fake) Sent() []SentRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

// Send validates and records envelope, returning a synthetic Telegram reply or
// any matching scripted failure.
func (f *Fake) Send(_ context.Context, envelope telegram.Envelope) (telegram.SendResult, error) {
	if err := envelope.Validate(); err != nil {
		return telegram.SendResult{}, err
	}
	if envelope.IsZero() {
		return telegram.SendResult{}, &telegram.ValidationError{
			Sentinel: telegram.ErrInvalidResponse,
			Message:  "telegram: empty message envelope",
		}
	}

	// Drafts must validate draft_id at send time, matching Client.Send.
	if draft, ok := envelope.RichMessageDraft(); ok {
		if _, err := draft.CheckedDraftPayload(); err != nil {
			return telegram.SendResult{}, err
		}
	}

	chatID, _ := envelope.ChatID()
	method := envelope.MethodName()
	botName := envelope.BotName()
	hasOverride := envelope.HasToken()

	f.mu.Lock()
	defer f.mu.Unlock()

	// Chunked Message records one call per chunk, keeping reply_markup on final chunk only.
	if msg, ok := envelope.Message(); ok && msg.ShouldChunk() {
		base := msg.ToPayload()
		replyMarkup, hasMarkup := base.Get("reply_markup")
		if hasMarkup && replyMarkup != nil {
			base = base.Delete("reply_markup")
		}
		chunks := msg.Chunks()
		responses := make([]map[string]any, 0, len(chunks))
		for i, ch := range chunks {
			p := base.Set("text", ch)
			if i == len(chunks)-1 && hasMarkup && replyMarkup != nil {
				p = p.Set("reply_markup", replyMarkup)
			}
			f.sent = append(f.sent, SentRecord{
				Method:           method,
				Kind:             envelope.Kind(),
				BotName:          botName,
				ChatID:           chatID,
				Payload:          p,
				HasTokenOverride: hasOverride,
			})
			if failErr := f.failureForLocked(chatID); failErr != nil {
				return telegram.SendResult{}, failErr
			}
			f.nextMsgID++
			responses = append(responses, map[string]any{
				"ok":     true,
				"result": map[string]any{"message_id": f.nextMsgID},
			})
		}
		return telegram.SendResult{
			Response:  responses[len(responses)-1],
			Responses: responses,
			Chunked:   true,
		}, nil
	}

	f.sent = append(f.sent, SentRecord{
		Method:           method,
		Kind:             envelope.Kind(),
		BotName:          botName,
		ChatID:           chatID,
		Payload:          envelope.ToPayload(),
		HasTokenOverride: hasOverride,
	})
	if failErr := f.failureForLocked(chatID); failErr != nil {
		return telegram.SendResult{}, failErr
	}

	if envelope.Kind() == telegram.KindRichMessageDraft {
		resp := map[string]any{"ok": true, "result": true}
		return telegram.SendResult{Response: resp, Responses: []map[string]any{resp}}, nil
	}
	f.nextMsgID++
	resp := map[string]any{
		"ok":     true,
		"result": map[string]any{"message_id": f.nextMsgID},
	}
	return telegram.SendResult{Response: resp, Responses: []map[string]any{resp}}, nil
}

// FinalizeDraft validates and records a finalized draft send via sendRichMessage.
func (f *Fake) FinalizeDraft(_ context.Context, draft telegram.RichMessageDraft) (map[string]any, error) {
	payload, err := draft.FinalizePayload()
	if err != nil {
		return nil, err
	}
	chatID, _ := draft.Envelope().ChatID()

	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, SentRecord{
		Method:           "sendRichMessage",
		BotName:          draft.BotName(),
		ChatID:           chatID,
		Payload:          payload,
		HasTokenOverride: draft.HasToken(),
		Finalized:        true,
	})
	if failErr := f.failureForLocked(chatID); failErr != nil {
		return nil, failErr
	}
	f.nextMsgID++
	return map[string]any{
		"ok":     true,
		"result": map[string]any{"message_id": f.nextMsgID},
	}, nil
}

// FetchUpdates records a getUpdates call and returns the configured updates
// reply (or `{"ok": true, "result": []}`).
func (f *Fake) FetchUpdates(_ context.Context, updates telegram.Updates) (map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, SentRecord{
		Method:  "getUpdates",
		Payload: updates.ToPayload(),
	})
	if f.failAll != nil {
		return nil, f.failAll.Error()
	}
	if f.updatesReply != nil {
		return deepCloneMap(f.updatesReply), nil
	}
	return map[string]any{"ok": true, "result": []any{}}, nil
}

type cloneVisitKey struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func deepCloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	return deepCloneAnySeen(m, make(map[cloneVisitKey]any)).(map[string]any)
}

func deepCloneAnySeen(v any, seen map[cloneVisitKey]any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return nil
		}
		key := cloneVisitKey{typ: reflect.TypeOf(x), ptr: reflect.ValueOf(x).Pointer()}
		if existing, ok := seen[key]; ok {
			return existing
		}
		cp := make(map[string]any, len(x))
		seen[key] = cp
		for k, elem := range x {
			cp[k] = deepCloneAnySeen(elem, seen)
		}
		return cp
	case []any:
		if x == nil {
			return nil
		}
		if len(x) == 0 {
			return []any{}
		}
		key := cloneVisitKey{typ: reflect.TypeOf(x), ptr: reflect.ValueOf(x).Pointer(), len: len(x)}
		if existing, ok := seen[key]; ok {
			return existing
		}
		cp := make([]any, len(x))
		seen[key] = cp
		for i, elem := range x {
			cp[i] = deepCloneAnySeen(elem, seen)
		}
		return cp
	case []byte:
		return slices.Clone(x)
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Slice:
			if rv.IsNil() {
				return v
			}
			if rv.Len() == 0 {
				return reflect.MakeSlice(rv.Type(), 0, 0).Interface()
			}
			key := cloneVisitKey{typ: rv.Type(), ptr: rv.Pointer(), len: rv.Len()}
			if existing, ok := seen[key]; ok {
				return existing
			}
			cp := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
			seen[key] = cp.Interface()
			for i := range rv.Len() {
				elem := deepCloneAnySeen(rv.Index(i).Interface(), seen)
				if elem != nil {
					cp.Index(i).Set(reflect.ValueOf(elem))
				}
			}
			return cp.Interface()
		case reflect.Array:
			cp := reflect.New(rv.Type()).Elem()
			for i := range rv.Len() {
				elem := deepCloneAnySeen(rv.Index(i).Interface(), seen)
				if elem != nil {
					cp.Index(i).Set(reflect.ValueOf(elem))
				}
			}
			return cp.Interface()
		case reflect.Map:
			if rv.IsNil() {
				return v
			}
			key := cloneVisitKey{typ: rv.Type(), ptr: rv.Pointer()}
			if existing, ok := seen[key]; ok {
				return existing
			}
			cp := reflect.MakeMapWithSize(rv.Type(), rv.Len())
			seen[key] = cp.Interface()
			iter := rv.MapRange()
			for iter.Next() {
				val := deepCloneAnySeen(iter.Value().Interface(), seen)
				if val != nil {
					cp.SetMapIndex(iter.Key(), reflect.ValueOf(val))
				} else {
					cp.SetMapIndex(iter.Key(), reflect.Zero(rv.Type().Elem()))
				}
			}
			return cp.Interface()
		default:
			return v
		}
	}
}

func (f *Fake) failureForLocked(chatID telegram.ChatID) error {
	if fail, ok := f.failByChat[chatID]; ok {
		return fail.Error()
	}
	if f.failAll != nil {
		return f.failAll.Error()
	}
	return nil
}

// AssertNothingSent fails t if any Telegram call was recorded.
func (f *Fake) AssertNothingSent(t testing.TB) {
	t.Helper()
	sent := f.Sent()
	if len(sent) != 0 {
		t.Fatalf("telegramtest: expected no Telegram calls, got %d", len(sent))
	}
}

// AssertSentTimes fails t unless exactly count Telegram calls were recorded.
func (f *Fake) AssertSentTimes(t testing.TB, count int) {
	t.Helper()
	sent := f.Sent()
	if len(sent) != count {
		t.Fatalf("telegramtest: expected %d Telegram call(s), got %d", count, len(sent))
	}
}

// AssertSent fails t unless at least one recorded call satisfies every predicate
// in match.
func (f *Fake) AssertSent(t testing.TB, match ...func(SentRecord) bool) {
	t.Helper()
	for _, rec := range f.Sent() {
		if matchesAll(rec, match) {
			return
		}
	}
	t.Fatalf("telegramtest: no recorded Telegram call matched predicates (%d recorded)", len(f.Sent()))
}

// AssertSentTo fails t unless at least one recorded call targeted chatID and
// satisfies every predicate in match.
func (f *Fake) AssertSentTo(t testing.TB, chatID telegram.ChatID, match ...func(SentRecord) bool) {
	t.Helper()
	for _, rec := range f.Sent() {
		if rec.ChatID == chatID && matchesAll(rec, match) {
			return
		}
	}
	t.Fatalf("telegramtest: no recorded Telegram call to %s matched predicates (%d recorded)", chatID, len(f.Sent()))
}

// AssertSentToInt fails t unless at least one recorded call targeted numeric chatID.
func (f *Fake) AssertSentToInt(t testing.TB, chatID int64, match ...func(SentRecord) bool) {
	t.Helper()
	f.AssertSentTo(t, telegram.ChatIDInt(chatID), match...)
}

// AssertSentToUsername fails t unless at least one recorded call targeted string chatID.
func (f *Fake) AssertSentToUsername(t testing.TB, username string, match ...func(SentRecord) bool) {
	t.Helper()
	f.AssertSentTo(t, telegram.ChatIDString(username), match...)
}

func matchesAll(r SentRecord, match []func(SentRecord) bool) bool {
	for _, fn := range match {
		if fn != nil && !fn(r) {
			return false
		}
	}
	return true
}
