# Testing

Test Telegram notifications and Bot API calls with zero network requests and no real bot tokens using `telegramtest.Fake`, `laraveltelegram.Fake`, and `httptest.Server`.

## In-memory Laravel fake

In `APP_ENV=testing`, install an in-memory fake with `laraveltelegram.Fake(app)`:

```go
func TestInvoiceNotification(t *testing.T) {
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	fake := laraveltelegram.Fake(app)

	err := notification.Send(app.Context(), InvoicePaid{InvoiceID: 42}, &User{ChatID: 12345})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	fake.AssertSentTimes(t, 1)
	fake.AssertSentToInt(t, 12345, func(r telegramtest.SentRecord) bool {
		return r.Method == "sendMessage" && strings.Contains(r.Text(), "PAID")
	})
}
```

`InstallFake` and `Fake` refuse to run outside `APP_ENV=testing`. In `APP_ENV=production`, `laraveltelegram.Package` also refuses to boot if `Config.Sender` or `Config.NamedSenders` holds a `*telegramtest.Fake`.

## Scripting Telegram errors

Script per-chat or global failures on `*telegramtest.Fake`:

```go
fake.FailChatInt(99999, telegramtest.FailureChatNotFound())
fake.FailChatUsername("@blocked", telegramtest.FailureForbidden())
fake.FailChatInt(77777, telegramtest.FailureRateLimited(30))
fake.FailAll(telegramtest.FailureCommunication("connection reset"))
```

`FailureRateLimited(seconds)` produces a 429 `*telegram.APIError` with `RetryAfter` populated. For `sendRichMessageDraft`, `*telegramtest.Fake` returns `{"ok": true, "result": true}` to match Telegram's wire contract.

## Testing queued notifications

Use `notificationtest.New(app)` to intercept `notification.Queue` calls without executing jobs, or run `notification.Queue` directly on `laraveltest.New` (whose default `sync` queue serializes through `encoding/json/v2`, encrypts with `APP_KEY`, and delivers immediately to your fake or `httptest.Server`).

## Standalone HTTP tests with `httptest`

When testing wire encoding, chunking delays, or 429 retries against `*telegram.Client`, point `telegram.WithBaseURI(srv.URL)` at a loopback `httptest.NewServer` (`127.0.0.1`) with a synthetic token (`"123456:SYNTHETIC-TEST-TOKEN"`) and `telegram.WithSleeper(...)` so tests finish without waiting. Never call `https://api.telegram.org` in tests.
