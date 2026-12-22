package laraveltelegram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/bowerbird-si/laravel-go-telegram"
	"github.com/bowerbird-si/laravel-go-telegram/laraveltelegram"
	"github.com/bowerbird-si/laravel-go-telegram/telegramtest"
)

const (
	syntheticToken  = "123456:SYNTHETIC-TEST-TOKEN"
	overrideToken   = "999999:OVERRIDE-TOKEN"
	secondaryBotTok = "777777:SECONDARY-BOT-TOKEN"
)

type routedUser struct {
	route laraveltelegram.ChatRoute
}

func (u *routedUser) TelegramChatID() laraveltelegram.ChatRoute { return u.route }

type plainUser struct{}

type envelopeNotif struct {
	env telegram.Envelope
}

func (n envelopeNotif) Messages(_ context.Context, _ any) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.env}}, nil
}

type channelFixtureFile struct {
	Cases []json.RawMessage `json:"cases"`
}

func loadChannelFixtures(t *testing.T) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "conformance", "channel.json"))
	if err != nil {
		t.Fatalf("read channel.json: %v", err)
	}
	var ff channelFixtureFile
	if err := json.Unmarshal(raw, &ff); err != nil {
		t.Fatalf("parse channel.json: %v", err)
	}
	out := make(map[string]map[string]any, len(ff.Cases))
	for _, c := range ff.Cases {
		dec := json.NewDecoder(bytes.NewReader(c))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("decode case: %v", err)
		}
		m := normalizeJSON(t, v).(map[string]any)
		out[m["id"].(string)] = m
	}
	return out
}

func normalizeJSON(t *testing.T, v any) any {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeJSON(t, val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = normalizeJSON(t, elem)
		}
		return out
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := x.Int64(); err == nil {
				return i
			}
		}
		f, err := x.Float64()
		if err != nil {
			t.Fatalf("parse json.Number %q: %v", s, err)
		}
		return f
	default:
		return x
	}
}

type recordedHTTP struct {
	Method      string
	Path        string
	ContentType string
	Form        map[string]string
}

func newHTTPMock(t *testing.T, status int, body string) (*httptest.Server, *[]recordedHTTP, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	var reqs []recordedHTTP
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		ct := r.Header.Get("Content-Type")
		form := map[string]string{}
		if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			if vals, err := url.ParseQuery(string(raw)); err == nil {
				for k, v := range vals {
					if len(v) > 0 {
						form[k] = v[0]
					}
				}
			}
		}
		mu.Lock()
		reqs = append(reqs, recordedHTTP{
			Method:      r.Method,
			Path:        r.URL.Path,
			ContentType: ct,
			Form:        form,
		})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs, &mu
}

