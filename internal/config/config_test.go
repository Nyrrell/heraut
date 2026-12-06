package config

import (
	"log/slog"
	"net/netip"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HERAUT_PUBLIC_URL": "https://heraut.example.org/",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":8080" {
		t.Errorf("Listen = %q, want :8080", cfg.Listen)
	}
	if cfg.DataDir != "/data" {
		t.Errorf("DataDir = %q, want /data", cfg.DataDir)
	}
	if got := cfg.PublicURL.String(); got != "https://heraut.example.org" {
		t.Errorf("PublicURL = %q, want trailing slash removed", got)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want none", cfg.TrustedProxies)
	}
	if cfg.OIDC.Name != "" {
		t.Errorf("OIDC.Name = %q, want empty", cfg.OIDC.Name)
	}
	if cfg.Language != "en" {
		t.Errorf("Language = %q, want en", cfg.Language)
	}
	if cfg.MediaMaxSize != 2<<30 {
		t.Errorf("MediaMaxSize = %d, want 2 GiB", cfg.MediaMaxSize)
	}
	if !cfg.UpdateCheck {
		t.Error("UpdateCheck = false, want on by default")
	}
}

func TestUpdateCheck(t *testing.T) {
	cfg, err := Load(env(map[string]string{"HERAUT_PUBLIC_URL": "https://h.example", "HERAUT_UPDATE_CHECK": "false"}))
	if err != nil || cfg.UpdateCheck {
		t.Errorf("false: UpdateCheck = %v, %v", cfg.UpdateCheck, err)
	}
	_, err = Load(env(map[string]string{"HERAUT_PUBLIC_URL": "https://h.example", "HERAUT_UPDATE_CHECK": "nope"}))
	if err == nil || !strings.Contains(err.Error(), "HERAUT_UPDATE_CHECK") {
		t.Errorf("nope: err = %v", err)
	}
}

