package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-telegram"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
func (e errReader) Close() error             { return nil }

func TestGateRegressionsCore(t *testing.T) {
	const secret = "123456:ALPHA-BRAVO-CHARLIE"

	// 1. Dereferenced Client value formatting (%#v, %+v, %v, %s) never leaks token.
	client, err := telegram.NewClient(secret)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	clientVal := *client
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(verb, clientVal)
		if strings.Contains(out, secret) || strings.Contains(out, "ALPHA") || strings.Contains(out, "BRAVO") {
			t.Fatalf("Client value %s leaked token: %s", verb, out)
		}
	}

	// 2. Transport net.OpError.Op, arbitrary errors, sleeper errors, and body errors wrapping ErrResponseTooLarge never leak tokens.
	opClient, _ := telegram.NewClient(secret, telegram.WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: secret, Err: errors.New("failed")}
		}),
	}))
	if _, err := opClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrCommunication) || strings.Contains(err.Error(), "ALPHA") {
		t.Fatalf("net.OpError leaked secret or wrong type: %v", err)
	}

	arbClient, _ := telegram.NewClient(secret, telegram.WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, errors.New("custom leak " + secret)
		}),
	}))
	if _, err := arbClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrCommunication) || strings.Contains(err.Error(), "ALPHA") {
		t.Fatalf("arbitrary transport error leaked secret: %v", err)
	}

	bodyErrClient, _ := telegram.NewClient(secret, telegram.WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     make(http.Header),
				Body:       errReader{err: fmt.Errorf("body leak %s: %w", secret, telegram.ErrResponseTooLarge)},
			}, nil
		}),
	}))
	if _, err := bodyErrClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrCommunication) || strings.Contains(err.Error(), "ALPHA") {
		t.Fatalf("body read error leaked secret or returned wrong sentinel: %v", err)
	}

	// Inter-chunk sleeper error never leaks secret.
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	t.Cleanup(okSrv.Close)
	chunkClient, _ := telegram.NewClient(secret,
		telegram.WithBaseURI(okSrv.URL),
		telegram.WithSleeper(func(context.Context, time.Duration) error {
			return errors.New("sleeper leak " + secret)
		}),
	)
	if _, err := chunkClient.Send(context.Background(), telegram.NewMessage("ab").To(7).Chunk(1).Envelope()); !errors.Is(err, telegram.ErrCommunication) || strings.Contains(err.Error(), "ALPHA") {
		t.Fatalf("chunk sleeper error leaked secret: %v", err)
	}

	// 3. Peer description withholds proper substrings of secret suffix and Unicode C1 control U+0085.
	for _, desc := range []string{"failed BRAVO-CHARLIE", "fragment LPHA-BRA here", "line\u0085break"} {
		got := telegram.SanitizePeerDescription(desc, secret)
		if got != "description withheld" {
			t.Fatalf("SanitizePeerDescription(%q) = %q, want withheld", desc, got)
		}
	}
	if red := telegram.RedactToken("https://api.telegram.org/bot123456%3aALPHA-BRAVO-CHARLIE/sendMessage", secret); strings.Contains(red, "BRAVO") {
		t.Fatalf("RedactToken lowercase %%3a leaked secret: %q", red)
	}

	// 4. Direct builder JSON marshaling preserves content and redacts raw token fail-closed.
	rawMsg, err := json.Marshal(telegram.NewMessage("hello").To(7).Token(secret))
	if err != nil {
		t.Fatalf("Marshal Message: %v", err)
	}
	if strings.Contains(string(rawMsg), "ALPHA") || !strings.Contains(string(rawMsg), `"token_redacted":true`) || !strings.Contains(string(rawMsg), `"hello"`) {
		t.Fatalf("unexpected direct Message JSON: %s", rawMsg)
	}
	var restoredMsg telegram.Message
	if err := json.Unmarshal(rawMsg, &restoredMsg); err != nil {
		t.Fatalf("Unmarshal Message: %v", err)
	}
	if restoredMsg.Text() != "hello" || !errors.Is(restoredMsg.Validate(), telegram.ErrRedactedToken) {
		t.Fatalf("restored Message text=%q err=%v", restoredMsg.Text(), restoredMsg.Validate())
	}

	// 5. Envelope round-trip preserves buttons and ephemeral parameters for further chaining.
	orig := telegram.NewMessage("Hi").
		To(7).
		ButtonWithCallback("A", "cb_a").
		ReceiverUserID(123).
		ForceReply()
	rawEnv, err := json.Marshal(orig.Envelope())
	if err != nil {
		t.Fatalf("Marshal Envelope: %v", err)
	}
	var restoredEnv telegram.Envelope
	if err := json.Unmarshal(rawEnv, &restoredEnv); err != nil {
		t.Fatalf("Unmarshal Envelope: %v", err)
	}
	ext, ok := restoredEnv.Message()
	if !ok {
		t.Fatalf("expected KindMessage")
	}
	ext = ext.ButtonWithCallback("B", "cb_b").CallbackQueryID("xyz")
	pMap := ext.ToMap()
	rm, _ := pMap["reply_markup"].(string)
	ep, _ := pMap["ephemeral_message_parameters"].(string)
	if !strings.Contains(rm, "cb_a") || !strings.Contains(rm, "cb_b") || !strings.Contains(rm, `"force_reply":true`) {
		t.Fatalf("extended reply_markup lost prior buttons/force_reply: %s", rm)
	}
	if !strings.Contains(ep, `"receiver_user_id":123`) || !strings.Contains(ep, `"callback_query_id":"xyz"`) {
		t.Fatalf("extended ephemeral_message_parameters lost prior fields: %s", ep)
	}

	// 6. math.MaxInt columns never panics and emits one row with all buttons.
	kbdMsg := telegram.NewMessage("K").
		Keyboard("A").
		Keyboard("B").
		Keyboard("C", telegram.WithColumns(math.MaxInt))
	if rm, _ := kbdMsg.GetPayloadValue("reply_markup"); !strings.Contains(rm.(string), `"Option"`) && !strings.Contains(rm.(string), `"C"`) {
		t.Fatalf("unexpected keyboard markup: %v", rm)
	}
	btnMsg := telegram.NewMessage("B").
		Button("1", "https://1.example").
		Button("2", "https://2.example").
		Button("3", "https://3.example", telegram.WithButtonColumns(math.MaxInt))
	if rm, _ := btnMsg.GetPayloadValue("reply_markup"); !strings.Contains(rm.(string), `"3"`) {
		t.Fatalf("unexpected button markup: %v", rm)
	}

	// 7. FilePath("") fails with ErrFileAccess instead of empty byte upload.
	if _, err := telegram.NewFile().FilePath("", telegram.FileTypeDocument).ToMultipart(); !errors.Is(err, telegram.ErrFileAccess) {
		t.Fatalf("FilePath(\"\") err = %v, want ErrFileAccess", err)
	}

	// 8. EncodeMultipart enforces MaxUploadBytes on IsFile parts and defaults empty filename to "file".
	bigBytes := make([]byte, telegram.MaxUploadBytes+1)
	if _, _, err := telegram.EncodeMultipart([]telegram.MultipartPart{{Name: "document", Bytes: bigBytes, Filename: "big.bin", IsFile: true}}); !errors.Is(err, telegram.ErrUploadTooLarge) {
		t.Fatalf("EncodeMultipart oversized part err = %v, want ErrUploadTooLarge", err)
	}
	var gotFormFile string
	var gotFormBytes string
	fileSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, hdr, fErr := r.FormFile("document")
		if fErr != nil {
			http.Error(w, fErr.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = f.Close() }()
		b, _ := io.ReadAll(f)
		gotFormFile = hdr.Filename
		gotFormBytes = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	t.Cleanup(fileSrv.Close)
	fileClient, _ := telegram.NewClient(secret, telegram.WithBaseURI(fileSrv.URL))
	if _, err := fileClient.Send(context.Background(), telegram.NewFile().To(7).FileBytes([]byte("abc"), telegram.FileTypeDocument, "").Envelope()); err != nil {
		t.Fatalf("empty filename FileBytes send failed: %v", err)
	}
	if gotFormFile != "file" || gotFormBytes != "abc" {
		t.Fatalf("expected FormFile filename=file body=abc, got %q %q", gotFormFile, gotFormBytes)
	}

	// 9. 302 with oversized body (> 1 MiB) returns ErrCommunication, not ErrResponseTooLarge.
	bigRedirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://example.com/other")
		w.WriteHeader(http.StatusFound)
		chunk := strings.Repeat("x", 32*1024)
		for written := int64(0); written <= telegram.MaxResponseBytes+64; written += int64(len(chunk)) {
			_, _ = io.WriteString(w, chunk)
		}
	}))
	t.Cleanup(bigRedirSrv.Close)
	bigRedirClient, _ := telegram.NewClient(secret, telegram.WithBaseURI(bigRedirSrv.URL))
	if _, err := bigRedirClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("302 with >1MiB body err = %v, want ErrCommunication", err)
	}

	// 10. ParseRetryAfter matches PHP on 61.0, trailing junk, truncated JSON, and positive integer overflow.
	for _, tc := range []struct {
		body   string
		wantOK bool
		wantD  time.Duration
	}{
		{`{"parameters":{"retry_after":61.0}}`, true, 1 * time.Second},
		{`{"parameters":{"retry_after":5}}trailing`, true, 1 * time.Second},
		{`{"parameters":{"retry_after":`, true, 1 * time.Second},
		{`{"parameters":{"retry_after":999999999999999999999999999999}}`, false, 0},
		{`{"parameters":{"retry_after":61}}`, false, 0},
	} {
		d, ok := telegram.ParseRetryAfter(429, []byte(tc.body))
		if ok != tc.wantOK || d != tc.wantD {
			t.Fatalf("ParseRetryAfter(%s) = (%v, %v), want (%v, %v)", tc.body, d, ok, tc.wantD, tc.wantOK)
		}
	}

	// 11. Zero-value Client returns ErrCommunication instead of panicking.
	var zeroClient telegram.Client
	if _, err := zeroClient.Send(context.Background(), telegram.NewMessage("hi").To(7).Token(secret).Envelope()); !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("zero-value Client.Send err = %v, want ErrCommunication", err)
	}
	if _, err := zeroClient.FinalizeDraft(context.Background(), telegram.NewRichMessageDraft("hi").To(7).DraftID(1)); !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("zero-value Client.FinalizeDraft err = %v, want ErrCommunication", err)
	}

	// 12. RichMessage / RichMessageDraft with math.NaN() fails validation instead of sending "{}".
	badRich := telegram.NewRichMessage("valid").Block(map[string]any{"type": "paragraph", "text": math.NaN()}).To(7)
	if err := badRich.Validate(); err == nil {
		t.Fatalf("expected error for RichMessage containing NaN")
	}
	if _, err := fileClient.Send(context.Background(), badRich.Envelope()); err == nil {
		t.Fatalf("expected Send to reject RichMessage containing NaN")
	}
	badDraft := telegram.NewRichMessageDraft("valid").Block(map[string]any{"type": "paragraph", "text": math.NaN()}).To(7).DraftID(1)
	if _, err := badDraft.CheckedDraftPayload(); err == nil {
		t.Fatalf("expected CheckedDraftPayload to reject NaN")
	}
	if _, err := badDraft.FinalizePayload(); err == nil {
		t.Fatalf("expected FinalizePayload to reject NaN")
	}

	// 13. Payload clones typed slices (e.g. []int64) so caller mutations don't leak into Payload.
	ids := []int64{7, 8}
	p := telegram.NewPayload(telegram.Entry{Key: "message_ids", Value: ids})
	ids[0] = 42
	rawP, err := json.Marshal(p)
	if err != nil || string(rawP) != `{"message_ids":[7,8]}` {
		t.Fatalf("Payload aliased caller []int64 slice: %s, err=%v", rawP, err)
	}

	// 14. Concurrent overlapping token overrides stay isolated per request.
	const (
		tokDefault = "111111:DEFAULT-CONCURRENT-TOKEN"
		tokA       = "222222:OVERRIDE-A-TOKEN"
		tokB       = "333333:OVERRIDE-B-TOKEN"
	)
	started := make(chan struct{}, 3)
	release := make(chan struct{})
	var pathMu sync.Mutex
	seenByText := make(map[string]string)
	concSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		txt := r.FormValue("text")
		pathMu.Lock()
		seenByText[txt] = r.URL.Path
		pathMu.Unlock()
		started <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	t.Cleanup(concSrv.Close)
	concClient, err := telegram.NewClient(tokDefault, telegram.WithBaseURI(concSrv.URL))
	if err != nil {
		t.Fatalf("NewClient concurrent: %v", err)
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 3)
	sendOne := func(env telegram.Envelope) {
		defer wg.Done()
		if _, sErr := concClient.Send(context.Background(), env); sErr != nil {
			errCh <- sErr
		}
	}
	wg.Add(3)
	go sendOne(telegram.NewMessage("msgA").To(1).Token(tokA).Envelope())
	go sendOne(telegram.NewMessage("msgB").To(1).Token(tokB).Envelope())
	go sendOne(telegram.NewMessage("msgDef").To(1).Envelope())
	for range 3 {
		<-started
	}
	close(release)
	wg.Wait()
	close(errCh)
	for sErr := range errCh {
		t.Fatalf("concurrent send error: %v", sErr)
	}
	if seenByText["msgA"] != "/bot"+tokA+"/sendMessage" ||
		seenByText["msgB"] != "/bot"+tokB+"/sendMessage" ||
		seenByText["msgDef"] != "/bot"+tokDefault+"/sendMessage" {
		t.Fatalf("concurrent token isolation failed: %#v", seenByText)
	}
}

