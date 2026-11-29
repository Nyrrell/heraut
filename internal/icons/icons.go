// Package icons resolves icon names of public sets, written as in
// Homepage (gethomepage.dev): mdi-server (Material Design Icons),
// si-proxmox (Simple Icons), sh-sonarr (selfh.st icons) and sonarr
// (dashboard-icons). The server downloads each icon once from jsDelivr and
// keeps it in the database, so that clients never contact the CDN.
//
// mdi and si icons are monochrome SVGs: only their path is kept (no SVG
// markup, so nothing that could run), and clients tint it. sh and
// dashboard-icons are colour logos: their PNG version is kept.
package icons

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
)

// Families.
const (
	MDI       = "mdi"
	Simple    = "si"
	Selfhst   = "sh"
	Dashboard = "dashboard"
)

// DefaultBase is where the sets are downloaded from.
const DefaultBase = "https://cdn.jsdelivr.net"

const (
	maxSVG    = 64 << 10
	maxPNG    = 1 << 20
	maxPath   = 32 << 10
	missTTL   = 10 * time.Minute
	missMax   = 1024
	fetchTime = 10 * time.Second
)

// Errors of Ensure.
var (
	ErrUnknown     = errors.New("no such icon")
	ErrUnavailable = errors.New("icon set unreachable")
)

var (
	namePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	extPattern  = regexp.MustCompile(`\.(?:png|svg|webp)$`)
)

// Ref is a parsed icon name.
type Ref struct {
	Family string
	Name   string
}

// String is the canonical form, as stored: mdi-server, sh-sonarr, sonarr.
func (r Ref) String() string {
	if r.Family == Dashboard {
		return r.Name
	}
	return r.Family + "-" + r.Name
}

// Mono reports whether the icon is a monochrome path (tinted by clients).
func (r Ref) Mono() bool { return r.Family == MDI || r.Family == Simple }

// Parse reads an icon name. Anything else (an emoji, letters, a word with
// capitals or spaces) is not one. A file extension, as Homepage allows
// for sh and dashboard-icons, is accepted and dropped: the PNG is used.
// A dashboard-icons name has at least 3 characters, so that 1 or 2
// letters stay letters.
func Parse(s string) (Ref, bool) {
	s = strings.TrimSpace(s)
	for _, fam := range []string{MDI, Simple, Selfhst} {
		name, ok := strings.CutPrefix(s, fam+"-")
		if !ok {
			continue
		}
		if fam == Selfhst {
			name = extPattern.ReplaceAllString(name, "")
		}
		if namePattern.MatchString(name) {
			return Ref{Family: fam, Name: name}, true
		}
		return Ref{}, false
	}
	name := extPattern.ReplaceAllString(s, "")
	if len(name) >= 3 && namePattern.MatchString(name) {
		return Ref{Family: Dashboard, Name: name}, true
	}
	return Ref{}, false
}

// Normalize returns the stored form of an icon field: an icon name in its
// canonical form, anything else trimmed and unchanged.
func Normalize(s string) string {
	if r, ok := Parse(s); ok {
		return r.String()
	}
	return strings.TrimSpace(s)
}

// Downloader is media.Fetcher.Download.
type Downloader interface {
	Download(ctx context.Context, url string, max int64, accept string) ([]byte, string, error)
}

// Service downloads and keeps icons.
type Service struct {
	store *store.Store
	dl    Downloader
	base  string

	mu     sync.Mutex
	misses map[string]time.Time // ref → until when it is known unknown
	flight map[string]*call
}

type call struct {
	done chan struct{}
	err  error
}

// New returns a Service downloading from base (DefaultBase if empty).
func New(st *store.Store, dl Downloader, base string) *Service {
	if base == "" {
		base = DefaultBase
	}
	return &Service{store: st, dl: dl, base: strings.TrimRight(base, "/"),
		misses: map[string]time.Time{}, flight: map[string]*call{}}
}

func (s *Service) url(r Ref) string {
	switch r.Family {
	case MDI:
		return s.base + "/npm/@mdi/svg/svg/" + r.Name + ".svg"
	case Simple:
		return s.base + "/npm/simple-icons/icons/" + r.Name + ".svg"
	case Selfhst:
		return s.base + "/gh/selfhst/icons/png/" + r.Name + ".png"
	default:
		return s.base + "/gh/homarr-labs/dashboard-icons/png/" + r.Name + ".png"
	}
}

