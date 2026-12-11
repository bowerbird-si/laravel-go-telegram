# Migrating from PHP

Reference table mapping [`laravel-notification-channels/telegram`](https://github.com/laravel-notification-channels/telegram) 8.0.0 calls and configuration keys to Go, followed by every deliberate difference.

## PHP to Go mapping

| PHP (`laravel-notification-channels/telegram` 8.0.0) | Go (`laravel-go-telegram`) |
| --- | --- |
| `ParseMode::Markdown`, `HTML`, `MarkdownV2` | `telegram.ParseModeMarkdown`, `ParseModeHTML`, `ParseModeMarkdownV2` |
| `FileType::Document` … `LivePhoto`, `FileType::toArray()` | `telegram.FileTypeDocument` … `FileTypeLivePhoto`, `telegram.FileTypeMap()` |
| `TelegramMessage::create($text)` | `telegram.NewMessage($text)` |
| `->content($text, $limit)` | `.Content(text)` / `.ContentWithLimit(text, limit)` |
| `->line($s)`, `->lineIf($c, $s)`, `->escapedLine($s)` | `.Line(s)`, `.LineIf(c, s)`, `.EscapedLine(s)` |
| `TelegramMessage::escapeMarkdown($s)` / `escapeLegacyMarkdown($s)` | `telegram.EscapeMarkdown(s)` / `telegram.EscapeLegacyMarkdown(s)` |
| `->chunk($limit)`, `->shouldChunk()` | `.Chunk(limit)`, `.ShouldChunk()` |
| `->to($intOrString)`, `->toNotGiven()` | `.To(int64)`, `.ToUsername(string)`, `.ToChatID(ChatID)`, `.ToNotGiven()` |
| `->parseMode($m)`, `->normal()` | `.ParseMode(m)`, `.ParseModeString(s)`, `.Normal()` |
| `->keyboard($text, $cols, $contact, $loc)` | `.Keyboard(text, telegram.WithColumns(cols), telegram.WithRequestContact(contact), telegram.WithRequestLocation(loc))` |
| `->button($t, $url, $cols, $style, $emoji)` | `.Button(t, url, telegram.WithButtonColumns(cols), telegram.WithButtonStyle(style), telegram.WithButtonIconCustomEmojiID(emoji))` |
| `->buttonWithCallback(...)`, `->buttonWithWebApp(...)`, `->disabledButton(...)` | `.ButtonWithCallback(...)`, `.ButtonWithWebApp(...)`, `.DisabledButton(...)` |
| `->keyboardMarkup($m)`, `->forceReply($b)` | `.KeyboardMarkup(m)`, `.ForceReply(b)` |
| `->disableNotification()`, `->protectContent()`, `->allowPaidBroadcast()` | `.DisableNotification()`, `.ProtectContent()`, `.AllowPaidBroadcast()` |
| `->businessConnectionId()`, `->messageThreadId()`, `->directMessagesTopicId()`, `->messageEffectId()` | `.BusinessConnectionID()`, `.MessageThreadID()`, `.DirectMessagesTopicID()`, `.MessageEffectID()` |
| `->ephemeralMessageParameters()`, `->receiverUserId()`, `->callbackQueryId()`, `->replaceCallbackQueryMessage()` | `.EphemeralMessageParameters()`, `.ReceiverUserID()`, `.CallbackQueryID()`, `.ReplaceCallbackQueryMessage()` |
| `->replyParameters()`, `->suggestedPostParameters()`, `->options()` | `.ReplyParameters()`, `.SuggestedPostParameters()`, `.Options()` |
| `->token($tok)`, `->hasToken()`, `->sendWhen($c)`, `->canSend()`, `->when($c, $fn)` | `.Token(tok)`, `.HasToken()`, `.SendWhen(c)` / `.SendWhenFunc(fn)`, `.CanSend()`, `.When(c, fn)` |
| `TelegramFile::create($cap)` + `file()`, `fileId()`, `url()`, 9 type helpers | `telegram.NewFile(cap)` + `.File()`, `.FileBytes()`, `.FilePath()`, `.FileID()`, `.URL()`, 9 type helpers |
| `TelegramLocation::create($lat, $lng)` | `telegram.NewLocation(lat, lng)` / `telegram.NewLocationStrings(lat, lng)` |
| `TelegramVenue::create($lat, $lng, $title, $addr)` | `telegram.NewVenue(lat, lng, title, addr)` / `telegram.NewVenueStrings(...)` |
| `TelegramContact::create($phone)` | `telegram.NewContact(phone)` |
| `TelegramDice::create($emoji)` | `telegram.NewDice(emoji)` |
| `TelegramPoll::create($q)` + `choices()`, `quiz()`, voting flags | `telegram.NewPoll(q)` + `.Choices()` / `.ChoiceOptions()`, `.Quiz()`, voting flags |
| `TelegramMediaGroup::create()` | `telegram.NewMediaGroup()` |
| `TelegramRichMessage::create($md)` + 22 blocks | `telegram.NewRichMessage(md)` + all 22 block builders + `.Block()` |
| `TelegramRichMessageDraft::create($md)` + `draftId()`, `finalize()` | `telegram.NewRichMessageDraft(md)` + `.DraftID()`, `client.FinalizeDraft(ctx, draft)` |
| `TelegramUpdates::create()->limit()->latest()->get()` | `client.FetchUpdates(ctx, telegram.NewUpdates().Limit(n).Latest())` |
| `routeNotificationFor('telegram')` | `TelegramChatID() laraveltelegram.ChatRoute` on `laraveltelegram.Notifiable` |
| `return 'Hello'` from `toTelegram()` | `laraveltelegram.Text("Hello")` (or `telegram.TextEnvelope("Hello")`) |
| `config('services.telegram.token')` / `services.telegram-bot-api.token` | `TELEGRAM_BOT_TOKEN` (fallback `TELEGRAM_TOKEN`), `TELEGRAM_BOTS` |
| `config('services.telegram.base_uri')` | `TELEGRAM_BASE_URI` |
| `config('services.telegram.http.timeout')` / `connect_timeout` | `TELEGRAM_TIMEOUT` / `TELEGRAM_CONNECT_TIMEOUT` |

## Deliberate differences from PHP

Three abilities in [`parity.toml`](../parity.toml) diverge deliberately, matching the Rust port:

1. **`onError(callable)` (`shared.on_error`):** Queued Laravel for Go notifications serialize through `encoding/json/v2` and cannot hold closures. Register a listener for `laraveltelegram.NotificationFailed` in `laravel.Options.Listeners` or inspect the `error` returned by `laraveltelegram.Send(ctx, env)` / `client.Send(ctx, env)`.
2. **`view($view, $data)` (`message.view`):** Builders do not couple to a template engine. Render your template first (for example with [goblade](https://oss.bowerbird.si/goblade/) or Go's `html/template`) and pass the rendered string to `.Content(...)` or `.HTML(...)`.
3. **Static `Telegram` facade (`facade.telegram`):** Laravel for Go resolves services from context instead of static facades. Use `laraveltelegram.From(ctx)` or the package helpers `laraveltelegram.Send(ctx, env)`, `laraveltelegram.FinalizeDraft(ctx, draft)`, and `laraveltelegram.FetchUpdates(ctx, updates)`.

## Additional Go differences and migration traps

- **Immutable builders:** Every fluent call returns a new value. Always assign or chain the result (`msg = msg.Line("next")`).
- **Wrap messages in `Envelope`:** `go.laravel.com/notification` routes by Go type, so `notification.Messages.Channels` expects a `telegram.Envelope` (call `.Envelope()` on any builder, or `laraveltelegram.Text("...")` for plain strings).
- **Queued multi-bot delivery:** PHP allowed setting `->token($otherToken)` on any message. In Go, raw `.Token(...)` overrides are redacted on JSON serialization (`"token_redacted": true`) and fail closed when dequeued; configure named bots with `TELEGRAM_BOTS` and select them with `.Bot("name")`.
- **Recipient routing when `TelegramChatID()` returns zero:** Returning the zero `laraveltelegram.ChatRoute{}` tells `go.laravel.com/notification` to skip the `"telegram"` channel for that recipient before `Channel` runs. Return `laraveltelegram.ChatFromMessage()` (or omit implementing `Notifiable`) when notifications supply `.To(...)` directly on the builder.
- **Multipart boolean fields and response objects:** In `multipart/form-data`, Go encodes boolean fields as `"1"` / `"0"` (matching form encoding), whereas PHP/Guzzle encodes `false` as an empty string. `telegram.DecodeResponse` also requires a top-level JSON object rather than accepting arbitrary JSON arrays.
- **Stricter endpoint and token checks:** `ParseEndpoint` allows `https://` everywhere and `http://` only on numeric loopback IPs (`127.0.0.0/8` or `::1`), refusing `http://localhost`, userinfo, queries, fragments, and `/bot` base path segments.
