package telegram

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
)

// TableOption configures a rich message table block added via [RichMessage.Table]
// or [RichMessageDraft.Table].
type TableOption func(*tableConfig)

type tableConfig struct {
	bordered   bool
	striped    bool
	compact    bool
	hasCaption bool
	caption    any
}

// WithTableBordered sets is_bordered on a rich message table block.
func WithTableBordered(bordered bool) TableOption {
	return func(c *tableConfig) { c.bordered = bordered }
}

// WithTableStriped sets is_striped on a rich message table block.
func WithTableStriped(striped bool) TableOption {
	return func(c *tableConfig) { c.striped = striped }
}

// WithTableCompact sets is_compact on a rich message table block.
func WithTableCompact(compact bool) TableOption {
	return func(c *tableConfig) { c.compact = compact }
}

// WithTableCaption sets the optional caption on a rich message table block.
func WithTableCaption(caption any) TableOption {
	return func(c *tableConfig) {
		c.hasCaption = true
		c.caption = cloneValue(caption)
	}
}

func isValidRichMessageMediaID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// RichMessage builds an InputRichMessage for Telegram's sendRichMessage method.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramRichMessage.
type RichMessage struct {
	s    shared
	rich Payload
}

// NewRichMessage returns a [RichMessage]. When markdown is non-empty, it sets
// rich_message.markdown; when omitted or empty, rich_message stays empty ("{}").
//
// PHP equivalent: TelegramRichMessage::create($markdown).
func NewRichMessage(markdown ...string) RichMessage {
	var r RichMessage
	if md := firstString(markdown); md != "" {
		r = r.Markdown(md)
	}
	return r
}

// Markdown sets rich_message.markdown. PHP equivalent: TelegramRichMessage::markdown().
func (r RichMessage) Markdown(markdown string) RichMessage {
	r.rich = r.rich.Set("markdown", markdown)
	return r
}

// HTML sets rich_message.html. PHP equivalent: TelegramRichMessage::html().
func (r RichMessage) HTML(html string) RichMessage {
	r.rich = r.rich.Set("html", html)
	return r
}

// RTL sets rich_message.is_rtl. PHP equivalent: TelegramRichMessage::rtl().
func (r RichMessage) RTL(rtl ...bool) RichMessage {
	val := true
	if len(rtl) > 0 {
		val = rtl[0]
	}
	r.rich = r.rich.Set("is_rtl", val)
	return r
}

// SkipEntityDetection sets rich_message.skip_entity_detection.
// PHP equivalent: TelegramRichMessage::skipEntityDetection().
func (r RichMessage) SkipEntityDetection(skip ...bool) RichMessage {
	val := true
	if len(skip) > 0 {
		val = skip[0]
	}
	r.rich = r.rich.Set("skip_entity_detection", val)
	return r
}

// Media attaches an InputRichMessageMedia item referenced by id (1-64 chars,
// ASCII letters, digits, '_', or '-').
//
// PHP equivalent: TelegramRichMessage::media($id, $media).
func (r RichMessage) Media(id string, media map[string]any) RichMessage {
	if !isValidRichMessageMediaID(id) {
		r.s = r.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidRichMessageMediaID,
			Message:  fmt.Sprintf("Invalid rich message media identifier: %s. It must be 1-64 characters long and contain only letters, digits, underscores and hyphens.", id),
		})
		return r
	}
	var items []Payload
	if existing, ok := r.rich.Get("media"); ok {
		if existingSlice, ok := existing.([]Payload); ok {
			items = append(items, existingSlice...)
		} else if existingAny, ok := existing.([]any); ok {
			for _, elem := range existingAny {
				if p, ok := elem.(Payload); ok {
					items = append(items, p)
				} else if m, ok := elem.(map[string]any); ok {
					items = append(items, PayloadFromMap(m))
				}
			}
		}
	}
	items = append(items, NewPayload(
		Entry{Key: "id", Value: id},
		Entry{Key: "media", Value: PayloadFromMap(media)},
	))
	r.rich = r.rich.Set("media", items)
	return r
}

// Block appends a raw InputRichBlock payload. PHP equivalent: TelegramRichMessage::block().
func (r RichMessage) Block(block map[string]any) RichMessage {
	return r.appendBlock(PayloadFromMap(block))
}

// BlockPayload appends an ordered InputRichBlock [Payload].
func (r RichMessage) BlockPayload(block Payload) RichMessage {
	return r.appendBlock(block)
}

func (r RichMessage) appendBlock(block Payload) RichMessage {
	var blocks []Payload
	if existing, ok := r.rich.Get("blocks"); ok {
		if existingSlice, ok := existing.([]Payload); ok {
			blocks = append(blocks, existingSlice...)
		} else if existingAny, ok := existing.([]any); ok {
			for _, elem := range existingAny {
				if p, ok := elem.(Payload); ok {
					blocks = append(blocks, p)
				} else if m, ok := elem.(map[string]any); ok {
					blocks = append(blocks, PayloadFromMap(m))
				}
			}
		}
	}
	blocks = append(blocks, block)
	r.rich = r.rich.Set("blocks", blocks)
	return r
}

