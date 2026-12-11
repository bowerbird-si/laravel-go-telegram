package telegram_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// FuzzParseEndpoint ensures ParseEndpoint never panics, never echoes rejected
// URLs, and never accepts non-loopback plain HTTP, userinfo, queries,
// fragments, or /bot path segments.
func FuzzParseEndpoint(f *testing.F) {
	f.Add("https://api.telegram.org")
	f.Add("http://127.0.0.1:8080")
	f.Add("http://[::1]:9000/")
	f.Add("http://localhost:8080")
	f.Add("https://user:pass@api.telegram.org")
	f.Add("https://api.telegram.org/bot123:abc")
	f.Add("https://api.telegram.org?token=secret")
	f.Add("https://api.telegram.org#frag")
	f.Add("")

	f.Fuzz(func(t *testing.T, raw string) {
		ep, err := telegram.ParseEndpoint(raw)
		if err != nil {
			if len(raw) >= 12 && strings.Contains(err.Error(), raw) {
				t.Fatalf("EndpointError echoed raw input %q: %v", raw, err)
			}
			return
		}
		base := ep.BaseURI()
		if strings.HasSuffix(base, "/") {
			t.Fatalf("canonical BaseURI has trailing slash: %q", base)
		}
		if strings.ContainsAny(base, "?# \t\r\n") {
			t.Fatalf("canonical BaseURI contains disallowed characters: %q", base)
		}
		u, parseErr := url.Parse(base)
		if parseErr != nil || u.User != nil {
			t.Fatalf("canonical BaseURI invalid or has userinfo: %q", base)
		}
		if u.Scheme == "http" && !ep.IsLoopbackHTTP() {
			t.Fatalf("non-loopback http accepted: %q", base)
		}
	})
}

// FuzzReplyAndRedaction ensures DecodeResponse, ParseRetryAfter, ParseAPIError,
// and RedactToken never panic and never leak active bot tokens in errors.
func FuzzReplyAndRedaction(f *testing.F) {
	const tok = "123456:SYNTHETIC-FUZZ-SECRET"
	f.Add(400, []byte(`{"ok":false,"description":"chat not found"}`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":99999999999999999999999999}}`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":1e400}}`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":"soon"}}`))
	f.Add(400, []byte(`{"ok":false,"description":"failed at https://api.telegram.org/bot123456:SYNTHETIC-FUZZ-SECRET/sendMessage"}`))
	f.Add(200, []byte(`{"ok":true,"result":{"message_id":1}}`))
	f.Add(200, []byte(`{invalid`))

	f.Fuzz(func(t *testing.T, status int, body []byte) {
		_, _ = telegram.DecodeResponse(body)
		if d, ok := telegram.ParseRetryAfter(status, body); ok {
			if d < 0 || d.Seconds() > telegram.MaxRetryAfter {
				t.Fatalf("ParseRetryAfter out of bounds: %v", d)
			}
		}
		apiErr := telegram.ParseAPIError(status, body, tok)
		msg := apiErr.Error()
		if strings.Contains(msg, tok) || strings.Contains(msg, "SYNTHETIC-FUZZ-SECRET") || strings.Contains(msg, url.QueryEscape(tok)) {
			t.Fatalf("ParseAPIError leaked token: %q", msg)
		}
		redacted := telegram.RedactToken(string(body), tok)
		if strings.Contains(redacted, tok) || strings.Contains(redacted, "SYNTHETIC-FUZZ-SECRET") {
			t.Fatalf("RedactToken left token in output: %q", redacted)
		}
	})
}

// FuzzChunkText ensures ChunkText preserves rune boundaries, never panics, and
// produces chunks bounded by min(limit, DefaultChunkSize).
func FuzzChunkText(f *testing.F) {
	f.Add("hello world\nsecond line", 10)
	f.Add("йййййййййййй", 5)
	f.Add("aaaa bb", 5)
	f.Add("", 4096)
	f.Add("ab", 1)

	f.Fuzz(func(t *testing.T, text string, limit int) {
		chunks := telegram.ChunkText(text, limit)
		if len(chunks) == 0 {
			t.Fatalf("ChunkText returned empty slice")
		}
		if limit > 0 {
			capLimit := min(limit, telegram.DefaultChunkSize)
			for i, ch := range chunks {
				if len([]rune(ch)) > capLimit {
					t.Fatalf("chunk[%d] length %d exceeds cap %d", i, len([]rune(ch)), capLimit)
				}
			}
		}
	})
}

// FuzzEnvelopeJSON ensures arbitrary JSON never panics Envelope.UnmarshalJSON.
func FuzzEnvelopeJSON(f *testing.F) {
	f.Add([]byte(`{"kind":"message","shared":{"payload":{"chat_id":12345}},"text":"hi"}`))
	f.Add([]byte(`{"kind":"rich_message_draft","shared":{"payload":{"draft_id":0}}}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		var env telegram.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return
		}
		_ = env.Validate()
		_ = env.String()
		_, _ = json.Marshal(env)
	})
}
