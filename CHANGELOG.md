# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.4.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Migration from 0.3

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.3.0
    go.laravel.com v0.5.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-telegram@v0.4.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.4.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.3.0] - 2026-12-22

Requires `go.laravel.com` v0.5.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.5.0 (was v0.4.0).
- Updated `notification.Notification` examples and tests for Laravel for Go v0.5.0's `Messages(ctx context.Context, notifiable)` signature.
- Upgraded package kit scaffolding to `kit-v0.3.31`.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.5.0 github.com/bowerbird-si/laravel-go-telegram@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.3.0
    go.laravel.com v0.5.0
)
```

Update your `notification.Notification` implementations to accept `context.Context` as the first parameter:

```go
// Before (go.laravel.com v0.4.0)
func (n MyNotification) Messages(notifiable any) (notification.Messages, error)

// After (go.laravel.com v0.5.0)
func (n MyNotification) Messages(ctx context.Context, notifiable any) (notification.Messages, error)
```

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-telegram@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-telegram v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-12

### Changed

- Exercise mixed percent-encoded token redaction and malformed builder JSON in fuzz tests.
- Document the Laravel for Go v0.3.0 recorder’s handling of in-memory envelopes.

## [0.1.0] - 2026-12-11

### Added

- Framework-free `telegram` core package (Go standard library only, `GOARCH=386`-compatible): all 10 immutable Telegram message builders (`Message`, `File`, `Location`, `Venue`, `Contact`, `Dice`, `Poll`, `MediaGroup`, `RichMessage`, `RichMessageDraft`), `Updates`, `BotToken`, `Endpoint`, `ChatID`, `Payload`, `Envelope`, UTF-8 chunking, order-preserving form and multipart encoding, HTTP client for all 19 Bot API endpoints, 429 retry handling, and fail-closed token redaction.
- `laraveltelegram` adapter package for Laravel for Go (`go.laravel.com` v0.3.0): `"telegram"` notification channel, `Notifiable`, `ChatRoute`, `TELEGRAM_*` configuration, named bots for queued multi-bot delivery, `NotificationFailed` events, `Service`, and production credential/fake guards.
- `telegramtest` stdlib-only testing fake with scripted Telegram errors and assertion helpers.
- Full PHP parity verified against 93 shared PHP 8.5 fixtures (28 covered, 3 deliberate divergences, 0 planned), five fuzz targets, threat model, and user documentation.