// Paragraph appends a paragraph block. PHP equivalent: TelegramRichMessage::paragraph().
func (r RichMessage) Paragraph(text any) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "paragraph"},
		Entry{Key: "text", Value: text},
	))
}

// Heading appends a heading block (default size 1).
// PHP equivalent: TelegramRichMessage::heading().
func (r RichMessage) Heading(text any, size ...int) RichMessage {
	sz := 1
	if len(size) > 0 {
		sz = size[0]
	}
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "heading"},
		Entry{Key: "text", Value: text},
		Entry{Key: "size", Value: sz},
	))
}

// Preformatted appends a pre block with optional language.
// PHP equivalent: TelegramRichMessage::preformatted().
func (r RichMessage) Preformatted(text any, language ...string) RichMessage {
	b := NewPayload(
		Entry{Key: "type", Value: "pre"},
		Entry{Key: "text", Value: text},
	)
	if len(language) > 0 {
		b = b.Set("language", language[0])
	}
	return r.appendBlock(b)
}

// Footer appends a footer block. PHP equivalent: TelegramRichMessage::footer().
func (r RichMessage) Footer(text any) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "footer"},
		Entry{Key: "text", Value: text},
	))
}

// Divider appends a divider block. PHP equivalent: TelegramRichMessage::divider().
func (r RichMessage) Divider() RichMessage {
	return r.appendBlock(NewPayload(Entry{Key: "type", Value: "divider"}))
}

// Math appends a mathematical_expression block. PHP equivalent: TelegramRichMessage::math().
func (r RichMessage) Math(expression string) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "mathematical_expression"},
		Entry{Key: "expression", Value: expression},
	))
}

// Anchor appends an anchor block. PHP equivalent: TelegramRichMessage::anchor().
func (r RichMessage) Anchor(name string) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "anchor"},
		Entry{Key: "name", Value: name},
	))
}

// Blockquote appends a blockquote block. A string value for blocks is wrapped
// into a single paragraph block. Optional credit is included if provided.
//
// PHP equivalent: TelegramRichMessage::blockquote().
func (r RichMessage) Blockquote(blocks any, credit ...any) RichMessage {
	var blocksVal any
	if s, ok := blocks.(string); ok {
		blocksVal = []Payload{NewPayload(
			Entry{Key: "type", Value: "paragraph"},
			Entry{Key: "text", Value: s},
		)}
	} else {
		blocksVal = blocks
	}
	b := NewPayload(
		Entry{Key: "type", Value: "blockquote"},
		Entry{Key: "blocks", Value: blocksVal},
	)
	if len(credit) > 0 && credit[0] != nil {
		b = b.Set("credit", credit[0])
	}
	return r.appendBlock(b)
}

// ExpandableBlockquote appends an expandable_blockquote block.
// PHP equivalent: TelegramRichMessage::expandableBlockquote().
func (r RichMessage) ExpandableBlockquote(text any, credit ...any) RichMessage {
	b := NewPayload(
		Entry{Key: "type", Value: "expandable_blockquote"},
		Entry{Key: "text", Value: text},
	)
	if len(credit) > 0 && credit[0] != nil {
		b = b.Set("credit", credit[0])
	}
	return r.appendBlock(b)
}

// Pullquote appends a pullquote block. PHP equivalent: TelegramRichMessage::pullquote().
func (r RichMessage) Pullquote(text any, credit ...any) RichMessage {
	b := NewPayload(
		Entry{Key: "type", Value: "pullquote"},
		Entry{Key: "text", Value: text},
	)
	if len(credit) > 0 && credit[0] != nil {
		b = b.Set("credit", credit[0])
	}
	return r.appendBlock(b)
}

// Details appends a collapsible details block (default isOpen = false).
// PHP equivalent: TelegramRichMessage::details().
func (r RichMessage) Details(summary any, blocks []map[string]any, isOpen ...bool) RichMessage {
	open := false
	if len(isOpen) > 0 {
		open = isOpen[0]
	}
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "details"},
		Entry{Key: "summary", Value: summary},
		Entry{Key: "blocks", Value: blocks},
		Entry{Key: "is_open", Value: open},
	))
}

// Table appends a table block. PHP equivalent: TelegramRichMessage::table().
func (r RichMessage) Table(cells [][]map[string]any, opts ...TableOption) RichMessage {
	cfg := tableConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	b := NewPayload(
		Entry{Key: "type", Value: "table"},
		Entry{Key: "cells", Value: cells},
		Entry{Key: "is_bordered", Value: cfg.bordered},
		Entry{Key: "is_striped", Value: cfg.striped},
		Entry{Key: "is_compact", Value: cfg.compact},
	)
	if cfg.hasCaption && cfg.caption != nil {
		b = b.Set("caption", cfg.caption)
	}
	return r.appendBlock(b)
}

