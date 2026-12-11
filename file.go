package telegram

import (
	"fmt"
	"log/slog"
	"slices"
)

// File builds a Telegram file notification payload (sendDocument, sendPhoto,
// sendAudio, sendVideo, sendAnimation, sendVoice, sendVideoNote, sendSticker,
// or sendLivePhoto) supporting remote URLs, Telegram file IDs, local file paths,
// and in-memory byte uploads.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramFile.
//
// Every fluent method returns a modified copy and leaves the receiver
// unchanged.
type File struct {
	s        shared
	fileType FileType
	upload   uploadSource
}

// NewFile returns a [File] with optional caption, [ParseModeMarkdown], and
// default type [FileTypeDocument], matching PHP's TelegramFile::create($content).
func NewFile(caption ...string) File {
	f := File{
		fileType: FileTypeDocument,
	}
	f.s.payload = f.s.payload.Set("caption", firstString(caption))
	f.s = f.s.parseMode(ParseModeMarkdown)
	return f
}

// Content sets the file caption. PHP equivalent: TelegramFile::content().
func (f File) Content(caption string) File {
	f.s.payload = f.s.payload.Set("caption", caption)
	return f
}

// Type returns the configured [FileType] (default [FileTypeDocument]).
func (f File) Type() FileType {
	if f.fileType == "" {
		return FileTypeDocument
	}
	return f.fileType
}

// HasFile reports whether a multipart upload (local file or raw bytes) is attached.
// PHP equivalent: TelegramFile::hasFile().
func (f File) HasFile() bool {
	return f.upload.hasUpload()
}

// File attaches a file by auto-detecting a readable local file path, a remote
// URL, a Telegram file ID, or raw bytes (when filename is provided).
//
// Security note: never pass untrusted user input directly to File because
// readable local paths are uploaded from disk; use [File.FileID], [File.URL],
// or [File.FileBytes] for untrusted input.
//
// PHP equivalent: TelegramFile::file($file, $type, $filename).
func (f File) File(source string, fileType FileType, filename ...string) File {
	return f.FileByType(source, string(fileType), filename...)
}

// FileByType attaches a file using a string file type name (validated against
// the 9 supported [FileType] values).
func (f File) FileByType(source, rawType string, filename ...string) File {
	ft, err := ParseFileType(rawType)
	if err != nil {
		f.s = f.s.recordErr(err)
		return f
	}
	f.fileType = ft
	fname := firstString(filename)

	if isRemoteIdentifier(source, fname) {
		f.upload = uploadSource{}
		f.s.payload = f.s.payload.Set(string(ft), source)
		return f
	}

	if isReadableLocalFile(source) {
		f.upload = uploadSource{
			kind:     uploadPath,
			name:     string(ft),
			filePath: source,
			filename: fname,
		}
		return f
	}
	if fname != "" {
		f.upload = uploadSource{
			kind:     uploadBytes,
			name:     string(ft),
			rawBytes: []byte(source),
			filename: fname,
		}
		return f
	}

	f.s = f.s.recordErr(&ValidationError{
		Sentinel: ErrInvalidFileIdentifier,
		Message:  fmt.Sprintf("Invalid file identifier: %s", source),
	})
	return f
}

// FileBytes explicitly attaches in-memory bytes for multipart upload without
// touching the filesystem.
func (f File) FileBytes(data []byte, fileType FileType, filename string) File {
	ft, err := ParseFileType(string(fileType))
	if err != nil {
		f.s = f.s.recordErr(err)
		return f
	}
	f.fileType = ft
	f.upload = uploadSource{
		kind:     uploadBytes,
		name:     string(ft),
		rawBytes: slices.Clone(data),
		filename: filename,
	}
	return f
}

// FilePath explicitly attaches a local file on disk for multipart upload.
// The file is opened once, verified to be a regular file, and bounded to
// [MaxUploadBytes] when [File.ToMultipart] or [Client.Send] runs.
func (f File) FilePath(path string, fileType FileType, filename ...string) File {
	ft, err := ParseFileType(string(fileType))
	if err != nil {
		f.s = f.s.recordErr(err)
		return f
	}
	f.fileType = ft
	f.upload = uploadSource{
		kind:     uploadPath,
		name:     string(ft),
		filePath: path,
		filename: firstString(filename),
	}
	return f
}

