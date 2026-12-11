package laraveltelegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"go.laravel.com/event"
	"go.laravel.com/notification"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// ChannelName is the registered Laravel for Go notification channel name.
const ChannelName = "telegram"

// Notifiable is implemented by recipients (such as *models.User) that receive
// Telegram notifications on [Channel]. Returning the zero [ChatRoute] skips
// the Telegram channel for that recipient.
//
// PHP equivalent: routeNotificationForTelegram() / routeNotificationFor('telegram').
type Notifiable interface {
	TelegramChatID() ChatRoute
}

type chatRouteKind uint8

const (
	chatRouteZero chatRouteKind = iota
	chatRouteID
	chatRouteFromMessage
)

// ChatRoute is a comparable, JSON-serializable route for [Channel] ("telegram").
//
// Construct one with [ChatID], [ChatUsername], [Chat], or [ChatFromMessage].
// Its zero value skips the Telegram channel for that recipient.
type ChatRoute struct {
	kind   chatRouteKind
	chatID telegram.ChatID
}

// ChatID constructs a [ChatRoute] targeting a numeric Telegram chat ID.
func ChatID(id int64) ChatRoute {
	return ChatRoute{kind: chatRouteID, chatID: telegram.ChatIDInt(id)}
}

// ChatUsername constructs a [ChatRoute] targeting a string Telegram chat ID
// (such as "@my_channel").
func ChatUsername(username string) ChatRoute {
	return ChatRoute{kind: chatRouteID, chatID: telegram.ChatIDString(username)}
}

// Chat constructs a [ChatRoute] from a [telegram.ChatID]. Returning an unset
// ChatID yields the zero [ChatRoute].
func Chat(id telegram.ChatID) ChatRoute {
	if !id.IsSet() {
		return ChatRoute{}
	}
	return ChatRoute{kind: chatRouteID, chatID: id}
}

// ChatFromMessage directs [Channel] to use the chat_id set on the message
// itself (and skip with no error when the message also has no chat_id).
//
// Use this in [notification.Routes] when the notification builder calls .To(...)
// directly:
//
//	notification.Send(r, alert, notification.Routes{"telegram": laraveltelegram.ChatFromMessage()})
func ChatFromMessage() ChatRoute {
	return ChatRoute{kind: chatRouteFromMessage}
}

// IsZero reports whether r is the unset zero route.
func (r ChatRoute) IsZero() bool {
	return r.kind == chatRouteZero
}

// Target returns the explicit [telegram.ChatID] and true when r was constructed
// with [ChatID], [ChatUsername], or [Chat].
func (r ChatRoute) Target() (telegram.ChatID, bool) {
	if r.kind != chatRouteID {
		return telegram.ChatID{}, false
	}
	return r.chatID, true
}

// String returns a human-readable description of r.
func (r ChatRoute) String() string {
	switch r.kind {
	case chatRouteID:
		return r.chatID.String()
	case chatRouteFromMessage:
		return "<from-message>"
	default:
		return "<unset>"
	}
}

type storedChatRoute struct {
	Kind   string           `json:"kind"`
	ChatID *telegram.ChatID `json:"chat_id,omitempty"`
}

// MarshalJSON encodes r for queued Laravel notifications.
func (r ChatRoute) MarshalJSON() ([]byte, error) {
	switch r.kind {
	case chatRouteID:
		id := r.chatID
		return json.Marshal(storedChatRoute{Kind: "id", ChatID: &id})
	case chatRouteFromMessage:
		return json.Marshal(storedChatRoute{Kind: "from_message"})
	default:
		return []byte("null"), nil
	}
}

// UnmarshalJSON restores r from queued Laravel notification JSON.
func (r *ChatRoute) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*r = ChatRoute{}
		return nil
	}
	var s storedChatRoute
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	switch s.Kind {
	case "":
		*r = ChatRoute{}
	case "id":
		if s.ChatID == nil || !s.ChatID.IsSet() {
			return errors.New("laraveltelegram: queued chat route missing chat_id")
		}
		*r = ChatRoute{kind: chatRouteID, chatID: *s.ChatID}
	case "from_message":
		*r = ChatFromMessage()
	default:
		return fmt.Errorf("laraveltelegram: unknown queued chat route kind %q", s.Kind)
	}
	return nil
}

