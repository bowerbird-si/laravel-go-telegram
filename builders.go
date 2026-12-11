package telegram

import (
	"fmt"
	"log/slog"
	"slices"
)

// -----------------------------------------------------------------------------
// Location
// -----------------------------------------------------------------------------

// Location builds a Telegram sendLocation payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramLocation.
type Location struct {
	s shared
}

// NewLocation returns a [Location] with numeric latitude and longitude.
// PHP equivalent: TelegramLocation::create($latitude, $longitude).
func NewLocation(latitude, longitude float64) Location {
	var l Location
	l.s.payload = NewPayload(
		Entry{Key: "latitude", Value: latitude},
		Entry{Key: "longitude", Value: longitude},
	)
	return l
}

// NewLocationStrings returns a [Location] with string latitude and longitude.
// PHP equivalent: TelegramLocation::create((string)$latitude, (string)$longitude).
func NewLocationStrings(latitude, longitude string) Location {
	var l Location
	l.s.payload = NewPayload(
		Entry{Key: "latitude", Value: latitude},
		Entry{Key: "longitude", Value: longitude},
	)
	return l
}

// EmptyLocation returns a [Location] with empty string latitude and longitude,
// matching PHP's TelegramLocation::create() with no arguments.
func EmptyLocation() Location {
	return NewLocationStrings("", "")
}

// Latitude sets numeric latitude. PHP equivalent: TelegramLocation::latitude(float).
func (l Location) Latitude(latitude float64) Location {
	l.s.payload = l.s.payload.Set("latitude", latitude)
	return l
}

// LatitudeString sets string latitude. PHP equivalent: TelegramLocation::latitude(string).
func (l Location) LatitudeString(latitude string) Location {
	l.s.payload = l.s.payload.Set("latitude", latitude)
	return l
}

// Longitude sets numeric longitude. PHP equivalent: TelegramLocation::longitude(float).
func (l Location) Longitude(longitude float64) Location {
	l.s.payload = l.s.payload.Set("longitude", longitude)
	return l
}

// LongitudeString sets string longitude. PHP equivalent: TelegramLocation::longitude(string).
func (l Location) LongitudeString(longitude string) Location {
	l.s.payload = l.s.payload.Set("longitude", longitude)
	return l
}

// HorizontalAccuracy sets the uncertainty radius in meters (0-1500).
// PHP equivalent: TelegramLocation::horizontalAccuracy(float).
func (l Location) HorizontalAccuracy(meters float64) Location {
	l.s.payload = l.s.payload.Set("horizontal_accuracy", meters)
	return l
}

// HorizontalAccuracyInt sets the uncertainty radius as an integer.
func (l Location) HorizontalAccuracyInt(meters int64) Location {
	l.s.payload = l.s.payload.Set("horizontal_accuracy", meters)
	return l
}

// HorizontalAccuracyString sets the uncertainty radius as a string.
func (l Location) HorizontalAccuracyString(meters string) Location {
	l.s.payload = l.s.payload.Set("horizontal_accuracy", meters)
	return l
}

// LivePeriod sets live_period in seconds. PHP equivalent: TelegramLocation::livePeriod().
func (l Location) LivePeriod(seconds int64) Location {
	l.s.payload = l.s.payload.Set("live_period", seconds)
	return l
}

// Heading sets heading in degrees. PHP equivalent: TelegramLocation::heading().
func (l Location) Heading(degrees int64) Location {
	l.s.payload = l.s.payload.Set("heading", degrees)
	return l
}

// ProximityAlertRadius sets proximity_alert_radius in meters.
// PHP equivalent: TelegramLocation::proximityAlertRadius().
func (l Location) ProximityAlertRadius(meters int64) Location {
	l.s.payload = l.s.payload.Set("proximity_alert_radius", meters)
	return l
}

// To sets a numeric chat ID.
func (l Location) To(chatID int64) Location { l.s = l.s.toInt(chatID); return l }

// ToUsername sets a string chat ID.
func (l Location) ToUsername(chatID string) Location { l.s = l.s.toString(chatID); return l }

// ToChatID sets a [ChatID].
func (l Location) ToChatID(chatID ChatID) Location { l.s = l.s.toChatID(chatID); return l }