func TestParseSize(t *testing.T) {
	for raw, want := range map[string]int64{
		"0": 0, "1048576": 1 << 20, "500M": 500 << 20, "2G": 2 << 30, "2GiB": 2 << 30, "2 gb": 2 << 30, "1T": 1 << 40, "64k": 64 << 10,
	} {
		if got, err := parseSize(raw); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, bad := range []string{"", "G", "-1", "2X", "1.5G", "99999999999T"} {
		if _, err := parseSize(bad); err == nil {
			t.Errorf("parseSize(%q) accepted", bad)
		}
	}
}

func TestLoadAllSettings(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HERAUT_LISTEN":          "127.0.0.1:9000",
		"HERAUT_PUBLIC_URL":      "https://heraut.example.org",
		"HERAUT_DATA_DIR":        "/var/lib/heraut",
		"HERAUT_TRUSTED_PROXIES": "10.89.0.0/24, 192.168.1.10 ,fd00::1",
		"HERAUT_LOG_LEVEL":       "DEBUG",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.89.0.0/24"),
		netip.MustParsePrefix("192.168.1.10/32"),
		netip.MustParsePrefix("fd00::1/128"),
	}
	if len(cfg.TrustedProxies) != len(want) {
		t.Fatalf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
	for i := range want {
		if cfg.TrustedProxies[i] != want[i] {
			t.Errorf("TrustedProxies[%d] = %v, want %v", i, cfg.TrustedProxies[i], want[i])
		}
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
}

func TestLoadPublicURL(t *testing.T) {
	tests := []struct {
		raw     string
		wantErr string // empty means valid
	}{
		{"https://heraut.example.org", ""},
		{"http://localhost:8080", ""},
		{"http://127.0.0.1:8080", ""},
		{"http://[::1]:8080", ""},
		{"", "required"},
		{"http://heraut.example.org", "must use https"},
		{"ftp://heraut.example.org", "unsupported scheme"},
		{"heraut.example.org", "absolute URL"},
		{"https://heraut.example.org/heraut", "must not contain a path"},
		{"https://heraut.example.org/?a=b", "must not contain"},
		{"https://user:pass@heraut.example.org", "must not contain"},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			_, err := Load(env(map[string]string{"HERAUT_PUBLIC_URL": tt.raw}))
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tt.wantErr != "" && err == nil:
				t.Errorf("expected error containing %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	_, err := Load(env(map[string]string{
		"HERAUT_LISTEN":          "no-port",
		"HERAUT_TRUSTED_PROXIES": "not-an-ip",
		"HERAUT_LOG_LEVEL":       "verbose",
		"HERAUT_LANGUAGE":        "de",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"HERAUT_LISTEN", "HERAUT_PUBLIC_URL", "HERAUT_TRUSTED_PROXIES", "HERAUT_LOG_LEVEL", "HERAUT_LANGUAGE"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
}

func TestHealthcheckURL(t *testing.T) {
	tests := map[string]string{
		"":               "http://127.0.0.1:8080/healthz",
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"[::]:9000":      "http://127.0.0.1:9000/healthz",
		"10.0.0.5:8080":  "http://10.0.0.5:8080/healthz",
		"[fd00::1]:8080": "http://[fd00::1]:8080/healthz",
	}
	for listen, want := range tests {
		got, err := HealthcheckURL(listen)
		if err != nil {
			t.Errorf("HealthcheckURL(%q): %v", listen, err)
			continue
		}
		if got != want {
			t.Errorf("HealthcheckURL(%q) = %q, want %q", listen, got, want)
		}
	}
}

func TestLoadOIDC(t *testing.T) {
	base := map[string]string{"HERAUT_PUBLIC_URL": "https://heraut.example.org"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	full := map[string]string{
		"HERAUT_OIDC_ISSUER":          "https://auth.example.org/",
		"HERAUT_OIDC_CLIENT_ID":       "heraut",
		"HERAUT_OIDC_CLIENT_SECRET":   "s3cret",
		"HERAUT_OIDC_ALLOWED_SUBJECT": "uuid-1",
	}

	cfg, err := Load(env(base))
	if err != nil || cfg.OIDC.Enabled() {
		t.Fatalf("without OIDC: enabled=%v, err=%v", cfg.OIDC.Enabled(), err)
	}

	cfg, err = Load(env(with(full)))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.OIDC.Enabled() || cfg.OIDC.Issuer != "https://auth.example.org" || cfg.OIDC.AllowedSubject != "uuid-1" {
		t.Errorf("OIDC = %+v", cfg.OIDC)
	}

	pathIssuer := with(full)
	pathIssuer["HERAUT_OIDC_ISSUER"] = "https://example.org/authelia"
	if _, err := Load(env(pathIssuer)); err != nil {
		t.Errorf("issuer with a path: %v", err)
	}

	partial := with(map[string]string{"HERAUT_OIDC_ISSUER": "https://auth.example.org"})
	_, err = Load(env(partial))
	for _, want := range []string{"HERAUT_OIDC_CLIENT_ID", "HERAUT_OIDC_CLIENT_SECRET", "HERAUT_OIDC_ALLOWED_SUBJECT"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("partial config: err = %v, want mention of %s", err, want)
		}
	}

	plain := with(full)
	plain["HERAUT_OIDC_ISSUER"] = "http://auth.example.org"
	if _, err := Load(env(plain)); err == nil {
		t.Error("http issuer: want an error")
	}

	noIssuer := with(full)
	delete(noIssuer, "HERAUT_OIDC_ISSUER")
	if _, err := Load(env(noIssuer)); err == nil || !strings.Contains(err.Error(), "HERAUT_OIDC_ISSUER") {
		t.Errorf("missing issuer: err = %v", err)
	}
}

func TestParseHosts(t *testing.T) {
	got, err := parseHosts(" HA.lan:8123, nas.lan ,")
	if err != nil || strings.Join(got, "|") != "ha.lan:8123|nas.lan" {
		t.Errorf("got %v, %v", got, err)
	}
	for _, bad := range []string{"http://ha.lan", "ha.lan/x", "ha.lan:0", "ha.lan:x", "*.lan", "u@ha.lan"} {
		if _, err := parseHosts(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
