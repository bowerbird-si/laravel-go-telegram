package telegram

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"
)

// DefaultBaseURI is the production Telegram Bot API base URI.
const DefaultBaseURI = "https://api.telegram.org"

// Endpoint is a validated Telegram Bot API base URI.
//
// Custom endpoints must use https, or http strictly on a numeric loopback IP
// address (127.0.0.0/8 or ::1 with no IPv6 zone) for local tests. Hostnames
// such as "localhost" are rejected over plain http. Userinfo, queries,
// fragments, whitespace, control characters, and "/bot..." path segments are
// always refused.
type Endpoint struct {
	base         string
	scheme       string
	host         string
	path         string
	loopbackHTTP bool
}

// DefaultEndpoint returns [Endpoint] configured for [DefaultBaseURI].
func DefaultEndpoint() Endpoint {
	return Endpoint{
		base:   DefaultBaseURI,
		scheme: "https",
		host:   "api.telegram.org",
	}
}

// ParseEndpoint validates raw and returns a canonical [Endpoint] with any
// trailing slash stripped. Error messages never echo raw.
func ParseEndpoint(raw string) (Endpoint, error) {
	if raw == "" {
		return Endpoint{}, &EndpointError{Reason: "must not be empty"}
	}
	for i := range len(raw) {
		c := raw[i]
		if c <= 0x20 || c == 0x7f {
			return Endpoint{}, &EndpointError{Reason: "must not contain whitespace or control characters"}
		}
	}
	if !strings.Contains(raw, "://") {
		return Endpoint{}, &EndpointError{Reason: "must include an explicit scheme (https:// or loopback http://)"}
	}
	if strings.ContainsAny(raw, "?#") {
		return Endpoint{}, &EndpointError{Reason: "must not contain query parameters or fragments"}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return Endpoint{}, &EndpointError{Reason: "malformed URL"}
	}
	if u.User != nil {
		return Endpoint{}, &EndpointError{Reason: "must not contain userinfo"}
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return Endpoint{}, &EndpointError{Reason: "must not contain query parameters or fragments"}
	}
	if u.Host == "" || u.Hostname() == "" {
		return Endpoint{}, &EndpointError{Reason: "must include a host"}
	}
	if port := u.Port(); port != "" {
		for i := range len(port) {
			if port[i] < '0' || port[i] > '9' {
				return Endpoint{}, &EndpointError{Reason: "port must be numeric"}
			}
		}
	}

	scheme := strings.ToLower(u.Scheme)
	loopbackHTTP := false
	switch scheme {
	case "https":
		// Allowed for any valid host.
	case "http":
		addr, parseErr := netip.ParseAddr(u.Hostname())
		if parseErr != nil || addr.Zone() != "" || addr.Is4In6() || !addr.IsLoopback() {
			return Endpoint{}, &EndpointError{Reason: "http is allowed only for numeric loopback IP addresses (127.0.0.0/8 or ::1)"}
		}
		loopbackHTTP = true
	default:
		return Endpoint{}, &EndpointError{Reason: "scheme must be https (or http on a numeric loopback IP)"}
	}

	if u.RawPath != "" || strings.ContainsAny(raw, "%\\") || strings.Contains(u.Path, "\\") {
		return Endpoint{}, &EndpointError{Reason: "path must not contain percent-encoding or backslashes"}
	}

	cleanPath := strings.TrimRight(u.Path, "/")
	if cleanPath != "" {
		for seg := range strings.SplitSeq(strings.TrimPrefix(cleanPath, "/"), "/") {
			if seg == "" || seg == "." || seg == ".." {
				return Endpoint{}, &EndpointError{Reason: "path contains invalid segments"}
			}
			if strings.HasPrefix(strings.ToLower(seg), "bot") {
				return Endpoint{}, &EndpointError{Reason: "base URI path must not contain /bot segments"}
			}
		}
	}

	canonicalHost := strings.ToLower(u.Host)
	canonicalBase := scheme + "://" + canonicalHost + cleanPath
	return Endpoint{
		base:         canonicalBase,
		scheme:       scheme,
		host:         canonicalHost,
		path:         cleanPath,
		loopbackHTTP: loopbackHTTP,
	}, nil
}

// BaseURI returns the canonical base URI without a trailing slash.
//
// PHP equivalent: Telegram::getApiBaseUri().
func (e Endpoint) BaseURI() string {
	if e.base == "" {
		return DefaultBaseURI
	}
	return e.base
}

// IsLoopbackHTTP reports whether e uses plain HTTP on a validated numeric
// loopback IP address.
func (e Endpoint) IsLoopbackHTTP() bool {
	return e.loopbackHTTP
}

// MethodURL validates token and method and builds `<base>/bot<token>/<method>`.
func (e Endpoint) MethodURL(token BotToken, method string) (string, error) {
	if token.IsZero() {
		return "", &ValidationError{
			Sentinel: ErrMissingToken,
			Message:  "You must provide your telegram bot token to make any API requests.",
		}
	}
	if err := ValidateMethodName(method); err != nil {
		return "", err
	}
	base := e.BaseURI()
	return base + "/bot" + token.ExposeSecret() + "/" + method, nil
}

// MatchesURL reports whether rawURL targets the same scheme, host, and base
// path prefix followed by "/bot" as e.
func (e Endpoint) MatchesURL(rawURL string) bool {
	eff := e
	if eff.base == "" {
		eff = DefaultEndpoint()
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if strings.ToLower(u.Scheme) != eff.scheme {
		return false
	}
	if strings.ToLower(u.Host) != eff.host {
		return false
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	prefix := eff.path + "/bot"
	return strings.HasPrefix(u.Path, prefix)
}

// String returns only scheme://host[:port], omitting custom path prefixes.
func (e Endpoint) String() string {
	if e.base == "" {
		return DefaultBaseURI
	}
	return e.scheme + "://" + e.host
}

// GoString returns the safe summary for %#v formatting.
func (e Endpoint) GoString() string {
	return e.String()
}

// Format writes the safe summary for every fmt verb.
func (e Endpoint) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(e.String()))
}

// LogValue implements [slog.LogValuer] with custom path segments omitted.
func (e Endpoint) LogValue() slog.Value {
	return slog.StringValue(e.String())
}

// ValidateMethodName validates that method matches ^[A-Za-z][A-Za-z0-9]{0,63}$.
func ValidateMethodName(method string) error {
	if len(method) == 0 || len(method) > 64 {
		return &ValidationError{
			Sentinel: ErrInvalidMethod,
			Message:  "Bot API method name must be 1-64 ASCII alphanumeric characters",
		}
	}
	c0 := method[0]
	if !((c0 >= 'a' && c0 <= 'z') || (c0 >= 'A' && c0 <= 'Z')) {
		return &ValidationError{
			Sentinel: ErrInvalidMethod,
			Message:  "Bot API method name must start with an ASCII letter",
		}
	}
	for i := 1; i < len(method); i++ {
		c := method[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return &ValidationError{
				Sentinel: ErrInvalidMethod,
				Message:  "Bot API method name must contain only ASCII letters and digits",
			}
		}
	}
	return nil
}
