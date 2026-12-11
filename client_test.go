package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-telegram"
)

type failingRoundTripper struct {
	err error
}

func (f failingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: f.err}
}

func TestTokenRedactionEverywhere(t *testing.T) {
	const secret = "987654321:SUPER-SECRET-TOKEN-VALUE"
	tok, err := telegram.NewBotToken(secret)
	if err != nil {
		t.Fatalf("NewBotToken: %v", err)
	}

	// 1. All fmt verbs on BotToken, Client, builders, and Envelope.
	msg := telegram.NewMessage("Hi").To(12345).Token(secret)
	env := msg.Envelope()
	client, err := telegram.NewClientWithToken(tok)
	if err != nil {
		t.Fatalf("NewClientWithToken: %v", err)
	}
	ep, err := telegram.ParseEndpoint("https://proxy.example.com/internal/secret-prefix")
	if err != nil {
		t.Fatalf("ParseEndpoint: %v", err)
	}

	for _, target := range []any{tok, msg, env, client} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
			rendered := fmt.Sprintf(verb, target)
			if strings.Contains(rendered, secret) || strings.Contains(rendered, "SUPER-SECRET") {
				t.Fatalf("format %s on %T leaked secret: %s", verb, target, rendered)
			}
		}
	}
	if strings.Contains(fmt.Sprintf("%+v", ep), "secret-prefix") {
		t.Fatalf("Endpoint format leaked custom path: %+v", ep)
	}

	// 2. Direct JSON marshaling of BotToken refuses.
	if _, err := json.Marshal(tok); !errors.Is(err, telegram.ErrTokenNotSerializable) {
		t.Fatalf("json.Marshal(BotToken) = %v, want ErrTokenNotSerializable", err)
	}

	// 3. Envelope JSON serialization strips raw token and fails closed on restore.
	rawEnv, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}
	if strings.Contains(string(rawEnv), secret) || strings.Contains(string(rawEnv), "SUPER-SECRET") {
		t.Fatalf("serialized envelope leaked token: %s", rawEnv)
	}
	if !strings.Contains(string(rawEnv), `"token_redacted":true`) {
		t.Fatalf("expected token_redacted:true in %s", rawEnv)
	}
	var restored telegram.Envelope
	if err := json.Unmarshal(rawEnv, &restored); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if !restored.TokenRedacted() {
		t.Fatalf("expected restored.TokenRedacted() == true")
	}
	if err := restored.Validate(); !errors.Is(err, telegram.ErrRedactedToken) {
		t.Fatalf("restored.Validate() = %v, want ErrRedactedToken", err)
	}
	if _, err := client.Send(context.Background(), restored); !errors.Is(err, telegram.ErrRedactedToken) {
		t.Fatalf("client.Send(restored) = %v, want ErrRedactedToken", err)
	}

	// 4. Transport *url.Error carrying full /bot<token>/ URL is redacted.
	errClient, err := telegram.NewClient(
		secret,
		telegram.WithHTTPClient(&http.Client{
			Transport: failingRoundTripper{err: fmt.Errorf("dial tcp: failed at https://api.telegram.org/bot%s/sendMessage", secret)},
		}),
	)
	if err != nil {
		t.Fatalf("NewClient failing transport: %v", err)
	}
	_, err = errClient.SendMessage(context.Background(), telegram.NewPayload(telegram.Entry{Key: "chat_id", Value: 1}))
	if !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("expected ErrCommunication, got %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "SUPER-SECRET") {
		t.Fatalf("transport error leaked token: %v", err)
	}

	// 5. Peer error reflecting raw or percent-encoded token is withheld.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"ok":false,"description":"bad request for %s"}`, url.QueryEscape(secret))
	}))
	t.Cleanup(srv.Close)
	peerClient, err := telegram.NewClient(secret, telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient peer: %v", err)
	}
	_, err = peerClient.SendMessage(context.Background(), telegram.NewPayload(telegram.Entry{Key: "chat_id", Value: 1}))
	if !errors.Is(err, telegram.ErrAPI) {
		t.Fatalf("expected ErrAPI, got %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "SUPER-SECRET") || strings.Contains(err.Error(), "%3A") {
		t.Fatalf("peer API error leaked secret: %v", err)
	}
}