type flakyMarshaler struct {
	calls *int
}

func (m flakyMarshaler) MarshalJSON() ([]byte, error) {
	*m.calls++
	if *m.calls == 1 {
		return []byte(`"ok"`), nil
	}
	return nil, errors.New("boom on second marshal")
}

func TestGateRecheckRegressions(t *testing.T) {
	const secret = "123456:ALPHA-BRAVO-CHARLIE"

	// 1. Nil *Client.String() returns redacted nil summary without panicking,
	// AND dereferenced *client formatted with %#v/%+v still redacts token and custom path.
	var nilClient *telegram.Client
	if got := nilClient.String(); got != "telegram.Client(<nil>)" {
		t.Fatalf("nilClient.String() = %q", got)
	}
	c, err := telegram.NewClient(secret, telegram.WithBaseURI("https://proxy.example.com/secret-prefix"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	cVal := *c
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(verb, cVal)
		if strings.Contains(out, "ALPHA") || strings.Contains(out, "secret-prefix") {
			t.Fatalf("dereferenced Client %s leaked secret or path: %s", verb, out)
		}
	}

	// 2. RedactToken redacts percent-encoded token even when unrelated malformed %ZZ appears.
	mixed := "bad=%ZZ url=https://example.com/123456%3a%41LPHA-BRAVO-CHARLIE"
	if got := telegram.RedactToken(mixed, secret); strings.Contains(got, "BRAVO") || strings.Contains(got, "%41LPHA") {
		t.Fatalf("RedactToken with malformed %%ZZ leaked token: %q", got)
	}

	// 3. Builder JSON and Envelope JSON reject missing kind when token_redacted is set.
	for _, badJSON := range []string{
		`{"shared":{"token_redacted":true}}`,
		`{"shared":{"payload":{"chat_id":7}}}`,
	} {
		var env telegram.Envelope
		if err := json.Unmarshal([]byte(badJSON), &env); err == nil {
			t.Fatalf("Envelope.UnmarshalJSON(%s) unexpectedly succeeded", badJSON)
		}
		var msg telegram.Message
		if err := json.Unmarshal([]byte(badJSON), &msg); err == nil {
			t.Fatalf("Message.UnmarshalJSON(%s) unexpectedly succeeded", badJSON)
		}
	}
	var emptyObjMsg telegram.Message
	if err := json.Unmarshal([]byte(`{}`), &emptyObjMsg); err == nil {
		t.Fatalf("Message.UnmarshalJSON({}) should fail without kind")
	}

	// 4. Options containing NaN/Inf fail Validate() and EncodeFormParams().
	nanMsg := telegram.NewMessage("hi").To(7).Options(map[string]any{"message_thread_id": math.NaN()})
	if err := nanMsg.Validate(); err == nil {
		t.Fatalf("expected Validate() error for NaN in Options")
	}
	if _, err := telegram.EncodeFormParams(nanMsg.ToPayload()); err == nil {
		t.Fatalf("expected EncodeFormParams error for NaN")
	}

	// 5. RichMessage encoding happens once on checkedPayload; flaky marshaler failing on payload build fails Client.Send instead of sending "{}".
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	t.Cleanup(okSrv.Close)
	okClient, _ := telegram.NewClient(secret, telegram.WithBaseURI(okSrv.URL))
	calls := 0
	flakyRich := telegram.NewRichMessage("valid").To(7).Block(map[string]any{"type": "paragraph", "text": flakyMarshaler{calls: &calls}})
	if _, err := okClient.Send(context.Background(), flakyRich.Envelope()); err == nil {
		t.Fatalf("expected Client.Send to fail when flakyMarshaler fails during checkedPayload")
	}

	// 6. Payload deep cloning handles []map[string]any{nil}, arrays containing maps, and self-referential maps without panicking.
	nilMapSlice := []map[string]any{nil, {"k": "v"}}
	pNil := telegram.NewPayload(telegram.Entry{Key: "items", Value: nilMapSlice})
	rawNil, err := json.Marshal(pNil)
	if err != nil || string(rawNil) != `{"items":[null,{"k":"v"}]}` {
		t.Fatalf("[]map[string]any{nil} marshal = %s, err=%v", rawNil, err)
	}

	arr := [1]map[string]any{{"n": 1}}
	pArr := telegram.NewPayload(telegram.Entry{Key: "arr", Value: arr})
	arr[0]["n"] = 99
	rawArr, err := json.Marshal(pArr)
	if err != nil || string(rawArr) != `{"arr":[{"n":1}]}` {
		t.Fatalf("array nested map aliased caller mutation: %s, err=%v", rawArr, err)
	}

	type recMap map[string]any
	cyclic := recMap{}
	cyclic["self"] = cyclic
	_ = telegram.NewPayload(telegram.Entry{Key: "cycle", Value: cyclic})
}
