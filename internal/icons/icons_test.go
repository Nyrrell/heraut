package icons

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		"mdi-server":            "mdi-server",
		" mdi-backup-restore ":  "mdi-backup-restore",
		"si-proxmox":            "si-proxmox",
		"sh-sonarr":             "sh-sonarr",
		"sh-sonarr.svg":         "sh-sonarr",
		"sonarr":                "sonarr",
		"home-assistant.png":    "home-assistant",
		"n8n":                   "n8n",
		"ok":                    "", // letters
		"OK":                    "",
		"🔥":                     "",
		"mdi-Server":            "",
		"mdi-":                  "",
		"mdi-a/b":               "",
		"si-proxmox.svg":        "", // only sh and dashboard-icons take an extension
		"Mon salon":             "",
		"../etc":                "",
		"sonarr.png.png":        "",
		"https://example.org/x": "",
	} {
		r, ok := Parse(in)
		got := ""
		if ok {
			got = r.String()
		}
		if got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
	if r, _ := Parse("si-docker"); !r.Mono() {
		t.Error("si is monochrome")
	}
	if r, _ := Parse("sonarr"); r.Mono() || r.Family != Dashboard {
		t.Errorf("sonarr: %+v", r)
	}
	if Normalize(" sh-gatus.webp ") != "sh-gatus" || Normalize(" 🔥 ") != "🔥" {
		t.Error("Normalize")
	}
}

type fakeCDN struct {
	mu    sync.Mutex
	files map[string][]byte
	calls map[string]int
	err   error
}

func (f *fakeCDN) Download(_ context.Context, url string, max int64, _ string) ([]byte, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[url]++
	if f.err != nil {
		return nil, "", f.err
	}
	data, ok := f.files[url]
	if !ok {
		return nil, "", &media.StatusError{Code: 403}
	}
	if int64(len(data)) > max {
		return nil, "", media.ErrTooLarge
	}
	return data, "", nil
}

func newService(t *testing.T) (*Service, *fakeCDN, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var png1 bytes.Buffer
	if err := png.Encode(&png1, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	cdn := &fakeCDN{calls: map[string]int{}, files: map[string][]byte{
		"https://cdn.test/npm/@mdi/svg/svg/server.svg":                 []byte(`<svg xmlns="http://www.w3.org/2000/svg" id="mdi-server" viewBox="0 0 24 24"><path d="M4,1H20V6H4Z" /></svg>`),
		"https://cdn.test/npm/simple-icons/icons/proxmox.svg":          []byte(`<svg role="img" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg"><title>Proxmox</title><path d="M4.9 1.8c-1.09.55 1 2z"/></svg>`),
		"https://cdn.test/npm/@mdi/svg/svg/evil.svg":                   []byte(`<svg viewBox="0 0 24 24"><path d="M0 0&quot;/><script>"/></svg>`),
		"https://cdn.test/gh/selfhst/icons/png/sonarr.png":             png1.Bytes(),
		"https://cdn.test/gh/homarr-labs/dashboard-icons/png/fake.png": []byte("<html>not a png</html>"),
	}}
	return New(st, cdn, "https://cdn.test/"), cdn, st
}

func TestEnsure(t *testing.T) {
	s, cdn, st := newService(t)
	ctx := context.Background()
	ref := func(n string) Ref {
		r, ok := Parse(n)
		if !ok {
			t.Fatalf("parse %s", n)
		}
		return r
	}

	ic, err := s.Get(ctx, ref("mdi-server"))
	if err != nil || ic.Kind != store.IconPath || string(ic.Data) != "M4,1H20V6H4Z" {
		t.Fatalf("mdi: %+v %v", ic, err)
	}
	if _, err := s.Get(ctx, ref("mdi-server")); err != nil {
		t.Fatal(err)
	}
	if n := cdn.calls["https://cdn.test/npm/@mdi/svg/svg/server.svg"]; n != 1 {
		t.Errorf("downloaded %d times, want once", n)
	}
	if ic, err := s.Get(ctx, ref("si-proxmox")); err != nil || ic.Kind != store.IconPath {
		t.Fatalf("si: %+v %v", ic, err)
	}
	if ic, err := s.Get(ctx, ref("sh-sonarr.png")); err != nil || ic.Kind != store.IconImage || ic.Ref != "sh-sonarr" {
		t.Fatalf("sh: %+v %v", ic, err)
	}

	for _, n := range []string{"mdi-nope", "mdi-evil", "fake"} {
		if err := s.Ensure(ctx, ref(n)); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: %v, want ErrUnknown", n, err)
		}
	}
	// An unknown icon is remembered for a while.
	s.Ensure(ctx, ref("mdi-nope"))
	if n := cdn.calls["https://cdn.test/npm/@mdi/svg/svg/nope.svg"]; n != 1 {
		t.Errorf("unknown icon downloaded %d times, want once", n)
	}
	if _, err := st.IconByRef(ctx, "mdi-evil"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a bad SVG is not kept: %v", err)
	}

	cdn.err = errors.New("network down")
	if err := s.Ensure(ctx, ref("mdi-other")); !errors.Is(err, ErrUnavailable) {
		t.Errorf("unreachable: %v", err)
	}
	if err := s.Ensure(ctx, ref("mdi-server")); err != nil {
		t.Errorf("a kept icon needs no network: %v", err)
	}
}

func TestSVG(t *testing.T) {
	got := string(SVG([]byte("M0 0H24")))
	if !strings.HasPrefix(got, "<svg") || !strings.Contains(got, `<path d="M0 0H24"/>`) {
		t.Error(got)
	}
}
