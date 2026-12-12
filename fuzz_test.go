package telegram_test

import (
	"encoding/json"
	"errors"
	"fmt"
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

// FuzzPercentEncodedTokenRedaction exercises mixed raw bytes and percent
// escapes, including valid escapes next to malformed ones.
func FuzzPercentEncodedTokenRedaction(f *testing.F) {
	f.Add([]byte{0, 1, 2}, "")
	f.Add([]byte{1}, "broken %ZZ")
	f.Add([]byte{2}, "broken %")
	f.Add([]byte{1, 2}, "mixed %0")
	f.Add([]byte{}, "plain")

	f.Fuzz(func(t *testing.T, mask []byte, prefix string) {
		const token = "123456:ALPHA-BRAVO-CHARLIE"
		const suffix = "ALPHA-BRAVO-CHARLIE"
		if len(prefix) > 1024 {
			t.Skip()
		}
		encode := func(value string) string {
			var out strings.Builder
			for i := range len(value) {
				mode := byte(0)
				if len(mask) > 0 {
					mode = mask[i%len(mask)] % 3
				}
				switch mode {
				case 1:
					fmt.Fprintf(&out, "%%%02X", value[i])
				case 2:
					fmt.Fprintf(&out, "%%%02x", value[i])
				default:
					out.WriteByte(value[i])
				}
			}
			return out.String()
		}

		for _, secret := range []string{token, suffix} {
			encoded := encode(secret)
			description := prefix + " (" + encoded + ")"
			body, err := json.Marshal(map[string]any{"ok": false, "description": description})
			if err != nil {
				t.Fatal(err)
			}
			for _, output := range []string{
				telegram.RedactToken(description, token),
				telegram.ParseAPIError(400, body, token).Error(),
			} {
				if strings.Contains(output, encoded) || strings.Contains(output, suffix) {
					t.Fatalf("redaction left the raw or encoded secret in %q", output)
				}
				if decoded, err := url.PathUnescape(output); err == nil && strings.Contains(decoded, suffix) {
					t.Fatalf("decoded output contains the secret: %q", output)
				}
			}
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
		envErr := json.Unmarshal(data, &env)
		if envErr == nil {
			err := env.Validate()
			if env.TokenRedacted() && !errors.Is(err, telegram.ErrRedactedToken) {
				t.Fatalf("redacted envelope passed Validate() with err=%v", err)
			}
			_ = env.String()
			_, _ = json.Marshal(env)
		}
		var msg telegram.Message
		if err := json.Unmarshal(data, &msg); err == nil {
			if envErr != nil || (!env.IsZero() && env.Kind() != telegram.KindMessage) {
				t.Fatal("builder decoded without a matching envelope")
			}
			if env.TokenRedacted() && !errors.Is(msg.Validate(), telegram.ErrRedactedToken) {
				t.Fatal("redacted builder did not return ErrRedactedToken")
			}
		}
	})
}

// FuzzMalformedMessageJSON builds syntactically valid JSON with invalid
// envelope or builder field types. A rejected decode must preserve a receiver.
func FuzzMalformedMessageJSON(f *testing.F) {
	shapes := []string{
		`[%s]`,
		`{"kind":[%s]}`,
		`{"kind":"message","shared":[%s]}`,
		`{"kind":"message","shared":{"payload":[%s]}}`,
		`{"kind":"message","shared":{"token_redacted":[%s]}}`,
		`{"kind":"message","text":[%s]}`,
		`{"kind":"message","chunk_size":[%s]}`,
		`{"kind":"location","shared":{"payload":{"note":%s}}}`,
	}
	for i := range shapes {
		f.Add(uint8(i), "seed")
	}
	f.Fuzz(func(t *testing.T, shape uint8, value string) {
		original := telegram.NewMessage("original")
		before, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		quoted, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		index := int(shape) % len(shapes)
		input := fmt.Appendf(nil, shapes[index], quoted)
		if err := json.Unmarshal(input, &original); err == nil {
			t.Fatalf("builder accepted malformed shape %d", index)
		}
		after, err := json.Marshal(original)
		if err != nil || string(after) != string(before) {
			t.Fatalf("malformed shape %d changed the builder (marshal error: %v)", index, err)
		}
	})
}