func TestConformanceChannelMatchesPHPFixtures(t *testing.T) {
	t.Parallel()
	cases := loadChannelFixtures(t)

	// 1. channel:plain-string-and-route
	t.Run("channel:plain-string-and-route", func(t *testing.T) {
		c := cases["channel:plain-string-and-route"]
		srv, reqs, mu := newHTTPMock(t, 200, `{"ok":true,"result":{"message_id":10}}`)
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"TELEGRAM_BOT_TOKEN": syntheticToken,
				"TELEGRAM_BASE_URI":  srv.URL,
			}),
			Packages: []laravel.Package{laraveltelegram.New()},
		})
		user := &routedUser{route: laraveltelegram.ChatID(67890)}
		err := notification.Send(app.Context(), envelopeNotif{env: laraveltelegram.Text("Hello from a plain string!")}, any(user))
		if err != nil {
			t.Fatalf("notification.Send: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(*reqs) != 1 {
			t.Fatalf("requests = %d, want 1", len(*reqs))
		}
		wantReq := c["request"].(map[string]any)
		wantPath := strings.TrimPrefix(wantReq["uri"].(string), "https://api.telegram.org")
		if (*reqs)[0].Path != wantPath {
			t.Fatalf("path = %q, want %q", (*reqs)[0].Path, wantPath)
		}
		wantForm := wantReq["form"].(map[string]any)
		for k, v := range wantForm {
			if (*reqs)[0].Form[k] != v.(string) {
				t.Fatalf("form[%q] = %q, want %q", k, (*reqs)[0].Form[k], v)
			}
		}
	})

	// 2. channel:skip-when-send-when-false
	t.Run("channel:skip-when-send-when-false", func(t *testing.T) {
		srv, reqs, mu := newHTTPMock(t, 200, `{"ok":true}`)
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"TELEGRAM_BOT_TOKEN": syntheticToken,
				"TELEGRAM_BASE_URI":  srv.URL,
			}),
			Packages: []laravel.Package{laraveltelegram.New()},
		})
		msg := telegram.NewMessage("Skipped").To(12345).SendWhen(false).Envelope()
		if err := notification.Send(app.Context(), envelopeNotif{env: msg}, any(&plainUser{})); err != nil {
			t.Fatalf("sendWhen(false) returned err: %v", err)
		}
		mu.Lock()
		if len(*reqs) != 0 {
			mu.Unlock()
			t.Fatalf("expected 0 requests, got %d", len(*reqs))
		}
		mu.Unlock()
	})

	// 3. channel:skip-when-no-recipient
	t.Run("channel:skip-when-no-recipient", func(t *testing.T) {
		srv, reqs, mu := newHTTPMock(t, 200, `{"ok":true}`)
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"TELEGRAM_BOT_TOKEN": syntheticToken,
				"TELEGRAM_BASE_URI":  srv.URL,
			}),
			Packages: []laravel.Package{laraveltelegram.New()},
		})
		msg := telegram.NewMessage("Nobody").Envelope()
		if err := notification.Send(app.Context(), envelopeNotif{env: msg}, any(&plainUser{})); err != nil {
			t.Fatalf("no recipient returned err: %v", err)
		}
		mu.Lock()
		if len(*reqs) != 0 {
			mu.Unlock()
			t.Fatalf("expected 0 requests, got %d", len(*reqs))
		}
		mu.Unlock()
	})

	// 4. channel:token-override
	t.Run("channel:token-override", func(t *testing.T) {
		c := cases["channel:token-override"]
		srv, reqs, mu := newHTTPMock(t, 200, `{"ok":true,"result":{"message_id":11}}`)
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"TELEGRAM_BOT_TOKEN": syntheticToken,
				"TELEGRAM_BASE_URI":  srv.URL,
			}),
			Packages: []laravel.Package{laraveltelegram.New()},
		})
		msg := telegram.NewMessage("Custom bot").To(12345).Token(overrideToken).Envelope()
		if err := notification.Send(app.Context(), envelopeNotif{env: msg}, any(&plainUser{})); err != nil {
			t.Fatalf("token override send: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		wantReq := c["request"].(map[string]any)
		wantPath := strings.TrimPrefix(wantReq["uri"].(string), "https://api.telegram.org")
		if len(*reqs) != 1 || (*reqs)[0].Path != wantPath {
			t.Fatalf("unexpected requests: %#v, want path %q", *reqs, wantPath)
		}
	})

	// 5. channel:failure-dispatches-event-and-rethrows
	t.Run("channel:failure-dispatches-event-and-rethrows", func(t *testing.T) {
		c := cases["channel:failure-dispatches-event-and-rethrows"]
		srv, _, _ := newHTTPMock(t, 400, `{"ok":false,"description":"chat not found"}`)
		var failedEvents []laraveltelegram.NotificationFailed
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"TELEGRAM_BOT_TOKEN": syntheticToken,
				"TELEGRAM_BASE_URI":  srv.URL,
			}),
			Packages: []laravel.Package{laraveltelegram.New()},
			Listeners: []laravel.Listener{
				laravel.Listen(func(_ context.Context, e laraveltelegram.NotificationFailed) error {
					failedEvents = append(failedEvents, e)
					return nil
				}),
			},
		})
		msg := telegram.NewMessage("Boom").To(12345).Envelope()
		err := notification.Send(app.Context(), envelopeNotif{env: msg}, any(&plainUser{}))
		wantMsg := c["outcome"].(map[string]any)["message"].(string)
		if !errors.Is(err, telegram.ErrAPI) || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("send err = %v, want containing %q", err, wantMsg)
		}
		if len(failedEvents) != 1 {
			t.Fatalf("failed events = %d, want 1", len(failedEvents))
		}
		ev := failedEvents[0]
		wantEv := c["events"].([]any)[0].(map[string]any)
		if ev.Channel != wantEv["channel"].(string) {
			t.Fatalf("event channel = %q, want %q", ev.Channel, wantEv["channel"])
		}
		if gotTo, ok := ev.To.Int64(); !ok || gotTo != wantEv["to"].(int64) {
			t.Fatalf("event To = %v, want %v", ev.To, wantEv["to"])
		}
		if !strings.Contains(ev.Err.Error(), wantEv["exception_message"].(string)) {
			t.Fatalf("event err = %v, want %q", ev.Err, wantEv["exception_message"])
		}
		gotReqJSON, _ := json.Marshal(ev.Request)
		dec := json.NewDecoder(bytes.NewReader(gotReqJSON))
		dec.UseNumber()
		var gotReqAny any
		_ = dec.Decode(&gotReqAny)
		gotReqNorm := normalizeJSON(t, gotReqAny)
		if !reflect.DeepEqual(gotReqNorm, wantEv["request"]) {
			t.Fatalf("event Request = %#v, want %#v", gotReqNorm, wantEv["request"])
		}
	})
}

