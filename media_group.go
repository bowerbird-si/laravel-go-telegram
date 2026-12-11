package telegram

import (
	"fmt"
	"log/slog"
	"slices"
)

var allowedMediaGroupPayloadKeys = map[string]struct{}{
	"business_connection_id":    {},
	"chat_id":                   {},
	"message_thread_id":         {},
	"direct_messages_topic_id":  {},
	"disable_notification":      {},
	"protect_content":           {},
	"allow_paid_broadcast":      {},
	"message_effect_id":         {},
	"suggested_post_parameters": {},
	"reply_parameters":          {},
}

// MediaItemOption configures one item appended to a [MediaGroup].
type MediaItemOption func(*mediaItemConfig)

type mediaItemConfig struct {
	caption  *string
	filename string
}

// WithCaption sets an optional caption on a [MediaGroup] item. When the media
// group has a parse_mode set, that parse_mode is copied onto the item.
func WithCaption(caption string) MediaItemOption {
	return func(c *mediaItemConfig) {
		s := caption
		c.caption = &s
	}
}

// WithFilename sets an optional upload filename for a [MediaGroup] item.
// Providing a filename forces multipart upload (treating a string source that
// is not a readable local file as raw bytes, matching PHP).
func WithFilename(filename string) MediaItemOption {
	return func(c *mediaItemConfig) {
		c.filename = filename
	}
}

// MediaGroup builds a Telegram sendMediaGroup payload (2-10 photos, videos,
// audio files, documents, or live photos) with remote URLs/file IDs and/or
// multipart attach://fileN uploads.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramMediaGroup.
type MediaGroup struct {
	s           shared
	media       []Payload
	attachments []uploadSource
}

// NewMediaGroup returns an empty [MediaGroup] with default [ParseModeMarkdown].
// PHP equivalent: TelegramMediaGroup::create().
func NewMediaGroup() MediaGroup {
	var g MediaGroup
	g.s = g.s.parseMode(ParseModeMarkdown)
	return g
}

// Photo appends a photo item (remote URL/file_id, local file path, or raw
// bytes when [WithFilename] is passed).
// PHP equivalent: TelegramMediaGroup::photo().
func (g MediaGroup) Photo(media string, opts ...MediaItemOption) MediaGroup {
	return g.addMedia(FileTypePhoto, media, opts...)
}

// PhotoBytes explicitly appends an in-memory photo attachment without touching
// the filesystem.
func (g MediaGroup) PhotoBytes(data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	return g.addMediaBytes(FileTypePhoto, data, filename, opts...)
}

// Video appends a video item. PHP equivalent: TelegramMediaGroup::video().
func (g MediaGroup) Video(media string, opts ...MediaItemOption) MediaGroup {
	return g.addMedia(FileTypeVideo, media, opts...)
}

// VideoBytes explicitly appends an in-memory video attachment.
func (g MediaGroup) VideoBytes(data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	return g.addMediaBytes(FileTypeVideo, data, filename, opts...)
}

// Audio appends an audio item. PHP equivalent: TelegramMediaGroup::audio().
func (g MediaGroup) Audio(media string, opts ...MediaItemOption) MediaGroup {
	return g.addMedia(FileTypeAudio, media, opts...)
}

// AudioBytes explicitly appends an in-memory audio attachment.
func (g MediaGroup) AudioBytes(data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	return g.addMediaBytes(FileTypeAudio, data, filename, opts...)
}

// Document appends a document item. PHP equivalent: TelegramMediaGroup::document().
func (g MediaGroup) Document(media string, opts ...MediaItemOption) MediaGroup {
	return g.addMedia(FileTypeDocument, media, opts...)
}

// DocumentBytes explicitly appends an in-memory document attachment.
func (g MediaGroup) DocumentBytes(data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	return g.addMediaBytes(FileTypeDocument, data, filename, opts...)
}

// LivePhoto appends a live photo item. PHP equivalent: TelegramMediaGroup::livePhoto().
func (g MediaGroup) LivePhoto(media string, opts ...MediaItemOption) MediaGroup {
	return g.addMedia(FileTypeLivePhoto, media, opts...)
}

// LivePhotoBytes explicitly appends an in-memory live photo attachment.
func (g MediaGroup) LivePhotoBytes(data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	return g.addMediaBytes(FileTypeLivePhoto, data, filename, opts...)
}

func isAllowedMediaGroupType(ft FileType) bool {
	switch ft {
	case FileTypePhoto, FileTypeVideo, FileTypeAudio, FileTypeDocument, FileTypeLivePhoto:
		return true
	default:
		return false
	}
}

