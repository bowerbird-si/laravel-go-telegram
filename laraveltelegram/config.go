package laraveltelegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// Config holds the Laravel for Go Telegram settings. [New] reads TELEGRAM_*
// variables from the environment first, then applies any configure callbacks
// passed in code.
//
// PHP equivalent: config('services.telegram.*') / config('services.telegram-bot-api.*').
//
// String, GoString, Format, LogValue, MarshalText, and MarshalJSON redact bot
// tokens, TELEGRAM_BOTS entries, and custom base URIs so secrets never appear
// in logs or panic dumps.
type Config struct {
	// Token is the default Telegram bot token (TELEGRAM_BOT_TOKEN, falling back
	// to TELEGRAM_TOKEN when unset or blank). Prefer [Config.SetToken] when
	// configuring from a raw string in code.
	Token telegram.BotToken

	// Bots registers additional named bots selected via builder .Bot(name) for
	// queued multi-bot delivery. Entries set here override entries parsed from
	// TELEGRAM_BOTS.
	Bots map[string]telegram.BotToken

	// BaseURI overrides the Telegram Bot API base URI (TELEGRAM_BASE_URI,
	// default [telegram.DefaultBaseURI]). Must be https, or http on a numeric
	// loopback IP.
	BaseURI string

	// Timeout bounds one HTTP request to Telegram (TELEGRAM_TIMEOUT, default
	// 30s). Accepts Go durations (e.g. "30s") or positive integer seconds ("30").
	Timeout time.Duration

	// ConnectTimeout bounds establishing a TCP/TLS connection
	// (TELEGRAM_CONNECT_TIMEOUT, default 10s). Accepts Go durations or positive
	// integer seconds.
	ConnectTimeout time.Duration

	// HTTPClient overrides the HTTP client used by generated [*telegram.Client]
	// instances (with redirects always disabled).
	HTTPClient *http.Client

	// Sleeper overrides the sleep function used for 429 retries and inter-chunk
	// pauses in generated [*telegram.Client] instances.
	Sleeper func(context.Context, time.Duration) error

	// Sender replaces the default [telegram.Sender] (for example a custom
	// sender or [*telegramtest.Fake] in tests). Test fakes are refused in
	// APP_ENV=production.
	Sender telegram.Sender

	// NamedSenders replaces individual named bot senders with custom
	// [telegram.Sender] implementations. Test fakes are refused in production.
	NamedSenders map[string]telegram.Sender

	// Unexported fields track raw env entries and parse errors without echoing
	// any secret values.
	botsEnv []string
	envErr  error
}

func defaultConfig() Config {
	return Config{
		BaseURI:        telegram.DefaultBaseURI,
		Timeout:        telegram.DefaultTimeout,
		ConnectTimeout: telegram.DefaultConnectTimeout,
	}
}

// SetToken validates raw and assigns [Config.Token]. Invalid token errors are
// recorded on c without echoing raw and returned during [Package.Register].
func (c *Config) SetToken(raw string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		c.Token = telegram.BotToken{}
		return
	}
	tok, err := telegram.NewBotToken(trimmed)
	if err != nil {
		c.envErr = errors.Join(c.envErr, fmt.Errorf("TELEGRAM_BOT_TOKEN: %w", err))
		return
	}
	c.Token = tok
}

// SetBot validates name and rawToken and adds a named bot to [Config.Bots].
// Errors never echo rawToken.
func (c *Config) SetBot(name, rawToken string) {
	if !isValidBotName(name) {
		c.envErr = errors.Join(c.envErr, errors.New("TELEGRAM_BOTS: invalid bot name"))
		return
	}
	tok, err := telegram.NewBotToken(strings.TrimSpace(rawToken))
	if err != nil {
		c.envErr = errors.Join(c.envErr, fmt.Errorf("TELEGRAM_BOTS[%s]: %w", name, err))
		return
	}
	if c.Bots == nil {
		c.Bots = make(map[string]telegram.BotToken)
	}
	c.Bots[name] = tok
}

