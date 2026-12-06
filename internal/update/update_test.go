package update

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"v0.7.7", "v0.7.6", true},
		{"v0.8.0", "v0.7.12", true},
		{"v0.7.10", "v0.7.9", true},
		{"v0.7.6", "v0.7.6", false},
		{"v0.7.5", "v0.7.6", false},
		{"v0.7.7", "dev", false},
		{"v0.7.7", "v0.7.6-3-gabc1234", false},
		{"v0.7.7-rc1", "v0.7.6", false},
		{"0.7.7", "v0.7.6", false},
	} {
		if got := Newer(tc.a, tc.b); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheck(t *testing.T) {
	tag := "v0.7.7"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "heraut/v0.7.6" {
			t.Errorf("User-Agent = %q", ua)
		}
		_, _ = io.WriteString(w, `{"tag_name": "`+tag+`", "name": "x"}`)
	}))
	defer srv.Close()
	c := New("v0.7.6", slog.New(slog.DiscardHandler))
	c.url = srv.URL
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.Latest(); got != "v0.7.7" {
		t.Errorf("Latest = %q, want v0.7.7", got)
	}
	// Once running it, nothing newer.
	tag = "v0.7.6"
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.Latest(); got != "" {
		t.Errorf("Latest = %q, want empty", got)
	}
	var nilChecker *Checker
	if nilChecker.Latest() != "" {
		t.Error("a nil checker reports a release")
	}
}
