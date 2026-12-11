package telegram

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
)

// Entry is one key-value pair in an ordered [Payload].
type Entry struct {
	Key   string
	Value any
}

// Payload is an ordered key-value map representing a Telegram Bot API request
// payload. Insertion order is preserved; setting an existing key replaces its
// value in place, matching PHP associative arrays.
//
// Every mutating method returns a modified copy and leaves the receiver
// unchanged.
type Payload struct {
	entries []Entry
}

// NewPayload constructs a [Payload] from entries in order. Duplicate keys keep
// the first key's position with the last value.
func NewPayload(entries ...Entry) Payload {
	p := Payload{}
	for _, e := range entries {
		p = p.Set(e.Key, e.Value)
	}
	return p
}

// PayloadFromMap constructs a [Payload] from m with keys sorted
// lexicographically for deterministic output.
func PayloadFromMap(m map[string]any) Payload {
	if len(m) == 0 {
		return Payload{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	entries := make([]Entry, len(keys))
	for i, k := range keys {
		entries[i] = Entry{Key: k, Value: cloneValue(m[k])}
	}
	return Payload{entries: entries}
}

// Len returns the number of entries in p.
func (p Payload) Len() int {
	return len(p.entries)
}

// Entries returns a defensive copy of p's entries in order.
func (p Payload) Entries() []Entry {
	if len(p.entries) == 0 {
		return nil
	}
	out := make([]Entry, len(p.entries))
	for i, e := range p.entries {
		out[i] = Entry{Key: e.Key, Value: cloneValue(e.Value)}
	}
	return out
}

// Set returns a copy of p with key set to value. If key already exists, its
// value is updated in place.
func (p Payload) Set(key string, value any) Payload {
	clonedVal := cloneValue(value)
	for i := range p.entries {
		if p.entries[i].Key == key {
			next := slices.Clone(p.entries)
			next[i].Value = clonedVal
			return Payload{entries: next}
		}
	}
	next := make([]Entry, len(p.entries)+1)
	copy(next, p.entries)
	next[len(p.entries)] = Entry{Key: key, Value: clonedVal}
	return Payload{entries: next}
}

// Prepend returns a copy of p with key set to value at the front of the payload
// (or updated in place if key already exists at index 0; if key exists later it
// is moved to index 0).
func (p Payload) Prepend(key string, value any) Payload {
	clonedVal := cloneValue(value)
	next := make([]Entry, 0, len(p.entries)+1)
	next = append(next, Entry{Key: key, Value: clonedVal})
	for _, e := range p.entries {
		if e.Key == key {
			continue
		}
		next = append(next, e)
	}
	return Payload{entries: next}
}

// Delete returns a copy of p without key.
func (p Payload) Delete(key string) Payload {
	idx := -1
	for i := range p.entries {
		if p.entries[i].Key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return p
	}
	next := make([]Entry, 0, len(p.entries)-1)
	next = append(next, p.entries[:idx]...)
	next = append(next, p.entries[idx+1:]...)
	return Payload{entries: next}
}

// Get returns the value for key and true if present.
func (p Payload) Get(key string) (any, bool) {
	for _, e := range p.entries {
		if e.Key == key {
			return cloneValue(e.Value), true
		}
	}
	return nil, false
}

// Has reports whether key exists in p (even when its value is nil).
func (p Payload) Has(key string) bool {
	for _, e := range p.entries {
		if e.Key == key {
			return true
		}
	}
	return false
}

// Merge returns a copy of p with all entries from m applied in sorted key order.
func (p Payload) Merge(m map[string]any) Payload {
	if len(m) == 0 {
		return p
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := p
	for _, k := range keys {
		out = out.Set(k, m[k])
	}
	return out
}

// MergePayload returns a copy of p with all entries from other applied in order.
func (p Payload) MergePayload(other Payload) Payload {
	out := p
	for _, e := range other.entries {
		out = out.Set(e.Key, e.Value)
	}
	return out
}

// ToMap returns a deep-copied map representation of p.
func (p Payload) ToMap() map[string]any {
	out := make(map[string]any, len(p.entries))
	for _, e := range p.entries {
		out[e.Key] = cloneValue(e.Value)
	}
	return out
}

// MarshalJSON encodes p as a JSON object preserving entry order without HTML
// escaping of '<', '>', or '&'.
func (p Payload) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, e := range p.entries {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := encodeJSONBytes(e.Key)
		if err != nil {
			return nil, err
		}
		vb, err := encodeJSONBytes(e.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// UnmarshalJSON decodes a JSON object into p preserving key order and exact
// int64 values for integer JSON numbers.
func (p *Payload) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*p = Payload{}
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return errors.New("telegram: payload must be a JSON object")
	}
	var entries []Entry
	for dec.More() {
		ktok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := ktok.(string)
		if !ok {
			return errors.New("telegram: expected string key in JSON object")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		val, err := decodeOrderedJSONValue(raw)
		if err != nil {
			return err
		}
		entries = append(entries, Entry{Key: key, Value: val})
	}
	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if endDelim, ok := endTok.(json.Delim); !ok || endDelim != '}' {
		return errors.New("telegram: unterminated JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("telegram: trailing data after JSON object")
	}
	*p = NewPayload(entries...)
	return nil
}

func decodeOrderedJSONValue(raw []byte) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	switch trimmed[0] {
	case '{':
		var obj Payload
		if err := obj.UnmarshalJSON(trimmed); err != nil {
			return nil, err
		}
		return obj, nil
	case '[':
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		arr := make([]any, 0)
		for dec.More() {
			var elem json.RawMessage
			if err := dec.Decode(&elem); err != nil {
				return nil, err
			}
			v, err := decodeOrderedJSONValue(elem)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return arr, nil
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, err
		}
		return s, nil
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return nil, err
		}
		return b, nil
	default:
		s := string(trimmed)
		if !bytes.ContainsAny(trimmed, ".eE") {
			if i, err := strconv.ParseInt(s, 10, 64); err == nil {
				return i, nil
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, err
		}
		return f, nil
	}
}

func encodeJSONBytes(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	return b, nil
}

func encodeJSONString(v any) (string, error) {
	b, err := encodeJSONBytes(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

type cloneVisitKey struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func cloneValue(v any) any {
	return cloneValueSeen(v, nil)
}

func cloneValueSeen(v any, seen map[cloneVisitKey]any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case Payload:
		return Payload{entries: val.Entries()}
	case *Payload:
		if val == nil {
			return nil
		}
		cp := Payload{entries: val.Entries()}
		return &cp
	case map[string]any:
		if val == nil {
			return nil
		}
		if seen == nil {
			seen = make(map[cloneVisitKey]any)
		}
		key := cloneVisitKey{typ: reflect.TypeOf(val), ptr: reflect.ValueOf(val).Pointer()}
		if existing, ok := seen[key]; ok {
			return existing
		}
		cp := make(map[string]any, len(val))
		seen[key] = cp
		for k, elem := range val {
			cp[k] = cloneValueSeen(elem, seen)
		}
		return cp
	case []any:
		if val == nil {
			return nil
		}
		if len(val) == 0 {
			return []any{}
		}
		if seen == nil {
			seen = make(map[cloneVisitKey]any)
		}
		key := cloneVisitKey{typ: reflect.TypeOf(val), ptr: reflect.ValueOf(val).Pointer(), len: len(val)}
		if existing, ok := seen[key]; ok {
			return existing
		}
		cp := make([]any, len(val))
		seen[key] = cp
		for i, elem := range val {
			cp[i] = cloneValueSeen(elem, seen)
		}
		return cp
	case []map[string]any:
		if val == nil {
			return nil
		}
		if len(val) == 0 {
			return []map[string]any{}
		}
		if seen == nil {
			seen = make(map[cloneVisitKey]any)
		}
		key := cloneVisitKey{typ: reflect.TypeOf(val), ptr: reflect.ValueOf(val).Pointer(), len: len(val)}
		if existing, ok := seen[key]; ok {
			return existing
		}
		cp := make([]map[string]any, len(val))
		seen[key] = cp
		for i, elem := range val {
			if elem != nil {
				cp[i] = cloneValueSeen(elem, seen).(map[string]any)
			}
		}
		return cp
	case []string:
		return slices.Clone(val)
	case []int:
		return slices.Clone(val)
	case []byte:
		return slices.Clone(val)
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
			if seen == nil {
				seen = make(map[cloneVisitKey]any)
			}
			key := cloneVisitKey{typ: rv.Type(), ptr: rv.Pointer(), len: rv.Len()}
			if existing, ok := seen[key]; ok {
				return existing
			}
			cp := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
			seen[key] = cp.Interface()
			for i := range rv.Len() {
				elem := cloneValueSeen(rv.Index(i).Interface(), seen)
				if elem != nil {
					cp.Index(i).Set(reflect.ValueOf(elem))
				}
			}
			return cp.Interface()
		case reflect.Array:
			cp := reflect.New(rv.Type()).Elem()
			for i := range rv.Len() {
				elem := cloneValueSeen(rv.Index(i).Interface(), seen)
				if elem != nil {
					cp.Index(i).Set(reflect.ValueOf(elem))
				}
			}
			return cp.Interface()
		case reflect.Map:
			if rv.IsNil() {
				return v
			}
			if seen == nil {
				seen = make(map[cloneVisitKey]any)
			}
			key := cloneVisitKey{typ: rv.Type(), ptr: rv.Pointer()}
			if existing, ok := seen[key]; ok {
				return existing
			}
			cp := reflect.MakeMapWithSize(rv.Type(), rv.Len())
			seen[key] = cp.Interface()
			iter := rv.MapRange()
			for iter.Next() {
				val := cloneValueSeen(iter.Value().Interface(), seen)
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
