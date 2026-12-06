// Package config loads heraut's configuration from environment variables.
//
// Every setting has the HERAUT_ prefix. Load never reads the process
// environment directly: it takes a getenv function so tests can pass a map.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/nyrrell/heraut/internal/lang"
)

const (
	defaultListen  = ":8080"
	defaultDataDir = "/data"
	// DefaultMediaMaxSize bounds the downloaded images on disk.
	DefaultMediaMaxSize = 2 << 30
)

// Config is the validated runtime configuration.
type Config struct {
	// Listen is the TCP address the HTTP server binds to, e.g. ":8080".
	Listen string
	// PublicURL is the external HTTPS URL users and scripts reach heraut at.
	// It has no trailing slash and no path.
	PublicURL *url.URL
	// DataDir holds the database, cached images and VAPID keys.
	DataDir string
	// TrustedProxies lists the reverse proxies whose X-Forwarded-For header
	// is believed when resolving the client IP.
	TrustedProxies []netip.Prefix
	// LogLevel is the minimum level written to the logs.
	LogLevel slog.Level
	// ImageAllowedNets are networks heraut may download images from even
	// though they are private (a LAN with internal services). By default
	// only public addresses are contacted (HERAUT_IMAGE_ALLOWED_NETS).
	ImageAllowedNets []netip.Prefix
	// MediaMaxSize bounds the disk space of the downloaded images, in
	// bytes; past it, new images are not downloaded (shown unavailable).
	// 0: no bound (HERAUT_MEDIA_MAX_SIZE, 2 GiB by default).
	MediaMaxSize int64
	// VAPIDContact is the "sub" of the VAPID JWT, seen by push services
	// (Google, Mozilla): a neutral mailto: or https: URL, not a personal
	// address (HERAUT_VAPID_CONTACT).
	VAPIDContact string
	// ActionHosts are the hosts the buttons of messages may call ("host"
	// for any port, or "host:port"), lowercase (HERAUT_ACTION_HOSTS).
	// Empty: no http action.
	ActionHosts []string
	// Language is the language of the texts heraut stores itself: the
	// "Done: …" follow-up of a button, the reasons a button failed
	// (HERAUT_LANGUAGE, en by default). Pages and notifications follow
	// each browser or phone instead.
	Language lang.Lang
	// UpdateCheck: once a day, ask GitHub whether a newer release is out,
	// shown on the version in the clients (HERAUT_UPDATE_CHECK, on by
	// default).
	UpdateCheck bool
	// OIDC is the login through an OpenID Connect provider. When it is not configured, only
	// the rescue login link (heraut admin login-link) can open a session.
	OIDC OIDC
}

// OIDC configures the OpenID Connect client (HERAUT_OIDC_*).
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// AllowedSubject is the "sub" claim of the only account let in.
	AllowedSubject string
	// Name names the provider on the login button ("Log in with
	// Authelia"); empty, the button says "Log in" (HERAUT_OIDC_NAME).
	Name string
}

// Enabled reports whether OIDC login is configured.
func (o OIDC) Enabled() bool {
	return o.Issuer != ""
}

// DefaultVAPIDContact names no one (.invalid is a reserved domain).
const DefaultVAPIDContact = "mailto:push@heraut.invalid"

// Load reads and validates the configuration. It reports every invalid
// setting at once rather than stopping at the first one.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Listen:  valueOr(getenv("HERAUT_LISTEN"), defaultListen),
		DataDir: DataDir(getenv),
	}

	var errs []error

	if _, _, err := net.SplitHostPort(cfg.Listen); err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_LISTEN: %w", err))
	}

	publicURL, err := parsePublicURL(getenv("HERAUT_PUBLIC_URL"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_PUBLIC_URL: %w", err))
	}
	cfg.PublicURL = publicURL

	proxies, err := parseNets(getenv("HERAUT_TRUSTED_PROXIES"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_TRUSTED_PROXIES: %w", err))
	}
	cfg.TrustedProxies = proxies

	imageNets, err := parseNets(getenv("HERAUT_IMAGE_ALLOWED_NETS"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_IMAGE_ALLOWED_NETS: %w", err))
	}
	cfg.ImageAllowedNets = imageNets

	cfg.MediaMaxSize = DefaultMediaMaxSize
	if raw := getenv("HERAUT_MEDIA_MAX_SIZE"); raw != "" {
		n, err := parseSize(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("HERAUT_MEDIA_MAX_SIZE: %w", err))
		}
		cfg.MediaMaxSize = n
	}

	hosts, err := parseHosts(getenv("HERAUT_ACTION_HOSTS"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_ACTION_HOSTS: %w", err))
	}
	cfg.ActionHosts = hosts

	cfg.VAPIDContact = DefaultVAPIDContact
	if raw := getenv("HERAUT_VAPID_CONTACT"); raw != "" {
		if !strings.HasPrefix(raw, "mailto:") && !strings.HasPrefix(raw, "https://") {
			errs = append(errs, errors.New("HERAUT_VAPID_CONTACT: must start with mailto: or https://"))
		}
		cfg.VAPIDContact = raw
	}

	language, err := lang.Parse(getenv("HERAUT_LANGUAGE"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_LANGUAGE: %w", err))
	}
	cfg.Language = language

	cfg.UpdateCheck = true
	if raw := getenv("HERAUT_UPDATE_CHECK"); raw != "" {
		on, err := strconv.ParseBool(raw)
		if err != nil {
			errs = append(errs, errors.New("HERAUT_UPDATE_CHECK: expected true or false"))
		}
		cfg.UpdateCheck = on || err != nil
	}

	if raw := getenv("HERAUT_LOG_LEVEL"); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(raw)); err != nil {
			errs = append(errs, fmt.Errorf("HERAUT_LOG_LEVEL: %w", err))
		}
	}

	cfg.OIDC = OIDC{
		Issuer:         strings.TrimSuffix(getenv("HERAUT_OIDC_ISSUER"), "/"),
		ClientID:       getenv("HERAUT_OIDC_CLIENT_ID"),
		ClientSecret:   getenv("HERAUT_OIDC_CLIENT_SECRET"),
		Name:           strings.TrimSpace(getenv("HERAUT_OIDC_NAME")),
		AllowedSubject: getenv("HERAUT_OIDC_ALLOWED_SUBJECT"),
	}
	errs = append(errs, validateOIDC(cfg.OIDC)...)

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// parseHosts reads a comma-separated list of "host" or "host:port".
func parseHosts(raw string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		h := strings.ToLower(strings.TrimSpace(part))
		if h == "" {
			continue
		}
		host := h
		if hp, port, err := net.SplitHostPort(h); err == nil {
			n, perr := strconv.Atoi(port)
			if perr != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("%q: bad port", part)
			}
			host = hp
		}
		if host == "" || strings.ContainsAny(host, "/@?#* ") {
			return nil, fmt.Errorf("%q: expected a host or host:port, without scheme or path", strings.TrimSpace(part))
		}
		out = append(out, h)
	}
	return out, nil
}

