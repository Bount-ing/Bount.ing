// Package importer reads every source on a clock and writes what it finds.
// One source failing never touches the missions of another, and never closes
// its own: a failed read leaves the board as it was.
package importer

import (
	"context"
	"log/slog"
	"time"

	"github.com/Bount-ing/Bount.ing/api/internal/sources"
	"github.com/Bount-ing/Bount.ing/api/internal/store"
)

// Store is what the importer writes to.
type Store interface {
	ApplyImport(ctx context.Context, source string, ms []sources.Mission, started time.Time) (store.ImportResult, error)
	RecordRun(ctx context.Context, source string, started time.Time, res store.ImportResult, runErr error) error
	PurgeExpired(ctx context.Context) error
}

// Fetcher reads one source.
type Fetcher interface {
	Fetch(ctx context.Context, s sources.Source) ([]sources.Mission, error)
}

// Importer runs imports.
type Importer struct {
	Store   Store
	Fetcher Fetcher
	Sources []sources.Source
	Log     *slog.Logger
}

// RunOnce imports every source once.
func (im Importer) RunOnce(ctx context.Context) {
	for _, s := range im.Sources {
		started := time.Now().UTC().Truncate(time.Microsecond)
		ms, err := im.Fetcher.Fetch(ctx, s)
		var res store.ImportResult
		if err == nil {
			res, err = im.Store.ApplyImport(ctx, s.Name, ms, started)
		}
		if rerr := im.Store.RecordRun(ctx, s.Name, started, res, err); rerr != nil {
			im.Log.Error("record import run", "source", s.Name, "err", rerr)
		}
		switch {
		case err != nil:
			im.Log.Error("import failed", "source", s.Name, "err", err)
		case res.Held:
			im.Log.Warn("import held: new list under half the open missions, nothing closed",
				"source", s.Name, "rows", res.Rows)
		default:
			im.Log.Info("imported", "source", s.Name, "rows", res.Rows, "closed", res.Closed)
		}
	}
	if err := im.Store.PurgeExpired(ctx); err != nil {
		im.Log.Error("purge expired codes and sessions", "err", err)
	}
}

// Loop imports at once, then every interval, until ctx ends.
func (im Importer) Loop(ctx context.Context, every time.Duration) {
	im.RunOnce(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			im.RunOnce(ctx)
		}
	}
}
