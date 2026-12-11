package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func unmarshalBuilderEnvelope(data []byte, want EnvelopeKind) (Envelope, error) {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return Envelope{}, nil
	}
	var env Envelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return Envelope{}, err
	}
	if env.IsZero() || env.kind != want {
		return Envelope{}, fmt.Errorf("telegram: expected %q JSON payload, got %q", want, env.kind)
	}
	return env, nil
}

// MarshalJSON encodes m using the fail-closed [Envelope] format, stripping any
// raw per-message bot token override into "token_redacted": true.
func (m Message) MarshalJSON() ([]byte, error) { return m.Envelope().MarshalJSON() }

// UnmarshalJSON restores m from JSON produced by [Message.MarshalJSON] or [Envelope.MarshalJSON].
func (m *Message) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindMessage)
	if err != nil {
		return err
	}
	if env.message == nil {
		*m = Message{}
		return nil
	}
	*m = *env.message
	return nil
}

// MarshalJSON encodes f using the fail-closed [Envelope] format.
func (f File) MarshalJSON() ([]byte, error) { return f.Envelope().MarshalJSON() }

// UnmarshalJSON restores f from JSON produced by [File.MarshalJSON] or [Envelope.MarshalJSON].
func (f *File) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindFile)
	if err != nil {
		return err
	}
	if env.file == nil {
		*f = File{}
		return nil
	}
	*f = *env.file
	return nil
}

// MarshalJSON encodes l using the fail-closed [Envelope] format.
func (l Location) MarshalJSON() ([]byte, error) { return l.Envelope().MarshalJSON() }

// UnmarshalJSON restores l from JSON produced by [Location.MarshalJSON] or [Envelope.MarshalJSON].
func (l *Location) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindLocation)
	if err != nil {
		return err
	}
	if env.location == nil {
		*l = Location{}
		return nil
	}
	*l = *env.location
	return nil
}

// MarshalJSON encodes v using the fail-closed [Envelope] format.
func (v Venue) MarshalJSON() ([]byte, error) { return v.Envelope().MarshalJSON() }

// UnmarshalJSON restores v from JSON produced by [Venue.MarshalJSON] or [Envelope.MarshalJSON].
func (v *Venue) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindVenue)
	if err != nil {
		return err
	}
	if env.venue == nil {
		*v = Venue{}
		return nil
	}
	*v = *env.venue
	return nil
}

// MarshalJSON encodes c using the fail-closed [Envelope] format.
func (c Contact) MarshalJSON() ([]byte, error) { return c.Envelope().MarshalJSON() }

// UnmarshalJSON restores c from JSON produced by [Contact.MarshalJSON] or [Envelope.MarshalJSON].
func (c *Contact) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindContact)
	if err != nil {
		return err
	}
	if env.contact == nil {
		*c = Contact{}
		return nil
	}
	*c = *env.contact
	return nil
}

// MarshalJSON encodes d using the fail-closed [Envelope] format.
func (d Dice) MarshalJSON() ([]byte, error) { return d.Envelope().MarshalJSON() }

// UnmarshalJSON restores d from JSON produced by [Dice.MarshalJSON] or [Envelope.MarshalJSON].
func (d *Dice) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindDice)
	if err != nil {
		return err
	}
	if env.dice == nil {
		*d = Dice{}
		return nil
	}
	*d = *env.dice
	return nil
}

// MarshalJSON encodes p using the fail-closed [Envelope] format.
func (p Poll) MarshalJSON() ([]byte, error) { return p.Envelope().MarshalJSON() }

// UnmarshalJSON restores p from JSON produced by [Poll.MarshalJSON] or [Envelope.MarshalJSON].
func (p *Poll) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindPoll)
	if err != nil {
		return err
	}
	if env.poll == nil {
		*p = Poll{}
		return nil
	}
	*p = *env.poll
	return nil
}

// MarshalJSON encodes g using the fail-closed [Envelope] format.
func (g MediaGroup) MarshalJSON() ([]byte, error) { return g.Envelope().MarshalJSON() }

// UnmarshalJSON restores g from JSON produced by [MediaGroup.MarshalJSON] or [Envelope.MarshalJSON].
func (g *MediaGroup) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindMediaGroup)
	if err != nil {
		return err
	}
	if env.mediaGroup == nil {
		*g = MediaGroup{}
		return nil
	}
	*g = *env.mediaGroup
	return nil
}

// MarshalJSON encodes r using the fail-closed [Envelope] format.
func (r RichMessage) MarshalJSON() ([]byte, error) { return r.Envelope().MarshalJSON() }

// UnmarshalJSON restores r from JSON produced by [RichMessage.MarshalJSON] or [Envelope.MarshalJSON].
func (r *RichMessage) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindRichMessage)
	if err != nil {
		return err
	}
	if env.richMessage == nil {
		*r = RichMessage{}
		return nil
	}
	*r = *env.richMessage
	return nil
}

// MarshalJSON encodes d using the fail-closed [Envelope] format.
func (d RichMessageDraft) MarshalJSON() ([]byte, error) { return d.Envelope().MarshalJSON() }

// UnmarshalJSON restores d from JSON produced by [RichMessageDraft.MarshalJSON] or [Envelope.MarshalJSON].
func (d *RichMessageDraft) UnmarshalJSON(data []byte) error {
	env, err := unmarshalBuilderEnvelope(data, KindRichMessageDraft)
	if err != nil {
		return err
	}
	if env.richMessageDraft == nil {
		*d = RichMessageDraft{}
		return nil
	}
	*d = *env.richMessageDraft
	return nil
}
