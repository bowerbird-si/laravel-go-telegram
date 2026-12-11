package telegram

import (
	"fmt"
	"log/slog"
	"strings"
)

// DefaultChunkSize is Telegram's maximum text message length in UTF-8 code points.
const DefaultChunkSize = 4096

// Message builds a Telegram sendMessage payload with text formatting,
// escaping, keyboards, inline buttons, and optional long-message chunking.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramMessage.
//
// Every fluent method returns a modified copy and leaves the receiver
// unchanged, so a Message is safe to share across goroutines.
type Message struct {
	s         shared
	text      string
	chunkSize int
}

// NewMessage returns a [Message] initialized with optional content and
// [ParseModeMarkdown], matching PHP's TelegramMessage::create($content).
func NewMessage(content ...string) Message {
	m := Message{
		text: firstString(content),
	}
	m.s = m.s.parseMode(ParseModeMarkdown)
	return m
}

// EscapeMarkdown escapes MarkdownV2 special characters (`_*[]()~` + "`" + `>#+-=|{}.!`).
// Note that backslashes are not escaped here, matching PHP's
// TelegramMessage::escapeMarkdown(); [Message.EscapedLine] escapes backslashes
// before calling EscapeMarkdown.
func EscapeMarkdown(content string) string {
	var b strings.Builder
	b.Grow(len(content))
	for i := range len(content) {
		c := content[i]
		if strings.IndexByte("_*[]()~`>#+-=|{}.!", c) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// EscapeLegacyMarkdown escapes legacy Markdown special characters (`_`, `*`,
// “ ` “, `[`), matching PHP's TelegramMessage::escapeLegacyMarkdown().
func EscapeLegacyMarkdown(content string) string {
	var b strings.Builder
	b.Grow(len(content))
	for i := range len(content) {
		c := content[i]
		if c == '_' || c == '*' || c == '`' || c == '[' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// ChunkText splits value into UTF-8 rune chunks of at most limit characters
// (clamped to [DefaultChunkSize]), preferring the last newline, then the last
// space, and falling back to a hard split.
//
// PHP equivalent: TelegramMessage::chunkStrings().
func ChunkText(value string, limit int) []string {
	if limit <= 0 {
		return []string{value}
	}
	if limit > DefaultChunkSize {
		limit = DefaultChunkSize
	}

	remaining := []rune(value)
	if len(remaining) <= limit {
		return []string{value}
	}

	var chunks []string
	for len(remaining) > limit {
		slice := remaining[:limit]
		breakAt := -1
		for _, delim := range []rune{'\n', ' '} {
			pos := lastRuneIndex(slice, delim)
			if pos > 0 {
				breakAt = pos
				break
			}
		}
		if breakAt < 0 {
			chunks = append(chunks, string(slice))
			remaining = remaining[limit:]
			continue
		}
		chunks = append(chunks, string(remaining[:breakAt]))
		remaining = remaining[breakAt+1:]
	}
	chunks = append(chunks, string(remaining))
	return chunks
}

func lastRuneIndex(runes []rune, target rune) int {
	for i := len(runes) - 1; i >= 0; i-- {
		if runes[i] == target {
			return i
		}
	}
	return -1
}

// Content replaces the message text. PHP equivalent: TelegramMessage::content($content).
func (m Message) Content(content string) Message {
	m.text = content
	return m
}

// ContentWithLimit replaces the message text and sets the chunk size limit.
// PHP equivalent: TelegramMessage::content($content, $limit).
func (m Message) ContentWithLimit(content string, limit int) Message {
	m.text = content
	m.chunkSize = limit
	return m
}

// Line appends content followed by "\n". PHP equivalent: TelegramMessage::line().
func (m Message) Line(content string) Message {
	m.text += content + "\n"
	return m
}

// LineIf appends line followed by "\n" when condition is true.
// PHP equivalent: TelegramMessage::lineIf().
func (m Message) LineIf(condition bool, line string) Message {
	if condition {
		return m.Line(line)
	}
	return m
}

// EscapedLine appends content escaped for the current parse mode followed by
// "\n": MarkdownV2 escapes backslashes then MarkdownV2 specials, legacy
// Markdown escapes `_`, `*`, “ ` “, `[`, and HTML or Normal passes content
// through unchanged.
//
// PHP equivalent: TelegramMessage::escapedLine().
func (m Message) EscapedLine(content string) Message {
	mode, _ := m.s.getPayloadValue("parse_mode")
	escaped := content
	switch mode {
	case string(ParseModeMarkdownV2):
		escaped = EscapeMarkdown(strings.ReplaceAll(content, `\`, `\\`))
	case string(ParseModeMarkdown):
		escaped = EscapeLegacyMarkdown(content)
	}
	return m.Line(escaped)
}

// Entities sets explicit MessageEntity objects.
// PHP equivalent: TelegramMessage::entities().
func (m Message) Entities(entities []map[string]any) Message {
	m.s = m.s.jsonPayload("entities", entities)
	return m
}

// LinkPreviewOptions sets link_preview_options.
// PHP equivalent: TelegramMessage::linkPreviewOptions().
func (m Message) LinkPreviewOptions(opts map[string]any) Message {
	m.s = m.s.jsonPayload("link_preview_options", PayloadFromMap(opts))
	return m
}

// Chunk enables splitting long messages into chunks of at most limit runes
// (defaults to [DefaultChunkSize] when omitted).
// PHP equivalent: TelegramMessage::chunk().
func (m Message) Chunk(limit ...int) Message {
	if len(limit) > 0 {
		m.chunkSize = limit[0]
	} else {
		m.chunkSize = DefaultChunkSize
	}
	return m
}

// ChunkSize returns the configured chunk size (0 means chunking is disabled).
func (m Message) ChunkSize() int {
	return m.chunkSize
}

// ShouldChunk reports whether chunked delivery is enabled (ChunkSize() > 0).
// PHP equivalent: TelegramMessage::shouldChunk().
func (m Message) ShouldChunk() bool {
	return m.chunkSize > 0
}

// Chunks returns the chunked text pieces when chunking is enabled, or the
// single message text otherwise.
func (m Message) Chunks() []string {
	if !m.ShouldChunk() {
		return []string{m.text}
	}
	return ChunkText(m.text, m.chunkSize)
}

// Text returns the current message text.
func (m Message) Text() string {
	return m.text
}

// To sets a numeric target chat ID. PHP equivalent: HasSharedLogic::to(int).
func (m Message) To(chatID int64) Message { m.s = m.s.toInt(chatID); return m }

// ToUsername sets a string target chat ID (such as "@my_channel").
// PHP equivalent: HasSharedLogic::to(string).
func (m Message) ToUsername(chatID string) Message { m.s = m.s.toString(chatID); return m }

// ToChatID sets a [ChatID] target.
func (m Message) ToChatID(chatID ChatID) Message { m.s = m.s.toChatID(chatID); return m }

// ToNotGiven reports whether chat_id is unset or nil.
// PHP equivalent: HasSharedLogic::toNotGiven().
func (m Message) ToNotGiven() bool { return m.s.toNotGiven() }

// ParseMode sets the message parse mode. PHP equivalent: HasSharedLogic::parseMode(ParseMode).
func (m Message) ParseMode(mode ParseMode) Message { m.s = m.s.parseMode(mode); return m }

// ParseModeString sets the message parse mode from a raw string.
// PHP equivalent: HasSharedLogic::parseMode(string).
func (m Message) ParseModeString(mode string) Message { m.s = m.s.parseModeString(mode); return m }

// Normal unsets parse_mode. PHP equivalent: HasSharedLogic::normal().
func (m Message) Normal() Message { m.s = m.s.normal(); return m }

// KeyboardMarkup sets raw reply_markup JSON from a map.
// PHP equivalent: HasSharedLogic::keyboardMarkup().
func (m Message) KeyboardMarkup(markup map[string]any) Message {
	m.s = m.s.keyboardMarkupMap(markup)
	return m
}

// KeyboardMarkupPayload sets raw reply_markup JSON preserving key order.
func (m Message) KeyboardMarkupPayload(markup Payload) Message {
	m.s = m.s.keyboardMarkup(markup)
	return m
}

// ForceReply toggles force_reply on inline_keyboard or keyboard markups.
// PHP equivalent: HasSharedLogic::forceReply().
func (m Message) ForceReply(force ...bool) Message { m.s = m.s.forceReplyOpt(force...); return m }

// Keyboard appends a reply keyboard button. PHP equivalent: HasSharedLogic::keyboard().
func (m Message) Keyboard(text string, opts ...KeyboardOption) Message {
	m.s = m.s.keyboard(text, opts...)
	return m
}

// Button appends an inline URL button. PHP equivalent: HasSharedLogic::button().
func (m Message) Button(text, rawURL string, opts ...ButtonOption) Message {
	m.s = m.s.button(text, rawURL, opts...)
	return m
}

// ButtonWithCallback appends an inline callback_data button.
// PHP equivalent: HasSharedLogic::buttonWithCallback().
func (m Message) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Message {
	m.s = m.s.buttonWithCallback(text, callbackData, opts...)
	return m
}

// ButtonWithWebApp appends an inline web_app button.
// PHP equivalent: HasSharedLogic::buttonWithWebApp().
func (m Message) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Message {
	m.s = m.s.buttonWithWebApp(text, rawURL, opts...)
	return m
}

// DisabledButton appends a disabled inline button.
// PHP equivalent: HasSharedLogic::disabledButton().
func (m Message) DisabledButton(text string, opts ...ButtonOption) Message {
	m.s = m.s.disabledButton(text, opts...)
	return m
}

// DisableNotification sends silently. PHP equivalent: HasSharedLogic::disableNotification().
func (m Message) DisableNotification(disable ...bool) Message {
	m.s = m.s.disableNotification(disable...)
	return m
}

// BusinessConnectionID sets business_connection_id.
func (m Message) BusinessConnectionID(id string) Message {
	m.s = m.s.businessConnectionID(id)
	return m
}

// MessageThreadID sets message_thread_id.
func (m Message) MessageThreadID(id int64) Message { m.s = m.s.messageThreadID(id); return m }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (m Message) DirectMessagesTopicID(id int64) Message {
	m.s = m.s.directMessagesTopicID(id)
	return m
}

// ProtectContent sets protect_content.
func (m Message) ProtectContent(protect ...bool) Message {
	m.s = m.s.protectContent(protect...)
	return m
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (m Message) AllowPaidBroadcast(allow ...bool) Message {
	m.s = m.s.allowPaidBroadcast(allow...)
	return m
}

// MessageEffectID sets message_effect_id.
func (m Message) MessageEffectID(id string) Message { m.s = m.s.messageEffectID(id); return m }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (m Message) EphemeralMessageParameters(params map[string]any) Message {
	m.s = m.s.ephemeralMessageParametersMap(params)
	return m
}

// ReceiverUserID sets receiver_user_id inside ephemeral_message_parameters.
func (m Message) ReceiverUserID(userID int64) Message { m.s = m.s.receiverUserID(userID); return m }

// CallbackQueryID sets callback_query_id inside ephemeral_message_parameters.
func (m Message) CallbackQueryID(id string) Message { m.s = m.s.callbackQueryID(id); return m }

// ReplaceCallbackQueryMessage sets replace_callback_query_message inside ephemeral_message_parameters.
func (m Message) ReplaceCallbackQueryMessage(replace ...bool) Message {
	m.s = m.s.replaceCallbackQueryMessage(replace...)
	return m
}

// ReplyParameters sets reply_parameters.
func (m Message) ReplyParameters(params map[string]any) Message {
	m.s = m.s.replyParameters(params)
	return m
}

// SuggestedPostParameters sets suggested_post_parameters.
func (m Message) SuggestedPostParameters(params map[string]any) Message {
	m.s = m.s.suggestedPostParameters(params)
	return m
}

// Token sets a per-message bot token override. PHP equivalent: HasSharedLogic::token().
func (m Message) Token(token string) Message { m.s = m.s.withToken(token); return m }

// BotToken sets a validated per-message [BotToken] override.
func (m Message) BotToken(token BotToken) Message { m.s = m.s.withBotToken(token); return m }

// HasToken reports whether a per-message token override is set.
func (m Message) HasToken() bool { return m.s.hasToken() }

// Bot selects a named bot configured in the Laravel adapter for queued multi-bot delivery.
func (m Message) Bot(name string) Message { m.s = m.s.withBot(name); return m }

// BotName returns the named bot selector, or "" for the default bot.
func (m Message) BotName() string { return m.s.botName }

// Options merges arbitrary Bot API parameters into the payload.
// PHP equivalent: HasSharedLogic::options().
func (m Message) Options(opts map[string]any) Message { m.s = m.s.options(opts); return m }

// OptionsPayload merges an ordered [Payload] into the message payload.
func (m Message) OptionsPayload(opts Payload) Message { m.s = m.s.optionsPayload(opts); return m }

// SendWhen sets a boolean condition gating delivery.
// PHP equivalent: HasSharedLogic::sendWhen(bool).
func (m Message) SendWhen(cond bool) Message { m.s = m.s.sendWhen(cond); return m }

// SendWhenFunc evaluates fn and gates delivery on its result.
// PHP equivalent: HasSharedLogic::sendWhen(callable).
func (m Message) SendWhenFunc(fn func() bool) Message { m.s = m.s.sendWhenFunc(fn); return m }

// CanSend reports whether the message passes its sendWhen condition.
// PHP equivalent: HasSharedLogic::canSend().
func (m Message) CanSend() bool { return m.s.canSend() }

// When applies fn to m when condition is true.
// PHP equivalent: Conditionable::when().
func (m Message) When(condition bool, fn func(Message) Message) Message {
	if condition && fn != nil {
		return fn(m)
	}
	return m
}

// Unless applies fn to m when condition is false.
// PHP equivalent: Conditionable::unless().
func (m Message) Unless(condition bool, fn func(Message) Message) Message {
	if !condition && fn != nil {
		return fn(m)
	}
	return m
}

// Err returns the first validation error recorded while building m, if any.
func (m Message) Err() error { return m.s.validate() }

// Validate checks m for build-time validation errors.
func (m Message) Validate() error { return m.s.validate() }

// GetPayloadValue returns the value for key in the payload ("text" returns the
// message text), matching PHP's TelegramMessage::getPayloadValue().
func (m Message) GetPayloadValue(key string) (any, bool) {
	if key == "text" {
		return m.text, true
	}
	return m.s.getPayloadValue(key)
}

// ToPayload returns the complete ordered sendMessage payload.
// PHP equivalent: TelegramMessage::toArray().
func (m Message) ToPayload() Payload {
	return m.s.payload.Prepend("text", m.text)
}

// ToMap returns the complete sendMessage payload as a map.
func (m Message) ToMap() map[string]any {
	return m.ToPayload().ToMap()
}

// Envelope wraps m in an [Envelope] for delivery via [Client.Send] or the
// Laravel notification channel.
func (m Message) Envelope() Envelope {
	return Envelope{kind: KindMessage, message: &m}
}

// String returns a redacted summary without exposing any bot token.
func (m Message) String() string { return m.s.safeSummary("Message") }

// GoString returns a redacted summary for %#v formatting.
func (m Message) GoString() string { return m.String() }

// Format writes the redacted summary for every fmt verb.
func (m Message) Format(f fmt.State, _ rune) { formatSafe(f, m.String()) }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (m Message) LogValue() slog.Value { return logValueSafe(m.String()) }
