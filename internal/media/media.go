// Package media downloads the images of incoming messages and keeps them
// on disk, so that clients never contact third parties (no IP leak, no
// tracking pixel), images work offline, and the CSP can be img-src 'self'.
//
// Downloads are the main SSRF surface of heraut: only http(s), only
// public addresses (checked on each connection, redirects included), at
// most 3 redirects, 10 s, 5 MB, and the content must really be a raster
// image (SVG is refused: it can carry scripts).
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

const (
	DefaultMaxSize = 5 << 20
	DefaultTimeout = 10 * time.Second
	maxRedirects   = 3
	cacheTTL       = time.Hour
	cacheMax       = 512
	// PathPrefix is where clients find blobs: PathPrefix + sha256.
	PathPrefix = "/api/v1/blobs/"
)

// Errors of a download, for the logs.
var (
	ErrBadURL      = errors.New("not an http(s) URL")
	ErrStatus      = errors.New("unexpected HTTP status")
	ErrTooLarge    = errors.New("image too large")
	ErrNotImage    = errors.New("not a supported image")
	ErrRedirects   = errors.New("too many redirects")
	ErrUnavailable = errors.New("image unavailable")
	ErrStorageFull = errors.New("image storage full (HERAUT_MEDIA_MAX_SIZE)")
)

// maxDownloads bounds the downloads running at once, across all messages:
// each holds up to MaxSize bytes in memory.
const maxDownloads = 4

// Allowed image types, as detected from the content (never from the
// sender's Content-Type alone).
var allowedTypes = map[string]bool{
	"image/png":                true,
	"image/jpeg":               true,
	"image/gif":                true,
	"image/webp":               true,
	"image/bmp":                true,
	"image/x-icon":             true,
	"image/vnd.microsoft.icon": true,
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidHash reports whether s looks like a blob name.
func ValidHash(s string) bool { return hashPattern.MatchString(s) }

// Options configure a Fetcher. Zero values take the defaults.
type Options struct {
	Dir     string // where files go (created if missing)
	Allowed []netip.Prefix
	MaxSize int64
	Timeout time.Duration
	// MaxTotal bounds the stored images, in bytes; 0: no bound.
	MaxTotal int64
}

// Fetcher downloads images and stores them.
type Fetcher struct {
	store    *store.Store
	log      *slog.Logger
	dir      string
	client   *http.Client
	maxSize  int64
	maxTotal int64
	slots    chan struct{} // maxDownloads

	mu    sync.Mutex
	cache map[string]cached // URL → recent result
}

type cached struct {
	sha   string
	until time.Time
}

// New returns a Fetcher storing files in opts.Dir.
func New(st *store.Store, logger *slog.Logger, opts Options) (*Fetcher, error) {
	if opts.MaxSize == 0 {
		opts.MaxSize = DefaultMaxSize
	}
	if opts.Timeout == 0 {
		opts.Timeout = DefaultTimeout
	}
	if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
		return nil, err
	}
	guard := Guard{Allowed: opts.Allowed}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: guard.Control}
	transport := &http.Transport{
		Proxy:                  nil, // a proxy would hide the real destination from the guard
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  opts.Timeout,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns:           8,
		IdleConnTimeout:        30 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   opts.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return ErrRedirects
			}
			return checkURL(req.URL)
		},
	}
	return &Fetcher{
		store: st, log: logger, dir: opts.Dir, client: client, maxSize: opts.MaxSize,
		maxTotal: opts.MaxTotal, slots: make(chan struct{}, maxDownloads),
		cache: map[string]cached{},
	}, nil
}

func checkURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: %s", ErrBadURL, LogURL(u.String()))
	}
	return nil
}

// LogURL is how an image URL is written to the logs: its scheme and host
// only. The path or query may carry a credential (a signed link, an API
// key); "/…" says that there was more.
func LogURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(invalid URL)"
	}
	s := u.Scheme + "://" + u.Host
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		s += "/…"
	}
	return s
}

// Path is the client path of a blob.
func Path(sha string) string { return PathPrefix + sha }

// HashFromPath returns the hash of a blob path, if it is one.
func HashFromPath(p string) (string, bool) {
	sha, ok := strings.CutPrefix(p, PathPrefix)
	return sha, ok && ValidHash(sha)
}

// FilePath is where a blob's content is on disk.
func (f *Fetcher) FilePath(sha string) string { return filepath.Join(f.dir, sha) }