// Text returns a plain-text [telegram.Envelope] with default Markdown parsing,
// matching PHP's TelegramChannel plain-string coercion.
func Text(content string) telegram.Envelope {
	return telegram.TextEnvelope(content)
}

// NotificationFailed is dispatched on the Laravel event bus whenever [Channel]
// fails to deliver a Telegram notification, and [Channel] then returns the
// error (matching PHP's TelegramChannel::send() dispatching NotificationFailed
// and rethrowing).
//
// PHP equivalent: Illuminate\Notifications\Events\NotificationFailed (channel "telegram").
//
// Request comes from envelope.ToPayload() and never contains the bot token.
type NotificationFailed struct {
	// Channel is always "telegram".
	Channel string
	// To is the resolved Telegram chat ID.
	To telegram.ChatID
	// Method is the Bot API method attempted (for example "sendMessage").
	Method string
	// Request is the sanitized Bot API payload (never containing bot tokens).
	Request telegram.Payload
	// Err is the redacted Telegram error returned by the sender.
	Err error
}

// APIError returns the underlying [*telegram.APIError] and true when the
// failure came from a Telegram Bot API error reply.
func (e NotificationFailed) APIError() (*telegram.APIError, bool) {
	var apiErr *telegram.APIError
	if errors.As(e.Err, &apiErr) {
		return apiErr, true
	}
	return nil, false
}

// String returns a concise summary without exposing secrets.
func (e NotificationFailed) String() string {
	return fmt.Sprintf("laraveltelegram.NotificationFailed{channel:%s, to:%s, method:%s, err:%v}", e.Channel, e.To, e.Method, e.Err)
}

// LogValue implements [slog.LogValuer].
func (e NotificationFailed) LogValue() slog.Value {
	return slog.StringValue(e.String())
}

// Channel is the Laravel for Go notification channel ("telegram") that delivers
// [telegram.Envelope] values.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramChannel.
var Channel = notification.NewChannel[any, ChatRoute, telegram.Envelope](ChannelName, routeForTelegram, sendToTelegram)

func routeForTelegram(notifiable any) ChatRoute {
	if n, ok := notifiable.(Notifiable); ok {
		return n.TelegramChatID()
	}
	// Models that do not implement Notifiable may still receive notifications
	// whose builder explicitly called .To(...); sendToTelegram skips cleanly
	// when neither the message nor route provides a chat_id.
	return ChatFromMessage()
}

func sendToTelegram(ctx context.Context, route ChatRoute, envelope telegram.Envelope) error {
	if envelope.IsZero() || !envelope.CanSend() {
		return nil
	}

	// Recipient precedence matches PHP's TelegramChannel::resolveRecipient():
	// 1. valid int or string chat_id already set on the message wins;
	// 2. otherwise fall back to the recipient route;
	// 3. otherwise skip cleanly with no requests sent.
	resolved := envelope
	if _, hasValidChatID := resolved.ChatID(); !hasValidChatID {
		target, ok := route.Target()
		if !ok {
			return nil
		}
		resolved = resolved.WithChatID(target)
	}
	chatID, _ := resolved.ChatID()
	_, sendErr := From(ctx).Send(ctx, resolved)
	if sendErr == nil {
		return nil
	}

	ev := NotificationFailed{
		Channel: ChannelName,
		To:      chatID,
		Method:  resolved.MethodName(),
		Request: resolved.ToPayload(),
		Err:     sendErr,
	}
	if dispatchErr := event.Dispatch(ctx, ev); dispatchErr != nil {
		return errors.Join(sendErr, dispatchErr)
	}
	return sendErr
}
