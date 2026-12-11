package telegram_test

import (
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// FuzzParseEndpoint ensures ParseEndpoint never panics, never echoes rejected
// URLs, and independently validates that plain HTTP is accepted ONLY for
// unzoned, non-mapped numeric loopback IP addresses.
func FuzzParseEndpoint(f *testing.F) {
	f.Add("https://api.telegram.org")
	f.Add("http://127.0.0.1:8080")
	f.Add("http://[::1]:9000/")
	f.Add("http://[::ffff:127.0.0.1]:8080")
	f.Add("http://[::1%25eth0]:8080")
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
		if strings.ContainsAny(base, "?#%\\ \t\r\n") {
			t.Fatalf("canonical BaseURI contains disallowed characters: %q", base)
		}
		u, parseErr := url.Parse(base)
		if parseErr != nil || u.User != nil {
			t.Fatalf("canonical BaseURI invalid or has userinfo: %q", base)
		}
		if u.Scheme == "http" {
			// Independent oracle: parse Hostname directly with netip.ParseAddr.
			addr, addrErr := netip.ParseAddr(u.Hostname())
			if addrErr != nil || addr.Zone() != "" || addr.Is4In6() || !addr.IsLoopback() {
				t.Fatalf("non-loopback or mapped/zoned http accepted: %q (host=%q)", base, u.Hostname())
			}
		} else if u.Scheme != "https" {
			t.Fatalf("unexpected scheme %q in %q", u.Scheme, base)
		}
	})
}

// FuzzReplyAndRedaction ensures DecodeResponse, ParseRetryAfter, ParseAPIError,
// and RedactToken never panic and never leak active bot tokens or fragments.
func FuzzReplyAndRedaction(f *testing.F) {
	const tok = "123456:ALPHA-BRAVO-CHARLIE"
	f.Add(400, []byte(`{"ok":false,"description":"chat not found"}`))
	f.Add(400, []byte(`{"ok":false,"description":"leaked BRAVO-CHARLIE fragment"}`))
	f.Add(400, []byte("{\"ok\":false,\"description\":\"ctrl\u0085char\"}"))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":99999999999999999999999999}}`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":61.0}}`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":5}}trailing`))
	f.Add(429, []byte(`{"ok":false,"parameters":{"retry_after":`))
	f.Add(400, []byte(`{"ok":false,"description":"failed at https://api.telegram.org/bot123456:ALPHA-BRAVO-CHARLIE/sendMessage"}`))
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
		for _, forbidden := range []string{tok, "ALPHA-BRAVO-CHARLIE", "BRAVO-CHARLIE", url.QueryEscape(tok)} {
			if strings.Contains(msg, forbidden) {
				t.Fatalf("ParseAPIError leaked %q in %q", forbidden, msg)
			}
		}
		redacted := telegram.RedactToken(string(body), tok)
		if strings.Contains(redacted, tok) || strings.Contains(redacted, "ALPHA-BRAVO-CHARLIE") || strings.Contains(redacted, "123456%3aALPHA") {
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

// FuzzEnvelopeJSON ensures arbitrary JSON never panics Envelope.UnmarshalJSON
// and that token_redacted envelopes always fail Validate() with ErrRedactedToken.
func FuzzEnvelopeJSON(f *testing.F) {
	f.Add([]byte(`{"kind":"message","shared":{"payload":{"chat_id":12345}},"text":"hi"}`))
	f.Add([]byte(`{"kind":"message","shared":{"payload":{"chat_id":12345},"token_redacted":true},"text":"hi"}`))
	f.Add([]byte(`{"shared":{"token_redacted":true}}`))
	f.Add([]byte(`{"kind":"rich_message_draft","shared":{"payload":{"draft_id":0}}}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		var env telegram.Envelope
		if err := json.Unmarshal(data, &env); err == nil {
			err = env.Validate()
			if env.TokenRedacted() && !errors.Is(err, telegram.ErrRedactedToken) {
				t.Fatalf("redacted envelope passed Validate() with err=%v", err)
			}
			_ = env.String()
			_, _ = json.Marshal(env)
		}
		var msg telegram.Message
		if err := json.Unmarshal(data, &msg); err == nil {
			if strings.Contains(string(data), `"token_redacted":true`) && msg.Validate() == nil {
				t.Fatalf("builder with token_redacted:true passed Validate(): %s", data)
			}
		}
	})
}
