package telegram

import (
	"fmt"
	"strings"
)

// ParseMode selects how Telegram parses formatting entities in message text or
// captions.
//
// PHP equivalent: NotificationChannels\Telegram\Enums\ParseMode.
type ParseMode string

const (
	// ParseModeMarkdown selects Telegram's legacy Markdown parser.
	ParseModeMarkdown ParseMode = "Markdown"
	// ParseModeHTML selects Telegram's HTML parser.
	ParseModeHTML ParseMode = "HTML"
	// ParseModeMarkdownV2 selects Telegram's MarkdownV2 parser.
	ParseModeMarkdownV2 ParseMode = "MarkdownV2"
)

// AllParseModes returns every defined [ParseMode] in PHP declaration order.
func AllParseModes() []ParseMode {
	return []ParseMode{
		ParseModeMarkdown,
		ParseModeHTML,
		ParseModeMarkdownV2,
	}
}

// String returns the Bot API wire value of m.
func (m ParseMode) String() string {
	return string(m)
}

// FileType identifies the media/file kind sent by [File] and [MediaGroup].
//
// PHP equivalent: NotificationChannels\Telegram\Enums\FileType.
type FileType string

const (
	// FileTypeDocument sends a generic file via sendDocument.
	FileTypeDocument FileType = "document"
	// FileTypePhoto sends a photo via sendPhoto.
	FileTypePhoto FileType = "photo"
	// FileTypeAudio sends an audio file via sendAudio.
	FileTypeAudio FileType = "audio"
	// FileTypeVideo sends a video via sendVideo.
	FileTypeVideo FileType = "video"
	// FileTypeAnimation sends an animation (GIF/H.264) via sendAnimation.
	FileTypeAnimation FileType = "animation"
	// FileTypeVoice sends a voice message via sendVoice.
	FileTypeVoice FileType = "voice"
	// FileTypeVideoNote sends a rounded square video note via sendVideoNote.
	FileTypeVideoNote FileType = "video_note"
	// FileTypeSticker sends a sticker via sendSticker.
	FileTypeSticker FileType = "sticker"
	// FileTypeLivePhoto sends a live photo via sendLivePhoto.
	FileTypeLivePhoto FileType = "live_photo"
)

type fileTypeEntry struct {
	name   string
	value  FileType
	method string
}

var allFileTypes = []fileTypeEntry{
	{name: "Document", value: FileTypeDocument, method: "sendDocument"},
	{name: "Photo", value: FileTypePhoto, method: "sendPhoto"},
	{name: "Audio", value: FileTypeAudio, method: "sendAudio"},
	{name: "Video", value: FileTypeVideo, method: "sendVideo"},
	{name: "Animation", value: FileTypeAnimation, method: "sendAnimation"},
	{name: "Voice", value: FileTypeVoice, method: "sendVoice"},
	{name: "VideoNote", value: FileTypeVideoNote, method: "sendVideoNote"},
	{name: "Sticker", value: FileTypeSticker, method: "sendSticker"},
	{name: "LivePhoto", value: FileTypeLivePhoto, method: "sendLivePhoto"},
}

// AllFileTypes returns all 9 supported [FileType] values in PHP declaration order.
func AllFileTypes() []FileType {
	out := make([]FileType, len(allFileTypes))
	for i, e := range allFileTypes {
		out[i] = e.value
	}
	return out
}

// FileTypeMap returns the map of PHP enum case names to Bot API string values.
//
// PHP equivalent: FileType::toArray().
func FileTypeMap() map[string]string {
	out := make(map[string]string, len(allFileTypes))
	for _, e := range allFileTypes {
		out[e.name] = string(e.value)
	}
	return out
}

// ParseFileType validates raw as one of the 9 supported [FileType] wire values.
//
// PHP equivalent: FileType::tryFrom($type) ?? throw CouldNotSendNotification::invalidFileType($type).
func ParseFileType(raw string) (FileType, error) {
	for _, e := range allFileTypes {
		if string(e.value) == raw {
			return e.value, nil
		}
	}
	supported := make([]string, len(allFileTypes))
	for i, e := range allFileTypes {
		supported[i] = string(e.value)
	}
	return "", &ValidationError{
		Sentinel: ErrInvalidFileType,
		Message:  fmt.Sprintf("Invalid file type: %s. Supported types: %s.", raw, strings.Join(supported, ", ")),
	}
}

// Valid reports whether t is one of the 9 defined [FileType] values.
func (t FileType) Valid() bool {
	for _, e := range allFileTypes {
		if e.value == t {
			return true
		}
	}
	return false
}

// String returns the Bot API parameter name for t (for example "video_note").
func (t FileType) String() string {
	return string(t)
}

// MethodName returns the Bot API send method name for t (for example
// "sendVideoNote"), or "" if t is not a valid [FileType].
func (t FileType) MethodName() string {
	for _, e := range allFileTypes {
		if e.value == t {
			return e.method
		}
	}
	return ""
}

// SupportsCaption reports whether Telegram accepts a caption for t.
// VideoNote and Sticker do not support captions.
func (t FileType) SupportsCaption() bool {
	return t != FileTypeVideoNote && t != FileTypeSticker
}

// StudlyFileMethod builds "send" + StudlyCase(fileType) (matching PHP's
// `'send'.Str::studly($type)`) and validates the resulting Bot API method name.
func StudlyFileMethod(fileType string) (string, error) {
	var b strings.Builder
	b.WriteString("send")
	upperNext := true
	for i := range len(fileType) {
		c := fileType[i]
		if c == '_' || c == '-' || c == ' ' {
			upperNext = true
			continue
		}
		if upperNext && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		upperNext = false
		b.WriteByte(c)
	}
	method := b.String()
	if method == "send" {
		return "", &ValidationError{
			Sentinel: ErrInvalidMethod,
			Message:  "Invalid Bot API method name derived from empty file type",
		}
	}
	if err := ValidateMethodName(method); err != nil {
		return "", err
	}
	return method, nil
}
