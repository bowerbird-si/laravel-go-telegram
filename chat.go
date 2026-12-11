package telegram

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
)

type chatIDKind uint8

const (
	chatIDUnset chatIDKind = iota
	chatIDInt
	chatIDString
)

// ChatID represents a Telegram target chat identifier: either an integer chat
// ID (for example 12345 or -1001234567890) or a channel/chat string (for
// example "@my_channel"). Its zero value represents an unset chat ID.
//
// ChatID is comparable and round-trips cleanly through JSON.
//
// PHP equivalent: int|string $chatId in HasSharedLogic::to().
type ChatID struct {
	kind chatIDKind
	i    int64
	s    string
}

// ChatIDInt constructs a numeric [ChatID].
func ChatIDInt(id int64) ChatID {
	return ChatID{kind: chatIDInt, i: id}
}

// ChatIDString constructs a string [ChatID] (such as "@my_channel").
func ChatIDString(id string) ChatID {
	return ChatID{kind: chatIDString, s: id}
}

// IsSet reports whether c holds either an integer or a string chat ID.
func (c ChatID) IsSet() bool {
	return c.kind != chatIDUnset
}

// IsInt reports whether c holds a numeric chat ID.
func (c ChatID) IsInt() bool {
	return c.kind == chatIDInt
}

// IsString reports whether c holds a string chat ID.
func (c ChatID) IsString() bool {
	return c.kind == chatIDString
}

// Int64 returns the numeric chat ID and true when c is numeric.
func (c ChatID) Int64() (int64, bool) {
	if c.kind != chatIDInt {
		return 0, false
	}
	return c.i, true
}

// StringVal returns the string chat ID and true when c is a string.
func (c ChatID) StringVal() (string, bool) {
	if c.kind != chatIDString {
		return "", false
	}
	return c.s, true
}

// Value returns the underlying int64, string, or nil when unset.
func (c ChatID) Value() any {
	switch c.kind {
	case chatIDInt:
		return c.i
	case chatIDString:
		return c.s
	default:
		return nil
	}
}

// String formats c for display (decimal digits for int, raw string for string,
// or "" when unset).
func (c ChatID) String() string {
	switch c.kind {
	case chatIDInt:
		return strconv.FormatInt(c.i, 10)
	case chatIDString:
		return c.s
	default:
		return ""
	}
}

// MarshalJSON encodes c as a JSON integer, JSON string, or null.
func (c ChatID) MarshalJSON() ([]byte, error) {
	switch c.kind {
	case chatIDInt:
		return strconv.AppendInt(nil, c.i, 10), nil
	case chatIDString:
		return encodeJSONBytes(c.s)
	default:
		return []byte("null"), nil
	}
}

// UnmarshalJSON decodes a JSON integer, JSON string, or null into c.
func (c *ChatID) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*c = ChatID{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*c = ChatIDString(s)
		return nil
	}
	i, err := strconv.ParseInt(string(trimmed), 10, 64)
	if err != nil {
		return errors.New("telegram: chat_id must be a JSON integer, string, or null")
	}
	*c = ChatIDInt(i)
	return nil
}

func chatIDFromAny(v any) (ChatID, bool) {
	switch val := v.(type) {
	case ChatID:
		return val, val.IsSet()
	case int:
		return ChatIDInt(int64(val)), true
	case int64:
		return ChatIDInt(val), true
	case int32:
		return ChatIDInt(int64(val)), true
	case uint:
		return ChatIDInt(int64(val)), true
	case uint64:
		return ChatIDInt(int64(val)), true
	case string:
		return ChatIDString(val), true
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return ChatIDInt(i), true
		}
		return ChatID{}, false
	default:
		return ChatID{}, false
	}
}
