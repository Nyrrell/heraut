// Package update tells whether a newer release of heraut is out. Once a
// day, the server asks GitHub for the latest release (one GET, nothing
// sent but the request itself); HERAUT_UPDATE_CHECK=false turns it off.
// The clients show it on the version, in the sidebar.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LatestURL is GitHub's latest release of heraut (not a draft nor a
// pre-release).
const LatestURL = "https://api.github.com/repos/Nyrrell/heraut/releases/latest"

// Every is how often the check runs.
const Every = 24 * time.Hour

// Checker holds the latest release seen, if newer than the running one.
type Checker struct {
	current string
	url     string
	client  *http.Client
	log     *slog.Logger

	mu     sync.Mutex
	latest string
}

// New returns a checker for the running version. A build that is not a
// release (dev, a commit) never reports anything.
func New(current string, logger *slog.Logger) *Checker {
	return &Checker{current: current, url: LatestURL, client: &http.Client{Timeout: 15 * time.Second}, log: logger}
}

// Latest is the newer release's tag ("v0.7.7"), or "".
func (c *Checker) Latest() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.latest
}

// Run checks at once, then every interval, until ctx ends.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	if _, ok := parse(c.current); !ok {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := c.Check(ctx); err != nil && ctx.Err() == nil {
			c.log.Debug("update check", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Check asks for the latest release once.
func (c *Checker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "heraut/"+c.current)
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return err
	}
	newer := ""
	if Newer(rel.Tag, c.current) {
		newer = rel.Tag
		if c.Latest() != newer {
			c.log.Info("a newer release is out", "version", newer)
		}
	}
	c.mu.Lock()
	c.latest = newer
	c.mu.Unlock()
	return nil
}

// Newer reports whether release a is after release b, both "vX.Y.Z".
func Newer(a, b string) bool {
	va, ok1 := parse(a)
	vb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// parse reads "vX.Y.Z" (a release; not "v0.7.6-3-gabc", nor "dev").
func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if !strings.HasPrefix(v, "v") || len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
