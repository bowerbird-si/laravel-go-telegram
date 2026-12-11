# Troubleshooting

Common errors, sentinel matches with `errors.Is`, HTTP 429 retry behavior, startup checks, and 32-bit build guidance.

## Sentinel errors

Match errors with `errors.Is` and typed errors with `errors.As`:

| Sentinel / Type | Cause | Fix |
| --- | --- | --- |
| `telegram.ErrMissingToken` | No default token configured and no per-message `.Token(...)` supplied. | Set `TELEGRAM_BOT_TOKEN` (or `TELEGRAM_TOKEN`), or call `laraveltelegram.Fake(app)` in tests. |
| `telegram.ErrInvalidToken` | Token is empty, > 256 bytes, contains `..`, or has disallowed characters (`/`, `?`, `#`, whitespace, `%`). | Verify the token from `@BotFather` has no trailing spaces or extra URL path. |
| `telegram.ErrRedactedToken` | A message using raw `.Token(...)` was serialized (for example through `notification.Queue`) and later sent. | Configure a named bot in `TELEGRAM_BOTS` or `Config.Bots` and select it with `.Bot("name")`. |
| `telegram.ErrInvalidEndpoint` / `*telegram.EndpointError` | `TELEGRAM_BASE_URI` uses non-loopback `http://` (including `http://localhost`), userinfo, query/fragment, or `/bot` path segments. | Use `https://...`, or `http://127.0.0.1:<port>` / `http://[::1]:<port>` for local test servers. |
| `telegram.ErrInvalidFileType` / `ErrInvalidFileIdentifier` | Unknown file type string, or invalid `FileID`/`URL` or unreadable path passed to `File.File(...)`. | Use a valid `FileType` constant and explicit `FileID`, `URL`, `FileBytes`, or `FilePath`. |
| `telegram.ErrFileAccess` / `ErrUploadTooLarge` | Local upload path is missing, unreadable, not a regular file (such as a directory or FIFO), or larger than 50 MiB (`MaxUploadBytes`). | Point to a readable regular file within 50 MiB, or upload by `FileID` / `URL`. |
| `telegram.ErrInvalidRichMessageMediaID` | `RichMessage.Media` ID is empty, > 64 bytes, or contains characters outside `A-Za-z0-9_-`. | Use an identifier matching `^[A-Za-z0-9_-]{1,64}$`. |
| `telegram.ErrInvalidDraftID` / `ErrMissingDraftID` | `RichMessageDraft` has `draft_id == 0` or no `draft_id` when sent. | Set a non-zero integer with `.DraftID(n)` before sending the draft. |
| `telegram.ErrAPI` / `*telegram.APIError` | Telegram returned 4xx/5xx or 2xx with `"ok": false`. | Inspect `apiErr.StatusCode`, `apiErr.Description`, and `apiErr.RetryAfter`. Non-retryable 4xx errors report `Permanent() == true` to stop queue retries. |
| `telegram.ErrCommunication` / `*telegram.CommunicationError` | Timeout, DNS/TLS error, connection failure, or 3xx redirect response. | Check network reachability, `TELEGRAM_TIMEOUT` / `TELEGRAM_CONNECT_TIMEOUT`, and ensure the endpoint does not redirect. |
| `telegram.ErrInvalidResponse` / `ErrResponseTooLarge` | Peer returned non-JSON, non-object JSON, missing boolean `"ok"`, or body > 1 MiB (`MaxResponseBytes`). | Check that `TELEGRAM_BASE_URI` points at a Telegram Bot API server. |

## HTTP 429 rate-limit retries

When Telegram responds with HTTP 429:

- If `parameters.retry_after` is an integer between `0` and `60` (`MaxRetryAfter`), `*telegram.Client` sleeps for that duration (respecting `ctx` cancellation) and retries **once** (`MaxRateLimitRetries = 1`).
- If `parameters.retry_after` is missing, malformed (for example `"soon"`), or negative, `*telegram.Client` waits `1` second and retries once, matching PHP.
- If `parameters.retry_after > 60` (including oversized integers above `math.MaxInt64`), `*telegram.Client` fails fast immediately without sleeping and returns `*telegram.APIError`.

## Application refuses to boot in production

In `APP_ENV=production`, `laraveltelegram.Package` fails boot if:

- neither `TELEGRAM_BOT_TOKEN` nor `TELEGRAM_TOKEN` is set (and no custom `Config.Sender` is supplied);
- `Config.Sender` or `Config.NamedSenders` contains a `*telegramtest.Fake`.

Check your production environment variables and remove any test-only `Config.Sender` override.

## Building on 32-bit `GOARCH=386`

The root `telegram` package and `telegramtest` import only the Go standard library and build cleanly on `GOARCH=386`. `laraveltelegram` imports `go.laravel.com` v0.3.0, whose `pagination` package overflows 32-bit `int`; test core packages with `GOARCH=386 go test . ./telegramtest`.