// FileID attaches an existing Telegram file by its file_id, skipping local-file
// and URL heuristics. Defaults to [FileTypeDocument] when fileType is omitted.
//
// PHP equivalent: TelegramFile::fileId($fileId, $type).
func (f File) FileID(fileID string, fileType ...FileType) File {
	ft := FileTypeDocument
	if len(fileType) > 0 {
		ft = fileType[0]
	}
	return f.FileIDByType(fileID, string(ft))
}

// FileIDByType attaches an existing Telegram file by file_id using a string file type.
func (f File) FileIDByType(fileID, rawType string) File {
	if !isValidFileID(fileID) {
		f.s = f.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidFileIdentifier,
			Message:  fmt.Sprintf("Invalid file identifier: %s", fileID),
		})
		return f
	}
	ft, err := ParseFileType(rawType)
	if err != nil {
		f.s = f.s.recordErr(err)
		return f
	}
	f.fileType = ft
	f.upload = uploadSource{}
	f.s.payload = f.s.payload.Set(string(ft), fileID)
	return f
}

// URL attaches a remote file by URL, skipping local-file and file_id
// heuristics. Defaults to [FileTypeDocument] when fileType is omitted.
//
// PHP equivalent: TelegramFile::url($url, $type).
func (f File) URL(rawURL string, fileType ...FileType) File {
	ft := FileTypeDocument
	if len(fileType) > 0 {
		ft = fileType[0]
	}
	return f.URLByType(rawURL, string(ft))
}

// URLByType attaches a remote file by URL using a string file type.
func (f File) URLByType(rawURL, rawType string) File {
	if !isValidFileURL(rawURL) {
		f.s = f.s.recordErr(&ValidationError{
			Sentinel: ErrInvalidFileIdentifier,
			Message:  fmt.Sprintf("Invalid file identifier: %s", rawURL),
		})
		return f
	}
	ft, err := ParseFileType(rawType)
	if err != nil {
		f.s = f.s.recordErr(err)
		return f
	}
	f.fileType = ft
	f.upload = uploadSource{}
	f.s.payload = f.s.payload.Set(string(ft), rawURL)
	return f
}

// Photo attaches a photo. PHP equivalent: TelegramFile::photo().
func (f File) Photo(source string) File { return f.File(source, FileTypePhoto) }

// Audio attaches an audio file. PHP equivalent: TelegramFile::audio().
func (f File) Audio(source string) File { return f.File(source, FileTypeAudio) }

// Document attaches a document with an optional custom filename.
// PHP equivalent: TelegramFile::document().
func (f File) Document(source string, filename ...string) File {
	return f.File(source, FileTypeDocument, filename...)
}

// Video attaches a video file. PHP equivalent: TelegramFile::video().
func (f File) Video(source string) File { return f.File(source, FileTypeVideo) }

// Animation attaches an animation file. PHP equivalent: TelegramFile::animation().
func (f File) Animation(source string) File { return f.File(source, FileTypeAnimation) }

// Voice attaches a voice message file. PHP equivalent: TelegramFile::voice().
func (f File) Voice(source string) File { return f.File(source, FileTypeVoice) }

// VideoNote attaches a video note file. Captions are stripped automatically.
// PHP equivalent: TelegramFile::videoNote().
func (f File) VideoNote(source string) File { return f.File(source, FileTypeVideoNote) }

// Sticker attaches a sticker. Captions are stripped automatically.
// PHP equivalent: TelegramFile::sticker().
func (f File) Sticker(source string) File { return f.File(source, FileTypeSticker) }

// LivePhoto attaches a live photo. PHP equivalent: TelegramFile::livePhoto().
func (f File) LivePhoto(source string) File { return f.File(source, FileTypeLivePhoto) }

// CaptionEntities sets caption_entities JSON.
// PHP equivalent: TelegramFile::captionEntities().
func (f File) CaptionEntities(entities []map[string]any) File {
	f.s = f.s.jsonPayload("caption_entities", entities)
	return f
}

// ShowCaptionAboveMedia sets show_caption_above_media.
// PHP equivalent: TelegramFile::showCaptionAboveMedia().
func (f File) ShowCaptionAboveMedia(show ...bool) File {
	val := true
	if len(show) > 0 {
		val = show[0]
	}
	f.s.payload = f.s.payload.Set("show_caption_above_media", val)
	return f
}

