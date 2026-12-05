package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func newFetcher(t *testing.T, allowed ...string) (*Fetcher, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var nets []netip.Prefix
	for _, a := range allowed {
		nets = append(nets, netip.MustParsePrefix(a))
	}
	f, err := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		Dir: filepath.Join(dir, "blobs"), Allowed: nets, MaxSize: 1 << 20, Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, st
}

// serve starts a server on a given loopback address (127.0.0.2 stands
// for an allowed host, 127.0.0.1 for a forbidden one).
func serve(t *testing.T, addr string, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	l, err := net.Listen("tcp", addr+":0")
	if err != nil {
		t.Skipf("cannot listen on %s: %v", addr, err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchStoresImage(t *testing.T) {
	data := pngBytes(t)
	hits := 0
	srv := serve(t, "127.0.0.2", func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("User-Agent") != "heraut-image-fetcher" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	})
	f, st := newFetcher(t, "127.0.0.2/32")
	ctx := context.Background()

	sha, err := f.Fetch(ctx, srv.URL+"/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if !ValidHash(sha) {
		t.Fatalf("hash = %q", sha)
	}
	got, err := os.ReadFile(f.FilePath(sha))
	if err != nil || !bytes.Equal(got, data) {
		t.Errorf("file content differs: %v", err)
	}
	if b, err := st.BlobByHash(ctx, sha); err != nil || b.MIME != "image/png" || b.Size != int64(len(data)) {
		t.Errorf("blob = %+v, %v", b, err)
	}
	// Seen recently: not downloaded again.
	if sha2, err := f.Fetch(ctx, srv.URL+"/a.png"); err != nil || sha2 != sha || hits != 1 {
		t.Errorf("second fetch: %s, %v, hits=%d", sha2, err, hits)
	}
	// Same content from another URL: same blob.
	if sha3, err := f.Fetch(ctx, srv.URL+"/b.png"); err != nil || sha3 != sha {
		t.Errorf("same content: %s, %v", sha3, err)
	}
}

// TestFetchSSRF checks that images are never fetched from internal
// addresses, directly or through a redirect, nor when too large or not images.
func TestFetchSSRF(t *testing.T) {
	data := pngBytes(t)
	internal := serve(t, "127.0.0.1", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the internal server was contacted: %s", r.URL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	})
	big := bytes.Repeat([]byte{0}, 2<<20)
	public := serve(t, "127.0.0.2", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-internal":
			http.Redirect(w, r, internal.URL+"/secret.png", http.StatusFound)
		case "/to-metadata":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/to-file":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/big":
			w.Header().Set("Content-Type", "image/png")
			w.Write(append(append([]byte{}, data...), big...))
		case "/big-declared":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", "3000000")
			w.WriteHeader(200)
		case "/html-as-png":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, "<!doctype html><script>alert(1)</script>")
		case "/svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
		case "/png-as-html":
			w.Header().Set("Content-Type", "text/html")
			w.Write(data)
		case "/404":
			http.NotFound(w, r)
		case "/slow":
			time.Sleep(1500 * time.Millisecond)
			w.Header().Set("Content-Type", "image/png")
			w.Write(data)
		}
	})
	f, _ := newFetcher(t, "127.0.0.2/32")
	ctx := context.Background()

	cases := []struct {
		name string
		url  string
		want error // nil: any error
	}{
		{"loopback", internal.URL + "/x.png", ErrForbiddenAddress},
		{"localhost name", strings.Replace(internal.URL, "127.0.0.1", "localhost", 1) + "/x.png", ErrForbiddenAddress},
		{"private 10.x", "http://10.0.0.1/x.png", ErrForbiddenAddress},
		{"private 192.168.x", "http://192.168.1.1/x.png", ErrForbiddenAddress},
		{"cloud metadata", "http://169.254.169.254/latest/meta-data/", ErrForbiddenAddress},
		{"ipv6 loopback", "http://[::1]/x.png", ErrForbiddenAddress},
		{"ipv4-mapped ipv6", "http://[::ffff:127.0.0.1]/x.png", ErrForbiddenAddress},
		{"unspecified", "http://0.0.0.0/x.png", ErrForbiddenAddress},
		{"cgnat", "http://100.64.0.1/x.png", ErrForbiddenAddress},
		{"redirect to private", public.URL + "/to-internal", ErrForbiddenAddress},
		{"redirect to metadata", public.URL + "/to-metadata", ErrForbiddenAddress},
		{"redirect to file", public.URL + "/to-file", ErrBadURL},
		{"redirect loop", public.URL + "/loop", ErrRedirects},
		{"too large", public.URL + "/big", ErrTooLarge},
		{"too large (declared)", public.URL + "/big-declared", ErrTooLarge},
		{"html served as png", public.URL + "/html-as-png", ErrNotImage},
		{"svg", public.URL + "/svg", ErrNotImage},
		{"png served as html", public.URL + "/png-as-html", ErrNotImage},
		{"not found", public.URL + "/404", ErrStatus},
		{"timeout", public.URL + "/slow", nil},
		{"file scheme", "file:///etc/passwd", ErrBadURL},
		{"data scheme", "data:image/png;base64,AAAA", ErrBadURL},
		{"credentials", "http://user:pass@127.0.0.2/x.png", ErrBadURL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sha, err := f.Fetch(ctx, c.url)
			if err == nil {
				t.Fatalf("fetched %s", sha)
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
	entries, _ := os.ReadDir(f.dir)
	if len(entries) != 0 {
		t.Errorf("files left after refused downloads: %v", entries)
	}
}

func TestGuard(t *testing.T) {
	g := Guard{Allowed: []netip.Prefix{netip.MustParsePrefix("192.168.10.0/24")}}
	for _, ip := range []string{"8.8.8.8", "2606:4700:4700::1111", "192.168.10.5"} {
		if err := g.Check(netip.MustParseAddr(ip)); err != nil {
			t.Errorf("%s refused: %v", ip, err)
		}
	}
	for _, ip := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.100.100.100",
		"0.0.0.0", "255.255.255.255", "224.0.0.1", "::1", "fe80::1", "fc00::1", "fd12::1",
		"::ffff:10.0.0.1", "64:ff9b::a00:1", "2002:a00:1::1", "198.18.0.1",
	} {
		if err := g.Check(netip.MustParseAddr(ip)); !errors.Is(err, ErrForbiddenAddress) {
			t.Errorf("%s allowed", ip)
		}
	}
}

func TestPurge(t *testing.T) {
	data := pngBytes(t)
	srv := serve(t, "127.0.0.2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	})
	f, st := newFetcher(t, "127.0.0.2/32")
	ctx := context.Background()
	ch, _ := st.CreateChannel(ctx, store.NewChannel{Slug: "a", Name: "A"})

	sha, err := f.Fetch(ctx, srv.URL+"/a.png")
	if err != nil {
		t.Fatal(err)
	}
	stray := f.FilePath(strings.Repeat("0", 64))
	tmp := f.FilePath(".tmp-123")
	other := f.FilePath("README")
	for _, p := range []string{stray, tmp, other} {
		os.WriteFile(p, []byte("x"), 0o600)
	}
	old := time.Now().Add(-2 * PurgeGrace)
	for _, p := range []string{stray, tmp, other, f.FilePath(sha)} {
		os.Chtimes(p, old, old)
	}

	// Used by a message: kept.
	m, err := st.CreateMessage(ctx, store.NewMessage{ChannelID: ch.ID, Priority: store.PriorityNormal, Content: "x", Blobs: []string{sha}})
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * PurgeGrace)
	res, err := f.Purge(ctx, later)
	if err != nil || res.Blobs != 0 || res.Files != 2 {
		t.Errorf("purge = %+v, %v", res, err)
	}
	if _, err := os.Stat(f.FilePath(sha)); err != nil {
		t.Errorf("used blob deleted: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("foreign file deleted: %v", err)
	}

	// Message gone: the blob goes too.
	st.DeleteMessage(ctx, m.Message.ID)
	res, err = f.Purge(ctx, later)
	if err != nil || res.Blobs != 1 {
		t.Errorf("purge = %+v, %v", res, err)
	}
	if _, err := os.Stat(f.FilePath(sha)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("orphan file kept: %v", err)
	}
}

// TestFetchStorageFull: past MaxTotal, no new image is downloaded.
func TestFetchStorageFull(t *testing.T) {
	data := pngBytes(t)
	hits := 0
	srv := serve(t, "127.0.0.2", func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "image/png")
		w.Write(append(data, byte(hits))) // a new content each time
	})
	f, st := newFetcher(t, "127.0.0.2/32")
	f.maxTotal = int64(len(data)) + 1
	ctx := context.Background()
	if _, err := f.Fetch(ctx, srv.URL+"/a.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Fetch(ctx, srv.URL+"/b.png"); !errors.Is(err, ErrStorageFull) || hits != 1 {
		t.Errorf("over the bound: %v, hits=%d", err, hits)
	}
	if used, err := st.BlobsSize(ctx); err != nil || used != int64(len(data))+1 {
		t.Errorf("BlobsSize = %d, %v", used, err)
	}
}

// TestDownloadsShared: the bound of downloads holds across FetchAll calls.
func TestDownloadsShared(t *testing.T) {
	data := pngBytes(t)
	var mu sync.Mutex
	running, peak := 0, 0
	srv := serve(t, "127.0.0.2", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		running++
		peak = max(peak, running)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		running--
		mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	})
	f, _ := newFetcher(t, "127.0.0.2/32")
	var wg sync.WaitGroup
	for m := range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var urls []string
			for i := range 6 {
				urls = append(urls, fmt.Sprintf("%s/%d/%d.png", srv.URL, m, i))
			}
			f.FetchAll(context.Background(), urls)
		}()
	}
	wg.Wait()
	if peak > maxDownloads {
		t.Errorf("%d downloads at once, want %d at most", peak, maxDownloads)
	}
}

func TestLogURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://grafana.lan/render/d/x?apiKey=s3cret": "https://grafana.lan/…",
		"https://cdn.example.org":                      "https://cdn.example.org",
		"https://cdn.example.org/":                     "https://cdn.example.org",
		"https://u:p@cdn.example.org/a.png":            "https://cdn.example.org/…",
		"not a url":                                    "(invalid URL)",
	} {
		if got := LogURL(raw); got != want {
			t.Errorf("LogURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

// TestDownloadErrorHidesPath: a failed download's error names the host,
// not the path and query.
func TestDownloadErrorHidesPath(t *testing.T) {
	f, _ := newFetcher(t)
	_, err := f.Fetch(context.Background(), "http://127.0.0.1:1/render?apiKey=s3cret")
	if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "render") {
		t.Errorf("error = %v", err)
	}
}
