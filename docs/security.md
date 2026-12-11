# Security

Security guarantees, secret handling, escaping rules, and application responsibilities when sending Telegram Bot API notifications. Report vulnerabilities through [Security policy](../SECURITY.md); see the full [Threat model](../design/threat-model.md).

## What the package enforces

- **Bot token validation and redaction:** `BotToken` restricts tokens to 1–256 ASCII bytes (`[A-Za-z0-9:_.-]`, no `..`) so tokens cannot inject URL path segments, queries, or fragments. `BotToken`, `Client`, `Endpoint`, `Config`, `Service`, `Envelope`, and all 10 builders redact tokens across `String`, `GoString`, `Format` (`%v`, `%+v`, `%#v`, `%s`), `slog.LogValuer`, and JSON.
- **No tokens in queued payloads or fakes:** Serializing an `Envelope` carrying a raw `.Token(...)` override strips the token and writes `"token_redacted": true`; deserialized envelopes with redacted tokens fail closed with `telegram.ErrRedactedToken` instead of falling back to the default bot. Use named bots (`TELEGRAM_BOTS` + `.Bot(name)`) for queued multi-bot delivery.
- **Transport and peer error redaction:** `*url.Error` messages (which include the `/bot<token>/` URL path) are mapped to fixed local diagnostics. `DecodeResponse` never echoes raw peer bytes on invalid JSON. Peer `description` fields containing URLs, `/bot`, percent-encoding, control characters, bot-token patterns, or fragments of the active token are withheld fail-closed.
- **Strict endpoint and method checks:** `ParseEndpoint` allows `https://` everywhere and `http://` strictly on numeric loopback IP literals (`127.0.0.0/8` or `::1` without zone; `http://localhost` is refused). Redirects are disabled (`http.ErrUseLastResponse`) and `3xx` responses return `ErrCommunication`. Cleartext loopback requests disable ambient HTTP proxies (`Proxy: nil`). Every Bot API method name is validated against `^[A-Za-z][A-Za-z0-9]{0,63}$`.
- **Bounded responses and uploads:** Responses are capped at `MaxResponseBytes` (1 MiB). Local file uploads open the file descriptor once, verify `Mode().IsRegular()` on that descriptor, and read at most `MaxUploadBytes` (50 MiB). Multipart headers strip `\r`, `\n`, `\0`, use basename-only filenames, escape `"` and `\`, and choose a random non-colliding boundary.
- **Production fake guard:** `laraveltelegram.Package` refuses to boot in `APP_ENV=production` without usable credentials or with a `*telegramtest.Fake`. `Service.InstallFake` refuses outside `APP_ENV=testing`.

## What your application must still do

- **Escape untrusted text for the active parse mode:**
  - In `ParseModeMarkdownV2` or `ParseModeMarkdown`, pass untrusted lines through `Message.EscapedLine(...)` (or call `Message.Normal()` to disable formatting entirely).
  - If you call `telegram.EscapeMarkdown(s)` directly for MarkdownV2, escape backslashes first (`strings.ReplaceAll(s, "\\", "\\\\")`), because `EscapeMarkdown` matches PHP and does not escape `\`.
  - In `ParseModeHTML`, escape untrusted text with `html.EscapeString(...)` before passing it to `Line` or `EscapedLine` (`EscapedLine` leaves HTML untouched, matching PHP).
- **Never pass untrusted input to `File.File(...)` or `MediaGroup.Photo(...)`:** Because PHP-compatible auto-detection uploads readable local paths from disk, untrusted user strings could reference local files. Use explicit `File.FileID`, `File.URL`, `File.FileBytes`, or `MediaGroup.PhotoBytes` whenever values come from users.
- **Keep secrets out of message payloads:** `laraveltelegram.NotificationFailed.Request` preserves caller-supplied payload fields (`text`, `caption`, `options`). Never place secrets in message text or `Options`.
- **Do not log raw URLs in custom `http.RoundTripper` values:** A custom `*http.Client` passed via `WithHTTPClient` receives the full Bot API request URL containing `/bot<token>/`.