func (c *Config) readFrom(env *config.Env) {
	if env == nil {
		return
	}
	// Read secrets with raw Lookup so typed env parsers can never echo tokens.
	rawToken := ""
	if v, ok := env.Lookup("TELEGRAM_BOT_TOKEN"); ok && strings.TrimSpace(v) != "" {
		rawToken = strings.TrimSpace(v)
	} else if v, ok := env.Lookup("TELEGRAM_TOKEN"); ok && strings.TrimSpace(v) != "" {
		rawToken = strings.TrimSpace(v)
	}
	if rawToken != "" {
		tok, err := telegram.NewBotToken(rawToken)
		if err != nil {
			c.envErr = errors.Join(c.envErr, fmt.Errorf("TELEGRAM_BOT_TOKEN: %w", err))
		} else {
			c.Token = tok
		}
	}

	if raw, ok := env.Lookup("TELEGRAM_BOTS"); ok && strings.TrimSpace(raw) != "" {
		parts := strings.Split(raw, ",")
		entries := make([]string, 0, len(parts))
		for _, part := range parts {
			entries = append(entries, strings.TrimSpace(part))
		}
		c.botsEnv = entries
	}

	if raw, ok := env.Lookup("TELEGRAM_BASE_URI"); ok && strings.TrimSpace(raw) != "" {
		c.BaseURI = strings.TrimSpace(raw)
	}

	if raw, ok := env.Lookup("TELEGRAM_TIMEOUT"); ok && strings.TrimSpace(raw) != "" {
		d, err := parsePositiveTimeout(raw)
		if err != nil {
			c.envErr = errors.Join(c.envErr, fmt.Errorf("TELEGRAM_TIMEOUT: %w", err))
		} else {
			c.Timeout = d
		}
	}

	if raw, ok := env.Lookup("TELEGRAM_CONNECT_TIMEOUT"); ok && strings.TrimSpace(raw) != "" {
		d, err := parsePositiveTimeout(raw)
		if err != nil {
			c.envErr = errors.Join(c.envErr, fmt.Errorf("TELEGRAM_CONNECT_TIMEOUT: %w", err))
		} else {
			c.ConnectTimeout = d
		}
	}
}

func parsePositiveTimeout(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if secs, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if secs <= 0 {
			return 0, errors.New("must be above zero")
		}
		d := time.Duration(secs) * time.Second
		if d/time.Second != time.Duration(secs) {
			return 0, errors.New("duration overflows")
		}
		return d, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d <= 0 {
		return 0, errors.New("must be a positive duration above zero (such as 30s or 30)")
	}
	return d, nil
}

func isValidBotName(name string) bool {
	if len(name) == 0 || len(name) > 64 {
		return false
	}
	for i := range len(name) {
		b := name[i]
		ok := (b >= 'a' && b <= 'z') ||
			(b >= 'A' && b <= 'Z') ||
			(b >= '0' && b <= '9') ||
			b == '-' || b == '_' || b == '.'
		if !ok {
			return false
		}
	}
	return true
}

func parseBotEnvEntry(entry string) (string, telegram.BotToken, error) {
	name, rawTok, ok := strings.Cut(entry, "=")
	if !ok {
		return "", telegram.BotToken{}, errors.New("expected name=token entry")
	}
	name = strings.TrimSpace(name)
	rawTok = strings.TrimSpace(rawTok)
	if !isValidBotName(name) {
		return "", telegram.BotToken{}, errors.New("invalid bot name")
	}
	tok, err := telegram.NewBotToken(rawTok)
	if err != nil {
		return "", telegram.BotToken{}, fmt.Errorf("bot %q: %w", name, err)
	}
	return name, tok, nil
}

func (c Config) baseURISummary() string {
	if c.BaseURI == "" || c.BaseURI == telegram.DefaultBaseURI {
		return telegram.DefaultBaseURI
	}
	return "custom endpoint (TELEGRAM_BASE_URI)"
}

func (c Config) botNames() []string {
	if len(c.Bots) == 0 && len(c.NamedSenders) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(c.Bots)+len(c.NamedSenders))
	for name := range c.Bots {
		seen[name] = struct{}{}
	}
	for name := range c.NamedSenders {
		seen[name] = struct{}{}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// String formats c without exposing bot tokens, TELEGRAM_BOTS values, or
// custom base URIs.
func (c Config) String() string {
	tokState := "unset"
	if !c.Token.IsZero() {
		tokState = "set"
	} else if c.Sender != nil {
		tokState = "custom-sender"
	}
	return fmt.Sprintf(
		"laraveltelegram.Config{Token:%s, Bots:%v, BaseURI:%s, Timeout:%s, ConnectTimeout:%s}",
		tokState,
		c.botNames(),
		c.baseURISummary(),
		c.Timeout,
		c.ConnectTimeout,
	)
}

// GoString formats c safely without revealing secrets.
func (c Config) GoString() string { return c.String() }

// Format writes the redacted config summary for every fmt verb.
func (c Config) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(c.String())) }

// LogValue implements [slog.LogValuer] with all secrets redacted.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

// MarshalText implements [encoding.TextMarshaler] with secrets redacted.
func (c Config) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

// MarshalJSON implements [json.Marshaler] with secrets redacted.
func (c Config) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }
