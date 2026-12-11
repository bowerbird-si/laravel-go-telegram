package telegram

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
)

// EnvelopeKind identifies which builder payload an [Envelope] holds.
type EnvelopeKind string

const (
	// KindMessage holds a [Message] (sendMessage).
	KindMessage EnvelopeKind = "message"
	// KindFile holds a [File] (sendDocument / sendPhoto / ...).
	KindFile EnvelopeKind = "file"
	// KindLocation holds a [Location] (sendLocation).
	KindLocation EnvelopeKind = "location"
	// KindVenue holds a [Venue] (sendVenue).
	KindVenue EnvelopeKind = "venue"
	// KindContact holds a [Contact] (sendContact).
	KindContact EnvelopeKind = "contact"
	// KindDice holds a [Dice] (sendDice).
	KindDice EnvelopeKind = "dice"
	// KindPoll holds a [Poll] (sendPoll).
	KindPoll EnvelopeKind = "poll"
	// KindMediaGroup holds a [MediaGroup] (sendMediaGroup).
	KindMediaGroup EnvelopeKind = "media_group"
	// KindRichMessage holds a [RichMessage] (sendRichMessage).
	KindRichMessage EnvelopeKind = "rich_message"
	// KindRichMessageDraft holds a [RichMessageDraft] (sendRichMessageDraft).
	KindRichMessageDraft EnvelopeKind = "rich_message_draft"
)

// Envelope wraps any of the 10 Telegram message builders for delivery through
// [Client.Send] or Laravel for Go's single-type notification channel.
//
// Envelope implements json.Marshaler and json.Unmarshaler for queued
// notifications. Any raw per-message Token override is stripped during
// serialization and replaced with "token_redacted": true so queued payloads and
// test fakes never contain credentials; deserialized envelopes with redacted
// tokens fail closed with [ErrRedactedToken]. Use Bot(name) for queued
// multi-bot delivery.
type Envelope struct {
	kind             EnvelopeKind
	message          *Message
	file             *File
	location         *Location
	venue            *Venue
	contact          *Contact
	dice             *Dice
	poll             *Poll
	mediaGroup       *MediaGroup
	richMessage      *RichMessage
	richMessageDraft *RichMessageDraft
}

// TextEnvelope wraps plain text in a default [Message] [Envelope], matching
// PHP's TelegramChannel plain-string coercion.
func TextEnvelope(content string) Envelope {
	return NewMessage(content).Envelope()
}

// Wrap wraps a supported Telegram message value (any of the 10 builders, an
// existing [Envelope], or a plain string) into an [Envelope].
func Wrap(v any) (Envelope, error) {
	switch m := v.(type) {
	case Envelope:
		return m, nil
	case string:
		return TextEnvelope(m), nil
	case Message:
		return m.Envelope(), nil
	case *Message:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Message")
		}
		return m.Envelope(), nil
	case File:
		return m.Envelope(), nil
	case *File:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *File")
		}
		return m.Envelope(), nil
	case Location:
		return m.Envelope(), nil
	case *Location:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Location")
		}
		return m.Envelope(), nil
	case Venue:
		return m.Envelope(), nil
	case *Venue:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Venue")
		}
		return m.Envelope(), nil
	case Contact:
		return m.Envelope(), nil
	case *Contact:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Contact")
		}
		return m.Envelope(), nil
	case Dice:
		return m.Envelope(), nil
	case *Dice:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Dice")
		}
		return m.Envelope(), nil
	case Poll:
		return m.Envelope(), nil
	case *Poll:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *Poll")
		}
		return m.Envelope(), nil
	case MediaGroup:
		return m.Envelope(), nil
	case *MediaGroup:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *MediaGroup")
		}
		return m.Envelope(), nil
	case RichMessage:
		return m.Envelope(), nil
	case *RichMessage:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *RichMessage")
		}
		return m.Envelope(), nil
	case RichMessageDraft:
		return m.Envelope(), nil
	case *RichMessageDraft:
		if m == nil {
			return Envelope{}, errors.New("telegram: nil *RichMessageDraft")
		}
		return m.Envelope(), nil
	default:
		return Envelope{}, fmt.Errorf("telegram: unsupported message type %T", v)
	}
}

// IsZero reports whether e carries no message.
func (e Envelope) IsZero() bool {
	return e.kind == ""
}

// Kind returns the message kind carried by e.
func (e Envelope) Kind() EnvelopeKind {
	return e.kind
}

