# Telegram threat model

This module sends notifications through the Telegram Bot API (`https://api.telegram.org/bot<token>/<method>`).
Its primary secret is the bot token, which Telegram requires in the URL path of every request. Its untrusted
inputs are HTTP replies from the Bot API peer, user-supplied text and filenames placed in messages or uploads,
and environment configuration values.

## Trust boundaries

- **The bot token** comes from `TELEGRAM_BOT_TOKEN` (fallback `TELEGRAM_TOKEN`), `TELEGRAM_BOTS`, or a
  per-message override via `.Token(...)`. Anyone holding the token can send messages as the bot and read
  updates via `getUpdates`.
- **The Bot API endpoint** is a network peer reached over HTTPS (`https://api.telegram.org` by default) or
  plain HTTP strictly on numeric loopback (`127.0.0.1` or `[::1]`) for local test servers. Its responses
  (status codes, headers, JSON and non-JSON bodies) are treated as untrusted bytes.
- **Application inputs** supply chat IDs, message text, Markdown content, file paths or bytes, filenames, and
  arbitrary `Options(...)` JSON values.
- **The environment** supplies `TELEGRAM_BOT_TOKEN`, `TELEGRAM_TOKEN`, `TELEGRAM_BOTS`, `TELEGRAM_BASE_URI`,
  `TELEGRAM_TIMEOUT`, `TELEGRAM_CONNECT_TIMEOUT`, and ambient `HTTP_PROXY`/`HTTPS_PROXY` variables.

## Assets

| Asset | Who may see it |
| --- | --- |
| Bot token (default, named, or per-message) | Only the Telegram Bot API endpoint over TLS (or a numeric loopback `http://` server without proxies) and a caller-supplied `http.RoundTripper`. Never logs, errors, `%v`/`%+v`/`%#v` formatting, `slog` values, `telegramtest.Fake` records, queued JSON payloads, or `NotificationFailed` events. |
| Chat IDs and message contents | Telegram and the application's notification pipeline (encrypted when queued by Laravel for Go). |
| Local files uploaded by path | Read only when explicitly passed as a file input; never accessed by relative URL tricks. |

## Controls

### Bot token handling and redaction