// ToPayload returns the form payload with caption stripped when [File.Type] is
// [FileTypeVideoNote] or [FileTypeSticker].
// PHP equivalent: TelegramFile::toArray() when hasFile() is false.
func (f File) ToPayload() Payload {
	p := f.s.payload
	if !f.Type().SupportsCaption() {
		p = p.Delete("caption")
	}
	return p
}

// ToMap returns the form payload as a map.
func (f File) ToMap() map[string]any {
	return f.ToPayload().ToMap()
}

// ToMultipart returns the multipart parts (payload fields followed by the
// attached file part), stripping caption for VideoNote and Sticker.
// PHP equivalent: TelegramFile::toMultipart().
func (f File) ToMultipart() ([]MultipartPart, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	p := f.ToPayload()
	parts := payloadToMultipartParts(p)
	if f.upload.hasUpload() {
		filePart, err := f.upload.toMultipartPart()
		if err != nil {
			return nil, err
		}
		parts = append(parts, filePart)
	}
	return parts, nil
}

// Shared fluent methods returning File.

// To sets a numeric chat ID.
func (f File) To(chatID int64) File { f.s = f.s.toInt(chatID); return f }

// ToUsername sets a string chat ID.
func (f File) ToUsername(chatID string) File { f.s = f.s.toString(chatID); return f }

// ToChatID sets a [ChatID].
func (f File) ToChatID(chatID ChatID) File { f.s = f.s.toChatID(chatID); return f }

// ToNotGiven reports whether chat_id is unset or nil.
func (f File) ToNotGiven() bool { return f.s.toNotGiven() }

// ParseMode sets parse_mode.
func (f File) ParseMode(mode ParseMode) File { f.s = f.s.parseMode(mode); return f }

// ParseModeString sets parse_mode from a raw string.
func (f File) ParseModeString(mode string) File { f.s = f.s.parseModeString(mode); return f }

// Normal unsets parse_mode.
func (f File) Normal() File { f.s = f.s.normal(); return f }

// KeyboardMarkup sets reply_markup from a map.
func (f File) KeyboardMarkup(markup map[string]any) File {
	f.s = f.s.keyboardMarkupMap(markup)
	return f
}

// KeyboardMarkupPayload sets reply_markup preserving key order.
func (f File) KeyboardMarkupPayload(markup Payload) File {
	f.s = f.s.keyboardMarkup(markup)
	return f
}

// ForceReply toggles force_reply on button markups.
func (f File) ForceReply(force ...bool) File { f.s = f.s.forceReplyOpt(force...); return f }

// Keyboard appends a reply keyboard button.
func (f File) Keyboard(text string, opts ...KeyboardOption) File {
	f.s = f.s.keyboard(text, opts...)
	return f
}

// Button appends an inline URL button.
func (f File) Button(text, rawURL string, opts ...ButtonOption) File {
	f.s = f.s.button(text, rawURL, opts...)
	return f
}

// ButtonWithCallback appends an inline callback button.
func (f File) ButtonWithCallback(text, callbackData string, opts ...ButtonOption) File {
	f.s = f.s.buttonWithCallback(text, callbackData, opts...)
	return f
}

// ButtonWithWebApp appends an inline Web App button.
func (f File) ButtonWithWebApp(text, rawURL string, opts ...ButtonOption) File {
	f.s = f.s.buttonWithWebApp(text, rawURL, opts...)
	return f
}

// DisabledButton appends a disabled inline button.
func (f File) DisabledButton(text string, opts ...ButtonOption) File {
	f.s = f.s.disabledButton(text, opts...)
	return f
}

// DisableNotification sends silently.
func (f File) DisableNotification(disable ...bool) File {
	f.s = f.s.disableNotification(disable...)
	return f
}

// BusinessConnectionID sets business_connection_id.
func (f File) BusinessConnectionID(id string) File { f.s = f.s.businessConnectionID(id); return f }

// MessageThreadID sets message_thread_id.
func (f File) MessageThreadID(id int64) File { f.s = f.s.messageThreadID(id); return f }

// DirectMessagesTopicID sets direct_messages_topic_id.
func (f File) DirectMessagesTopicID(id int64) File {
	f.s = f.s.directMessagesTopicID(id)
	return f
}

