# Getting started

Add `laravel-go-telegram` to your Go or Laravel for Go project, register the package, and send your first Telegram message in a few minutes.

## Prerequisites

- Go 1.27 or newer
- For Laravel integration: `go.laravel.com` v0.5.0
- A Telegram bot token from `@BotFather` (use synthetic tokens in local tests)

## Installation

Install the module:

```shellscript
go get github.com/bowerbird-si/laravel-go-telegram
```

## Standalone Go quick start

The root `telegram` package uses only the Go standard library. Build a message and inspect or send its payload:

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/bowerbird-si/laravel-go-telegram"
)

func main() {
	message := telegram.NewMessage().
		To(12345).
		ParseMode(telegram.ParseModeMarkdown).
		Line("Hello there!").
		Line("Your invoice has been *PAID*.").
		Line("Thank you!").
		Button("View Invoice", "https://example.com/invoices/42").
		ButtonWithCallback(
			"Download PDF",
			"download_invoice_42",
			telegram.WithButtonColumns(2),
			telegram.WithButtonStyle("primary"),
		)

	raw, err := json.Marshal(message.ToPayload())
	if err != nil {
		panic(err)
	}
	fmt.Println(string(raw))

	if token := os.Getenv("TELEGRAM_BOT_TOKEN"); token != "" {
		client, err := telegram.NewClient(token)
		if err != nil {
			panic(err)
		}
		if _, err := client.Send(context.Background(), message.Envelope()); err != nil {
			panic(err)
		}
	}
}
```

## Laravel for Go setup

1. Set `TELEGRAM_BOT_TOKEN` in your environment.
2. Register `laraveltelegram.New()` in `bootstrap/app.go`:

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laraveltelegram.New(),
	},
	Listeners: []laravel.Listener{
		laravel.Listen(func(ctx context.Context, e laraveltelegram.NotificationFailed) error {
			slog.ErrorContext(ctx, "Telegram notification failed", "chat_id", e.To.String(), "method", e.Method)
			return nil
		}),
	},
}
```

3. Implement `laraveltelegram.Notifiable` on your user model:

```go
type User struct {
	ID     int64
	ChatID int64
}

func (u *User) TelegramChatID() laraveltelegram.ChatRoute {
	if u.ChatID == 0 {
		return laraveltelegram.ChatRoute{}
	}
	return laraveltelegram.ChatID(u.ChatID)
}
```

4. Return a `telegram.Envelope` from your notification's `Messages` method:

```go
type InvoicePaid struct {
	InvoiceID int64
}

func (n InvoicePaid) Messages(_ context.Context, _ *User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				Line("Hello there!").
				Line(fmt.Sprintf("Your invoice #%d has been *PAID*.", n.InvoiceID)).
				Button("View Invoice", fmt.Sprintf("https://example.com/invoices/%d", n.InvoiceID)).
				Envelope(),
		},
	}, nil
}
```

5. Send or queue the notification:

```go
err := notification.Send(r, InvoicePaid{InvoiceID: 42}, user)
err = notification.Queue(r, InvoicePaid{InvoiceID: 42}, user)
```

## Next

- [Messages and builders](messages.md) for files, polls, media groups, rich messages, streaming drafts, and keyboards.
- [Configuration](configuration.md) for environment variables, named bots, custom endpoints, and timeouts.
- [Testing](testing.md) to write tests with no bot token or network calls.