// validateOIDC requires every setting once the issuer is set, so that a
// half-configured login fails at startup rather than at the first login.
func validateOIDC(o OIDC) []error {
	set := o.Issuer != "" || o.ClientID != "" || o.ClientSecret != "" || o.AllowedSubject != ""
	if !set {
		return nil
	}
	var errs []error
	if o.Issuer == "" {
		errs = append(errs, errors.New("HERAUT_OIDC_ISSUER: required when another HERAUT_OIDC_* setting is set"))
	} else if err := checkIssuer(o.Issuer); err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_OIDC_ISSUER: %w", err))
	}
	for name, v := range map[string]string{
		"HERAUT_OIDC_CLIENT_ID":       o.ClientID,
		"HERAUT_OIDC_CLIENT_SECRET":   o.ClientSecret,
		"HERAUT_OIDC_ALLOWED_SUBJECT": o.AllowedSubject,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s: required when HERAUT_OIDC_ISSUER is set", name))
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return errs
}

// parsePublicURL requires an absolute https URL without path, query or
// fragment. Plain http is accepted only for loopback hosts, for local
// development: heraut must never be exposed without TLS.
func parsePublicURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, errors.New("required (e.g. https://heraut.example.org)")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := checkSchemeAndHost(u); err != nil {
		return nil, err
	}
	if strings.TrimSuffix(u.Path, "/") != "" {
		return nil, errors.New("must not contain a path: heraut is served at the root of its domain")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("must not contain credentials, a query or a fragment")
	}
	u.Path = ""
	return u, nil
}

// checkSchemeAndHost requires an absolute https URL; plain http is
// accepted only for loopback hosts (local development and tests).
func checkSchemeAndHost(u *url.URL) error {
	if u.Host == "" {
		return errors.New("must be an absolute URL with a host")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return errors.New("must use https (http is only allowed for localhost)")
		}
	default:
		return fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	return nil
}

// checkIssuer validates an OIDC issuer URL. Unlike the public URL, it may
// have a path.
func checkIssuer(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if err := checkSchemeAndHost(u); err != nil {
		return err
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return errors.New("must not contain credentials, a query or a fragment")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// parseNets accepts a comma-separated list of CIDRs or single IPs.
func parseNets(raw string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, err
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

// DataDir returns HERAUT_DATA_DIR or its default. The admin commands only
// need this setting, so they do not go through Load.
func DataDir(getenv func(string) string) string {
	return valueOr(getenv("HERAUT_DATA_DIR"), defaultDataDir)
}

// HealthcheckURL returns the local URL the healthcheck command should probe
// for a given listen address. A wildcard or empty host becomes 127.0.0.1.
func HealthcheckURL(listen string) (string, error) {
	listen = valueOr(listen, defaultListen)
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}

// parseSize reads a size in bytes, with an optional binary unit: "500M",
// "2G", "2GiB", "1048576". 0 is allowed.
func parseSize(raw string) (int64, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimSuffix(strings.TrimSuffix(s, "B"), "I")
	shift := 0
	if s != "" {
		if i := strings.IndexByte("KMGT", s[len(s)-1]); i >= 0 {
			shift = 10 * (i + 1)
			s = strings.TrimSpace(s[:len(s)-1])
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || n > (1<<62)>>shift {
		return 0, fmt.Errorf("%q is not a size (a number of bytes, or with K, M, G or T)", raw)
	}
	return n << shift, nil
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// ImageNets reads HERAUT_IMAGE_ALLOWED_NETS alone, for commands that
// download images without the rest of the server configuration.
func ImageNets(getenv func(string) string) ([]netip.Prefix, error) {
	return parseNets(getenv("HERAUT_IMAGE_ALLOWED_NETS"))
}
