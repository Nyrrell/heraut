// Package jobs runs heraut's periodic maintenance.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

// RetentionEvery is how often retention and the event log purge run.
const RetentionEvery = time.Hour

// RunRetention applies channel retention and purges old events once at
// start, then every interval, until ctx ends.
func RunRetention(ctx context.Context, st *store.Store, logger *slog.Logger, interval time.Duration) {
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
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