// MethodName returns the Telegram Bot API method name for e.
func (e Envelope) MethodName() string {
	switch e.kind {
	case KindMessage:
		return "sendMessage"
	case KindFile:
		if e.file != nil {
			return e.file.Type().MethodName()
		}
		return FileTypeDocument.MethodName()
	case KindLocation:
		return "sendLocation"
	case KindVenue:
		return "sendVenue"
	case KindContact:
		return "sendContact"
	case KindDice:
		return "sendDice"
	case KindPoll:
		return "sendPoll"
	case KindMediaGroup:
		return "sendMediaGroup"
	case KindRichMessage:
		return "sendRichMessage"
	case KindRichMessageDraft:
		return "sendRichMessageDraft"
	default:
		return ""
	}
}

func (e Envelope) shared() shared {
	switch e.kind {
	case KindMessage:
		if e.message != nil {
			return e.message.s
		}
	case KindFile:
		if e.file != nil {
			return e.file.s
		}
	case KindLocation:
		if e.location != nil {
			return e.location.s
		}
	case KindVenue:
		if e.venue != nil {
			return e.venue.s
		}
	case KindContact:
		if e.contact != nil {
			return e.contact.s
		}
	case KindDice:
		if e.dice != nil {
			return e.dice.s
		}
	case KindPoll:
		if e.poll != nil {
			return e.poll.s
		}
	case KindMediaGroup:
		if e.mediaGroup != nil {
			return e.mediaGroup.s
		}
	case KindRichMessage:
		if e.richMessage != nil {
			return e.richMessage.s
		}
	case KindRichMessageDraft:
		if e.richMessageDraft != nil {
			return e.richMessageDraft.inner.s
		}
	}
	return shared{}
}

// CanSend reports whether e passes its sendWhen condition.
func (e Envelope) CanSend() bool {
	if e.IsZero() {
		return false
	}
	return e.shared().canSend()
}

// ToNotGiven reports whether chat_id is unset or nil on the wrapped message.
func (e Envelope) ToNotGiven() bool {
	return e.shared().toNotGiven()
}

// ChatID returns the resolved chat_id on the wrapped message, if set.
func (e Envelope) ChatID() (ChatID, bool) {
	return e.shared().chatID()
}

// WithChatID returns a copy of e with chat_id set to id.
func (e Envelope) WithChatID(id ChatID) Envelope {
	switch e.kind {
	case KindMessage:
		if e.message != nil {
			m := e.message.ToChatID(id)
			return m.Envelope()
		}
	case KindFile:
		if e.file != nil {
			f := e.file.ToChatID(id)
			return f.Envelope()
		}
	case KindLocation:
		if e.location != nil {
			l := e.location.ToChatID(id)
			return l.Envelope()
		}
	case KindVenue:
		if e.venue != nil {
			v := e.venue.ToChatID(id)
			return v.Envelope()
		}
	case KindContact:
		if e.contact != nil {
			c := e.contact.ToChatID(id)
			return c.Envelope()
		}
	case KindDice:
		if e.dice != nil {
			d := e.dice.ToChatID(id)
			return d.Envelope()
		}
	case KindPoll:
		if e.poll != nil {
			p := e.poll.ToChatID(id)
			return p.Envelope()
		}
	case KindMediaGroup:
		if e.mediaGroup != nil {
			g := e.mediaGroup.ToChatID(id)
			return g.Envelope()
		}
	case KindRichMessage:
		if e.richMessage != nil {
			r := e.richMessage.ToChatID(id)
			return r.Envelope()
		}
	case KindRichMessageDraft:
		if e.richMessageDraft != nil {
			d := e.richMessageDraft.ToChatID(id)
			return d.Envelope()
		}
	}
	return e
}

// BotName returns the named bot selector on e, or "" for the default bot.
func (e Envelope) BotName() string {
	return e.shared().botName
}

// HasToken reports whether e carries a per-message token override (or had one
// redacted on serialization).
func (e Envelope) HasToken() bool {
	return e.shared().hasToken()
}

func (e Envelope) tokenOverride() (BotToken, bool) {
	s := e.shared()
	if s.token.IsZero() {
		return BotToken{}, false
	}
	return s.token, true
}

// TokenRedacted reports whether e carried a raw per-message token that was
// redacted during serialization.
func (e Envelope) TokenRedacted() bool {
	return e.shared().tokenRedacted
}