// ToNotGiven reports whether chat_id is unset or nil.
func (l Location) ToNotGiven() bool { return l.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (l Location) KeyboardMarkup(markup map[string]any) Location {
	l.s = l.s.keyboardMarkupMap(markup)
	return l
}

// ForceReply toggles force_reply on button markups.
func (l Location) ForceReply(force ...bool) Location { l.s = l.s.forceReplyOpt(force...); return l }

// Keyboard appends a reply keyboard button.
func (l Location) Keyboard(text string, opts ...KeyboardOption) Location {
	l.s = l.s.keyboard(text, opts...)
	return l
}

// Button appends an inline URL button.
func (l Location) Button(text, rawURL string, opts ...ButtonOption) Location {
	l.s = l.s.button(text, rawURL, opts...)
	return l
}

// ButtonWithCallback appends an inline callback button.
func (l Location) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Location {
	l.s = l.s.buttonWithCallback(text, callbackData, opts...)
	return l
}

// ButtonWithWebApp appends an inline Web App button.
func (l Location) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Location {
	l.s = l.s.buttonWithWebApp(text, rawURL, opts...)
	return l
}

// DisabledButton appends a disabled inline button.
func (l Location) DisabledButton(text string, opts ...ButtonOption) Location {
	l.s = l.s.disabledButton(text, opts...)
	return l
}

// DisableNotification sends silently.
func (l Location) DisableNotification(disable ...bool) Location {
	l.s = l.s.disableNotification(disable...)
	return l
}

// BusinessConnectionID sets business_connection_id.
func (l Location) BusinessConnectionID(id string) Location {
	l.s = l.s.businessConnectionID(id)
	return l
}

// MessageThreadID sets message_thread_id.
func (l Location) MessageThreadID(id int64) Location { l.s = l.s.messageThreadID(id); return l }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (l Location) DirectMessagesTopicID(id int64) Location {
	l.s = l.s.directMessagesTopicID(id)
	return l
}

// ProtectContent sets protect_content.
func (l Location) ProtectContent(protect ...bool) Location {
	l.s = l.s.protectContent(protect...)
	return l
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (l Location) AllowPaidBroadcast(allow ...bool) Location {
	l.s = l.s.allowPaidBroadcast(allow...)
	return l
}

// MessageEffectID sets message_effect_id.
func (l Location) MessageEffectID(id string) Location { l.s = l.s.messageEffectID(id); return l }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (l Location) EphemeralMessageParameters(params map[string]any) Location {
	l.s = l.s.ephemeralMessageParametersMap(params)
	return l
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (l Location) ReceiverUserID(userID int64) Location { l.s = l.s.receiverUserID(userID); return l }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (l Location) CallbackQueryID(id string) Location { l.s = l.s.callbackQueryID(id); return l }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (l Location) ReplaceCallbackQueryMessage(replace ...bool) Location {
	l.s = l.s.replaceCallbackQueryMessage(replace...)
	return l
}

// ReplyParameters sets reply_parameters.
func (l Location) ReplyParameters(params map[string]any) Location {
	l.s = l.s.replyParameters(params)
	return l
}

// SuggestedPostParameters sets suggested_post_parameters.
func (l Location) SuggestedPostParameters(params map[string]any) Location {
	l.s = l.s.suggestedPostParameters(params)
	return l
}

// Token sets a per-message bot token override.
func (l Location) Token(token string) Location { l.s = l.s.withToken(token); return l }

// BotToken sets a validated per-message [BotToken] override.
func (l Location) BotToken(token BotToken) Location { l.s = l.s.withBotToken(token); return l }

// HasToken reports whether a per-message token override is set.
func (l Location) HasToken() bool { return l.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (l Location) Bot(name string) Location { l.s = l.s.withBot(name); return l }

// BotName returns the named bot selector.
func (l Location) BotName() string { return l.s.botName }

// Options merges additional Bot API parameters.
func (l Location) Options(opts map[string]any) Location { l.s = l.s.options(opts); return l }

// SendWhen gates delivery on cond.
func (l Location) SendWhen(cond bool) Location { l.s = l.s.sendWhen(cond); return l }

// SendWhenFunc gates delivery on fn().
func (l Location) SendWhenFunc(fn func() bool) Location { l.s = l.s.sendWhenFunc(fn); return l }

// CanSend reports whether the sendWhen condition allows delivery.
func (l Location) CanSend() bool { return l.s.canSend() }

// When applies fn when condition is true.
func (l Location) When(condition bool, fn func(Location) Location) Location {
	if condition && fn != nil {
		return fn(l)
	}
	return l
}

// Err returns the first build error, if any.
func (l Location) Err() error { return l.s.validate() }

// Validate checks l for build errors.
func (l Location) Validate() error { return l.s.validate() }

// GetPayloadValue returns the value for key in l's payload.
func (l Location) GetPayloadValue(key string) (any, bool) { return l.s.getPayloadValue(key) }

// ToPayload returns the ordered sendLocation payload.
func (l Location) ToPayload() Payload { return l.s.payload }

// ToMap returns the sendLocation payload as a map.
func (l Location) ToMap() map[string]any { return l.ToPayload().ToMap() }

// Envelope wraps l in an [Envelope] for delivery.
func (l Location) Envelope() Envelope { return Envelope{kind: KindLocation, location: &l} }

// String returns a redacted summary.
func (l Location) String() string { return l.s.safeSummary("Location") }

// GoString returns a redacted summary.
func (l Location) GoString() string { return l.String() }

// Format writes the redacted summary for every fmt verb.
func (l Location) Format(f fmt.State, _ rune) { formatSafe(f, l.String()) }

// LogValue implements [slog.LogValuer].
func (l Location) LogValue() slog.Value { return logValueSafe(l.String()) }

// -----------------------------------------------------------------------------
// Venue
// -----------------------------------------------------------------------------

// Venue builds a Telegram sendVenue payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramVenue.
type Venue struct {
	s shared
}

// NewVenue returns a [Venue] with numeric coordinates, title, and address.
// PHP equivalent: TelegramVenue::create($latitude, $longitude, $title, $address).
func NewVenue(latitude, longitude float64, title, address string) Venue {
	var v Venue
	v.s.payload = NewPayload(
		Entry{Key: "latitude", Value: latitude},
		Entry{Key: "longitude", Value: longitude},
		Entry{Key: "title", Value: title},
		Entry{Key: "address", Value: address},
	)
	return v
}

// NewVenueStrings returns a [Venue] with string coordinates, title, and address.
func NewVenueStrings(latitude, longitude, title, address string) Venue {
	var v Venue
	v.s.payload = NewPayload(
		Entry{Key: "latitude", Value: latitude},
		Entry{Key: "longitude", Value: longitude},
		Entry{Key: "title", Value: title},
		Entry{Key: "address", Value: address},
	)
	return v
}

// EmptyVenue returns a [Venue] with empty string defaults, matching PHP's
// TelegramVenue::create().
func EmptyVenue() Venue {
	return NewVenueStrings("", "", "", "")
}

// Latitude sets numeric latitude.
func (v Venue) Latitude(latitude float64) Venue {
	v.s.payload = v.s.payload.Set("latitude", latitude)
	return v
}

// LatitudeString sets string latitude.
func (v Venue) LatitudeString(latitude string) Venue {
	v.s.payload = v.s.payload.Set("latitude", latitude)
	return v
}

// Longitude sets numeric longitude.
func (v Venue) Longitude(longitude float64) Venue {
	v.s.payload = v.s.payload.Set("longitude", longitude)
	return v
}

// LongitudeString sets string longitude.
func (v Venue) LongitudeString(longitude string) Venue {
	v.s.payload = v.s.payload.Set("longitude", longitude)
	return v
}

// Title sets the venue title.
func (v Venue) Title(title string) Venue { v.s.payload = v.s.payload.Set("title", title); return v }

// Address sets the venue address.
func (v Venue) Address(address string) Venue {
	v.s.payload = v.s.payload.Set("address", address)
	return v
}

// FoursquareID sets foursquare_id.
func (v Venue) FoursquareID(id string) Venue {
	v.s.payload = v.s.payload.Set("foursquare_id", id)
	return v
}

// FoursquareType sets foursquare_type.
func (v Venue) FoursquareType(kind string) Venue {
	v.s.payload = v.s.payload.Set("foursquare_type", kind)
	return v
}

// GooglePlaceID sets google_place_id.
func (v Venue) GooglePlaceID(id string) Venue {
	v.s.payload = v.s.payload.Set("google_place_id", id)
	return v
}

// GooglePlaceType sets google_place_type.
func (v Venue) GooglePlaceType(kind string) Venue {
	v.s.payload = v.s.payload.Set("google_place_type", kind)
	return v
}

// To sets a numeric chat ID.
func (v Venue) To(chatID int64) Venue { v.s = v.s.toInt(chatID); return v }

// ToUsername sets a string chat ID.
func (v Venue) ToUsername(chatID string) Venue { v.s = v.s.toString(chatID); return v }

// ToChatID sets a [ChatID].
func (v Venue) ToChatID(chatID ChatID) Venue { v.s = v.s.toChatID(chatID); return v }

// ToNotGiven reports whether chat_id is unset or nil.
func (v Venue) ToNotGiven() bool { return v.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (v Venue) KeyboardMarkup(markup map[string]any) Venue {
	v.s = v.s.keyboardMarkupMap(markup)
	return v
}

// ForceReply toggles force_reply on button markups.
func (v Venue) ForceReply(force ...bool) Venue { v.s = v.s.forceReplyOpt(force...); return v }

// Keyboard appends a reply keyboard button.
func (v Venue) Keyboard(text string, opts ...KeyboardOption) Venue {
	v.s = v.s.keyboard(text, opts...)
	return v
}

// Button appends an inline URL button.
func (v Venue) Button(text, rawURL string, opts ...ButtonOption) Venue {
	v.s = v.s.button(text, rawURL, opts...)
	return v
}

// ButtonWithCallback appends an inline callback button.
func (v Venue) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Venue {
	v.s = v.s.buttonWithCallback(text, callbackData, opts...)
	return v
}

// ButtonWithWebApp appends an inline Web App button.
func (v Venue) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Venue {
	v.s = v.s.buttonWithWebApp(text, rawURL, opts...)
	return v
}

// DisabledButton appends a disabled inline button.
func (v Venue) DisabledButton(text string, opts ...ButtonOption) Venue {
	v.s = v.s.disabledButton(text, opts...)
	return v
}

// DisableNotification sends silently.
func (v Venue) DisableNotification(disable ...bool) Venue {
	v.s = v.s.disableNotification(disable...)
	return v
}

// BusinessConnectionID sets business_connection_id.
func (v Venue) BusinessConnectionID(id string) Venue { v.s = v.s.businessConnectionID(id); return v }

// MessageThreadID sets message_thread_id.
func (v Venue) MessageThreadID(id int64) Venue { v.s = v.s.messageThreadID(id); return v }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (v Venue) DirectMessagesTopicID(id int64) Venue {
	v.s = v.s.directMessagesTopicID(id)
	return v
}

// ProtectContent sets protect_content.
func (v Venue) ProtectContent(protect ...bool) Venue { v.s = v.s.protectContent(protect...); return v }

// AllowPaidBroadcast sets allow_paid_broadcast.
func (v Venue) AllowPaidBroadcast(allow ...bool) Venue {
	v.s = v.s.allowPaidBroadcast(allow...)
	return v
}

// MessageEffectID sets message_effect_id.
func (v Venue) MessageEffectID(id string) Venue { v.s = v.s.messageEffectID(id); return v }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (v Venue) EphemeralMessageParameters(params map[string]any) Venue {
	v.s = v.s.ephemeralMessageParametersMap(params)
	return v
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (v Venue) ReceiverUserID(userID int64) Venue { v.s = v.s.receiverUserID(userID); return v }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (v Venue) CallbackQueryID(id string) Venue { v.s = v.s.callbackQueryID(id); return v }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (v Venue) ReplaceCallbackQueryMessage(replace ...bool) Venue {
	v.s = v.s.replaceCallbackQueryMessage(replace...)
	return v
}

// ReplyParameters sets reply_parameters.
func (v Venue) ReplyParameters(params map[string]any) Venue {
	v.s = v.s.replyParameters(params)
	return v
}

// SuggestedPostParameters sets suggested_post_parameters.
func (v Venue) SuggestedPostParameters(params map[string]any) Venue {
	v.s = v.s.suggestedPostParameters(params)
	return v
}

// Token sets a per-message bot token override.
func (v Venue) Token(token string) Venue { v.s = v.s.withToken(token); return v }

// BotToken sets a validated per-message [BotToken] override.
func (v Venue) BotToken(token BotToken) Venue { v.s = v.s.withBotToken(token); return v }

// HasToken reports whether a per-message token override is set.
func (v Venue) HasToken() bool { return v.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (v Venue) Bot(name string) Venue { v.s = v.s.withBot(name); return v }

// BotName returns the named bot selector.
func (v Venue) BotName() string { return v.s.botName }

// Options merges additional Bot API parameters.
func (v Venue) Options(opts map[string]any) Venue { v.s = v.s.options(opts); return v }

// SendWhen gates delivery on cond.
func (v Venue) SendWhen(cond bool) Venue { v.s = v.s.sendWhen(cond); return v }

// SendWhenFunc gates delivery on fn().
func (v Venue) SendWhenFunc(fn func() bool) Venue { v.s = v.s.sendWhenFunc(fn); return v }

// CanSend reports whether the sendWhen condition allows delivery.
func (v Venue) CanSend() bool { return v.s.canSend() }

// When applies fn when condition is true.
func (v Venue) When(condition bool, fn func(Venue) Venue) Venue {
	if condition && fn != nil {
		return fn(v)
	}
	return v
}

// Err returns the first build error, if any.
func (v Venue) Err() error { return v.s.validate() }

// Validate checks v for build errors.
func (v Venue) Validate() error { return v.s.validate() }

// GetPayloadValue returns the value for key in v's payload.
func (v Venue) GetPayloadValue(key string) (any, bool) { return v.s.getPayloadValue(key) }

// ToPayload returns the ordered sendVenue payload.
func (v Venue) ToPayload() Payload { return v.s.payload }

// ToMap returns the sendVenue payload as a map.
func (v Venue) ToMap() map[string]any { return v.ToPayload().ToMap() }

// Envelope wraps v in an [Envelope] for delivery.
func (v Venue) Envelope() Envelope { return Envelope{kind: KindVenue, venue: &v} }

// String returns a redacted summary.
func (v Venue) String() string { return v.s.safeSummary("Venue") }

// GoString returns a redacted summary.
func (v Venue) GoString() string { return v.String() }

// Format writes the redacted summary for every fmt verb.
func (v Venue) Format(f fmt.State, _ rune) { formatSafe(f, v.String()) }

// LogValue implements [slog.LogValuer].
func (v Venue) LogValue() slog.Value { return logValueSafe(v.String()) }

// -----------------------------------------------------------------------------
// Contact
// -----------------------------------------------------------------------------

// Contact builds a Telegram sendContact payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramContact.
type Contact struct {
	s shared
}

// NewContact returns a [Contact] initialized with optional phone number.
// PHP equivalent: TelegramContact::create($phoneNumber).
func NewContact(phoneNumber ...string) Contact {
	var c Contact
	c.s.payload = NewPayload(Entry{Key: "phone_number", Value: firstString(phoneNumber)})
	return c
}

// PhoneNumber sets phone_number. PHP equivalent: TelegramContact::phoneNumber().
func (c Contact) PhoneNumber(phone string) Contact {
	c.s.payload = c.s.payload.Set("phone_number", phone)
	return c
}

// FirstName sets first_name. PHP equivalent: TelegramContact::firstName().
func (c Contact) FirstName(firstName string) Contact {
	c.s.payload = c.s.payload.Set("first_name", firstName)
	return c
}

// LastName sets last_name. PHP equivalent: TelegramContact::lastName().
func (c Contact) LastName(lastName string) Contact {
	c.s.payload = c.s.payload.Set("last_name", lastName)
	return c
}

// VCard sets vcard. PHP equivalent: TelegramContact::vCard().
func (c Contact) VCard(vcard string) Contact {
	c.s.payload = c.s.payload.Set("vcard", vcard)
	return c
}

// To sets a numeric chat ID.
func (c Contact) To(chatID int64) Contact { c.s = c.s.toInt(chatID); return c }

// ToUsername sets a string chat ID.
func (c Contact) ToUsername(chatID string) Contact { c.s = c.s.toString(chatID); return c }

// ToChatID sets a [ChatID].
func (c Contact) ToChatID(chatID ChatID) Contact { c.s = c.s.toChatID(chatID); return c }

// ToNotGiven reports whether chat_id is unset or nil.
func (c Contact) ToNotGiven() bool { return c.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (c Contact) KeyboardMarkup(markup map[string]any) Contact {
	c.s = c.s.keyboardMarkupMap(markup)
	return c
}

// ForceReply toggles force_reply on button markups.
func (c Contact) ForceReply(force ...bool) Contact { c.s = c.s.forceReplyOpt(force...); return c }

// Keyboard appends a reply keyboard button.
func (c Contact) Keyboard(text string, opts ...KeyboardOption) Contact {
	c.s = c.s.keyboard(text, opts...)
	return c
}

// Button appends an inline URL button.
func (c Contact) Button(text, rawURL string, opts ...ButtonOption) Contact {
	c.s = c.s.button(text, rawURL, opts...)
	return c
}

// ButtonWithCallback appends an inline callback button.
func (c Contact) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Contact {
	c.s = c.s.buttonWithCallback(text, callbackData, opts...)
	return c
}

// ButtonWithWebApp appends an inline Web App button.
func (c Contact) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Contact {
	c.s = c.s.buttonWithWebApp(text, rawURL, opts...)
	return c
}

// DisabledButton appends a disabled inline button.
func (c Contact) DisabledButton(text string, opts ...ButtonOption) Contact {
	c.s = c.s.disabledButton(text, opts...)
	return c
}

// DisableNotification sends silently.
func (c Contact) DisableNotification(disable ...bool) Contact {
	c.s = c.s.disableNotification(disable...)
	return c
}

// BusinessConnectionID sets business_connection_id.
func (c Contact) BusinessConnectionID(id string) Contact {
	c.s = c.s.businessConnectionID(id)
	return c
}

// MessageThreadID sets message_thread_id.
func (c Contact) MessageThreadID(id int64) Contact { c.s = c.s.messageThreadID(id); return c }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (c Contact) DirectMessagesTopicID(id int64) Contact {
	c.s = c.s.directMessagesTopicID(id)
	return c
}

// ProtectContent sets protect_content.
func (c Contact) ProtectContent(protect ...bool) Contact {
	c.s = c.s.protectContent(protect...)
	return c
}

// AllowPaidBroadcast sets allow_paid_broadcast.
func (c Contact) AllowPaidBroadcast(allow ...bool) Contact {
	c.s = c.s.allowPaidBroadcast(allow...)
	return c
}

// MessageEffectID sets message_effect_id.
func (c Contact) MessageEffectID(id string) Contact { c.s = c.s.messageEffectID(id); return c }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (c Contact) EphemeralMessageParameters(params map[string]any) Contact {
	c.s = c.s.ephemeralMessageParametersMap(params)
	return c
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (c Contact) ReceiverUserID(userID int64) Contact { c.s = c.s.receiverUserID(userID); return c }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (c Contact) CallbackQueryID(id string) Contact { c.s = c.s.callbackQueryID(id); return c }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (c Contact) ReplaceCallbackQueryMessage(replace ...bool) Contact {
	c.s = c.s.replaceCallbackQueryMessage(replace...)
	return c
}

// ReplyParameters sets reply_parameters.
func (c Contact) ReplyParameters(params map[string]any) Contact {
	c.s = c.s.replyParameters(params)
	return c
}

// SuggestedPostParameters sets suggested_post_parameters.
func (c Contact) SuggestedPostParameters(params map[string]any) Contact {
	c.s = c.s.suggestedPostParameters(params)
	return c
}

// Token sets a per-message bot token override.
func (c Contact) Token(token string) Contact { c.s = c.s.withToken(token); return c }

// BotToken sets a validated per-message [BotToken] override.
func (c Contact) BotToken(token BotToken) Contact { c.s = c.s.withBotToken(token); return c }

// HasToken reports whether a per-message token override is set.
func (c Contact) HasToken() bool { return c.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (c Contact) Bot(name string) Contact { c.s = c.s.withBot(name); return c }

// BotName returns the named bot selector.
func (c Contact) BotName() string { return c.s.botName }

// Options merges additional Bot API parameters.
func (c Contact) Options(opts map[string]any) Contact { c.s = c.s.options(opts); return c }

// SendWhen gates delivery on cond.
func (c Contact) SendWhen(cond bool) Contact { c.s = c.s.sendWhen(cond); return c }

// SendWhenFunc gates delivery on fn().
func (c Contact) SendWhenFunc(fn func() bool) Contact { c.s = c.s.sendWhenFunc(fn); return c }

// CanSend reports whether the sendWhen condition allows delivery.
func (c Contact) CanSend() bool { return c.s.canSend() }

// When applies fn when condition is true.
func (c Contact) When(condition bool, fn func(Contact) Contact) Contact {
	if condition && fn != nil {
		return fn(c)
	}
	return c
}

// Err returns the first build error, if any.
func (c Contact) Err() error { return c.s.validate() }

// Validate checks c for build errors.
func (c Contact) Validate() error { return c.s.validate() }

// GetPayloadValue returns the value for key in c's payload.
func (c Contact) GetPayloadValue(key string) (any, bool) { return c.s.getPayloadValue(key) }

// ToPayload returns the ordered sendContact payload.
func (c Contact) ToPayload() Payload { return c.s.payload }

// ToMap returns the sendContact payload as a map.
func (c Contact) ToMap() map[string]any { return c.ToPayload().ToMap() }

// Envelope wraps c in an [Envelope] for delivery.
func (c Contact) Envelope() Envelope { return Envelope{kind: KindContact, contact: &c} }

// String returns a redacted summary.
func (c Contact) String() string { return c.s.safeSummary("Contact") }

// GoString returns a redacted summary.
func (c Contact) GoString() string { return c.String() }

// Format writes the redacted summary for every fmt verb.
func (c Contact) Format(f fmt.State, _ rune) { formatSafe(f, c.String()) }

// LogValue implements [slog.LogValuer].
func (c Contact) LogValue() slog.Value { return logValueSafe(c.String()) }

// -----------------------------------------------------------------------------
// Dice
// -----------------------------------------------------------------------------

// Dice builds a Telegram sendDice payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramDice.
type Dice struct {
	s shared
}

// NewDice returns a [Dice] builder. When emoji is non-empty, it sets the
// "emoji" field; when omitted or empty, "emoji" is omitted from the payload.
//
// PHP equivalent: TelegramDice::create($emoji).
func NewDice(emoji ...string) Dice {
	var d Dice
	if e := firstString(emoji); e != "" {
		d = d.Emoji(e)
	}
	return d
}

// Emoji sets the animated dice emoji. PHP equivalent: TelegramDice::emoji().
func (d Dice) Emoji(emoji string) Dice {
	d.s.payload = d.s.payload.Set("emoji", emoji)
	return d
}

// To sets a numeric chat ID.
func (d Dice) To(chatID int64) Dice { d.s = d.s.toInt(chatID); return d }

// ToUsername sets a string chat ID.
func (d Dice) ToUsername(chatID string) Dice { d.s = d.s.toString(chatID); return d }

// ToChatID sets a [ChatID].
func (d Dice) ToChatID(chatID ChatID) Dice { d.s = d.s.toChatID(chatID); return d }

// ToNotGiven reports whether chat_id is unset or nil.
func (d Dice) ToNotGiven() bool { return d.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (d Dice) KeyboardMarkup(markup map[string]any) Dice {
	d.s = d.s.keyboardMarkupMap(markup)
	return d
}

// ForceReply toggles force_reply on button markups.
func (d Dice) ForceReply(force ...bool) Dice { d.s = d.s.forceReplyOpt(force...); return d }

// Keyboard appends a reply keyboard button.
func (d Dice) Keyboard(text string, opts ...KeyboardOption) Dice {
	d.s = d.s.keyboard(text, opts...)
	return d
}

// Button appends an inline URL button.
func (d Dice) Button(text, rawURL string, opts ...ButtonOption) Dice {
	d.s = d.s.button(text, rawURL, opts...)
	return d
}

// ButtonWithCallback appends an inline callback button.
func (d Dice) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Dice {
	d.s = d.s.buttonWithCallback(text, callbackData, opts...)
	return d
}

// ButtonWithWebApp appends an inline Web App button.
func (d Dice) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Dice {
	d.s = d.s.buttonWithWebApp(text, rawURL, opts...)
	return d
}

// DisabledButton appends a disabled inline button.
func (d Dice) DisabledButton(text string, opts ...ButtonOption) Dice {
	d.s = d.s.disabledButton(text, opts...)
	return d
}

// DisableNotification sends silently.
func (d Dice) DisableNotification(disable ...bool) Dice {
	d.s = d.s.disableNotification(disable...)
	return d
}

// BusinessConnectionID sets business_connection_id.
func (d Dice) BusinessConnectionID(id string) Dice { d.s = d.s.businessConnectionID(id); return d }

// MessageThreadID sets message_thread_id.
func (d Dice) MessageThreadID(id int64) Dice { d.s = d.s.messageThreadID(id); return d }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (d Dice) DirectMessagesTopicID(id int64) Dice {
	d.s = d.s.directMessagesTopicID(id)
	return d
}

// ProtectContent sets protect_content.
func (d Dice) ProtectContent(protect ...bool) Dice { d.s = d.s.protectContent(protect...); return d }

// AllowPaidBroadcast sets allow_paid_broadcast.
func (d Dice) AllowPaidBroadcast(allow ...bool) Dice {
	d.s = d.s.allowPaidBroadcast(allow...)
	return d
}

// MessageEffectID sets message_effect_id.
func (d Dice) MessageEffectID(id string) Dice { d.s = d.s.messageEffectID(id); return d }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (d Dice) EphemeralMessageParameters(params map[string]any) Dice {
	d.s = d.s.ephemeralMessageParametersMap(params)
	return d
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (d Dice) ReceiverUserID(userID int64) Dice { d.s = d.s.receiverUserID(userID); return d }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (d Dice) CallbackQueryID(id string) Dice { d.s = d.s.callbackQueryID(id); return d }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (d Dice) ReplaceCallbackQueryMessage(replace ...bool) Dice {
	d.s = d.s.replaceCallbackQueryMessage(replace...)
	return d
}

// ReplyParameters sets reply_parameters.
func (d Dice) ReplyParameters(params map[string]any) Dice {
	d.s = d.s.replyParameters(params)
	return d
}

// SuggestedPostParameters sets suggested_post_parameters.
func (d Dice) SuggestedPostParameters(params map[string]any) Dice {
	d.s = d.s.suggestedPostParameters(params)
	return d
}

// Token sets a per-message bot token override.
func (d Dice) Token(token string) Dice { d.s = d.s.withToken(token); return d }

// BotToken sets a validated per-message [BotToken] override.
func (d Dice) BotToken(token BotToken) Dice { d.s = d.s.withBotToken(token); return d }

// HasToken reports whether a per-message token override is set.
func (d Dice) HasToken() bool { return d.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (d Dice) Bot(name string) Dice { d.s = d.s.withBot(name); return d }

// BotName returns the named bot selector.
func (d Dice) BotName() string { return d.s.botName }

// Options merges additional Bot API parameters.
func (d Dice) Options(opts map[string]any) Dice { d.s = d.s.options(opts); return d }

// SendWhen gates delivery on cond.
func (d Dice) SendWhen(cond bool) Dice { d.s = d.s.sendWhen(cond); return d }

// SendWhenFunc gates delivery on fn().
func (d Dice) SendWhenFunc(fn func() bool) Dice { d.s = d.s.sendWhenFunc(fn); return d }

// CanSend reports whether the sendWhen condition allows delivery.
func (d Dice) CanSend() bool { return d.s.canSend() }

// When applies fn when condition is true.
func (d Dice) When(condition bool, fn func(Dice) Dice) Dice {
	if condition && fn != nil {
		return fn(d)
	}
	return d
}

// Err returns the first build error, if any.
func (d Dice) Err() error { return d.s.validate() }

// Validate checks d for build errors.
func (d Dice) Validate() error { return d.s.validate() }

// GetPayloadValue returns the value for key in d's payload.
func (d Dice) GetPayloadValue(key string) (any, bool) { return d.s.getPayloadValue(key) }

// ToPayload returns the ordered sendDice payload.
func (d Dice) ToPayload() Payload { return d.s.payload }

// ToMap returns the sendDice payload as a map.
func (d Dice) ToMap() map[string]any { return d.ToPayload().ToMap() }

// Envelope wraps d in an [Envelope] for delivery.
func (d Dice) Envelope() Envelope { return Envelope{kind: KindDice, dice: &d} }

// String returns a redacted summary.
func (d Dice) String() string { return d.s.safeSummary("Dice") }

// GoString returns a redacted summary.
func (d Dice) GoString() string { return d.String() }

// Format writes the redacted summary for every fmt verb.
func (d Dice) Format(f fmt.State, _ rune) { formatSafe(f, d.String()) }

// LogValue implements [slog.LogValuer].
func (d Dice) LogValue() slog.Value { return logValueSafe(d.String()) }

// -----------------------------------------------------------------------------
// Poll
// -----------------------------------------------------------------------------

// PollOption represents one Telegram InputPollOption passed to
// [Poll.ChoiceOptions].
type PollOption struct {
	payload Payload
}

// PollChoice creates a plain-text [PollOption] (`{"text": text}`).
func PollChoice(text string) PollOption {
	return PollOption{payload: NewPayload(Entry{Key: "text", Value: text})}
}

// PollChoiceMap creates a structured [PollOption] from an InputPollOption map
// (for example `{"text": "4", "text_parse_mode": "HTML"}`).
func PollChoiceMap(option map[string]any) PollOption {
	return PollOption{payload: PayloadFromMap(option)}
}

// PollChoicePayload creates a structured [PollOption] preserving entry order.
func PollChoicePayload(option Payload) PollOption {
	return PollOption{payload: option}
}

// Poll builds a Telegram sendPoll payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramPoll.
type Poll struct {
	s shared
}

// NewPoll returns a [Poll] initialized with optional question.
// PHP equivalent: TelegramPoll::create($question).
func NewPoll(question ...string) Poll {
	var p Poll
	p.s.payload = NewPayload(Entry{Key: "question", Value: firstString(question)})
	return p
}

// Question sets the poll question. PHP equivalent: TelegramPoll::question().
func (p Poll) Question(question string) Poll {
	p.s.payload = p.s.payload.Set("question", question)
	return p
}

// Choices sets plain-string poll options (`[{"text": ...}, ...]`).
// PHP equivalent: TelegramPoll::choices(string[]).
func (p Poll) Choices(choices ...string) Poll {
	opts := make([]Payload, len(choices))
	for i, c := range choices {
		opts[i] = NewPayload(Entry{Key: "text", Value: c})
	}
	p.s = p.s.jsonPayload("options", opts)
	return p
}

// ChoiceOptions sets structured or mixed [PollOption] choices.
// PHP equivalent: TelegramPoll::choices(array<string|InputPollOption>).
func (p Poll) ChoiceOptions(choices ...PollOption) Poll {
	opts := make([]Payload, len(choices))
	for i, c := range choices {
		opts[i] = c.payload
	}
	p.s = p.s.jsonPayload("options", opts)
	return p
}

// Description sets the poll description. PHP equivalent: TelegramPoll::description().
func (p Poll) Description(description string) Poll {
	p.s.payload = p.s.payload.Set("description", description)
	return p
}

// DescriptionParseMode sets description_parse_mode.
func (p Poll) DescriptionParseMode(mode ParseMode) Poll {
	p.s.payload = p.s.payload.Set("description_parse_mode", string(mode))
	return p
}

// DescriptionParseModeString sets description_parse_mode from a raw string.
func (p Poll) DescriptionParseModeString(mode string) Poll {
	p.s.payload = p.s.payload.Set("description_parse_mode", mode)
	return p
}

// DescriptionEntities sets description_entities.
func (p Poll) DescriptionEntities(entities []map[string]any) Poll {
	p.s = p.s.jsonPayload("description_entities", entities)
	return p
}

// Explanation sets the quiz explanation text.
func (p Poll) Explanation(explanation string) Poll {
	p.s.payload = p.s.payload.Set("explanation", explanation)
	return p
}

// ExplanationParseMode sets explanation_parse_mode.
func (p Poll) ExplanationParseMode(mode ParseMode) Poll {
	p.s.payload = p.s.payload.Set("explanation_parse_mode", string(mode))
	return p
}

// ExplanationParseModeString sets explanation_parse_mode from a raw string.
func (p Poll) ExplanationParseModeString(mode string) Poll {
	p.s.payload = p.s.payload.Set("explanation_parse_mode", mode)
	return p
}

// ExplanationEntities sets explanation_entities.
func (p Poll) ExplanationEntities(entities []map[string]any) Poll {
	p.s = p.s.jsonPayload("explanation_entities", entities)
	return p
}

// Type sets the poll type ("regular" or "quiz").
func (p Poll) Type(pollType string) Poll {
	p.s.payload = p.s.payload.Set("type", pollType)
	return p
}

// Quiz sets type="quiz" and correct_option_ids to the given zero-based choice
// indexes. PHP equivalent: TelegramPoll::quiz($correctOptionIds).
func (p Poll) Quiz(correctOptionIDs ...int) Poll {
	ids := slices.Clone(correctOptionIDs)
	if ids == nil {
		ids = []int{}
	}
	p = p.Type("quiz")
	p.s = p.s.jsonPayload("correct_option_ids", ids)
	return p
}

// AllowsRevoting sets allows_revoting.
func (p Poll) AllowsRevoting(allow ...bool) Poll {
	val := true
	if len(allow) > 0 {
		val = allow[0]
	}
	p.s.payload = p.s.payload.Set("allows_revoting", val)
	return p
}

// ShuffleOptions sets shuffle_options.
func (p Poll) ShuffleOptions(shuffle ...bool) Poll {
	val := true
	if len(shuffle) > 0 {
		val = shuffle[0]
	}
	p.s.payload = p.s.payload.Set("shuffle_options", val)
	return p
}

// AllowAddingOptions sets allow_adding_options.
func (p Poll) AllowAddingOptions(allow ...bool) Poll {
	val := true
	if len(allow) > 0 {
		val = allow[0]
	}
	p.s.payload = p.s.payload.Set("allow_adding_options", val)
	return p
}

// HideResultsUntilCloses sets hide_results_until_closes.
func (p Poll) HideResultsUntilCloses(hide ...bool) Poll {
	val := true
	if len(hide) > 0 {
		val = hide[0]
	}
	p.s.payload = p.s.payload.Set("hide_results_until_closes", val)
	return p
}

// MembersOnly sets members_only.
func (p Poll) MembersOnly(membersOnly ...bool) Poll {
	val := true
	if len(membersOnly) > 0 {
		val = membersOnly[0]
	}
	p.s.payload = p.s.payload.Set("members_only", val)
	return p
}

// CountryCodes sets country_codes.
func (p Poll) CountryCodes(codes []string) Poll {
	vals := slices.Clone(codes)
	if vals == nil {
		vals = []string{}
	}
	p.s = p.s.jsonPayload("country_codes", vals)
	return p
}

// IsAnonymous sets is_anonymous.
func (p Poll) IsAnonymous(anonymous ...bool) Poll {
	val := true
	if len(anonymous) > 0 {
		val = anonymous[0]
	}
	p.s.payload = p.s.payload.Set("is_anonymous", val)
	return p
}

// AllowsMultipleAnswers sets allows_multiple_answers.
func (p Poll) AllowsMultipleAnswers(allow ...bool) Poll {
	val := true
	if len(allow) > 0 {
		val = allow[0]
	}
	p.s.payload = p.s.payload.Set("allows_multiple_answers", val)
	return p
}

// OpenPeriod sets open_period in seconds.
func (p Poll) OpenPeriod(seconds int64) Poll {
	p.s.payload = p.s.payload.Set("open_period", seconds)
	return p
}

// CloseDate sets close_date as a Unix timestamp.
func (p Poll) CloseDate(timestamp int64) Poll {
	p.s.payload = p.s.payload.Set("close_date", timestamp)
	return p
}

// Media sets media (InputPollMedia).
func (p Poll) Media(media map[string]any) Poll {
	p.s = p.s.jsonPayload("media", PayloadFromMap(media))
	return p
}

// ExplanationMedia sets explanation_media (InputPollMedia).
func (p Poll) ExplanationMedia(media map[string]any) Poll {
	p.s = p.s.jsonPayload("explanation_media", PayloadFromMap(media))
	return p
}

// To sets a numeric chat ID.
func (p Poll) To(chatID int64) Poll { p.s = p.s.toInt(chatID); return p }

// ToUsername sets a string chat ID.
func (p Poll) ToUsername(chatID string) Poll { p.s = p.s.toString(chatID); return p }

// ToChatID sets a [ChatID].
func (p Poll) ToChatID(chatID ChatID) Poll { p.s = p.s.toChatID(chatID); return p }

// ToNotGiven reports whether chat_id is unset or nil.
func (p Poll) ToNotGiven() bool { return p.s.toNotGiven() }

// KeyboardMarkup sets reply_markup from a map.
func (p Poll) KeyboardMarkup(markup map[string]any) Poll {
	p.s = p.s.keyboardMarkupMap(markup)
	return p
}

// ForceReply toggles force_reply on button markups.
func (p Poll) ForceReply(force ...bool) Poll { p.s = p.s.forceReplyOpt(force...); return p }

// Keyboard appends a reply keyboard button.
func (p Poll) Keyboard(text string, opts ...KeyboardOption) Poll {
	p.s = p.s.keyboard(text, opts...)
	return p
}

// Button appends an inline URL button.
func (p Poll) Button(text, rawURL string, opts ...ButtonOption) Poll {
	p.s = p.s.button(text, rawURL, opts...)
	return p
}

// ButtonWithCallback appends an inline callback button.
func (p Poll) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) Poll {
	p.s = p.s.buttonWithCallback(text, callbackData, opts...)
	return p
}

// ButtonWithWebApp appends an inline Web App button.
func (p Poll) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) Poll {
	p.s = p.s.buttonWithWebApp(text, rawURL, opts...)
	return p
}

// DisabledButton appends a disabled inline button.
func (p Poll) DisabledButton(text string, opts ...ButtonOption) Poll {
	p.s = p.s.disabledButton(text, opts...)
	return p
}

// DisableNotification sends silently.
func (p Poll) DisableNotification(disable ...bool) Poll {
	p.s = p.s.disableNotification(disable...)
	return p
}

// BusinessConnectionID sets business_connection_id.
func (p Poll) BusinessConnectionID(id string) Poll { p.s = p.s.businessConnectionID(id); return p }

// MessageThreadID sets message_thread_id.
func (p Poll) MessageThreadID(id int64) Poll { p.s = p.s.messageThreadID(id); return p }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (p Poll) DirectMessagesTopicID(id int64) Poll {
	p.s = p.s.directMessagesTopicID(id)
	return p
}

// ProtectContent sets protect_content.
func (p Poll) ProtectContent(protect ...bool) Poll { p.s = p.s.protectContent(protect...); return p }

// AllowPaidBroadcast sets allow_paid_broadcast.
func (p Poll) AllowPaidBroadcast(allow ...bool) Poll {
	p.s = p.s.allowPaidBroadcast(allow...)
	return p
}

// MessageEffectID sets message_effect_id.
func (p Poll) MessageEffectID(id string) Poll { p.s = p.s.messageEffectID(id); return p }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (p Poll) EphemeralMessageParameters(params map[string]any) Poll {
	p.s = p.s.ephemeralMessageParametersMap(params)
	return p
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (p Poll) ReceiverUserID(userID int64) Poll { p.s = p.s.receiverUserID(userID); return p }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (p Poll) CallbackQueryID(id string) Poll { p.s = p.s.callbackQueryID(id); return p }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (p Poll) ReplaceCallbackQueryMessage(replace ...bool) Poll {
	p.s = p.s.replaceCallbackQueryMessage(replace...)
	return p
}

// ReplyParameters sets reply_parameters.
func (p Poll) ReplyParameters(params map[string]any) Poll {
	p.s = p.s.replyParameters(params)
	return p
}

// SuggestedPostParameters sets suggested_post_parameters.
func (p Poll) SuggestedPostParameters(params map[string]any) Poll {
	p.s = p.s.suggestedPostParameters(params)
	return p
}

// Token sets a per-message bot token override.
func (p Poll) Token(token string) Poll { p.s = p.s.withToken(token); return p }

// BotToken sets a validated per-message [BotToken] override.
func (p Poll) BotToken(token BotToken) Poll { p.s = p.s.withBotToken(token); return p }

// HasToken reports whether a per-message token override is set.
func (p Poll) HasToken() bool { return p.s.hasToken() }

// Bot selects a named bot for queued delivery.
func (p Poll) Bot(name string) Poll { p.s = p.s.withBot(name); return p }

// BotName returns the named bot selector.
func (p Poll) BotName() string { return p.s.botName }

// Options merges additional Bot API parameters.
func (p Poll) Options(opts map[string]any) Poll { p.s = p.s.options(opts); return p }

// SendWhen gates delivery on cond.
func (p Poll) SendWhen(cond bool) Poll { p.s = p.s.sendWhen(cond); return p }

// SendWhenFunc gates delivery on fn().
func (p Poll) SendWhenFunc(fn func() bool) Poll { p.s = p.s.sendWhenFunc(fn); return p }

// CanSend reports whether the sendWhen condition allows delivery.
func (p Poll) CanSend() bool { return p.s.canSend() }

// When applies fn when condition is true.
func (p Poll) When(condition bool, fn func(Poll) Poll) Poll {
	if condition && fn != nil {
		return fn(p)
	}
	return p
}

// Err returns the first build error, if any.
func (p Poll) Err() error { return p.s.validate() }

// Validate checks p for build errors.
func (p Poll) Validate() error { return p.s.validate() }

// GetPayloadValue returns the value for key in p's payload.
func (p Poll) GetPayloadValue(key string) (any, bool) { return p.s.getPayloadValue(key) }

// ToPayload returns the ordered sendPoll payload.
func (p Poll) ToPayload() Payload { return p.s.payload }

// ToMap returns the sendPoll payload as a map.
func (p Poll) ToMap() map[string]any { return p.ToPayload().ToMap() }

// Envelope wraps p in an [Envelope] for delivery.
func (p Poll) Envelope() Envelope { return Envelope{kind: KindPoll, poll: &p} }

// String returns a redacted summary.
func (p Poll) String() string { return p.s.safeSummary("Poll") }

// GoString returns a redacted summary.
func (p Poll) GoString() string { return p.String() }

// Format writes the redacted summary for every fmt verb.
func (p Poll) Format(f fmt.State, _ rune) { formatSafe(f, p.String()) }

// LogValue implements [slog.LogValuer].
func (p Poll) LogValue() slog.Value { return logValueSafe(p.String()) }

// -----------------------------------------------------------------------------
// Updates
// -----------------------------------------------------------------------------

// Updates builds a Telegram getUpdates query payload.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramUpdates.
type Updates struct {
	payload Payload
}

// NewUpdates returns an empty [Updates] query builder.
// PHP equivalent: TelegramUpdates::create().
func NewUpdates() Updates {
	return Updates{}
}

// Limit sets the maximum number of updates to retrieve.
// PHP equivalent: TelegramUpdates::limit().
func (u Updates) Limit(limit int) Updates {
	u.payload = u.payload.Set("limit", limit)
	return u
}

// Latest sets offset = -1 to fetch only the latest update.
// PHP equivalent: TelegramUpdates::latest().
func (u Updates) Latest() Updates {
	u.payload = u.payload.Set("offset", -1)
	return u
}

// Options merges arbitrary getUpdates parameters (such as timeout or allowed_updates).
// PHP equivalent: TelegramUpdates::options().
func (u Updates) Options(opts map[string]any) Updates {
	u.payload = u.payload.Merge(opts)
	return u
}

// OptionsPayload merges an ordered [Payload] into the getUpdates parameters.
func (u Updates) OptionsPayload(opts Payload) Updates {
	u.payload = u.payload.MergePayload(opts)
	return u
}

// ToPayload returns the ordered getUpdates payload.
// PHP equivalent: TelegramUpdates::toArray().
func (u Updates) ToPayload() Payload {
	return u.payload
}

// ToMap returns the getUpdates payload as a map.
func (u Updates) ToMap() map[string]any {
	return u.payload.ToMap()
}
