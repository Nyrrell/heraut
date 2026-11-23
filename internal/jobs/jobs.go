// Package jobs runs heraut's periodic maintenance.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
)

// RetentionEvery is how often retention and the event log purge run.
const RetentionEvery = time.Hour

// RunRetention applies channel retention, purges old events and the
// images no message uses any more, once at start, then every interval,
// until ctx ends.
func RunRetention(ctx context.Context, st *store.Store, m *media.Fetcher, logger *slog.Logger, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		res, err := st.Prune(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.Error("retention", "error", err)
		case res.Messages > 0 || res.Events > 0:
			logger.Info("retention", "messages_deleted", res.Messages, "events_purged", res.Events)
		}
		// After retention, which frees images.
		pr, err := m.Purge(ctx, time.Now())
		switch {
		case err != nil && ctx.Err() == nil:
			logger.Error("image purge", "error", err)
		case pr.Blobs > 0 || pr.Files > 0:
			logger.Info("image purge", "blobs_deleted", pr.Blobs, "stray_files_deleted", pr.Files)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