// Validate checks e for build-time validation errors, unencodable rich message
// payloads, and redacted tokens. Missing draft_id on a [RichMessageDraft] is
// checked at send time so sendWhen(false) and unaddressed notifications skip
// cleanly.
func (e Envelope) Validate() error {
	if e.IsZero() {
		return nil
	}
	switch e.kind {
	case KindRichMessage:
		if e.richMessage != nil {
			return e.richMessage.Validate()
		}
	case KindRichMessageDraft:
		if e.richMessageDraft != nil {
			return e.richMessageDraft.Validate()
		}
	}
	return e.shared().validate()
}

// ToPayload returns the top-level Bot API payload for e (excluding multipart
// binary file data and never including bot tokens).
func (e Envelope) ToPayload() Payload {
	switch e.kind {
	case KindMessage:
		if e.message != nil {
			return e.message.ToPayload()
		}
	case KindFile:
		if e.file != nil {
			return e.file.ToPayload()
		}
	case KindLocation:
		if e.location != nil {
			return e.location.ToPayload()
		}
	case KindVenue:
		if e.venue != nil {
			return e.venue.ToPayload()
		}
	case KindContact:
		if e.contact != nil {
			return e.contact.ToPayload()
		}
	case KindDice:
		if e.dice != nil {
			return e.dice.ToPayload()
		}
	case KindPoll:
		if e.poll != nil {
			return e.poll.ToPayload()
		}
	case KindMediaGroup:
		if e.mediaGroup != nil {
			return e.mediaGroup.ToPayload()
		}
	case KindRichMessage:
		if e.richMessage != nil {
			return e.richMessage.ToPayload()
		}
	case KindRichMessageDraft:
		if e.richMessageDraft != nil {
			return e.richMessageDraft.ToPayload()
		}
	}
	return Payload{}
}

// Message returns the wrapped [Message] and true when Kind() == [KindMessage].
func (e Envelope) Message() (Message, bool) {
	if e.kind == KindMessage && e.message != nil {
		return *e.message, true
	}
	return Message{}, false
}

// File returns the wrapped [File] and true when Kind() == [KindFile].
func (e Envelope) File() (File, bool) {
	if e.kind == KindFile && e.file != nil {
		cp := *e.file
		cp.upload = e.file.upload.clone()
		return cp, true
	}
	return File{}, false
}

// RichMessageDraft returns the wrapped [RichMessageDraft] and true when
// Kind() == [KindRichMessageDraft].
func (e Envelope) RichMessageDraft() (RichMessageDraft, bool) {
	if e.kind == KindRichMessageDraft && e.richMessageDraft != nil {
		return *e.richMessageDraft, true
	}
	return RichMessageDraft{}, false
}

type serializedUpload struct {
	Kind      string `json:"kind,omitempty"`
	Name      string `json:"name,omitempty"`
	FilePath  string `json:"file_path,omitempty"`
	RawBytes  []byte `json:"raw_bytes,omitempty"`
	Filename  string `json:"filename,omitempty"`
	HasUpload bool   `json:"has_upload,omitempty"`
}

func (u uploadSource) toSerialized() serializedUpload {
	var kind string
	switch u.kind {
	case uploadPath:
		kind = "path"
	case uploadBytes:
		kind = "bytes"
	}
	return serializedUpload{
		Kind:      kind,
		Name:      u.name,
		FilePath:  u.filePath,
		RawBytes:  slices.Clone(u.rawBytes),
		Filename:  u.filename,
		HasUpload: u.hasUpload(),
	}
}

func uploadFromSerialized(su serializedUpload) uploadSource {
	var kind uploadKind
	switch su.Kind {
	case "path":
		kind = uploadPath
	case "bytes":
		kind = uploadBytes
	default:
		if su.HasUpload {
			if su.FilePath != "" {
				kind = uploadPath
			} else {
				kind = uploadBytes
			}
		}
	}
	return uploadSource{
		kind:     kind,
		name:     su.Name,
		filePath: su.FilePath,
		rawBytes: slices.Clone(su.RawBytes),
		filename: su.Filename,
	}
}

type serializedEnvelope struct {
	Kind        EnvelopeKind       `json:"kind"`
	Shared      serializedShared   `json:"shared"`
	Text        string             `json:"text,omitempty"`
	ChunkSize   int                `json:"chunk_size,omitempty"`
	FileType    FileType           `json:"file_type,omitempty"`
	Upload      *serializedUpload  `json:"upload,omitempty"`
	Media       []Payload          `json:"media,omitempty"`
	Attachments []serializedUpload `json:"attachments,omitempty"`
	Rich        *Payload           `json:"rich,omitempty"`
}

