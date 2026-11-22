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
	"strings"
)

const (
	defaultListen  = ":8080"
	defaultDataDir = "/data"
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
}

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

	proxies, err := parseTrustedProxies(getenv("HERAUT_TRUSTED_PROXIES"))
	if err != nil {
		errs = append(errs, fmt.Errorf("HERAUT_TRUSTED_PROXIES: %w", err))
	}
	cfg.TrustedProxies = proxies

	if raw := getenv("HERAUT_LOG_LEVEL"); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(raw)); err != nil {
			errs = append(errs, fmt.Errorf("HERAUT_LOG_LEVEL: %w", err))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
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
	if u.Host == "" {
		return nil, errors.New("must be an absolute URL with a host")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return nil, errors.New("must use https (http is only allowed for localhost)")
		}
	default:
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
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

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// parseTrustedProxies accepts a comma-separated list of CIDRs or single IPs.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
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

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