func TestProviderConfigProductionGuardsAndSecretRedaction(t *testing.T) {
	t.Parallel()

	prodCfg := func() *config.Config {
		c := laraveltest.Config()
		c.App.Env = config.Production
		return c
	}

	// Production refuses missing token.
	_, err := laravel.New(laravel.Options{
		Config:   prodCfg(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	if err == nil || !errors.Is(err, telegram.ErrMissingToken) {
		t.Fatalf("missing token in prod: got %v, want ErrMissingToken", err)
	}

	// Production refuses invalid token without echoing secret.
	const badSecret = "12345:BAD/SECRET/VALUE"
	_, err = laravel.New(laravel.Options{
		Config:   prodCfg(),
		Env:      config.NewEnv(map[string]string{"TELEGRAM_BOT_TOKEN": badSecret}),
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	if err == nil || !errors.Is(err, telegram.ErrInvalidToken) {
		t.Fatalf("bad token in prod: got %v, want ErrInvalidToken", err)
	}
	if strings.Contains(err.Error(), "BAD/SECRET") {
		t.Fatalf("error echoed secret: %v", err)
	}

	// Production refuses test fake.
	_, err = laravel.New(laravel.Options{
		Config: prodCfg(),
		Env:    config.NewEnv(nil),
		Packages: []laravel.Package{
			laraveltelegram.New(func(cfg *laraveltelegram.Config) {
				cfg.Sender = telegramtest.New()
			}),
		},
	})
	if err == nil || !strings.Contains(err.Error(), "testing fake") {
		t.Fatalf("fake in prod: got %v", err)
	}

	// Production boots with fallback TELEGRAM_TOKEN when TELEGRAM_BOT_TOKEN is blank.
	_, err = laravel.New(laravel.Options{
		Config: prodCfg(),
		Env: config.NewEnv(map[string]string{
			"TELEGRAM_BOT_TOKEN": "   ",
			"TELEGRAM_TOKEN":     syntheticToken,
		}),
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	if err != nil {
		t.Fatalf("fallback TELEGRAM_TOKEN in prod failed: %v", err)
	}

	// Invalid TELEGRAM_* settings fail boot in every environment.
	badEnvCases := []struct {
		key, val string
	}{
		{"TELEGRAM_BASE_URI", "http://api.telegram.org"},
		{"TELEGRAM_BASE_URI", "http://localhost:8080"},
		{"TELEGRAM_TIMEOUT", "0"},
		{"TELEGRAM_TIMEOUT", "-1s"},
		{"TELEGRAM_CONNECT_TIMEOUT", "bad"},
		{"TELEGRAM_BOTS", "missing_equals"},
		{"TELEGRAM_BOTS", "alerts=bad/token/secret"},
	}
	for _, tc := range badEnvCases {
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(map[string]string{tc.key: tc.val}),
			Packages: []laravel.Package{laraveltelegram.New()},
		})
		if err == nil {
			t.Fatalf("%s=%q expected boot error", tc.key, tc.val)
		}
		if strings.Contains(err.Error(), "bad/token/secret") {
			t.Fatalf("error echoed secret from TELEGRAM_BOTS: %v", err)
		}
	}

	// Config and Service formatters redact secrets and custom paths.
	var cfg laraveltelegram.Config
	cfg.SetToken(syntheticToken)
	cfg.SetBot("ops", secondaryBotTok)
	cfg.BaseURI = "https://proxy.example.com/secret-prefix"
	cfg.Timeout = 15 * time.Second
	cfg.ConnectTimeout = 5 * time.Second
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(verb, cfg)
		if strings.Contains(out, syntheticToken) || strings.Contains(out, secondaryBotTok) || strings.Contains(out, "secret-prefix") {
			t.Fatalf("Config %s leaked secret: %s", verb, out)
		}
	}
	jsonCfg, err := json.Marshal(cfg)
	if err != nil || strings.Contains(string(jsonCfg), syntheticToken) {
		t.Fatalf("Config MarshalJSON leaked secret: %s, %v", jsonCfg, err)
	}

	// Outside production, app boots without token, reports ConfigError, and allows InstallFake in testing.
	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	svc := laraveltelegram.From(app.Context())
	if !errors.Is(svc.ConfigError(), telegram.ErrMissingToken) {
		t.Fatalf("ConfigError = %v, want ErrMissingToken", svc.ConfigError())
	}
	fake := laraveltelegram.Fake(app)
	if _, err := laraveltelegram.Send(app.Context(), telegram.NewMessage("Fake test").To(123).Envelope()); err != nil {
		t.Fatalf("Send via fake: %v", err)
	}
	fake.AssertSentTimes(t, 1)
	if strings.Contains(fmt.Sprintf("%+v", svc), syntheticToken) {
		t.Fatalf("Service leaked secret")
	}

	// InstallFake refuses outside APP_ENV=testing.
	devCfg := laraveltest.Config()
	devCfg.App.Env = config.Local
	devApp, err := laravel.New(laravel.Options{
		Config:   devCfg,
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	if err != nil {
		t.Fatalf("dev boot: %v", err)
	}
	devCtx := devApp.Context(context.Background())
	if _, err := laraveltelegram.From(devCtx).InstallFake(); err == nil {
		t.Fatalf("InstallFake should refuse in APP_ENV=local")
	}
}

func TestNamedBotsQueuedRoundTripAndDraftFailures(t *testing.T) {
	t.Parallel()

	// Named bots via TELEGRAM_BOTS + on-demand notification.Routes.
	srv, reqs, mu := newHTTPMock(t, 200, `{"ok":true,"result":{"message_id":77}}`)
	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": syntheticToken,
		"TELEGRAM_BOTS":      "alerts=" + secondaryBotTok,
		"TELEGRAM_BASE_URI":  srv.URL,
	}))

	alertMsg := telegram.NewMessage("Alert!").Bot("alerts").Envelope()
	err := notification.Send(app.Context(), envelopeNotif{env: alertMsg}, any(notification.Routes{
		"telegram": laraveltelegram.ChatUsername("@ops_channel"),
	}))
	if err != nil {
		t.Fatalf("named bot send: %v", err)
	}
	mu.Lock()
	if len(*reqs) != 1 || (*reqs)[0].Path != "/bot"+secondaryBotTok+"/sendMessage" || (*reqs)[0].Form["chat_id"] != "@ops_channel" {
		mu.Unlock()
		t.Fatalf("unexpected named bot request: %#v", *reqs)
	}
	mu.Unlock()

	// Queue with the sync queue connection exercises full encoding/json/v2
	// serialization + APP_KEY encryption + job delivery end-to-end.
	queuedMsg := telegram.NewMessage("Queued!").Bot("alerts").Envelope()
	if err := notification.Queue(app.Context(), envelopeNotif{env: queuedMsg}, any(&routedUser{route: laraveltelegram.ChatID(555)})); err != nil {
		t.Fatalf("notification.Queue: %v", err)
	}
	mu.Lock()
	if len(*reqs) != 2 || (*reqs)[1].Path != "/bot"+secondaryBotTok+"/sendMessage" || (*reqs)[1].Form["chat_id"] != "555" {
		mu.Unlock()
		t.Fatalf("unexpected queued request: %#v", *reqs)
	}
	mu.Unlock()

	// Queuing a raw per-message .Token(...) fails closed with ErrRedactedToken
	// instead of leaking credentials or falling back to the default bot.
	redactedMsg := telegram.NewMessage("Secret").Token(overrideToken).Envelope()
	if err := notification.Queue(app.Context(), envelopeNotif{env: redactedMsg}, any(&routedUser{route: laraveltelegram.ChatID(555)})); !errors.Is(err, telegram.ErrRedactedToken) {
		t.Fatalf("queued raw token override err = %v, want ErrRedactedToken", err)
	}

	// Verify notificationtest.New records queued messages cleanly and runs Validate().
	sentFake := notificationtest.New(app)
	badBuild := telegram.NewFile().FileID("bad/id").Envelope()
	if err := notification.Queue(app.Context(), envelopeNotif{env: badBuild}, any(&routedUser{route: laraveltelegram.ChatID(555)})); !errors.Is(err, telegram.ErrInvalidFileIdentifier) {
		t.Fatalf("expected Validate() to fail before queueing, got %v", err)
	}
	sentFake.AssertNothingSent()
	// Verify addressed draft missing draft_id dispatches NotificationFailed and returns ErrMissingDraftID.
	var failedEvents []laraveltelegram.NotificationFailed
	appDraft := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"TELEGRAM_BOT_TOKEN": syntheticToken,
			"TELEGRAM_BASE_URI":  srv.URL,
		}),
		Packages: []laravel.Package{laraveltelegram.New()},
		Listeners: []laravel.Listener{
			laravel.Listen(func(_ context.Context, e laraveltelegram.NotificationFailed) error {
				failedEvents = append(failedEvents, e)
				return nil
			}),
		},
	})
	badDraft := telegram.NewRichMessageDraft("No draft id").To(12345).Envelope()
	err = notification.Send(appDraft.Context(), envelopeNotif{env: badDraft}, any(&plainUser{}))
	if !errors.Is(err, telegram.ErrMissingDraftID) {
		t.Fatalf("missing draft_id err = %v, want ErrMissingDraftID", err)
	}
	if len(failedEvents) != 1 || !errors.Is(failedEvents[0].Err, telegram.ErrMissingDraftID) {
		t.Fatalf("expected NotificationFailed for missing draft_id, got %#v", failedEvents)
	}

	// Verify draft with SendWhen(false) skips cleanly without failing on missing draft_id.
	skippedDraft := telegram.NewRichMessageDraft("Skipped").To(12345).SendWhen(false).Envelope()
	if err := notification.Send(appDraft.Context(), envelopeNotif{env: skippedDraft}, any(&plainUser{})); err != nil {
		t.Fatalf("skipped draft should not fail: %v", err)
	}

	// FinalizeDraft and FetchUpdates helpers work via Service.
	draft := telegram.NewRichMessageDraft("Final").To(12345).DraftID(9)
	if _, err := laraveltelegram.FinalizeDraft(appDraft.Context(), draft); err != nil {
		t.Fatalf("FinalizeDraft: %v", err)
	}
	if _, err := laraveltelegram.FetchUpdates(appDraft.Context(), telegram.NewUpdates().Limit(5).Latest()); err != nil {
		t.Fatalf("FetchUpdates: %v", err)
	}
}