// MarshalJSON encodes e for queued notifications while stripping any raw
// per-message bot token override into "token_redacted": true.
func (e Envelope) MarshalJSON() ([]byte, error) {
	if e.IsZero() {
		return []byte("null"), nil
	}
	if err := e.shared().buildErr; err != nil {
		return nil, err
	}
	ser := serializedEnvelope{
		Kind:   e.kind,
		Shared: e.shared().toSerialized(),
	}
	switch e.kind {
	case KindMessage:
		ser.Text = e.message.text
		ser.ChunkSize = e.message.chunkSize
	case KindFile:
		ser.FileType = e.file.Type()
		if e.file.upload.hasUpload() {
			u := e.file.upload.toSerialized()
			ser.Upload = &u
		}
	case KindMediaGroup:
		ser.Media = e.mediaGroup.media
		if len(e.mediaGroup.attachments) > 0 {
			ser.Attachments = make([]serializedUpload, len(e.mediaGroup.attachments))
			for i, a := range e.mediaGroup.attachments {
				ser.Attachments[i] = a.toSerialized()
			}
		}
	case KindRichMessage:
		rich := e.richMessage.rich
		ser.Rich = &rich
	case KindRichMessageDraft:
		rich := e.richMessageDraft.inner.rich
		ser.Rich = &rich
	}
	return encodeJSONBytes(ser)
}

// UnmarshalJSON restores e from queued notification JSON.
func (e *Envelope) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*e = Envelope{}
		return nil
	}
	var ser serializedEnvelope
	if err := json.Unmarshal(trimmed, &ser); err != nil {
		return err
	}
	if ser.Kind == "" {
		if ser.Shared.TokenRedacted {
			return &ValidationError{
				Sentinel: ErrRedactedToken,
				Message:  "per-message raw token overrides cannot be serialized for queued delivery; configure a named bot instead",
			}
		}
		if bytes.Equal(trimmed, []byte("{}")) {
			*e = Envelope{}
			return nil
		}
		return errors.New("telegram: envelope JSON missing kind")
	}
	sh := sharedFromSerialized(ser.Shared)
	switch ser.Kind {
	case KindMessage:
		m := Message{s: sh, text: ser.Text, chunkSize: ser.ChunkSize}
		*e = m.Envelope()
	case KindFile:
		ft := ser.FileType
		if ft == "" {
			ft = FileTypeDocument
		}
		if _, err := ParseFileType(string(ft)); err != nil {
			return err
		}
		f := File{s: sh, fileType: ft}
		if ser.Upload != nil {
			f.upload = uploadFromSerialized(*ser.Upload)
		}
		*e = f.Envelope()
	case KindLocation:
		l := Location{s: sh}
		*e = l.Envelope()
	case KindVenue:
		v := Venue{s: sh}
		*e = v.Envelope()
	case KindContact:
		c := Contact{s: sh}
		*e = c.Envelope()
	case KindDice:
		d := Dice{s: sh}
		*e = d.Envelope()
	case KindPoll:
		p := Poll{s: sh}
		*e = p.Envelope()
	case KindMediaGroup:
		g := MediaGroup{s: sh, media: ser.Media}
		if len(ser.Attachments) > 0 {
			g.attachments = make([]uploadSource, len(ser.Attachments))
			for i, a := range ser.Attachments {
				g.attachments[i] = uploadFromSerialized(a)
			}
		}
		*e = g.Envelope()
	case KindRichMessage:
		r := RichMessage{s: sh}
		if ser.Rich != nil {
			r.rich = *ser.Rich
		}
		*e = r.Envelope()
	case KindRichMessageDraft:
		r := RichMessage{s: sh}
		if ser.Rich != nil {
			r.rich = *ser.Rich
		}
		d := RichMessageDraft{inner: r}
		*e = d.Envelope()
	default:
		return fmt.Errorf("telegram: unknown envelope kind %q", ser.Kind)
	}
	return nil
}

// String returns a redacted summary without exposing any bot token.
func (e Envelope) String() string {
	if e.IsZero() {
		return "telegram.Envelope{<empty>}"
	}
	return fmt.Sprintf("telegram.Envelope{kind:%s, %s}", e.kind, e.shared().safeSummary(string(e.kind)))
}

// GoString returns a redacted summary for %#v formatting.
func (e Envelope) GoString() string { return e.String() }

// Format writes the redacted summary for every fmt verb.
func (e Envelope) Format(f fmt.State, _ rune) { formatSafe(f, e.String()) }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (e Envelope) LogValue() slog.Value { return logValueSafe(e.String()) }