// ListBlock appends a list block. Each element may be a string (wrapped into
// `{"blocks":[{"type":"paragraph","text":item}]}`) or a structured item map/Payload.
//
// PHP equivalent: TelegramRichMessage::listBlock().
func (r RichMessage) ListBlock(items []any) RichMessage {
	normalized := make([]any, len(items))
	for i, item := range items {
		if s, ok := item.(string); ok {
			normalized[i] = NewPayload(Entry{
				Key: "blocks",
				Value: []Payload{NewPayload(
					Entry{Key: "type", Value: "paragraph"},
					Entry{Key: "text", Value: s},
				)},
			})
		} else {
			normalized[i] = cloneValue(item)
		}
	}
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "list"},
		Entry{Key: "items", Value: normalized},
	))
}

// Buttons appends a buttons block with optional horizontal alignment ("left",
// "center", or "right").
//
// PHP equivalent: TelegramRichMessage::buttons().
func (r RichMessage) Buttons(buttons []map[string]any, align ...string) RichMessage {
	b := NewPayload(
		Entry{Key: "type", Value: "buttons"},
		Entry{Key: "buttons", Value: buttons},
	)
	if len(align) > 0 && align[0] != "" {
		b = b.Set("align", align[0])
	}
	return r.appendBlock(b)
}

// Thinking appends a thinking block. PHP equivalent: TelegramRichMessage::thinking().
func (r RichMessage) Thinking(text any) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "thinking"},
		Entry{Key: "text", Value: text},
	))
}

// Map appends a map block. PHP equivalent: TelegramRichMessage::map().
func (r RichMessage) Map(latitude, longitude float64, zoom, width, height int) RichMessage {
	return r.appendBlock(NewPayload(
		Entry{Key: "type", Value: "map"},
		Entry{Key: "location", Value: NewPayload(
			Entry{Key: "latitude", Value: latitude},
			Entry{Key: "longitude", Value: longitude},
		)},
		Entry{Key: "zoom", Value: zoom},
		Entry{Key: "width", Value: width},
		Entry{Key: "height", Value: height},
	))
}

func (r RichMessage) mediaBlock(blockType string, media map[string]any, caption ...map[string]any) RichMessage {
	b := NewPayload(
		Entry{Key: "type", Value: blockType},
		Entry{Key: blockType, Value: PayloadFromMap(media)},
	)
	if len(caption) > 0 && caption[0] != nil {
		b = b.Set("caption", PayloadFromMap(caption[0]))
	}
	return r.appendBlock(b)
}

// PhotoBlock appends a photo block. PHP equivalent: TelegramRichMessage::photoBlock().
func (r RichMessage) PhotoBlock(photo map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("photo", photo, caption...)
}

// VideoBlock appends a video block. PHP equivalent: TelegramRichMessage::videoBlock().
func (r RichMessage) VideoBlock(video map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("video", video, caption...)
}

// AudioBlock appends an audio block. PHP equivalent: TelegramRichMessage::audioBlock().
func (r RichMessage) AudioBlock(audio map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("audio", audio, caption...)
}

// DocumentBlock appends a document block. PHP equivalent: TelegramRichMessage::documentBlock().
func (r RichMessage) DocumentBlock(document map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("document", document, caption...)
}

// AnimationBlock appends an animation block. PHP equivalent: TelegramRichMessage::animationBlock().
func (r RichMessage) AnimationBlock(animation map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("animation", animation, caption...)
}

// VoiceNoteBlock appends a voice_note block. PHP equivalent: TelegramRichMessage::voiceNoteBlock().
func (r RichMessage) VoiceNoteBlock(voiceNote map[string]any, caption ...map[string]any) RichMessage {
	return r.mediaBlock("voice_note", voiceNote, caption...)
}

// RichMessage returns the underlying InputRichMessage [Payload] built so far.
// PHP equivalent: TelegramRichMessage::getRichMessage().
func (r RichMessage) RichMessage() Payload {
	return r.rich
}

// ToPayload returns the complete ordered sendRichMessage payload, always
// encoding rich_message as a JSON object ("{}" when empty).
//
// PHP equivalent: TelegramRichMessage::toArray().
func (r RichMessage) checkedPayload() (Payload, error) {
	if err := r.s.validate(); err != nil {
		return Payload{}, err
	}
	encoded, err := encodeJSONString(r.rich)
	if err != nil {
		return Payload{}, &ValidationError{
			Sentinel: ErrInvalidResponse,
			Message:  fmt.Sprintf("telegram: encode rich_message: %v", err),
		}
	}
	return r.s.payload.Set("rich_message", encoded), nil
}

func (r RichMessage) ToPayload() Payload {
	encoded, err := encodeJSONString(r.rich)
	if err != nil {
		encoded = "{}"
	}
	return r.s.payload.Set("rich_message", encoded)
}

// ToMap returns the sendRichMessage payload as a map.
func (r RichMessage) ToMap() map[string]any {
	return r.ToPayload().ToMap()
}

