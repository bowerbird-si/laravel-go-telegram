# Cookbook

End-to-end recipes for common Telegram notification workflows in Go and Laravel for Go. Every recipe below is compiled and tested in `laraveltelegram/cookbook_test.go`.

## 1. Send a notification with inline buttons and handle failures

**Goal:** Send a formatted invoice notification to a user's Telegram chat and log or clean up unreachable chats via `laraveltelegram.NotificationFailed`.

**Setup:** Register `laraveltelegram.New()` and an event listener on `laraveltelegram.NotificationFailed`.

```go
type Customer struct {
	ID     int64
	ChatID int64
}

func (c *Customer) TelegramChatID() laraveltelegram.ChatRoute {
	if c.ChatID == 0 {
		return laraveltelegram.ChatRoute{}
	}
	return laraveltelegram.ChatID(c.ChatID)
}

type OrderPaid struct {
	OrderID int64
}

func (n OrderPaid) Messages(_ context.Context, _ *Customer) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				ParseMode(telegram.ParseModeMarkdownV2).
				EscapedLine(fmt.Sprintf("Order #%d (paid)!", n.OrderID)).
				Button("View Order", fmt.Sprintf("https://example.com/orders/%d", n.OrderID), telegram.WithButtonStyle("primary")).
				ButtonWithCallback("Receipt PDF", fmt.Sprintf("receipt_%d", n.OrderID)).
				Envelope(),
		},
	}, nil
}
```

**How it works and pitfalls:** `EscapedLine` automatically escapes MarkdownV2 punctuation (`#`, `(`, `)`, `!`) so user-controlled strings cannot break Telegram parsing. When Telegram responds with 400 or 403, `laraveltelegram.Channel` dispatches `NotificationFailed` and returns the `*telegram.APIError`.

## 2. On-demand channel alerts with a named bot

**Goal:** Queue an operations alert to a Telegram channel (`@ops_alerts`) using a secondary bot configured via `TELEGRAM_BOTS`.

**Setup:** Set `TELEGRAM_BOTS=alerts=<synthetic-bot-token>` (or `cfg.SetBot("alerts", token)`).

```go
type DeployAlert struct {
	Release string
}

func (a DeployAlert) Messages(_ context.Context, _ notification.Routes) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				Bot("alerts").
				Line("Release deployed: " + a.Release).
				DisableNotification().
				Envelope(),
		},
	}, nil
}

err := notification.Queue(ctx, DeployAlert{Release: "v1.4.0"}, notification.Routes{
	"telegram": laraveltelegram.ChatUsername("@ops_alerts"),
})
```

**How it works and pitfalls:** Use `.Bot("alerts")` instead of `.Token(...)` for queued notifications. Raw `.Token(...)` overrides are stripped into `"token_redacted": true` during JSON marshaling and fail closed with `telegram.ErrRedactedToken` when dequeued.

## 3. Upload a PDF document and a mixed media group

**Goal:** Send an in-memory PDF attachment via `sendDocument` and a multi-item album via `sendMediaGroup`.

```go
doc := telegram.NewFile("Monthly invoice attached").
	To(12345).
	FileBytes(pdfBytes, telegram.FileTypeDocument, "invoice-2026-12.pdf")

album := telegram.NewMediaGroup().
	To(12345).
	Photo("https://example.com/chart.png", telegram.WithCaption("*Summary*")).
	DocumentBytes(csvBytes, "report.csv", telegram.WithCaption("Raw data"))

_, err := laraveltelegram.Send(ctx, doc.Envelope())
_, err = laraveltelegram.Send(ctx, album.Envelope())
```

**How it works and pitfalls:** `FileBytes` and `DocumentBytes` never access the local filesystem, making them safe for generated or uploaded buffers. `MediaGroup.ToPayload` automatically filters top-level options through `AllowedPayload()`.

## 4. Stream an AI answer with `RichMessageDraft` and finalize it

**Goal:** Stream progressive Markdown updates into a private chat draft and convert the finished answer into a permanent rich message.

```go
draft := telegram.NewRichMessageDraft().
	To(12345).
	DraftID(101).
	CanStop().
	KeepOnStop()

var buf strings.Builder
for _, chunk := range chunks {
	buf.WriteString(chunk)
	if _, err := laraveltelegram.Send(ctx, draft.Markdown(buf.String()).Envelope()); err != nil {
		return err
	}
}

_, err := laraveltelegram.FinalizeDraft(ctx, draft.Markdown(buf.String()))
```

**How it works and pitfalls:** `DraftID` must be a non-zero integer (negative integers are accepted). Batch updates roughly every 0.5–1 second to stay within Telegram rate limits. `FinalizeDraft` drops `draft_id`, `can_stop`, and `keep_on_stop` from the `sendRichMessage` request without modifying `draft`.

## 5. Long chunked report with final-chunk buttons

**Goal:** Send a report exceeding Telegram's 4096-character limit with action buttons attached only to the last chunk.

```go
msg := telegram.NewMessage(longReport).
	To(12345).
	Normal().
	Chunk(4096).
	Button("Open Dashboard", "https://example.com/reports")

res, err := laraveltelegram.Send(ctx, msg.Envelope())
// res.Chunked == true, len(res.Responses) == number of chunks sent
```

**How it works and pitfalls:** Use `.Normal()` for arbitrary machine-generated text that will be chunked, because a split can otherwise land inside an unclosed `*bold*` Markdown entity.

## 6. Fetch recent chat IDs with `Updates`

**Goal:** Poll `getUpdates` using `telegram.Updates` to inspect recent incoming messages or discover chat IDs during setup.

```go
reply, err := laraveltelegram.FetchUpdates(
	ctx,
	telegram.NewUpdates().Limit(10).Latest().Options(map[string]any{"timeout": 5}),
)
```

**How it works and pitfalls:** `Latest()` sets `offset: -1`, returning only the newest pending update. Calling `getUpdates` requires that no webhook is currently active on the bot.