func (g MediaGroup) addMedia(ft FileType, source string, opts ...MediaItemOption) MediaGroup {
	if !isAllowedMediaGroupType(ft) {
		g.s = g.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidFileIdentifier,
			Message:  fmt.Sprintf("Invalid file identifier: %s", ft),
		})
		return g
	}
	cfg := mediaItemConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	item := NewPayload(Entry{Key: "type", Value: string(ft)})
	if isRemoteIdentifier(source, cfg.filename) {
		item = item.Set("media", source)
	} else {
		var src uploadSource
		attachName := fmt.Sprintf("file%d", len(g.attachments))
		switch {
		case isReadableLocalFile(source):
			src = uploadSource{
				kind:     uploadPath,
				name:     attachName,
				filePath: source,
				filename: cfg.filename,
			}
		case cfg.filename != "":
			src = uploadSource{
				kind:     uploadBytes,
				name:     attachName,
				rawBytes: []byte(source),
				filename: cfg.filename,
			}
		default:
			g.s = g.s.recordErr(&ValidationError{
				Sentinel: ErrInvalidFileIdentifier,
				Message:  fmt.Sprintf("Invalid file identifier: %s", source),
			})
			return g
		}
		item = item.Set("media", "attach://"+attachName)
		nextAttach := make([]uploadSource, len(g.attachments)+1)
		for i, a := range g.attachments {
			nextAttach[i] = a.clone()
		}
		nextAttach[len(g.attachments)] = src
		g.attachments = nextAttach
	}

	item = g.applyItemCaption(item, cfg.caption)
	nextMedia := make([]Payload, len(g.media)+1)
	copy(nextMedia, g.media)
	nextMedia[len(g.media)] = item
	g.media = nextMedia
	return g
}

func (g MediaGroup) addMediaBytes(ft FileType, data []byte, filename string, opts ...MediaItemOption) MediaGroup {
	if !isAllowedMediaGroupType(ft) {
		g.s = g.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidFileIdentifier,
			Message:  fmt.Sprintf("Invalid file identifier: %s", ft),
		})
		return g
	}
	cfg := mediaItemConfig{filename: filename}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	attachName := fmt.Sprintf("file%d", len(g.attachments))
	item := NewPayload(
		Entry{Key: "type", Value: string(ft)},
		Entry{Key: "media", Value: "attach://" + attachName},
	)
	item = g.applyItemCaption(item, cfg.caption)

	nextAttach := make([]uploadSource, len(g.attachments)+1)
	for i, a := range g.attachments {
		nextAttach[i] = a.clone()
	}
	nextAttach[len(g.attachments)] = uploadSource{
		kind:     uploadBytes,
		name:     attachName,
		rawBytes: slices.Clone(data),
		filename: cfg.filename,
	}
	g.attachments = nextAttach

	nextMedia := make([]Payload, len(g.media)+1)
	copy(nextMedia, g.media)
	nextMedia[len(g.media)] = item
	g.media = nextMedia
	return g
}

func (g MediaGroup) applyItemCaption(item Payload, caption *string) Payload {
	if caption == nil {
		return item
	}
	item = item.Set("caption", *caption)
	if pm, ok := g.s.getPayloadValue("parse_mode"); ok {
		if pmStr, ok := pm.(string); ok {
			item = item.Set("parse_mode", pmStr)
		}
	}
	return item
}

// HasAttachments reports whether any item in g requires multipart upload.
// PHP equivalent: TelegramMediaGroup::hasAttachments().
func (g MediaGroup) HasAttachments() bool {
	return len(g.attachments) > 0
}

// AllowedPayload returns only the top-level parameters accepted by Telegram's
// sendMediaGroup endpoint, preserving insertion order.
//
// PHP equivalent: TelegramMediaGroup::allowedPayload().
func (g MediaGroup) AllowedPayload() Payload {
	var out Payload
	for _, e := range g.s.payload.Entries() {
		if _, ok := allowedMediaGroupPayloadKeys[e.Key]; ok {
			out = out.Set(e.Key, e.Value)
		}
	}
	return out
}

// ToPayload returns the form payload (`AllowedPayload()` plus JSON-encoded `media`).
// PHP equivalent: TelegramMediaGroup::toArray() when hasAttachments() is false.
func (g MediaGroup) ToPayload() Payload {
	mediaSlice := g.media
	if mediaSlice == nil {
		mediaSlice = []Payload{}
	}
	encodedMedia, err := encodeJSONString(mediaSlice)
	if err != nil {
		return g.AllowedPayload()
	}
	return g.AllowedPayload().Set("media", encodedMedia)
}

// ToMap returns the form payload as a map.
func (g MediaGroup) ToMap() map[string]any {
	return g.ToPayload().ToMap()
}

