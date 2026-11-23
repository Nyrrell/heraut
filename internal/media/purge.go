package media

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

// PurgeGrace protects a blob just downloaded for a message that is not
// stored yet, and a file written before its database row.
const PurgeGrace = time.Hour

// PurgeResult counts what Purge removed.
type PurgeResult struct {
	Blobs int // unused blobs (row and file)
	Files int // files without a row (interrupted downloads)
}

// Purge deletes the blobs no message uses any more, then the stray files.
func (f *Fetcher) Purge(ctx context.Context, now time.Time) (PurgeResult, error) {
	var res PurgeResult
	cutoff := now.Add(-PurgeGrace)
	orphans, err := f.store.OrphanBlobs(ctx, cutoff)
	if err != nil {
		return res, err
	}
	for _, sha := range orphans {
		deleted, err := f.store.DeleteOrphanBlob(ctx, sha)
		if err != nil {
			return res, err
		}
		if !deleted { // used again in between
			continue
		}
		if err := os.Remove(f.FilePath(sha)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		}
		res.Blobs++
	}

	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return res, err
	}
	for _, e := range entries {
		name := e.Name()
		info, err := e.Info()
		if err != nil || e.IsDir() || info.ModTime().After(cutoff) {
			continue
		}
		if ValidHash(name) {
			if _, err := f.store.BlobByHash(ctx, name); !errors.Is(err, store.ErrNotFound) {
				continue // known, or the lookup failed: keep it
			}
		} else if !strings.HasPrefix(name, ".tmp-") {
			continue // not ours
		}
		if err := os.Remove(f.FilePath(name)); err == nil {
			res.Files++
		}
	}
	return res, nil
}
