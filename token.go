package telegram

import (
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

const (
	maxBotTokenBytes = 256
	redactedTokenStr = "BotToken([redacted])"
	redactedEmptyStr = "BotToken(<empty>)"
	redactedMarker   = "[redacted]"
)

// BotToken wraps a Telegram bot token secret and prevents accidental leakage in
// logs, formatting verbs (%v, %+v, %#v, %s), slog records, and JSON output.
type BotToken struct {
	secret string
}

// NewBotToken validates raw and returns a [BotToken].
//
// Allowed characters are ASCII letters, digits, ':', '_', '-', and '.', up to
// 256 bytes, with no ".." sequence. Validation errors never echo raw.
func NewBotToken(raw string) (BotToken, error) {
	if len(raw) == 0 {
		return BotToken{}, &ValidationError{
			Sentinel: ErrInvalidToken,
			Message:  "Telegram bot token must not be empty",
		}
	}
	if len(raw) > maxBotTokenBytes {
		return BotToken{}, &ValidationError{
			Sentinel: ErrInvalidToken,
			Message:  "Telegram bot token exceeds maximum length of 256 bytes",
		}
	}
	if strings.Contains(raw, "..") {
		return BotToken{}, &ValidationError{
			Sentinel: ErrInvalidToken,
			Message:  "Telegram bot token must not contain '..'",
		}
	}
	for i := range len(raw) {
		b := raw[i]
		valid := (b >= 'a' && b <= 'z') ||
			(b >= 'A' && b <= 'Z') ||
			(b >= '0' && b <= '9') ||
			b == ':' || b == '_' || b == '-' || b == '.'
		if !valid {
			return BotToken{}, &ValidationError{
				Sentinel: ErrInvalidToken,
				Message:  "Telegram bot token contains disallowed characters",
			}
		}
	}
	return BotToken{secret: raw}, nil
}

// IsZero reports whether t holds no token.
func (t BotToken) IsZero() bool {
	return t.secret == ""
}

// ExposeSecret returns the raw bot token string. Callers must never log or
// include the returned value in errors.
func (t BotToken) ExposeSecret() string {
	return t.secret
}

// String returns a redacted placeholder instead of the token.
func (t BotToken) String() string {
	if t.secret == "" {
		return redactedEmptyStr
	}
	return redactedTokenStr
}

// GoString returns a redacted placeholder for %#v formatting.
func (t BotToken) GoString() string {
	return t.String()
}

// Format writes the redacted placeholder for every fmt verb (%v, %+v, %#v, %s, %q).
func (t BotToken) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(t.String()))
}

// LogValue implements [slog.LogValuer] with the token redacted.
func (t BotToken) LogValue() slog.Value {
	return slog.StringValue(t.String())
}

// MarshalText implements [encoding.TextMarshaler] with the token redacted.
func (t BotToken) MarshalText() ([]byte, error) {
	return []byte(t.String()), nil
}

// MarshalJSON refuses to serialize a raw [BotToken] into JSON so credentials
// cannot leak into queued payloads or structured logs.
func (BotToken) MarshalJSON() ([]byte, error) {
	return nil, ErrTokenNotSerializable
}

// UnmarshalJSON refuses to deserialize a [BotToken] from JSON.
func (*BotToken) UnmarshalJSON([]byte) error {
	return ErrTokenNotSerializable
}

// RedactToken replaces raw and percent-encoded occurrences of every token in
// tokens, as well as any "/bot<token>" URL path segments, with "[redacted]".
func RedactToken(text string, tokens ...string) string {
	if text == "" {
		return text
	}
	out := text
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		out = strings.ReplaceAll(out, tok, redactedMarker)
		if pe := url.PathEscape(tok); pe != tok {
			out = strings.ReplaceAll(out, pe, redactedMarker)
		}
		if qe := url.QueryEscape(tok); qe != tok {
			out = strings.ReplaceAll(out, qe, redactedMarker)
		}
		// Also redact the secret suffix after ':' when present and non-trivial.
		if _, secretPart, ok := strings.Cut(tok, ":"); ok && len(secretPart) >= 6 {
			out = strings.ReplaceAll(out, secretPart, redactedMarker)
			if qe := url.QueryEscape(secretPart); qe != secretPart {
				out = strings.ReplaceAll(out, qe, redactedMarker)
			}
		}
	}
	return redactBotPathSegments(out)
}