type countingSender struct {
	calls int
}

func (s *countingSender) Send(_ context.Context, _ telegram.Envelope) (telegram.SendResult, error) {
	s.calls++
	resp := map[string]any{"ok": true, "result": map[string]any{"message_id": 1}}
	return telegram.SendResult{Response: resp, Responses: []map[string]any{resp}}, nil
}

func (s *countingSender) FinalizeDraft(_ context.Context, _ telegram.RichMessageDraft) (map[string]any, error) {
	s.calls++
	return map[string]any{"ok": true, "result": map[string]any{"message_id": 1}}, nil
}

func (s *countingSender) FetchUpdates(_ context.Context, _ telegram.Updates) (map[string]any, error) {
	s.calls++
	return map[string]any{"ok": true, "result": []any{}}, nil
}

func TestGateRegressionsAdapter(t *testing.T) {
	t.Parallel()

	// 1. Production refuses a tokenless *telegram.Client passed via Config.Sender.
	prodCfg := laraveltest.Config()
	prodCfg.App.Env = config.Production
	tokenless, err := telegram.NewClient("")
	if err != nil {
		t.Fatalf("NewClient empty: %v", err)
	}
	_, err = laravel.New(laravel.Options{
		Config: prodCfg,
		Env:    config.NewEnv(nil),
		Packages: []laravel.Package{
			laraveltelegram.New(func(cfg *laraveltelegram.Config) {
				cfg.Sender = tokenless
			}),
		},
	})
	if err == nil || !errors.Is(err, telegram.ErrMissingToken) {
		t.Fatalf("production with tokenless *telegram.Client err = %v, want ErrMissingToken", err)
	}

	// 2. Queued raw .Token(...) override fails closed before invoking a custom Sender.
	counter := &countingSender{}
	appCustom := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laraveltelegram.New(func(cfg *laraveltelegram.Config) {
				cfg.Sender = counter
			}),
		},
	})
	redacted := telegram.NewMessage("hi").To(7).Token(overrideToken).Envelope()
	if err := notification.Queue(appCustom.Context(), envelopeNotif{env: redacted}, any(&routedUser{route: laraveltelegram.ChatID(7)})); !errors.Is(err, telegram.ErrRedactedToken) {
		t.Fatalf("queued redacted token on custom sender err = %v, want ErrRedactedToken", err)
	}
	if counter.calls != 0 {
		t.Fatalf("custom sender was invoked %d times for redacted token!", counter.calls)
	}

	// 3. Invalid non-int/non-string chat_id in Options falls back to recipient route (PHP parity).
	appRoute := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	fake := laraveltelegram.Fake(appRoute)
	badChatID := telegram.NewMessage("hi").Options(map[string]any{"chat_id": true}).Envelope()
	if err := notification.Send(appRoute.Context(), envelopeNotif{env: badChatID}, any(&routedUser{route: laraveltelegram.ChatID(7)})); err != nil {
		t.Fatalf("Send with bool chat_id: %v", err)
	}
	fake.AssertSentToInt(t, 7)

	// 4. Configured TELEGRAM_TIMEOUT is wired into the HTTP client and times out slow replies.
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(250 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(slowSrv.Close)
	appTimeout := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": syntheticToken,
		"TELEGRAM_BASE_URI":  slowSrv.URL,
		"TELEGRAM_TIMEOUT":   "25ms",
	}))
	start := time.Now()
	_, err = laraveltelegram.Send(appTimeout.Context(), telegram.NewMessage("slow").To(7).Envelope())
	if !errors.Is(err, telegram.ErrCommunication) || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout ErrCommunication, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("configured 25ms timeout took %v", elapsed)
	}

	// 5. Options setting float64 chat_id falls back to recipient route identically on both Send and Queue.
	appFloat := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
	})
	floatFake := laraveltelegram.Fake(appFloat)
	floatChatMsg := telegram.NewMessage("float chat").Options(map[string]any{"chat_id": float64(42)}).Envelope()
	if err := notification.Send(appFloat.Context(), envelopeNotif{env: floatChatMsg}, any(&routedUser{route: laraveltelegram.ChatID(7)})); err != nil {
		t.Fatalf("Send float chat_id: %v", err)
	}
	if err := notification.Queue(appFloat.Context(), envelopeNotif{env: floatChatMsg}, any(&routedUser{route: laraveltelegram.ChatID(7)})); err != nil {
		t.Fatalf("Queue float chat_id: %v", err)
	}
	floatFake.AssertSentTimes(t, 2)
	for i, rec := range floatFake.Sent() {
		if id, ok := rec.ChatID.Int64(); !ok || id != 7 {
			t.Fatalf("sent[%d] chat_id = %v, want 7 (matching Send and Queue)", i, rec.ChatID)
		}
	}
}
