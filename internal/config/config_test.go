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
		"NOTIFIER_PUBLIC_URL": "https://notify.example.org/",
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
	if got := cfg.PublicURL.String(); got != "https://notify.example.org" {
		t.Errorf("PublicURL = %q, want trailing slash removed", got)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want none", cfg.TrustedProxies)
	}
}

func TestLoadAllSettings(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"NOTIFIER_LISTEN":          "127.0.0.1:9000",
		"NOTIFIER_PUBLIC_URL":      "https://notify.example.org",
		"NOTIFIER_DATA_DIR":        "/var/lib/notifier",
		"NOTIFIER_TRUSTED_PROXIES": "10.89.0.0/24, 192.168.1.10 ,fd00::1",
		"NOTIFIER_LOG_LEVEL":       "DEBUG",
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
		{"https://notify.example.org", ""},
		{"http://localhost:8080", ""},
		{"http://127.0.0.1:8080", ""},
		{"http://[::1]:8080", ""},
		{"", "required"},
		{"http://notify.example.org", "must use https"},
		{"ftp://notify.example.org", "unsupported scheme"},
		{"notify.example.org", "absolute URL"},
		{"https://notify.example.org/notifier", "must not contain a path"},
		{"https://notify.example.org/?a=b", "must not contain"},
		{"https://user:pass@notify.example.org", "must not contain"},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			_, err := Load(env(map[string]string{"NOTIFIER_PUBLIC_URL": tt.raw}))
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
		"NOTIFIER_LISTEN":          "no-port",
		"NOTIFIER_TRUSTED_PROXIES": "not-an-ip",
		"NOTIFIER_LOG_LEVEL":       "verbose",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"NOTIFIER_LISTEN", "NOTIFIER_PUBLIC_URL", "NOTIFIER_TRUSTED_PROXIES", "NOTIFIER_LOG_LEVEL"} {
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