// ProtectContent sets protect_content.
func (f File) ProtectContent(protect ...bool) File { f.s = f.s.protectContent(protect...); return f }

// AllowPaidBroadcast sets allow_paid_broadcast.
func (f File) AllowPaidBroadcast(allow ...bool) File {
	f.s = f.s.allowPaidBroadcast(allow...)
	return f
}

// MessageEffectID sets message_effect_id.
func (f File) MessageEffectID(id string) File { f.s = f.s.messageEffectID(id); return f }

// EphemeralMessageParameters merges params into ephemeral_message_parameters.
func (f File) EphemeralMessageParameters(params map[string]any) File {
	f.s = f.s.ephemeralMessageParametersMap(params)
	return f
}

// ReceiverUserID sets receiver_user_id in ephemeral_message_parameters.
func (f File) ReceiverUserID(userID int64) File { f.s = f.s.receiverUserID(userID); return f }

// CallbackQueryID sets callback_query_id in ephemeral_message_parameters.
func (f File) CallbackQueryID(id string) File { f.s = f.s.callbackQueryID(id); return f }

// ReplaceCallbackQueryMessage sets replace_callback_query_message in ephemeral_message_parameters.
func (f File) ReplaceCallbackQueryMessage(replace ...bool) File {
	f.s = f.s.replaceCallbackQueryMessage(replace...)
	return f
}

// ReplyParameters sets reply_parameters.
func (f File) ReplyParameters(params map[string]any) File {
	f.s = f.s.replyParameters(params)
	return f
}

// SuggestedPostParameters sets suggested_post_parameters.
func (f File) SuggestedPostParameters(params map[string]any) File {
	f.s = f.s.suggestedPostParameters(params)
	return f
}

// Token sets a per-message bot token override.
func (f File) Token(token string) File { f.s = f.s.withToken(token); return f }

// BotToken sets a validated per-message [BotToken] override.
func (f File) BotToken(token BotToken) File { f.s = f.s.withBotToken(token); return f }

// HasToken reports whether a per-message token override is set.
func (f File) HasToken() bool { return f.s.hasToken() }

// Bot selects a named bot for queued multi-bot delivery.
func (f File) Bot(name string) File { f.s = f.s.withBot(name); return f }

// BotName returns the named bot selector.
func (f File) BotName() string { return f.s.botName }

// Options merges additional Bot API parameters into the payload.
func (f File) Options(opts map[string]any) File { f.s = f.s.options(opts); return f }

// OptionsPayload merges an ordered [Payload] into the file payload.
func (f File) OptionsPayload(opts Payload) File { f.s = f.s.optionsPayload(opts); return f }

// SendWhen gates delivery on cond.
func (f File) SendWhen(cond bool) File { f.s = f.s.sendWhen(cond); return f }

// SendWhenFunc gates delivery on fn().
func (f File) SendWhenFunc(fn func() bool) File { f.s = f.s.sendWhenFunc(fn); return f }

// CanSend reports whether the sendWhen condition allows delivery.
func (f File) CanSend() bool { return f.s.canSend() }

// When applies fn when condition is true.
func (f File) When(condition bool, fn func(File) File) File {
	if condition && fn != nil {
		return fn(f)
	}
	return f
}

// Unless applies fn when condition is false.
func (f File) Unless(condition bool, fn func(File) File) File {
	if !condition && fn != nil {
		return fn(f)
	}
	return f
}

// Err returns the first validation error recorded while building f, if any.
func (f File) Err() error { return f.s.validate() }

// Validate checks f for build-time validation errors.
func (f File) Validate() error { return f.s.validate() }

// GetPayloadValue returns the value for key in f's payload.
func (f File) GetPayloadValue(key string) (any, bool) { return f.s.getPayloadValue(key) }

// Envelope wraps f in an [Envelope] for delivery.
func (f File) Envelope() Envelope {
	cp := f
	cp.upload = f.upload.clone()
	return Envelope{kind: KindFile, file: &cp}
}

// String returns a redacted summary without exposing any bot token.
func (f File) String() string { return f.s.safeSummary("File") }

// GoString returns a redacted summary for %#v formatting.
func (f File) GoString() string { return f.String() }

// Format writes the redacted summary for every fmt verb.
func (f File) Format(st fmt.State, _ rune) { formatSafe(st, f.String()) }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (f File) LogValue() slog.Value { return logValueSafe(f.String()) }