// To sets a numeric chat ID.
func (r RichMessage) To(chatID int64) RichMessage { r.s = r.s.toInt(chatID); return r }

// ToUsername sets a string chat ID.
func (r RichMessage) ToUsername(chatID string) RichMessage { r.s = r.s.toString(chatID); return r }

// ToChatID sets a [ChatID].
func (r RichMessage) ToChatID(chatID ChatID) RichMessage { r.s = r.s.toChatID(chatID); return r }

// ToNotGiven reports whether chat_id is unset or nil.
func (r RichMessage) ToNotGiven() bool { return r.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (r RichMessage) KeyboardMarkup(markup map[string]any) RichMessage {
	r.s = r.s.keyboardMarkupMap(markup)
	return r
}

// ForceReply toggles force_reply on button markups.
func (r RichMessage) ForceReply(force ...bool) RichMessage {
	r.s = r.s.forceReplyOpt(force...)
	return r
}

// Keyboard appends a reply keyboard button.
func (r RichMessage) Keyboard(text string, opts ...KeyboardOption) RichMessage {
	r.s = r.s.keyboard(text, opts...)
	return r
}

// Button appends an inline URL button.
func (r RichMessage) Button(text, rawURL string, opts ...ButtonOption) RichMessage {
	r.s = r.s.button(text, rawURL, opts...)
	return r
}

// ButtonWithCallback appends an inline callback button.
func (r RichMessage) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) RichMessage {
	r.s = r.s.buttonWithCallback(text, callbackData, opts...)
	return r
}

// ButtonWithWebApp appends an inline Web App button.
func (r RichMessage) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) RichMessage {
	r.s = r.s.buttonWithWebApp(text, rawURL, opts...)
	return r
}

// DisabledButton appends a disabled inline button.
func (r RichMessage) DisabledButton(text string, opts ...ButtonOption) RichMessage {
	r.s = r.s.disabledButton(text, opts...)
	return r
}

// DisableNotification sends silently.
func (r RichMessage) DisableNotification(disable ...bool) RichMessage {
	r.s = r.s.disableNotification(disable...)
	return r
}

// BusinessConnectionID sets business_connection_id.
func (r RichMessage) BusinessConnectionID(id string) RichMessage {
	r.s = r.s.businessConnectionID(id)
	return r
}

// MessageThreadID sets message_thread_id.
func (r RichMessage) MessageThreadID(id int64) RichMessage { r.s = r.s.messageThreadID(id); return r }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (r RichMessage) DirectMessagesTopicID(id int64) RichMessage {
	r.s = r.s.directMessagesTopicID(id)
	return r
}

