package laraveltelegram

import (
	"errors"
	"fmt"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-telegram"
)

type testFakeMarker interface {
	IsTelegramTestFake() bool
}

// Package installs Telegram notifications in a Laravel for Go application:
// the [*Service] and the "telegram" notification [Channel].
//
// Its zero value installs the defaults. Package is immutable: [Package.Register]
// builds fresh state for each application, so one Package value can be shared
// across applications and parallel tests.
//
// PHP equivalent: NotificationChannels\Telegram\TelegramServiceProvider.
type Package struct {
	configure []func(cfg *Config)
}

// New returns the Laravel package. Each configure callback modifies [Config]
// after reading TELEGRAM_* variables from the environment:
//
//	laravel.Options{
//		Packages: []laravel.Package{
//			laraveltelegram.New(func(cfg *laraveltelegram.Config) {
//				cfg.Timeout = 15 * time.Second
//			}),
//		},
//	}
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register installs the Telegram service and "telegram" notification channel
// on app. Returning an error stops the application from booting.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laraveltelegram: package is nil: create it with New")
	}
	cfg := defaultConfig()
	cfg.readFrom(app.Env())
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	svc, err := buildService(cfg, app.Config().App.Env)
	if err != nil {
		return fmt.Errorf("laraveltelegram: %w", err)
	}

	app.Services(svc)
	app.NotificationChannels(Channel)
	return nil
}

func buildService(cfg Config, env config.Environment) (*Service, error) {
	if cfg.envErr != nil {
		return nil, cfg.envErr
	}
	if cfg.Timeout <= 0 {
		return nil, errors.New("TELEGRAM_TIMEOUT must be above zero")
	}
	if cfg.ConnectTimeout <= 0 {
		return nil, errors.New("TELEGRAM_CONNECT_TIMEOUT must be above zero")
	}

	ep, err := telegram.ParseEndpoint(cfg.BaseURI)
	if err != nil {
		return nil, fmt.Errorf("TELEGRAM_BASE_URI: %w", err)
	}

	// Validate TELEGRAM_BOTS syntax in every environment without echoing tokens.
	envBots := make(map[string]telegram.BotToken, len(cfg.botsEnv))
	for _, rawEntry := range cfg.botsEnv {
		if rawEntry == "" {
			return nil, errors.New("TELEGRAM_BOTS contains an empty entry: expected comma-separated name=token entries")
		}
		name, tok, parseErr := parseBotEnvEntry(rawEntry)
		if parseErr != nil {
			return nil, fmt.Errorf("TELEGRAM_BOTS: %w", parseErr)
		}
		envBots[name] = tok
	}

	for name, tok := range cfg.Bots {
		if !isValidBotName(name) {
			return nil, errors.New("named bot has an invalid name")
		}
		if tok.IsZero() {
			return nil, fmt.Errorf("named bot %q must have a non-empty token", name)
		}
	}

	production := env == config.Production
	if production {
		if isTestFake(cfg.Sender) {
			return nil, errors.New("a testing fake cannot be installed in production")
		}
		if tc, ok := cfg.Sender.(*telegram.Client); ok && !tc.HasToken() {
			return nil, fmt.Errorf("default Telegram client has no bot token configured in production: %w", telegram.ErrMissingToken)
		}
		for name, s := range cfg.NamedSenders {
			if isTestFake(s) {
				return nil, fmt.Errorf("named bot %q cannot use a testing fake in production", name)
			}
			if tc, ok := s.(*telegram.Client); ok && !tc.HasToken() {
				return nil, fmt.Errorf("named bot %q client has no bot token configured in production: %w", name, telegram.ErrMissingToken)
			}
		}
	}
	buildClient := func(tok telegram.BotToken) (*telegram.Client, error) {
		opts := []telegram.ClientOption{
			telegram.WithEndpoint(ep),
			telegram.WithTimeout(cfg.Timeout),
			telegram.WithConnectTimeout(cfg.ConnectTimeout),
		}
		if cfg.HTTPClient != nil {
			opts = append(opts, telegram.WithHTTPClient(cfg.HTTPClient))
		}
		if cfg.Sleeper != nil {
			opts = append(opts, telegram.WithSleeper(cfg.Sleeper))
		}
		return telegram.NewClientWithToken(tok, opts...)
	}

	svc := &Service{
		env:      env,
		endpoint: ep,
		named:    make(map[string]senderEntry),
	}

	switch {
	case cfg.Sender != nil:
		svc.defaultEntry = senderEntry{sender: cfg.Sender}
	case cfg.Token.IsZero():
		missingErr := &telegram.ValidationError{
			Sentinel: telegram.ErrMissingToken,
			Message:  "You must provide your telegram bot token to make any API requests.",
		}
		if production {
			return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN is not set: %w", missingErr)
		}
		// Outside production, construct a tokenless client so per-message
		// .Token(...) overrides still work while default sends fail cleanly
		// with ErrMissingToken.
		client, clientErr := buildClient(telegram.BotToken{})
		if clientErr != nil {
			return nil, clientErr
		}
		svc.defaultEntry = senderEntry{sender: client, err: missingErr}
	default:
		client, clientErr := buildClient(cfg.Token)
		if clientErr != nil {
			return nil, clientErr
		}
		svc.defaultEntry = senderEntry{sender: client}
	}

	// Build named bots from TELEGRAM_BOTS, then overlay code-configured Bots
	// and NamedSenders.
	for name, tok := range envBots {
		client, clientErr := buildClient(tok)
		if clientErr != nil {
			return nil, clientErr
		}
		svc.named[name] = senderEntry{sender: client}
	}
	for name, tok := range cfg.Bots {
		client, clientErr := buildClient(tok)
		if clientErr != nil {
			return nil, clientErr
		}
		svc.named[name] = senderEntry{sender: client}
	}
	for name, custom := range cfg.NamedSenders {
		if !isValidBotName(name) {
			return nil, errors.New("named sender has an invalid name")
		}
		if custom == nil {
			return nil, fmt.Errorf("named sender %q must not be nil", name)
		}
		svc.named[name] = senderEntry{sender: custom}
	}

	return svc, nil
}

func isTestFake(s telegram.Sender) bool {
	if s == nil {
		return false
	}
	m, ok := s.(testFakeMarker)
	return ok && m.IsTelegramTestFake()
}