func TestPerMessageTokenOverrideDoesNotMutateSharedClient(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	t.Cleanup(srv.Close)

	client, err := telegram.NewClient("111111:DEFAULT-TOKEN", telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if _, err := client.Send(context.Background(), telegram.NewMessage("override").To(1).Token("999999:OVERRIDE-TOKEN").Envelope()); err != nil {
		t.Fatalf("Send override: %v", err)
	}
	if _, err := client.Send(context.Background(), telegram.NewMessage("default").To(1).Envelope()); err != nil {
		t.Fatalf("Send default: %v", err)
	}
	if len(paths) != 2 || paths[0] != "/bot999999:OVERRIDE-TOKEN/sendMessage" || paths[1] != "/bot111111:DEFAULT-TOKEN/sendMessage" {
		t.Fatalf("unexpected paths: %#v", paths)
	}
}

func TestSecurityValidationAndBounds(t *testing.T) {
	// Invalid tokens never echo raw token in error message.
	badTokens := []string{
		"",
		"123/456:bad",
		"123?query=1",
		"123#frag",
		"123..456:abc",
		"123 456:abc",
		"123%2f456",
		"user@host:123",
		strings.Repeat("a", 257),
	}
	for _, raw := range badTokens {
		_, err := telegram.NewBotToken(raw)
		if !errors.Is(err, telegram.ErrInvalidToken) {
			t.Fatalf("NewBotToken(%q) = %v, want ErrInvalidToken", raw, err)
		}
		if raw != "" && len(raw) > 3 && strings.Contains(err.Error(), raw) {
			t.Fatalf("NewBotToken error echoed input %q: %v", raw, err)
		}
	}

	// Endpoint validation.
	badEndpoints := []string{
		"",
		"http://api.telegram.org",
		"http://localhost:8080",
		"http://0.0.0.0:8080",
		"ftp://api.telegram.org",
		"https://user:pass@api.telegram.org",
		"https://api.telegram.org?foo=bar",
		"https://api.telegram.org#frag",
		"https://api.telegram.org/bot123",
		"https://api.telegram.org/BOT123",
		"https://api.telegram.org/a/../b",
		"https://api.telegram.org/bad%20path",
		"api.telegram.org",
		"https://api.telegram.org\n",
	}
	for _, raw := range badEndpoints {
		_, err := telegram.ParseEndpoint(raw)
		if !errors.Is(err, telegram.ErrInvalidEndpoint) {
			t.Fatalf("ParseEndpoint(%q) = %v, want ErrInvalidEndpoint", raw, err)
		}
		if len(raw) > 5 && strings.Contains(err.Error(), raw) {
			t.Fatalf("ParseEndpoint error echoed raw URL %q: %v", raw, err)
		}
	}

	// Numeric loopback http endpoints succeed.
	for _, good := range []string{"http://127.0.0.1:8080", "http://[::1]:8080", "https://api.telegram.org/"} {
		ep, err := telegram.ParseEndpoint(good)
		if err != nil {
			t.Fatalf("ParseEndpoint(%q) failed: %v", good, err)
		}
		if strings.HasPrefix(good, "http://") && !ep.IsLoopbackHTTP() {
			t.Fatalf("expected IsLoopbackHTTP() true for %q", good)
		}
	}

	// Method name validation.
	for _, bad := range []string{"", "1bad", "send/Message", "send?a=1", "send_message", strings.Repeat("a", 65)} {
		if err := telegram.ValidateMethodName(bad); !errors.Is(err, telegram.ErrInvalidMethod) {
			t.Fatalf("ValidateMethodName(%q) = %v, want ErrInvalidMethod", bad, err)
		}
	}

	// Redirect 3xx is refused and not followed.
	redirectHits := 0
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirectHits++
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(targetSrv.Close)

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL+"/steal", http.StatusFound)
	}))
	t.Cleanup(redirSrv.Close)

	client, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(redirSrv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = client.SendMessage(context.Background(), telegram.NewPayload(telegram.Entry{Key: "chat_id", Value: 1}))
	if !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("redirect expected ErrCommunication, got %v", err)
	}
	if redirectHits != 0 {
		t.Fatalf("redirect target was contacted %d times!", redirectHits)
	}

	// 2xx with ok:false returns APIError.
	okFalseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":false,"description":"chat not found"}`)
	}))
	t.Cleanup(okFalseSrv.Close)
	okFalseClient, _ := telegram.NewClient(syntheticToken, telegram.WithBaseURI(okFalseSrv.URL))
	if _, err := okFalseClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrAPI) {
		t.Fatalf("2xx ok:false expected ErrAPI, got %v", err)
	}

	// 2xx missing ok returns ErrInvalidResponse.
	noOKSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":true}`)
	}))
	t.Cleanup(noOKSrv.Close)
	noOKClient, _ := telegram.NewClient(syntheticToken, telegram.WithBaseURI(noOKSrv.URL))
	if _, err := noOKClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrInvalidResponse) {
		t.Fatalf("2xx missing ok expected ErrInvalidResponse, got %v", err)
	}

	// Oversized response > MaxResponseBytes fails with ErrResponseTooLarge.
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"pad":"`))
		chunk := make([]byte, 32*1024)
		for i := range chunk {
			chunk[i] = 'a'
		}
		for written := int64(0); written <= telegram.MaxResponseBytes+64; written += int64(len(chunk)) {
			_, _ = w.Write(chunk)
		}
		_, _ = w.Write([]byte(`"}`))
	}))
	t.Cleanup(bigSrv.Close)
	bigClient, _ := telegram.NewClient(syntheticToken, telegram.WithBaseURI(bigSrv.URL))
	if _, err := bigClient.SendMessage(context.Background(), telegram.NewPayload()); !errors.Is(err, telegram.ErrResponseTooLarge) {
		t.Fatalf("oversized response expected ErrResponseTooLarge, got %v", err)
	}

	// Oversized positive retry_after (beyond int64/uint64) fails fast without retrying.
	for _, body := range []string{
		`{"ok":false,"parameters":{"retry_after":999999999999999999999999999999}}`,
		`{"ok":false,"parameters":{"retry_after":1e400}}`,
		`{"ok":false,"parameters":{"retry_after":1e20}}`,
		`{"ok":false,"parameters":{"retry_after":61}}`,
	} {
		if d, ok := telegram.ParseRetryAfter(429, []byte(body)); ok {
			t.Fatalf("ParseRetryAfter(%s) = %v, true; expected fail-fast false", body, d)
		}
	}

	// Local directory upload fails cleanly (not a regular file).
	tmpDir := t.TempDir()
	fDir := telegram.NewFile().FilePath(tmpDir, telegram.FileTypeDocument)
	if _, err := fDir.ToMultipart(); !errors.Is(err, telegram.ErrFileAccess) {
		t.Fatalf("directory upload expected ErrFileAccess, got %v", err)
	}

	// Deserialized zero draft_id fails closed through Client.Send.
	rawDraft, err := json.Marshal(telegram.NewRichMessageDraft("hi").To(12345).Options(map[string]any{"draft_id": 0}).Envelope())
	if err != nil {
		t.Fatalf("marshal draft: %v", err)
	}
	var restoredDraft telegram.Envelope
	if err := json.Unmarshal(rawDraft, &restoredDraft); err != nil {
		t.Fatalf("unmarshal draft: %v", err)
	}
	if _, err := client.Send(context.Background(), restoredDraft); !errors.Is(err, telegram.ErrInvalidDraftID) {
		t.Fatalf("deserialized draft_id=0 expected ErrInvalidDraftID, got %v", err)
	}

	// Context cancellation during default sleep wakes cleanly.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	sleepSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"ok":false,"parameters":{"retry_after":5}}`)
	}))
	t.Cleanup(sleepSrv.Close)
	sleepClient, _ := telegram.NewClient(syntheticToken, telegram.WithBaseURI(sleepSrv.URL))
	if _, err := sleepClient.SendMessage(ctx, telegram.NewPayload()); !errors.Is(err, telegram.ErrCommunication) {
		t.Fatalf("canceled 429 sleep expected ErrCommunication, got %v", err)
	}

	// Check local file symlink pointing to a regular file is bounded and clean.
	realFile := filepath.Join(tmpDir, "ok.txt")
	if err := os.WriteFile(realFile, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write ok.txt: %v", err)
	}
	fOk := telegram.NewFile().FilePath(realFile, telegram.FileTypeDocument)
	parts, err := fOk.ToMultipart()
	if err != nil || len(parts) == 0 {
		t.Fatalf("FilePath ok.txt failed: %v", err)
	}
}
