package telegram

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// EncodeFormParams encodes p as an application/x-www-form-urlencoded body
// preserving key order and matching PHP's Telegram::formParams() +
// http_build_query():
//   - nil values are omitted;
//   - bools encode as "1" and "0";
//   - arrays, slices, maps, and nested Payloads are JSON-encoded;
//   - keys and values are form-escaped with '+' for spaces.
func EncodeFormParams(p Payload) ([]byte, error) {
	entries := p.Entries()
	var buf bytes.Buffer
	first := true
	for _, e := range entries {
		val, include, err := formatFormValue(e.Value)
		if err != nil {
			return nil, fmt.Errorf("telegram: encode form field %q: %w", e.Key, err)
		}
		if !include {
			continue
		}
		if !first {
			buf.WriteByte('&')
		}
		first = false
		buf.WriteString(url.QueryEscape(e.Key))
		buf.WriteByte('=')
		buf.WriteString(url.QueryEscape(val))
	}
	return buf.Bytes(), nil
}

func formatFormValue(v any) (string, bool, error) {
	switch val := v.(type) {
	case nil:
		return "", false, nil
	case string:
		return val, true, nil
	case bool:
		if val {
			return "1", true, nil
		}
		return "0", true, nil
	case int:
		return strconv.Itoa(val), true, nil
	case int64:
		return strconv.FormatInt(val, 10), true, nil
	case int32:
		return strconv.FormatInt(int64(val), 10), true, nil
	case uint:
		return strconv.FormatUint(uint64(val), 10), true, nil
	case uint64:
		return strconv.FormatUint(val, 10), true, nil
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return "", false, &ValidationError{
				Sentinel: ErrInvalidResponse,
				Message:  "telegram: non-finite float value (NaN/Inf) is not supported",
			}
		}
		return strconv.FormatFloat(val, 'f', -1, 64), true, nil
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false, &ValidationError{
				Sentinel: ErrInvalidResponse,
				Message:  "telegram: non-finite float value (NaN/Inf) is not supported",
			}
		}
		return strconv.FormatFloat(f, 'f', -1, 32), true, nil
	case json.Number:
		return val.String(), true, nil
	case ChatID:
		if !val.IsSet() {
			return "", false, nil
		}
		return val.String(), true, nil
	case ParseMode:
		return string(val), true, nil
	case FileType:
		return string(val), true, nil
	default:
		s, err := encodeJSONString(val)
		if err != nil {
			return "", false, err
		}
		return s, true, nil
	}
}

func formatMultipartFieldBytes(v any) ([]byte, error) {
	if v == nil {
		// Preserve nil as an empty part, matching Guzzle multipart semantics.
		return nil, nil
	}
	s, _, err := formatFormValue(v)
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// EncodeMultipart encodes parts into a multipart/form-data payload using a
// random non-colliding boundary, sanitized basename-only filenames, escaped
// header parameter quotes/backslashes, and explicit per-part Content-Type
// headers.
func EncodeMultipart(parts []MultipartPart) (contentType string, body []byte, err error) {
	renderedParts := make([][]byte, len(parts))
	for i, part := range parts {
		if part.IsFile {
			if int64(len(part.Bytes)) > MaxUploadBytes {
				return "", nil, &ValidationError{
					Sentinel: ErrUploadTooLarge,
					Message:  fmt.Sprintf("upload exceeds %d bytes", MaxUploadBytes),
				}
			}
			renderedParts[i] = part.Bytes
		} else {
			b, convErr := formatMultipartFieldBytes(part.Value)
			if convErr != nil {
				return "", nil, fmt.Errorf("telegram: encode multipart field %q: %w", part.Name, convErr)
			}
			renderedParts[i] = b
		}
	}

	boundary, err := selectMultipartBoundary(parts, renderedParts)
	if err != nil {
		return "", nil, err
	}

	var buf bytes.Buffer
	for i, part := range parts {
		safeName := escapeMultipartParam(stripHeaderControlChars(part.Name))
		buf.WriteString("--")
		buf.WriteString(boundary)
		buf.WriteString("\r\n")
		if part.IsFile {
			safeFilename := sanitizeMultipartFilename(part.Filename)
			if safeFilename == "" {
				safeFilename = "file"
			}
			buf.WriteString(`Content-Disposition: form-data; name="`)
			buf.WriteString(safeName)
			buf.WriteString(`"; filename="`)
			buf.WriteString(escapeMultipartParam(safeFilename))
			buf.WriteString("\"\r\n")
			buf.WriteString("Content-Type: application/octet-stream\r\n\r\n")
		} else {
			buf.WriteString(`Content-Disposition: form-data; name="`)
			buf.WriteString(safeName)
			buf.WriteString("\"\r\n")
			buf.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		}
		buf.Write(renderedParts[i])
		buf.WriteString("\r\n")
	}
	buf.WriteString("--")
	buf.WriteString(boundary)
	buf.WriteString("--\r\n")

	return "multipart/form-data; boundary=" + boundary, buf.Bytes(), nil
}

func selectMultipartBoundary(parts []MultipartPart, rendered [][]byte) (string, error) {
	var raw [24]byte
	for range 16 {
		if _, err := rand.Read(raw[:]); err != nil {
			return "", fmt.Errorf("telegram: generate multipart boundary: %w", err)
		}
		boundary := "laravelgotelegram_" + hex.EncodeToString(raw[:])
		boundaryBytes := []byte(boundary)
		collides := false
		for i, p := range parts {
			if strings.Contains(p.Name, boundary) || strings.Contains(p.Filename, boundary) || bytes.Contains(rendered[i], boundaryBytes) {
				collides = true
				break
			}
		}
		if !collides {
			return boundary, nil
		}
	}
	return "", fmt.Errorf("telegram: failed to find non-colliding multipart boundary")
}

func stripHeaderControlChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		if c == '\r' || c == '\n' || c == 0 {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func escapeMultipartParam(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		if c == '\\' || c == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func sanitizeMultipartFilename(raw string) string {
	cleaned := stripHeaderControlChars(raw)
	if cleaned == "" {
		return ""
	}
	normalized := strings.ReplaceAll(cleaned, `\`, "/")
	base := path.Base(normalized)
	if base == "" || base == "." || base == ".." || base == "/" {
		return ""
	}
	return base
}