// ProtectContent sets protect_content.
func (r RichMessage) ProtectContent(protect ...bool) RichMessage {
	r.s = r.s.protectContent(protect...)
	return r
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (r RichMessage) AllowPaidBroadcast(allow ...bool) RichMessage {
	r.s = r.s.allowPaidBroadcast(allow...)
	return r
}

// MessageEffectID sets message_effect_id.
func (r RichMessage) MessageEffectID(id string) RichMessage { r.s = r.s.messageEffectID(id); return r }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (r RichMessage) EphemeralMessageParameters(params map[string]any) RichMessage {
	r.s = r.s.ephemeralMessageParametersMap(params)
	return r
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (r RichMessage) ReceiverUserID(userID int64) RichMessage {
	r.s = r.s.receiverUserID(userID)
	return r
}

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (r RichMessage) CallbackQueryID(id string) RichMessage {
	r.s = r.s.callbackQueryID(id)
	return r
}

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (r RichMessage) ReplaceCallbackQueryMessage(replace ...bool) RichMessage {
	r.s = r.s.replaceCallbackQueryMessage(replace...)
	return r
}

// ReplyParameters sets reply_parameters.
func (r RichMessage) ReplyParameters(params map[string]any) RichMessage {
	r.s = r.s.replyParameters(params)
	return r
}

// SuggestedPostParameters sets suggested_post_parameters.
func (r RichMessage) SuggestedPostParameters(params map[string]any) RichMessage {
	r.s = r.s.suggestedPostParameters(params)
	return r
}

// Token sets a per-message bot token override.
func (r RichMessage) Token(token string) RichMessage { r.s = r.s.withToken(token); return r }

// BotToken sets a validated per-message [BotToken] override.
func (r RichMessage) BotToken(token BotToken) RichMessage { r.s = r.s.withBotToken(token); return r }

// HasToken reports whether a per-message token override is set.
func (r RichMessage) HasToken() bool { return r.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (r RichMessage) Bot(name string) RichMessage { r.s = r.s.withBot(name); return r }

// BotName returns the named bot selector.
func (r RichMessage) BotName() string { return r.s.botName }

// Options merges additional Bot API parameters.
func (r RichMessage) Options(opts map[string]any) RichMessage { r.s = r.s.options(opts); return r }

// SendWhen gates delivery on cond.
func (r RichMessage) SendWhen(cond bool) RichMessage { r.s = r.s.sendWhen(cond); return r }

// SendWhenFunc gates delivery on fn().
func (r RichMessage) SendWhenFunc(fn func() bool) RichMessage { r.s = r.s.sendWhenFunc(fn); return r }

// CanSend reports whether the sendWhen condition allows delivery.
func (r RichMessage) CanSend() bool { return r.s.canSend() }

// When applies fn when condition is true.
func (r RichMessage) When(condition bool, fn func(RichMessage) RichMessage) RichMessage {
	if condition && fn != nil {
		return fn(r)
	}
	return r
}

// Err returns the first build or JSON encoding error on r, if any.
func (r RichMessage) Err() error { return r.Validate() }

// Validate checks r for build errors and verifies rich_message can be JSON-encoded.
func (r RichMessage) Validate() error {
	if err := r.s.validate(); err != nil {
		return err
	}
	if _, err := encodeJSONString(r.rich); err != nil {
		return &ValidationError{
			Sentinel: ErrInvalidResponse,
			Message:  fmt.Sprintf("telegram: encode rich_message: %v", err),
		}
	}
	return nil
}

// GetPayloadValue returns the value for key in r's shared payload.
func (r RichMessage) GetPayloadValue(key string) (any, bool) { return r.s.getPayloadValue(key) }

// Envelope wraps r in an [Envelope] for delivery.
func (r RichMessage) Envelope() Envelope {
	return Envelope{kind: KindRichMessage, richMessage: &r}
}

// String returns a redacted summary.
func (r RichMessage) String() string { return r.s.safeSummary("RichMessage") }

// GoString returns a redacted summary.
func (r RichMessage) GoString() string { return r.String() }

// Format writes the redacted summary for every fmt verb.
func (r RichMessage) Format(f fmt.State, _ rune) { formatSafe(f, r.String()) }

// LogValue implements [slog.LogValuer].
func (r RichMessage) LogValue() slog.Value { return logValueSafe(r.String()) }

// -----------------------------------------------------------------------------
// RichMessageDraft
// -----------------------------------------------------------------------------

// RichMessageDraft builds an InputRichMessage for Telegram's
// sendRichMessageDraft method (for streaming answers) and can be finalized into
// a permanent message via [Client.FinalizeDraft] or [RichMessageDraft.FinalizePayload].
//
// PHP equivalent: NotificationChannels\Telegram\TelegramRichMessageDraft.
type RichMessageDraft struct {
	inner RichMessage
}

// NewRichMessageDraft returns a [RichMessageDraft].
// PHP equivalent: TelegramRichMessageDraft::create($markdown).
func NewRichMessageDraft(markdown ...string) RichMessageDraft {
	return RichMessageDraft{inner: NewRichMessage(markdown...)}
}

// DraftID sets draft_id (must be a non-zero integer; negative integers are allowed).
// PHP equivalent: TelegramRichMessageDraft::draftId($draftId).
func (d RichMessageDraft) DraftID(draftID int64) RichMessageDraft {
	if draftID == 0 {
		d.inner.s = d.inner.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidDraftID,
			Message:  "Invalid rich message draft identifier: 0. It must be a non-zero integer.",
		})
		return d
	}
	d.inner.s.payload = d.inner.s.payload.Set("draft_id", draftID)
	return d
}

// CanStop shows a button to stop further draft updates.
// PHP equivalent: TelegramRichMessageDraft::canStop().
func (d RichMessageDraft) CanStop(canStop ...bool) RichMessageDraft {
	val := true
	if len(canStop) > 0 {
		val = canStop[0]
	}
	d.inner.s.payload = d.inner.s.payload.Set("can_stop", val)
	return d
}

// KeepOnStop keeps the draft in chat when the user taps the stop button.
// PHP equivalent: TelegramRichMessageDraft::keepOnStop().
func (d RichMessageDraft) KeepOnStop(keep ...bool) RichMessageDraft {
	val := true
	if len(keep) > 0 {
		val = keep[0]
	}
	d.inner.s.payload = d.inner.s.payload.Set("keep_on_stop", val)
	return d
}

// Markdown sets rich_message.markdown.
func (d RichMessageDraft) Markdown(markdown string) RichMessageDraft {
	d.inner = d.inner.Markdown(markdown)
	return d
}

// HTML sets rich_message.html.
func (d RichMessageDraft) HTML(html string) RichMessageDraft {
	d.inner = d.inner.HTML(html)
	return d
}

// RTL sets rich_message.is_rtl.
func (d RichMessageDraft) RTL(rtl ...bool) RichMessageDraft {
	d.inner = d.inner.RTL(rtl...)
	return d
}

// SkipEntityDetection sets rich_message.skip_entity_detection.
func (d RichMessageDraft) SkipEntityDetection(skip ...bool) RichMessageDraft {
	d.inner = d.inner.SkipEntityDetection(skip...)
	return d
}

// Media attaches a validated media item by ID.
func (d RichMessageDraft) Media(id string, media map[string]any) RichMessageDraft {
	d.inner = d.inner.Media(id, media)
	return d
}

// Block appends a raw InputRichBlock.
func (d RichMessageDraft) Block(block map[string]any) RichMessageDraft {
	d.inner = d.inner.Block(block)
	return d
}

// Paragraph appends a paragraph block.
func (d RichMessageDraft) Paragraph(text any) RichMessageDraft {
	d.inner = d.inner.Paragraph(text)
	return d
}

// Heading appends a heading block.
func (d RichMessageDraft) Heading(text any, size ...int) RichMessageDraft {
	d.inner = d.inner.Heading(text, size...)
	return d
}

// Preformatted appends a pre block.
func (d RichMessageDraft) Preformatted(text any, language ...string) RichMessageDraft {
	d.inner = d.inner.Preformatted(text, language...)
	return d
}

// Footer appends a footer block.
func (d RichMessageDraft) Footer(text any) RichMessageDraft {
	d.inner = d.inner.Footer(text)
	return d
}

// Divider appends a divider block.
func (d RichMessageDraft) Divider() RichMessageDraft {
	d.inner = d.inner.Divider()
	return d
}

// Math appends a mathematical_expression block.
func (d RichMessageDraft) Math(expression string) RichMessageDraft {
	d.inner = d.inner.Math(expression)
	return d
}

// Anchor appends an anchor block.
func (d RichMessageDraft) Anchor(name string) RichMessageDraft {
	d.inner = d.inner.Anchor(name)
	return d
}

// Blockquote appends a blockquote block.
func (d RichMessageDraft) Blockquote(blocks any, credit ...any) RichMessageDraft {
	d.inner = d.inner.Blockquote(blocks, credit...)
	return d
}

// ExpandableBlockquote appends an expandable_blockquote block.
func (d RichMessageDraft) ExpandableBlockquote(text any, credit ...any) RichMessageDraft {
	d.inner = d.inner.ExpandableBlockquote(text, credit...)
	return d
}

// Pullquote appends a pullquote block.
func (d RichMessageDraft) Pullquote(text any, credit ...any) RichMessageDraft {
	d.inner = d.inner.Pullquote(text, credit...)
	return d
}

// Details appends a details block.
func (d RichMessageDraft) Details(summary any, blocks []map[string]any, isOpen ...bool) RichMessageDraft {
	d.inner = d.inner.Details(summary, blocks, isOpen...)
	return d
}

// Table appends a table block.
func (d RichMessageDraft) Table(cells [][]map[string]any, opts ...TableOption) RichMessageDraft {
	d.inner = d.inner.Table(cells, opts...)
	return d
}

// ListBlock appends a list block.
func (d RichMessageDraft) ListBlock(items []any) RichMessageDraft {
	d.inner = d.inner.ListBlock(items)
	return d
}

// Buttons appends a buttons block.
func (d RichMessageDraft) Buttons(buttons []map[string]any, align ...string) RichMessageDraft {
	d.inner = d.inner.Buttons(buttons, align...)
	return d
}

// Thinking appends a thinking block.
func (d RichMessageDraft) Thinking(text any) RichMessageDraft {
	d.inner = d.inner.Thinking(text)
	return d
}

// Map appends a map block.
func (d RichMessageDraft) Map(latitude, longitude float64, zoom, width, height int) RichMessageDraft {
	d.inner = d.inner.Map(latitude, longitude, zoom, width, height)
	return d
}

// PhotoBlock appends a photo block.
func (d RichMessageDraft) PhotoBlock(photo map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.PhotoBlock(photo, caption...)
	return d
}

// VideoBlock appends a video block.
func (d RichMessageDraft) VideoBlock(video map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.VideoBlock(video, caption...)
	return d
}

// AudioBlock appends an audio block.
func (d RichMessageDraft) AudioBlock(audio map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.AudioBlock(audio, caption...)
	return d
}

// DocumentBlock appends a document block.
func (d RichMessageDraft) DocumentBlock(document map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.DocumentBlock(document, caption...)
	return d
}

// AnimationBlock appends an animation block.
func (d RichMessageDraft) AnimationBlock(animation map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.AnimationBlock(animation, caption...)
	return d
}

// VoiceNoteBlock appends a voice_note block.
func (d RichMessageDraft) VoiceNoteBlock(voiceNote map[string]any, caption ...map[string]any) RichMessageDraft {
	d.inner = d.inner.VoiceNoteBlock(voiceNote, caption...)
	return d
}

// RichMessage returns the underlying InputRichMessage [Payload].
func (d RichMessageDraft) RichMessage() Payload { return d.inner.RichMessage() }

// ToPayload returns the complete ordered sendRichMessageDraft payload.
func (d RichMessageDraft) ToPayload() Payload { return d.inner.ToPayload() }

// ToMap returns the sendRichMessageDraft payload as a map.
func (d RichMessageDraft) ToMap() map[string]any { return d.ToPayload().ToMap() }

// CheckedDraftPayload validates build errors and verifies draft_id is a
// present, non-zero integer before sending via sendRichMessageDraft.
//
// PHP equivalent: TelegramRichMessageDraft::send() precondition checks.
func (d RichMessageDraft) CheckedDraftPayload() (Payload, error) {
	payload, err := d.inner.checkedPayload()
	if err != nil {
		return Payload{}, err
	}
	raw, ok := d.inner.s.getPayloadValue("draft_id")
	if !ok || raw == nil {
		return Payload{}, &ValidationError{
			Sentinel: ErrMissingDraftID,
			Message:  "You must provide a draft identifier with `draftId()` to send a rich message draft.",
		}
	}
	if !isNonZeroInt(raw) {
		return Payload{}, &ValidationError{
			Sentinel: ErrInvalidDraftID,
			Message:  "Invalid rich message draft identifier: 0. It must be a non-zero integer.",
		}
	}
	return payload, nil
}

func isNonZeroInt(v any) bool {
	switch n := v.(type) {
	case int:
		return n != 0
	case int64:
		return n != 0
	case int32:
		return n != 0
	case uint:
		return n != 0
	case uint64:
		return n != 0
	case float64:
		return n != 0 && !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n
	case json.Number:
		i, err := n.Int64()
		return err == nil && i != 0
	default:
		return false
	}
}

// FinalizePayload returns the sendRichMessage payload with draft-only fields
// (`draft_id`, `can_stop`, `keep_on_stop`) removed while leaving d untouched.
//
// PHP equivalent: TelegramRichMessageDraft::finalize() payload preparation.
func (d RichMessageDraft) FinalizePayload() (Payload, error) {
	payload, err := d.inner.checkedPayload()
	if err != nil {
		return Payload{}, err
	}
	return payload.Delete("draft_id").Delete("can_stop").Delete("keep_on_stop"), nil
}

// AsRichMessage converts d into a permanent [RichMessage] dropping draft-only
// parameters while leaving d untouched.
func (d RichMessageDraft) AsRichMessage() RichMessage {
	r := d.inner
	r.s.payload = r.s.payload.Delete("draft_id").Delete("can_stop").Delete("keep_on_stop")
	return r
}

// Shared fluent methods returning RichMessageDraft.

// To sets a numeric chat ID.
func (d RichMessageDraft) To(chatID int64) RichMessageDraft {
	d.inner = d.inner.To(chatID)
	return d
}

// ToUsername sets a string chat ID.
func (d RichMessageDraft) ToUsername(chatID string) RichMessageDraft {
	d.inner = d.inner.ToUsername(chatID)
	return d
}

// ToChatID sets a [ChatID].
func (d RichMessageDraft) ToChatID(chatID ChatID) RichMessageDraft {
	d.inner = d.inner.ToChatID(chatID)
	return d
}

// ToNotGiven reports whether chat_id is unset or nil.
func (d RichMessageDraft) ToNotGiven() bool { return d.inner.ToNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (d RichMessageDraft) KeyboardMarkup(markup map[string]any) RichMessageDraft {
	d.inner = d.inner.KeyboardMarkup(markup)
	return d
}

// ForceReply toggles force_reply on button markups.
func (d RichMessageDraft) ForceReply(force ...bool) RichMessageDraft {
	d.inner = d.inner.ForceReply(force...)
	return d
}

// Keyboard appends a reply keyboard button.
func (d RichMessageDraft) Keyboard(text string, opts ...KeyboardOption) RichMessageDraft {
	d.inner = d.inner.Keyboard(text, opts...)
	return d
}

// Button appends an inline URL button.
func (d RichMessageDraft) Button(text, rawURL string, opts ...ButtonOption) RichMessageDraft {
	d.inner = d.inner.Button(text, rawURL, opts...)
	return d
}

// ButtonWithCallback appends an inline callback button.
func (d RichMessageDraft) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) RichMessageDraft {
	d.inner = d.inner.ButtonWithCallback(text, callbackData, opts...)
	return d
}

// ButtonWithWebApp appends an inline Web App button.
func (d RichMessageDraft) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) RichMessageDraft {
	d.inner = d.inner.ButtonWithWebApp(text, rawURL, opts...)
	return d
}

