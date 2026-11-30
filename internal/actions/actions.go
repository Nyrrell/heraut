// Package actions runs the buttons of messages: an http action is a
// request heraut makes (a Home Assistant webhook, say), only to the hosts
// HERAUT_ACTION_HOSTS allows, so that a token able to post messages cannot
// make heraut call anything else on its network.
package actions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/lang"
	"github.com/nyrrell/heraut/internal/store"
)

// Timeout of a call.
const Timeout = 10 * time.Second

// Hosts are the allowed hosts: "host" (any port) or "host:port".
type Hosts []string

// Allows reports whether u may be called.
func (h Hosts) Allows(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	for _, e := range h {
		if e == host || e == net.JoinHostPort(host, port) {
			return true
		}
	}
	return false
}

// Runner calls http actions.
type Runner struct {
	Hosts  Hosts
	Client *http.Client
	// Lang is the language of the reasons Run gives (HERAUT_LANGUAGE):
	// they are stored with the button.
	Lang lang.Lang
}

// NewRunner returns a runner that follows no redirect (it could lead
// outside the allowed hosts).
func NewRunner(hosts Hosts, l lang.Lang) *Runner {
	return &Runner{Hosts: hosts, Lang: l, Client: &http.Client{
		Timeout:       Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ErrNotAllowed: the host is not (or no longer) in HERAUT_ACTION_HOSTS.
var ErrNotAllowed = errors.New("host not allowed")

// Run makes the call of a. It returns "" when it succeeded (a 2xx), else
// a short reason for the reader, in the server's language (r.Lang).
func (r *Runner) Run(ctx context.Context, a store.Action) string {
	u, err := url.Parse(a.URL)
	if err != nil || !r.Hosts.Allows(u) {
		return r.Lang.Pick("host not allowed", "hôte non autorisé") + " (HERAUT_ACTION_HOSTS)"
	}
	var body *strings.Reader
	if a.Body != "" {
		body = strings.NewReader(a.Body)
	}
	method := a.Method
	if method == "" {
		method = http.MethodPost
	}
	var req *http.Request
	if body != nil {
		req, err = http.NewRequestWithContext(ctx, method, a.URL, body)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, a.URL, nil)
	}
	if err != nil {
		return r.Lang.Pick("invalid request", "requête invalide")
	}
	req.Header.Set("User-Agent", "heraut-action")
	if body != nil && looksJSON(a.Body) {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}
	res, err := r.Client.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return fmt.Sprintf(r.Lang.Pick("no answer in %d s", "pas de réponse en %d s"), int(Timeout.Seconds()))
		}
		return r.Lang.Pick("unreachable", "injoignable")
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Sprintf("HTTP %d", res.StatusCode)
	}
	return ""
}

func looksJSON(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}
