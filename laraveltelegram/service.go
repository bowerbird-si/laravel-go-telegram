package laraveltelegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-telegram"
	"github.com/bowerbird-si/laravel-go-telegram/telegramtest"
)

type senderEntry struct {
	sender telegram.Sender
	err    error
}

// Service manages the application's configured Telegram bot senders (the
// default bot plus any named bots from TELEGRAM_BOTS or Config.Bots) and an
// optional testing fake.
//
// Retrieve it from an application or request context with [From]. Service is
// concurrency-safe and never prints bot tokens or custom endpoint paths.
//
// PHP equivalent: resolving NotificationChannels\Telegram\Telegram from the container.
type Service struct {
	env          config.Environment
	endpoint     telegram.Endpoint
	defaultEntry senderEntry
	named        map[string]senderEntry

	mu   sync.RWMutex
	fake *telegramtest.Fake
}

// From returns the [*Service] installed on ctx's Laravel application. Like
// [laravel.ServicesOf], it panics if ctx carries no application that installed
// [Package].
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// ConfigError returns the default bot's configuration error when the
// application booted outside production without TELEGRAM_BOT_TOKEN, or nil if
// the default bot is configured.
func (s *Service) ConfigError() error {
	if s == nil {
		return errors.New("laraveltelegram: service is nil")
	}
	return s.defaultEntry.err
}

// Sender resolves the default sender (when botName is "") or a named bot
// configured in TELEGRAM_BOTS / Config.Bots. When a testing fake is installed,
// it takes precedence over configured senders.
func (s *Service) Sender(botName string) (telegram.Sender, error) {
	if s == nil {
		return nil, errors.New("laraveltelegram: service is nil")
	}
	if fake := s.activeFake(); fake != nil {
		return fake, nil
	}
	if botName == "" {
		if s.defaultEntry.sender != nil {
			return s.defaultEntry.sender, nil
		}
		if s.defaultEntry.err != nil {
			return nil, s.defaultEntry.err
		}
		return nil, telegram.ErrMissingToken
	}
	entry, ok := s.named[botName]
	if !ok {
		return nil, fmt.Errorf("laraveltelegram: unknown bot %q", botName)
	}
	if entry.err != nil {
		return nil, entry.err
	}
	return entry.sender, nil
}

// Send delivers envelope using the sender selected by envelope.BotName() (or
// the default sender). Per-message .Token(...) overrides apply only to that
// request without mutating shared client state.
func (s *Service) Send(ctx context.Context, envelope telegram.Envelope) (telegram.SendResult, error) {
	if err := envelope.Validate(); err != nil {
		return telegram.SendResult{}, err
	}
	sender, err := s.Sender(envelope.BotName())
	if err != nil {
		return telegram.SendResult{}, err
	}
	return sender.Send(ctx, envelope)
}

// FinalizeDraft finalizes draft into a permanent message via sendRichMessage.
func (s *Service) FinalizeDraft(ctx context.Context, draft telegram.RichMessageDraft) (map[string]any, error) {
	if err := draft.Validate(); err != nil {
		return nil, err
	}
	sender, err := s.Sender(draft.BotName())
	if err != nil {
		return nil, err
	}
	return sender.FinalizeDraft(ctx, draft)
}

// FetchUpdates retrieves updates from the default bot via getUpdates.
func (s *Service) FetchUpdates(ctx context.Context, updates telegram.Updates) (map[string]any, error) {
	return s.FetchUpdatesFrom(ctx, "", updates)
}

// FetchUpdatesFrom retrieves updates from the named bot (or default bot when
// botName is "") via getUpdates.
func (s *Service) FetchUpdatesFrom(ctx context.Context, botName string, updates telegram.Updates) (map[string]any, error) {
	sender, err := s.Sender(botName)
	if err != nil {
		return nil, err
	}
	return sender.FetchUpdates(ctx, updates)
}

// InstallFake installs an in-memory [*telegramtest.Fake] on s so sends require
// no token and make no network calls. Refuses outside APP_ENV=testing.
func (s *Service) InstallFake() (*telegramtest.Fake, error) {
	if s == nil {
		return nil, errors.New("laraveltelegram: service is nil")
	}
	if s.env != config.Testing {
		return nil, fmt.Errorf("laraveltelegram: testing fake can only be installed in APP_ENV=testing (got %q)", s.env)
	}
	f := telegramtest.New()
	s.mu.Lock()
	s.fake = f
	s.mu.Unlock()
	return f, nil
}

// RestoreFake removes any testing fake installed on s.
func (s *Service) RestoreFake() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.fake = nil
	s.mu.Unlock()
}

// Fake installs an in-memory [*telegramtest.Fake] on the test client's Laravel
// application and returns it. Panics if the application is not running in
// APP_ENV=testing or did not install [Package].
func Fake(client interface{ Context() context.Context }) *telegramtest.Fake {
	f, err := From(client.Context()).InstallFake()
	if err != nil {
		panic(err)
	}
	return f
}

func (s *Service) activeFake() *telegramtest.Fake {
	s.mu.RLock()
	f := s.fake
	s.mu.RUnlock()
	return f
}

// String formats s safely without exposing bot tokens or custom endpoint paths.
func (s *Service) String() string {
	if s == nil {
		return "laraveltelegram.Service(<nil>)"
	}
	names := make([]string, 0, len(s.named))
	for name := range s.named {
		names = append(names, name)
	}
	slices.Sort(names)
	return fmt.Sprintf(
		"laraveltelegram.Service{endpoint:%s, default_ready:%t, bots:%v, fake:%t}",
		s.endpoint.String(),
		s.defaultEntry.err == nil && s.defaultEntry.sender != nil,
		names,
		s.activeFake() != nil,
	)
}

// GoString formats s safely without revealing secrets.
func (s *Service) GoString() string { return s.String() }

// Format writes the redacted service summary for every fmt verb.
func (s *Service) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(s.String())) }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (s *Service) LogValue() slog.Value { return slog.StringValue(s.String()) }

// Send is a convenience helper calling [Service.Send] on ctx's application.
func Send(ctx context.Context, envelope telegram.Envelope) (telegram.SendResult, error) {
	return From(ctx).Send(ctx, envelope)
}

// FinalizeDraft is a convenience helper calling [Service.FinalizeDraft] on ctx's application.
func FinalizeDraft(ctx context.Context, draft telegram.RichMessageDraft) (map[string]any, error) {
	return From(ctx).FinalizeDraft(ctx, draft)
}

// FetchUpdates is a convenience helper calling [Service.FetchUpdates] on ctx's application.
func FetchUpdates(ctx context.Context, updates telegram.Updates) (map[string]any, error) {
	return From(ctx).FetchUpdates(ctx, updates)
}
