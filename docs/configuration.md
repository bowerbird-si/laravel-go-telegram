# Configuration

Configure `laraveltelegram` through `TELEGRAM_*` environment variables, code callbacks passed to `laraveltelegram.New(...)`, or both.

## Environment variables

| Variable | What | Default |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Default Telegram Bot API token. | none |
| `TELEGRAM_TOKEN` | Fallback default token used when `TELEGRAM_BOT_TOKEN` is unset or blank. | none |
| `TELEGRAM_BOTS` | Optional named bots for queued multi-bot delivery, as comma-separated `name=token` entries. | none |
| `TELEGRAM_BASE_URI` | Bot API base URL (`https://`, or `http://` on numeric loopback `127.0.0.0/8` or `[::1]`). | `https://api.telegram.org` |
| `TELEGRAM_TIMEOUT` | Per-request HTTP timeout (Go duration such as `30s`, or positive integer seconds `30`). | `30s` |
| `TELEGRAM_CONNECT_TIMEOUT` | TCP/TLS dial timeout (Go duration or positive integer seconds). | `10s` |

All secret variables (`TELEGRAM_BOT_TOKEN`, `TELEGRAM_TOKEN`, `TELEGRAM_BOTS`) are read with raw environment lookup so validation errors never repeat token values.

## Configuring in code

Pass one or more callbacks to `laraveltelegram.New(...)`. Callbacks run after reading `TELEGRAM_*` environment variables:

```go
pkg := laraveltelegram.New(func(cfg *laraveltelegram.Config) {
	cfg.Timeout = 15 * time.Second
	cfg.ConnectTimeout = 5 * time.Second
	cfg.SetBot("alerts", alertsToken)
})
```

`Config` implements `fmt.Stringer`, `fmt.GoStringer`, `fmt.Formatter`, `slog.LogValuer`, `encoding.TextMarshaler`, and `json.Marshaler` with all tokens and custom endpoint paths redacted.

## Named bots for queued notifications

Raw per-message `.Token(...)` overrides are stripped during JSON serialization so bot tokens never enter queue storage or test dumps. When a queued notification must send from a secondary bot, configure a named bot via `TELEGRAM_BOTS` or `cfg.SetBot("alerts", token)` and select it on the builder:

```go
msg := telegram.NewMessage("Deploy finished").
	Bot("alerts").
	Envelope()
```

Only the bot name `"alerts"` is serialized into the queue payload; the worker resolves the configured token from `laraveltelegram.Service` at delivery time.

## Startup checks by environment

- **Every environment:** invalid `TELEGRAM_BOT_TOKEN`, `TELEGRAM_TOKEN`, `TELEGRAM_BOTS`, `TELEGRAM_BASE_URI`, `TELEGRAM_TIMEOUT`, or `TELEGRAM_CONNECT_TIMEOUT` values stop application boot immediately.
- **`APP_ENV=production`:** missing default credentials and any configured testing fake (`*telegramtest.Fake`) stop application boot.
- **Outside production (`local`, `testing`, etc.):** booting without `TELEGRAM_BOT_TOKEN` succeeds and records `telegram.ErrMissingToken` on `Service.ConfigError()`. Direct sends fail with `telegram.ErrMissingToken` until a token is configured or `laraveltelegram.Fake(client)` is installed.