// ToMultipart returns the multipart parts for g (allowed payload fields plus
// each attach://fileN upload).
// PHP equivalent: TelegramMediaGroup::toArray() when hasAttachments() is true.
func (g MediaGroup) ToMultipart() ([]MultipartPart, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	parts := payloadToMultipartParts(g.ToPayload())
	for _, att := range g.attachments {
		p, err := att.toMultipartPart()
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// To sets a numeric chat ID.
func (g MediaGroup) To(chatID int64) MediaGroup { g.s = g.s.toInt(chatID); return g }

// ToUsername sets a string chat ID.
func (g MediaGroup) ToUsername(chatID string) MediaGroup { g.s = g.s.toString(chatID); return g }

// ToChatID sets a [ChatID].
func (g MediaGroup) ToChatID(chatID ChatID) MediaGroup { g.s = g.s.toChatID(chatID); return g }

// ToNotGiven reports whether chat_id is unset or nil.
func (g MediaGroup) ToNotGiven() bool { return g.s.toNotGiven() }

// ParseMode sets the default parse_mode applied to subsequently added captioned items.
func (g MediaGroup) ParseMode(mode ParseMode) MediaGroup { g.s = g.s.parseMode(mode); return g }

// ParseModeString sets parse_mode from a raw string for captioned items.
func (g MediaGroup) ParseModeString(mode string) MediaGroup {
	g.s = g.s.parseModeString(mode)
	return g
}

// Normal unsets parse_mode so subsequent captioned items omit parse_mode.
func (g MediaGroup) Normal() MediaGroup { g.s = g.s.normal(); return g }

// DisableNotification sends silently.
func (g MediaGroup) DisableNotification(disable ...bool) MediaGroup {
	g.s = g.s.disableNotification(disable...)
	return g
}

// BusinessConnectionID sets business_connection_id.
func (g MediaGroup) BusinessConnectionID(id string) MediaGroup {
	g.s = g.s.businessConnectionID(id)
	return g
}

// MessageThreadID sets message_thread_id.
func (g MediaGroup) MessageThreadID(id int64) MediaGroup { g.s = g.s.messageThreadID(id); return g }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (g MediaGroup) DirectMessagesTopicID(id int64) MediaGroup {
	g.s = g.s.directMessagesTopicID(id)
	return g
}

// ProtectContent sets protect_content.
func (g MediaGroup) ProtectContent(protect ...bool) MediaGroup {
	g.s = g.s.protectContent(protect...)
	return g
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (g MediaGroup) AllowPaidBroadcast(allow ...bool) MediaGroup {
	g.s = g.s.allowPaidBroadcast(allow...)
	return g
}

// MessageEffectID sets message_effect_id.
func (g MediaGroup) MessageEffectID(id string) MediaGroup { g.s = g.s.messageEffectID(id); return g }

// ReplyParameters sets reply_parameters.
func (g MediaGroup) ReplyParameters(params map[string]any) MediaGroup {
	g.s = g.s.replyParameters(params)
	return g
}

// SuggestedPostParameters sets suggested_post_parameters.
func (g MediaGroup) SuggestedPostParameters(params map[string]any) MediaGroup {
	g.s = g.s.suggestedPostParameters(params)
	return g
}

// Token sets a per-message bot token override.
func (g MediaGroup) Token(token string) MediaGroup { g.s = g.s.withToken(token); return g }

// BotToken sets a validated per-message [BotToken] override.
func (g MediaGroup) BotToken(token BotToken) MediaGroup { g.s = g.s.withBotToken(token); return g }

// HasToken reports whether a per-message token override is set.
func (g MediaGroup) HasToken() bool { return g.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (g MediaGroup) Bot(name string) MediaGroup { g.s = g.s.withBot(name); return g }

// BotName returns the named bot selector.
func (g MediaGroup) BotName() string { return g.s.botName }

// Options merges additional parameters (filtered by [MediaGroup.AllowedPayload]).
func (g MediaGroup) Options(opts map[string]any) MediaGroup { g.s = g.s.options(opts); return g }

// SendWhen gates delivery on cond.
func (g MediaGroup) SendWhen(cond bool) MediaGroup { g.s = g.s.sendWhen(cond); return g }

// SendWhenFunc gates delivery on fn().
func (g MediaGroup) SendWhenFunc(fn func() bool) MediaGroup { g.s = g.s.sendWhenFunc(fn); return g }

// CanSend reports whether the sendWhen condition allows delivery.
func (g MediaGroup) CanSend() bool { return g.s.canSend() }

// When applies fn when condition is true.
func (g MediaGroup) When(condition bool, fn func(MediaGroup) MediaGroup) MediaGroup {
	if condition && fn != nil {
		return fn(g)
	}
	return g
}

// Err returns the first build error, if any.
func (g MediaGroup) Err() error { return g.s.validate() }

// Validate checks g for build errors.
func (g MediaGroup) Validate() error { return g.s.validate() }

// GetPayloadValue returns the value for key in g's raw shared payload.
func (g MediaGroup) GetPayloadValue(key string) (any, bool) { return g.s.getPayloadValue(key) }

// Envelope wraps g in an [Envelope] for delivery.
func (g MediaGroup) Envelope() Envelope {
	cp := g
	cp.media = slices.Clone(g.media)
	cp.attachments = make([]uploadSource, len(g.attachments))
	for i, a := range g.attachments {
		cp.attachments[i] = a.clone()
	}
	return Envelope{kind: KindMediaGroup, mediaGroup: &cp}
}

// String returns a redacted summary.
func (g MediaGroup) String() string { return g.s.safeSummary("MediaGroup") }

// GoString returns a redacted summary.
func (g MediaGroup) GoString() string { return g.String() }

// Format writes the redacted summary for every fmt verb.
func (g MediaGroup) Format(f fmt.State, _ rune) { formatSafe(f, g.String()) }

// LogValue implements [slog.LogValuer].
func (g MediaGroup) LogValue() slog.Value { return logValueSafe(g.String()) }