// DisabledButton appends a disabled inline button.
func (d RichMessageDraft) DisabledButton(text string, opts ...ButtonOption) RichMessageDraft {
	d.inner = d.inner.DisabledButton(text, opts...)
	return d
}

// DisableNotification sends silently.
func (d RichMessageDraft) DisableNotification(disable ...bool) RichMessageDraft {
	d.inner = d.inner.DisableNotification(disable...)
	return d
}

// BusinessConnectionID sets business_connection_id.
func (d RichMessageDraft) BusinessConnectionID(id string) RichMessageDraft {
	d.inner = d.inner.BusinessConnectionID(id)
	return d
}

// MessageThreadID sets message_thread_id.
func (d RichMessageDraft) MessageThreadID(id int64) RichMessageDraft {
	d.inner = d.inner.MessageThreadID(id)
	return d
}

// DirectMessagesTopicID sets direct_messages_topic_id.
func (d RichMessageDraft) DirectMessagesTopicID(id int64) RichMessageDraft {
	d.inner = d.inner.DirectMessagesTopicID(id)
	return d
}

// ProtectContent sets protect_content.
func (d RichMessageDraft) ProtectContent(protect ...bool) RichMessageDraft {
	d.inner = d.inner.ProtectContent(protect...)
	return d
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (d RichMessageDraft) AllowPaidBroadcast(allow ...bool) RichMessageDraft {
	d.inner = d.inner.AllowPaidBroadcast(allow...)
	return d
}

// MessageEffectID sets message_effect_id.
func (d RichMessageDraft) MessageEffectID(id string) RichMessageDraft {
	d.inner = d.inner.MessageEffectID(id)
	return d
}

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (d RichMessageDraft) EphemeralMessageParameters(params map[string]any) RichMessageDraft {
	d.inner = d.inner.EphemeralMessageParameters(params)
	return d
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (d RichMessageDraft) ReceiverUserID(userID int64) RichMessageDraft {
	d.inner = d.inner.ReceiverUserID(userID)
	return d
}

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (d RichMessageDraft) CallbackQueryID(id string) RichMessageDraft {
	d.inner = d.inner.CallbackQueryID(id)
	return d
}

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (d RichMessageDraft) ReplaceCallbackQueryMessage(replace ...bool) RichMessageDraft {
	d.inner = d.inner.ReplaceCallbackQueryMessage(replace...)
	return d
}

// ReplyParameters sets reply_parameters.
func (d RichMessageDraft) ReplyParameters(params map[string]any) RichMessageDraft {
	d.inner = d.inner.ReplyParameters(params)
	return d
}

// SuggestedPostParameters sets suggested_post_parameters.
func (d RichMessageDraft) SuggestedPostParameters(params map[string]any) RichMessageDraft {
	d.inner = d.inner.SuggestedPostParameters(params)
	return d
}

// Token sets a per-message bot token override.
func (d RichMessageDraft) Token(token string) RichMessageDraft {
	d.inner = d.inner.Token(token)
	return d
}

// BotToken sets a validated per-message [BotToken] override.
func (d RichMessageDraft) BotToken(token BotToken) RichMessageDraft {
	d.inner = d.inner.BotToken(token)
	return d
}

// HasToken reports whether a per-message token override is set.
func (d RichMessageDraft) HasToken() bool { return d.inner.HasToken() }

// Bot selects a named bot for queued delivery.
func (d RichMessageDraft) Bot(name string) RichMessageDraft {
	d.inner = d.inner.Bot(name)
	return d
}

// BotName returns the named bot selector.
func (d RichMessageDraft) BotName() string { return d.inner.BotName() }

// Options merges additional Bot API parameters.
func (d RichMessageDraft) Options(opts map[string]any) RichMessageDraft {
	d.inner = d.inner.Options(opts)
	return d
}

// SendWhen gates delivery on cond.
func (d RichMessageDraft) SendWhen(cond bool) RichMessageDraft {
	d.inner = d.inner.SendWhen(cond)
	return d
}

// SendWhenFunc gates delivery on fn().
func (d RichMessageDraft) SendWhenFunc(fn func() bool) RichMessageDraft {
	d.inner = d.inner.SendWhenFunc(fn)
	return d
}

// CanSend reports whether the sendWhen condition allows delivery.
func (d RichMessageDraft) CanSend() bool { return d.inner.CanSend() }

// When applies fn when condition is true.
func (d RichMessageDraft) When(condition bool, fn func(RichMessageDraft) RichMessageDraft) RichMessageDraft {
	if condition && fn != nil {
		return fn(d)
	}
	return d
}

// Err returns the first build error, if any.
func (d RichMessageDraft) Err() error { return d.inner.Err() }

// Validate checks d for build errors (note: missing draft_id is checked at
// send time via [RichMessageDraft.CheckedDraftPayload] so sendWhen(false) and
// missing-recipient notifications skip cleanly as in PHP).
func (d RichMessageDraft) Validate() error { return d.inner.Validate() }

// GetPayloadValue returns the value for key in d's shared payload.
func (d RichMessageDraft) GetPayloadValue(key string) (any, bool) {
	return d.inner.GetPayloadValue(key)
}

// Envelope wraps d in an [Envelope] for delivery.
func (d RichMessageDraft) Envelope() Envelope {
	return Envelope{kind: KindRichMessageDraft, richMessageDraft: &d}
}

// String returns a redacted summary.
func (d RichMessageDraft) String() string { return d.inner.s.safeSummary("RichMessageDraft") }

// GoString returns a redacted summary.
func (d RichMessageDraft) GoString() string { return d.String() }

// Format writes the redacted summary for every fmt verb.
func (d RichMessageDraft) Format(f fmt.State, _ rune) { formatSafe(f, d.String()) }

// LogValue implements [slog.LogValuer].
func (d RichMessageDraft) LogValue() slog.Value { return logValueSafe(d.String()) }
