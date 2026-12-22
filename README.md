# laravel-go-telegram

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-telegram/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-telegram/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-telegram) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-telegram/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2093%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`laravel-notification-channels/telegram`](https://github.com/laravel-notification-channels/telegram) 8.0.0: Telegram Bot API notification channel for Go and Laravel for Go, with 10 fluent message builders, inline and reply keyboards, Markdown escaping, UTF-8 chunking, multipart uploads, 429 retries, and `getUpdates`.

The module has three packages. The root `telegram` package imports only the Go standard library: it builds payloads, encodes form and multipart requests, chunks long messages, retries 429 responses, and redacts bot tokens across all 19 Telegram Bot API endpoints. `laraveltelegram` adds the `"telegram"` Laravel for Go v0.5.0 notification channel, `TELEGRAM_*` configuration, named bots for queued delivery, the `NotificationFailed` event, and `Service`. `telegramtest` provides an in-memory fake for tests.

## Quick start

```shellscript
go get github.com/bowerbird-si/laravel-go-telegram
```

```go
package main

import (
	"encoding/json"
	"fmt"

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
}
```

This matches [`example_test.go`](example_test.go); CI compiles and runs it.

In a Laravel for Go application, install `laraveltelegram.New()`, implement `laraveltelegram.Notifiable` on your user model, return a `telegram.Envelope` from `Messages`, and listen for `laraveltelegram.NotificationFailed`:

```go
type chatUser struct {
	ID     int64
	ChatID int64
}

func (u *chatUser) TelegramChatID() laraveltelegram.ChatRoute {
	if u.ChatID == 0 {
		return laraveltelegram.ChatRoute{}
	}
	return laraveltelegram.ChatID(u.ChatID)
}

type invoicePaid struct {
	InvoiceID int64
}

func (n invoicePaid) Messages(_ context.Context, _ *chatUser) (notification.Messages, error) {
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

// In bootstrap/app.go:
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

This matches [`laraveltelegram/example_test.go`](laraveltelegram/example_test.go). Set `TELEGRAM_BOT_TOKEN` to send real notifications.

## PHP parity

<!-- kit:parity -->
Follows [laravel-notification-channels/telegram](https://github.com/laravel-notification-channels/telegram) 8.0.0 (commit `eea15cb6275a`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 31 | 28 | 3 | 0 | 93 | 2026-12-11 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-telegram/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Every deliberate difference is recorded in [`parity.toml`](parity.toml) and detailed in [Migrating from PHP](docs/migrating-from-php.md):

- **`onError(callable)` (`shared.on_error`):** Queued Laravel for Go notification payloads serialize through `encoding/json/v2` and cannot hold closures. Listen for `laraveltelegram.NotificationFailed` events or handle the `error` returned by `laraveltelegram.Send(ctx, env)` / `client.Send(ctx, env)`.
- **`view($view, $data)` (`message.view`):** Builders do not couple to a template engine. Render the template first (for example with [goblade](https://oss.bowerbird.si/goblade/) or `html/template`) and pass the string to `.Content(...)` or `.HTML(...)`.
- **Static `Telegram` facade (`facade.telegram`):** Resolve the service from context with `laraveltelegram.From(ctx)` or use the package helpers (`laraveltelegram.Send`, `laraveltelegram.FinalizeDraft`, `laraveltelegram.FetchUpdates`).
- **Stricter URL and token safety:** `ParseEndpoint` allows `https://` everywhere and `http://` only on numeric loopback IPs (`127.0.0.0/8` or `::1`). `BotToken` validates characters before URL construction, redacts tokens from `*url.Error`, peer descriptions, logs, and `%+v` output, strips raw per-message `.Token(...)` overrides on JSON serialization (use named bots via `TELEGRAM_BOTS` + `.Bot(name)` for queued delivery), and never mutates shared client state.

## Installation and configuration

Install the module, register `laraveltelegram.New()` in `bootstrap/app.go`, and configure:

| Variable | What | Default |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Default Telegram Bot API token. | none |
| `TELEGRAM_TOKEN` | Fallback default token when `TELEGRAM_BOT_TOKEN` is unset or blank. | none |
| `TELEGRAM_BOTS` | Named bots for queued multi-bot delivery (`name=token,name2=token2`). | none |
| `TELEGRAM_BASE_URI` | Bot API base URL (`https://`, or `http://` on a numeric loopback IP). | `https://api.telegram.org` |
| `TELEGRAM_TIMEOUT` | Per-request timeout (duration such as `30s`, or positive integer seconds `30`). | `30s` |
| `TELEGRAM_CONNECT_TIMEOUT` | Connection timeout (duration or positive integer seconds). | `10s` |

In `APP_ENV=production`, the application refuses to start without a usable default bot token or with a `*telegramtest.Fake` installed. See [Configuration](docs/configuration.md) and [Security](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-telegram` | `go.laravel.com` v0.5.0 | v0.5.0 | v0.5.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
27 tests · 93 PHP fixtures · 7 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-telegram`](https://github.com/bowerbird-si/laravel-rust-telegram): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing tests, parity cases, docs fixes, and features. Contributions written with AI coding agents are welcome too; please say what you checked. Run `scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you are unsure, open an issue first.

## Credits

Based on [`laravel-notification-channels/telegram`](https://github.com/laravel-notification-channels/telegram) 8.0.0 (MIT). Its licence notice is kept in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