// Get returns the icon, downloading it if it is not kept yet.
func (s *Service) Get(ctx context.Context, r Ref) (store.Icon, error) {
	ic, err := s.store.IconByRef(ctx, r.String())
	if err == nil {
		return ic, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.Icon{}, err
	}
	if err := s.Ensure(ctx, r); err != nil {
		return store.Icon{}, err
	}
	return s.store.IconByRef(ctx, r.String())
}

// Ensure makes sure the icon is kept, downloading it once. ErrUnknown: the
// set has no such icon; ErrUnavailable: the CDN could not be reached.
func (s *Service) Ensure(ctx context.Context, r Ref) error {
	key := r.String()
	if _, err := s.store.IconByRef(ctx, key); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.mu.Lock()
	if until, ok := s.misses[key]; ok && time.Now().Before(until) {
		s.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknown, key)
	}
	// One download per icon at a time: a sidebar asks for each icon once
	// per open client.
	if c, ok := s.flight[key]; ok {
		s.mu.Unlock()
		select {
		case <-c.done:
			return c.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c := &call{done: make(chan struct{})}
	s.flight[key] = c
	s.mu.Unlock()

	c.err = s.fetch(ctx, r)

	s.mu.Lock()
	delete(s.flight, key)
	if errors.Is(c.err, ErrUnknown) {
		if len(s.misses) >= missMax {
			clear(s.misses)
		}
		s.misses[key] = time.Now().Add(missTTL)
	}
	s.mu.Unlock()
	close(c.done)
	return c.err
}

func (s *Service) fetch(ctx context.Context, r Ref) error {
	ctx, cancel := context.WithTimeout(ctx, fetchTime)
	defer cancel()
	max, accept := int64(maxPNG), "image/png"
	if r.Mono() {
		max, accept = maxSVG, "image/svg+xml"
	}
	data, _, err := s.dl.Download(ctx, s.url(r), max, accept)
	var status *media.StatusError
	switch {
	case errors.As(err, &status) && (status.Code == http.StatusNotFound || status.Code == http.StatusForbidden):
		// jsDelivr answers 403 for a missing file of a GitHub repo.
		return fmt.Errorf("%w: %s", ErrUnknown, r)
	case err != nil:
		return fmt.Errorf("%w: %s: %v", ErrUnavailable, r, err)
	}
	ic := store.Icon{Ref: r.String()}
	if r.Mono() {
		d, err := svgPath(data)
		if err != nil {
			return fmt.Errorf("%w: %s: %v", ErrUnknown, r, err)
		}
		ic.Kind, ic.Data = store.IconPath, []byte(d)
	} else {
		if http.DetectContentType(data) != "image/png" {
			return fmt.Errorf("%w: %s: not a PNG", ErrUnknown, r)
		}
		ic.Kind, ic.Data = store.IconImage, data
	}
	return s.store.PutIcon(ctx, ic)
}

var (
	viewBoxPattern = regexp.MustCompile(`viewBox="0 0 24 24"`)
	pathPattern    = regexp.MustCompile(`<path\b[^>]*?\sd="([^"]+)"`)
	dPattern       = regexp.MustCompile(`^[MmZzLlHhVvCcSsQqTtAa0-9eE.,+\-\s]+$`)
)

// svgPath extracts the path of a 24x24 icon: the paths of the file, joined
// (both sets draw their icons as filled paths, without transforms).
func svgPath(data []byte) (string, error) {
	if !bytes.Contains(data, []byte("<svg")) || !viewBoxPattern.Match(data) {
		return "", errors.New("not a 24x24 SVG icon")
	}
	var parts []string
	for _, m := range pathPattern.FindAllSubmatch(data, -1) {
		d := strings.TrimSpace(string(m[1]))
		if !dPattern.MatchString(d) {
			return "", errors.New("unexpected path data")
		}
		parts = append(parts, d)
	}
	d := strings.Join(parts, " ")
	if d == "" || len(d) > maxPath {
		return "", errors.New("no usable path")
	}
	return d, nil
}

// SVG is the file served for a path icon: the path alone, in a 24x24 box,
// drawn in black (clients use it as a mask and choose the colour). The
// path was checked on download: it holds only path commands and numbers.
func SVG(d []byte) []byte {
	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="`)
	b.Write(d)
	b.WriteString(`"/></svg>`)
	return b.Bytes()
}