- `BotToken` validates every token (1..=256 bytes, ASCII letters/digits/`:`/`_`/`-`/`.`, no `..`) so a
  malformed token cannot inject path separators (`/` or `\`), query strings (`?`), fragments (`#`), userinfo
  (`@`), percent-encoding, or whitespace into the request URL. Validation errors never repeat the token value.
- `BotToken` implements `fmt.Stringer`, `fmt.GoStringer`, `fmt.Formatter`, `slog.LogValuer`,
  `encoding.TextMarshaler`, and `json.Marshaler` safely: formatting always yields `BotToken([redacted])`, and
  JSON marshaling refuses to emit raw credentials.
- Serializing any builder or `Envelope` carrying a per-message `.Token(...)` override strips the raw token
  and writes `"token_redacted": true`, preventing queued payloads and `telegramtest.Fake` from retaining
  credentials and ensuring deserialized deliveries fail closed (`ErrRedactedToken`) even when a custom
  `Sender` is configured. Named bots (`TELEGRAM_BOTS` / `Config.Bots` + `.Bot(name)`) support queued
  multi-bot delivery without placing secrets in payloads. Note that `go.laravel.com/notification`'s
  `notificationtest` recorder retains the in-memory `Envelope` value; no exported method on `Envelope`
  exposes the raw token.
- `Config`, `Service`, `Client` (both value and pointer), `Endpoint`, `Envelope`, and all message builders
  implement `String`, `GoString`, `Format`, and `LogValue` without exposing bot tokens or custom endpoint
  paths.
- `Config` reads `TELEGRAM_BOT_TOKEN`, `TELEGRAM_TOKEN`, and `TELEGRAM_BOTS` via raw `env.Lookup` rather than
  typed parsers that might echo invalid values into errors.
- Transport, network, and sleeper errors (including `*url.Error`, which carries the full request URL
  containing `/bot<token>/`) are mapped exclusively to fixed local diagnostics before returning
  `ErrCommunication`.
- `DecodeResponse` never echoes peer bytes in invalid JSON errors. Peer error descriptions are sanitized
  fail-closed: descriptions containing URLs, `/bot`, percent-encoding, ASCII or Unicode control/format
  characters, bot-token shapes, or fragments of the active token are withheld.
- Per-message token overrides apply only to that request and never mutate the shared `*Client` state.

### URL, method, and transport safety

- `ParseEndpoint` rejects non-HTTPS schemes except `http://` on numeric loopback IP literals (`127.0.0.0/8`
  or `::1` with no IPv6 zone; hostnames such as `localhost` are rejected on plain HTTP). It rejects
  whitespace, control characters, missing `://`, userinfo, query strings, fragments, and `/bot` path
  segments, stores the canonical URL, and never repeats a rejected URL in `EndpointError`.
- `ValidateMethodName` enforces `^[A-Za-z][A-Za-z0-9]{0,63}$` on every Bot API method name before URL
  construction.
- `Client` clones or builds a dedicated `*http.Client` with redirects disabled (`http.ErrUseLastResponse`),
  verifies outbound URLs match the validated `Endpoint`, disables ambient proxies (`Proxy: nil`) on plain
  `http://` numeric loopback endpoints, rejects `3xx` responses as `ErrCommunication`, and verifies `2xx`
  replies are JSON objects with `"ok": true` (routing `"ok": false` to `*APIError`).

### Untrusted response and upload bounds

- Response reads are bounded to `MaxResponseBytes` (1 MiB) via `io.LimitReader(..., MaxResponseBytes+1)`;
  oversized responses fail closed with `ErrResponseTooLarge`.
- Local file uploads open the file descriptor once, check `info.Mode().IsRegular()` on that descriptor, and
  read at most `MaxUploadBytes + 1` bytes (50 MiB cap), rejecting non-regular files and oversized uploads.
- Multipart encoding uses basename-only filenames, strips `\r`, `\n`, and `\0`, escapes `"` and `\` in
  header parameters, emits per-part `Content-Type`, and uses a non-colliding boundary.
- `RichMessage.Media` validates media IDs against `^[A-Za-z0-9_-]{1,64}$`.
- `RichMessageDraft` enforces non-zero `draft_id` in both `DraftID` and send-time validation.
- HTTP 429 retries are capped at 1 retry (`MaxRateLimitRetries = 1`) and fail fast without sleeping when
  `retry_after > 60` (`MaxRetryAfter`), including integers above `math.MaxInt64`.

### Testing fake guard

- `laraveltelegram.Package` refuses to boot in `APP_ENV=production` when a testing fake is configured or
  when the default bot token is missing or invalid. `Service.InstallFake` refuses outside `APP_ENV=testing`.

## Residual risks and application responsibilities

- **Markdown/HTML injection:** Escape untrusted text per parse mode (`EscapedLine` in `MarkdownV2` or
  `Markdown`; HTML-escape text in `HTML` because `EscapedLine` leaves HTML untouched; escape `\` before
  calling `EscapeMarkdown` directly; or call `Normal()`).
- **Local file paths:** Never pass untrusted user input directly to `File.File(...)` or
  `MediaGroup.Photo(...)` because readable local paths are uploaded from disk; use explicit `FileID`, `URL`,
  or `FileBytes` for untrusted inputs.
- **Caller-supplied payload values:** `NotificationFailed.Request` preserves caller-supplied payload values,
  so applications should not place secrets in message text or `Options`.
- **Custom HTTP clients:** A caller-supplied `*http.Client` / `http.RoundTripper` receives the full request
  URL containing the bot token and must not log raw URLs.
