package telegram

import (
	"errors"
	"fmt"
)

// Sentinel errors returned directly or wrapped by typed errors in this package.
// Callers match them with [errors.Is].
var (
	// ErrMissingToken indicates that no bot token was configured or provided for a request.
	ErrMissingToken = errors.New("telegram: bot token not provided")
	// ErrInvalidToken indicates that a bot token failed syntax validation.
	ErrInvalidToken = errors.New("telegram: invalid bot token")
	// ErrRedactedToken indicates that a message carried a per-message token override
	// that was redacted during serialization; configure a named bot for queued delivery.
	ErrRedactedToken = errors.New("telegram: per-message token was redacted during serialization")
	// ErrInvalidEndpoint indicates that an API base URI failed validation.
	ErrInvalidEndpoint = errors.New("telegram: invalid endpoint")
	// ErrInvalidMethod indicates that a Telegram Bot API method name failed validation.
	ErrInvalidMethod = errors.New("telegram: invalid Bot API method name")
	// ErrInvalidFileType indicates that an unsupported Telegram file type string was given.
	ErrInvalidFileType = errors.New("telegram: invalid file type")
	// ErrInvalidFileIdentifier indicates that a file identifier, URL, or upload input is invalid.
	ErrInvalidFileIdentifier = errors.New("telegram: invalid file identifier")
	// ErrFileAccess indicates that a local file could not be opened or is not a regular file.
	ErrFileAccess = errors.New("telegram: file access failed")
	// ErrUploadTooLarge indicates that a local upload exceeded [MaxUploadBytes].
	ErrUploadTooLarge = errors.New("telegram: upload exceeds size limit")
	// ErrInvalidRichMessageMediaID indicates that a rich message media ID failed validation.
	ErrInvalidRichMessageMediaID = errors.New("telegram: invalid rich message media identifier")
	// ErrInvalidDraftID indicates that a rich message draft ID is zero or non-integer.
	ErrInvalidDraftID = errors.New("telegram: invalid rich message draft identifier")
	// ErrMissingDraftID indicates that a rich message draft was sent without setting a draft ID.
	ErrMissingDraftID = errors.New("telegram: rich message draft identifier not provided")
	// ErrAPI indicates that the Telegram Bot API returned an error response.
	ErrAPI = errors.New("telegram: API error")
	// ErrCommunication indicates a transport, redirect, or network failure talking to Telegram.
	ErrCommunication = errors.New("telegram: communication failed")
	// ErrInvalidResponse indicates that Telegram returned malformed or unexpected JSON.
	ErrInvalidResponse = errors.New("telegram: invalid response")
	// ErrResponseTooLarge indicates that a response body exceeded [MaxResponseBytes].
	ErrResponseTooLarge = errors.New("telegram: response exceeds size limit")
	// ErrTokenNotSerializable indicates an attempt to serialize a [BotToken] directly as JSON.
	ErrTokenNotSerializable = errors.New("telegram: bot token cannot be serialized directly")
)

// ValidationError reports a local input or builder validation error before any
// HTTP request is sent.
//
// PHP equivalent: validation factories on CouldNotSendNotification.
type ValidationError struct {
	Sentinel error
	Message  string
}

// Error returns the error message.
func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Sentinel != nil {
		return e.Sentinel.Error()
	}
	return "telegram: validation error"
}

// Unwrap returns the underlying sentinel error.
func (e *ValidationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Sentinel
}

// Permanent reports true so queued Laravel notifications do not retry local
// validation failures.
func (*ValidationError) Permanent() bool {
	return true
}

// EndpointError reports why an API base URI was rejected. It never includes the
// rejected URL because a refused URL may contain credentials or query tokens.
type EndpointError struct {
	Reason string
}

// Error returns the fixed validation reason without echoing the URL.
func (e *EndpointError) Error() string {
	if e == nil || e.Reason == "" {
		return ErrInvalidEndpoint.Error()
	}
	return "telegram: invalid endpoint: " + e.Reason
}

// Unwrap returns [ErrInvalidEndpoint].
func (*EndpointError) Unwrap() error {
	return ErrInvalidEndpoint
}

// Permanent reports true so queued notifications do not retry invalid endpoints.
func (*EndpointError) Permanent() bool {
	return true
}

// APIError reports an error returned by the Telegram Bot API (either a 4xx/5xx
// HTTP response or a 2xx response with "ok": false).
//
// PHP equivalent: CouldNotSendNotification::telegramRespondedWithAnError().
type APIError struct {
	StatusCode  int
	Description string
	RetryAfter  *int64
}

// Error formats the error in PHP's format:
// "Telegram responded with an error `<status> - <description>`".
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	desc := e.Description
	if desc == "" {
		desc = "no description given"
	}
	return fmt.Sprintf("Telegram responded with an error `%d - %s`", e.StatusCode, desc)
}

// Unwrap returns [ErrAPI].
func (*APIError) Unwrap() error {
	return ErrAPI
}

// Permanent reports true for non-retryable 4xx Telegram API errors (all 4xx
// except 408 Request Timeout and 429 Too Many Requests).
func (e *APIError) Permanent() bool {
	if e == nil {
		return false
	}
	return e.StatusCode >= 400 && e.StatusCode < 500 && e.StatusCode != 408 && e.StatusCode != 429
}

// CommunicationError reports a network, TLS, timeout, or redirect failure while
// communicating with Telegram. Its message never contains the bot token.
//
// PHP equivalent: CouldNotSendNotification::couldNotCommunicateWithTelegram().
type CommunicationError struct {
	Message string
}

// Error formats the communication error without revealing any secret token.
func (e *CommunicationError) Error() string {
	if e == nil {
		return ""
	}
	msg := e.Message
	if msg == "" {
		msg = "transport error"
	}
	return fmt.Sprintf("The communication with Telegram failed. `%s`", msg)
}

// Unwrap returns [ErrCommunication].
func (*CommunicationError) Unwrap() error {
	return ErrCommunication
}

// ResponseError reports a malformed, non-object, or oversized reply from the
// Telegram Bot API peer. It never echoes raw untrusted response bytes.
type ResponseError struct {
	Sentinel error
	Reason   string
}

// Error returns a concise description of the unusable reply.
func (e *ResponseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Reason != "" {
		return "telegram: " + e.Reason
	}
	if e.Sentinel != nil {
		return e.Sentinel.Error()
	}
	return ErrInvalidResponse.Error()
}

// Unwrap returns the underlying sentinel error ([ErrInvalidResponse] or [ErrResponseTooLarge]).
func (e *ResponseError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.Sentinel != nil {
		return e.Sentinel
	}
	return ErrInvalidResponse
}