// Fetch downloads an image and stores it; it returns its hash. A URL seen
// in the last hour is not downloaded again.
func (f *Fetcher) Fetch(ctx context.Context, raw string) (string, error) {
	if sha, ok := f.cached(ctx, raw); ok {
		return sha, nil
	}
	if f.maxTotal > 0 {
		used, err := f.store.BlobsSize(ctx)
		if err != nil {
			return "", err
		}
		if used >= f.maxTotal {
			return "", fmt.Errorf("%w: %d bytes stored", ErrStorageFull, used)
		}
	}
	data, declared, err := f.Download(ctx, raw, f.maxSize,
		"image/png,image/jpeg,image/gif,image/webp,image/*;q=0.8")
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(declared, "image/") {
		return "", fmt.Errorf("%w: Content-Type %q", ErrNotImage, declared)
	}
	detected := http.DetectContentType(data)
	if !allowedTypes[detected] {
		return "", fmt.Errorf("%w: content is %q", ErrNotImage, detected)
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	if err := f.write(sha, data); err != nil {
		return "", err
	}
	if err := f.store.AddBlob(ctx, store.Blob{SHA256: sha, MIME: detected, Size: int64(len(data))}); err != nil {
		return "", err
	}
	f.remember(raw, sha)
	return sha, nil
}

// StatusError is a download answered with another status than 200.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("%v: %d", ErrStatus, e.Code) }
func (e *StatusError) Unwrap() error { return ErrStatus }

// Download fetches raw with the same guards as Fetch (public addresses
// only, redirects, time) and returns at most max bytes of its body with
// its declared media type. It stores nothing and checks no content type:
// the caller does. At most maxDownloads run at once; the others wait,
// within ctx.
func (f *Fetcher) Download(ctx context.Context, raw string, max int64, accept string) ([]byte, string, error) {
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-ctx.Done():
		return nil, "", fmt.Errorf("%w: %v", ErrUnavailable, ctx.Err())
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	if err := checkURL(u); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	// Generic: nothing about the owner or the instance.
	req.Header.Set("User-Agent", "heraut-image-fetcher")
	req.Header.Set("Accept", accept)
	resp, err := f.client.Do(req)
	if err != nil {
		// The error repeats the URL (or a redirect's): logged, it would
		// show its path and query.
		var ue *url.Error
		if errors.As(err, &ue) {
			ue.URL = LogURL(ue.URL)
		}
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", &StatusError{Code: resp.StatusCode}
	}
	declared, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.ContentLength > max {
		return nil, "", fmt.Errorf("%w: %d bytes", ErrTooLarge, resp.ContentLength)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > max {
		return nil, "", fmt.Errorf("%w: more than %d bytes", ErrTooLarge, max)
	}
	return data, declared, nil
}

// write stores the content atomically; an existing file is kept (same
// hash, same content).
func (f *Fetcher) write(sha string, data []byte) error {
	dst := f.FilePath(sha)
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	tmp, err := os.CreateTemp(f.dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func (f *Fetcher) cached(ctx context.Context, raw string) (string, bool) {
	f.mu.Lock()
	c, ok := f.cache[raw]
	f.mu.Unlock()
	if !ok || time.Now().After(c.until) {
		return "", false
	}
	// The blob may have been purged since.
	if _, err := f.store.BlobByHash(ctx, c.sha); err != nil {
		return "", false
	}
	if _, err := os.Stat(f.FilePath(c.sha)); err != nil {
		return "", false
	}
	return c.sha, true
}

func (f *Fetcher) remember(raw, sha string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cache) >= cacheMax {
		clear(f.cache) // crude, but bounded
	}
	f.cache[raw] = cached{sha: sha, until: time.Now().Add(cacheTTL)}
}

// Result is the outcome of one URL in FetchAll.
type Result struct {
	SHA string
	Err error
}

// FetchAll downloads several URLs, each once, within the shared bound of
// downloads (maxDownloads).
func (f *Fetcher) FetchAll(ctx context.Context, urls []string) map[string]Result {
	unique := make(map[string]bool, len(urls))
	for _, u := range urls {
		unique[u] = true
	}
	out := make(map[string]Result, len(unique))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for u := range unique {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sha, err := f.Fetch(ctx, u)
			mu.Lock()
			out[u] = Result{SHA: sha, Err: err}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}
