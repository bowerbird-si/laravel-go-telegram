# Messages and builders

All 10 Telegram builders in the root `telegram` package are immutable value types: every fluent method returns a modified copy and leaves the receiver unchanged.

## Shared options

Every sendable builder supports common Telegram parameters:

- **Recipient:** `To(int64)`, `ToUsername(string)`, `ToChatID(ChatID)`, `ToNotGiven()`.
- **Parse mode (text, files, media groups):** `ParseMode(ParseMode)`, `ParseModeString(string)`, `Normal()`.
- **Buttons and keyboards:** `Button`, `ButtonWithCallback`, `ButtonWithWebApp`, `DisabledButton`, `Keyboard`, `KeyboardMarkup`, `ForceReply`.
- **Delivery flags:** `DisableNotification`, `BusinessConnectionID`, `MessageThreadID`, `DirectMessagesTopicID`, `ProtectContent`, `AllowPaidBroadcast`, `MessageEffectID`, `ReplyParameters`, `SuggestedPostParameters`.
- **Ephemeral parameters:** `EphemeralMessageParameters`, `ReceiverUserID`, `CallbackQueryID`, `ReplaceCallbackQueryMessage`.
- **Conditions, overrides, and raw options:** `SendWhen`, `SendWhenFunc`, `CanSend`, `When`, `Token`, `BotToken`, `HasToken`, `Bot`, `Options`.

All builders wrap into `telegram.Envelope` via `.Envelope()` (or `telegram.Wrap(...)`) for `Client.Send` and `laraveltelegram.Channel`.

## Text messages (`Message`)

`telegram.NewMessage` defaults to `ParseModeMarkdown` (`"Markdown"`):

```go
msg := telegram.NewMessage().
	To(12345).
	ParseMode(telegram.ParseModeMarkdownV2).
	EscapedLine("Invoice #42 (v2.0) paid!").
	LineIf(true, "*Thank you*").
	Chunk(4096)
```

- `EscapedLine` escapes according to the current parse mode: `MarkdownV2` escapes `\` and all 18 MarkdownV2 specials (`_*[]()~` + `` ` `` + `>#+-=|{}.!`); legacy `Markdown` escapes `_`, `*`, `` ` ``, `[`; `HTML` and `Normal()` pass text through unchanged.
- `Chunk(limit)` splits long text on UTF-8 rune boundaries (clamped to `DefaultChunkSize = 4096`), preferring the last newline, then the last space, then a hard split. During `Client.Send`, `reply_markup` is sent only on the final chunk and `Client` pauses `ChunkDelay` (1 second) between chunks.

## Files (`File`)

`telegram.NewFile` defaults to `FileTypeDocument` and `ParseModeMarkdown`. All 9 Telegram file types have dedicated helpers (`Photo`, `Audio`, `Document`, `Video`, `Animation`, `Voice`, `VideoNote`, `Sticker`, `LivePhoto`):

```go
file := telegram.NewFile("Quarterly report").
	To(12345).
	FileBytes(pdfBytes, telegram.FileTypeDocument, "q4.pdf").
	ShowCaptionAboveMedia(false)
```

- Prefer `FileID`, `URL`, or `FileBytes` for untrusted inputs; `File(...)` uploads readable local paths from disk.
- Captions are automatically stripped for `FileTypeVideoNote` and `FileTypeSticker`.

## Locations, venues, contacts, dice, and polls

- `NewLocation(lat, lng)` / `NewLocationStrings(lat, lng)`: `HorizontalAccuracy`, `LivePeriod`, `Heading`, `ProximityAlertRadius`.
- `NewVenue(lat, lng, title, address)`: `FoursquareID`, `FoursquareType`, `GooglePlaceID`, `GooglePlaceType`.
- `NewContact(phone)`: `FirstName`, `LastName`, `VCard`.
- `NewDice(emoji...)`: omits `emoji` when empty.
- `NewPoll(question)`: `Choices`, `ChoiceOptions`, `Description*`, `Explanation*`, `Type`, `Quiz`, `AllowsRevoting`, `ShuffleOptions`, `AllowAddingOptions`, `HideResultsUntilCloses`, `MembersOnly`, `CountryCodes`, `IsAnonymous`, `AllowsMultipleAnswers`, `OpenPeriod`, `CloseDate`, `Media`, `ExplanationMedia`.

## Media groups (`MediaGroup`)

`telegram.NewMediaGroup` builds `sendMediaGroup` requests from remote URLs, file IDs, local paths, or in-memory byte uploads (`Photo`, `Video`, `Audio`, `Document`, `LivePhoto` and their `*Bytes` variants):

```go
album := telegram.NewMediaGroup().
	To(12345).
	Photo("https://example.com/1.jpg", telegram.WithCaption("*First*")).
	PhotoBytes(imgBytes, "two.jpg", telegram.WithCaption("Second"))
```

Top-level parameters are filtered through `AllowedPayload()` to the 10 fields Telegram accepts on `sendMediaGroup`. Captioned items inherit the group's current `parse_mode` unless `Normal()` was called.

## Rich messages and streaming drafts

`telegram.NewRichMessage` builds an `InputRichMessage` for `sendRichMessage` using `Markdown`, `HTML`, `RTL`, `SkipEntityDetection`, validated `Media(id, media)` (`^[A-Za-z0-9_-]{1,64}$`), and all 22 block builders (`Paragraph`, `Heading`, `Preformatted`, `Footer`, `Divider`, `Math`, `Anchor`, `Blockquote`, `ExpandableBlockquote`, `Pullquote`, `Details`, `Table`, `ListBlock`, `Buttons`, `Thinking`, `Map`, `PhotoBlock`, `VideoBlock`, `AudioBlock`, `DocumentBlock`, `AnimationBlock`, `VoiceNoteBlock`, plus raw `Block`).

`telegram.NewRichMessageDraft` streams temporary updates via `sendRichMessageDraft`:

- `DraftID(id)` requires a non-zero integer (negative integers are allowed).
- `CanStop` and `KeepOnStop` control the stop button behavior.
- Call `client.Send(ctx, draft.Envelope())` for each streamed update and `client.FinalizeDraft(ctx, draft)` to publish the final permanent message via `sendRichMessage` (dropping `draft_id`, `can_stop`, and `keep_on_stop` without mutating `draft`).

## Updates (`Updates`)

`telegram.NewUpdates().Limit(20).Latest().Options(map[string]any{"timeout": 5})` builds `getUpdates` parameters for `client.FetchUpdates(ctx, updates)` or `laraveltelegram.FetchUpdates(ctx, updates)`.