// asciiLower lowercases only ASCII letters so byte length and offsets match s exactly.
func asciiLower(s string) string {
	b := make([]byte, len(s))
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

// redactBotPathSegments redacts "/bot<non-delim>" URL segments case-insensitively.
func redactBotPathSegments(s string) string {
	lower := asciiLower(s)
	if !strings.Contains(lower, "/bot") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		idx := strings.Index(lower[i:], "/bot")
		if idx < 0 {
			b.WriteString(s[i:])
			break
		}
		pos := i + idx
		after := pos + 4
		// Check whether anything immediately follows "/bot" before delimiter.
		end := after
		for end < len(s) {
			c := s[end]
			if c == '/' || c == '?' || c == '#' || c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '"' || c == '\'' || c == '`' || c == ')' || c == ']' || c == '>' {
				break
			}
			end++
		}
		if end > after {
			b.WriteString(s[i:pos])
			b.WriteString("/bot[redacted]")
			i = end
		} else {
			b.WriteString(s[i:after])
			i = after
		}
	}
	return b.String()
}

// SanitizePeerDescription filters an untrusted Telegram API error description
// fail-closed so reflected tokens, URLs, percent-encoding, or control
// characters cannot leak through [APIError].
func SanitizePeerDescription(desc, activeToken string) string {
	if desc == "" {
		return "no description given"
	}
	if len(desc) > 512 {
		return "description withheld"
	}
	for i := range len(desc) {
		c := desc[i]
		if c < 0x20 || c == 0x7f {
			return "description withheld"
		}
	}
	lower := strings.ToLower(desc)
	if strings.Contains(lower, "://") || strings.Contains(lower, "/bot") {
		return "description withheld"
	}
	if containsPercentEncoding(desc) {
		return "description withheld"
	}
	if containsBotTokenShape(desc) {
		return "description withheld"
	}
	if activeToken != "" {
		if containsTokenFragment(desc, activeToken) {
			return "description withheld"
		}
	}
	return desc
}

func containsPercentEncoding(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '%' && isHexDigit(s[i+1]) && isHexDigit(s[i+2]) {
			return true
		}
	}
	return false
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// containsBotTokenShape detects substrings matching <4+ digits>:<8+ token chars>.
func containsBotTokenShape(s string) bool {
	for i := range len(s) {
		if s[i] != ':' {
			continue
		}
		digits := 0
		for j := i - 1; j >= 0 && s[j] >= '0' && s[j] <= '9'; j-- {
			digits++
		}
		if digits < 4 {
			continue
		}
		tokChars := 0
		for j := i + 1; j < len(s); j++ {
			c := s[j]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
				tokChars++
			} else {
				break
			}
		}
		if tokChars >= 8 {
			return true
		}
	}
	return false
}

func containsTokenFragment(desc, token string) bool {
	if strings.Contains(desc, token) {
		return true
	}
	if pe := url.PathEscape(token); pe != "" && strings.Contains(desc, pe) {
		return true
	}
	if qe := url.QueryEscape(token); qe != "" && strings.Contains(desc, qe) {
		return true
	}
	if botID, secretPart, ok := strings.Cut(token, ":"); ok {
		if len(secretPart) >= 6 && strings.Contains(desc, secretPart) {
			return true
		}
		if len(botID) >= 6 && strings.Contains(desc, botID+":") {
			return true
		}
	}
	return false
}
