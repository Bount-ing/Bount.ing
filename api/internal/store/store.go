// Package store is the PostgreSQL side of Bount.ing: missions, import runs,
// accounts, sign-in codes, sessions and the visit funnel.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Bount-ing/Bount.ing/api/internal/sources"
)

var ErrNotFound = errors.New("not found")

// Store wraps a connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping checks the database.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// --- import ------------------------------------------------------------------

// ImportResult is what one import of one source changed.
type ImportResult struct {
	Rows   int
	Closed int
	// Held is true when the new list was much shorter than the open one, so
	// nothing was closed: a broken source file must not empty the board.
	Held bool
}

// ApplyImport upserts every mission of one source read at started, then
// closes that source's open missions the read did not contain. When the read
// holds fewer than half the missions open now, nothing is closed (Held).
func (s *Store) ApplyImport(ctx context.Context, source string, ms []sources.Mission, started time.Time) (ImportResult, error) {
	res := ImportResult{Rows: len(ms)}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM missions WHERE source = $1 AND closed_at IS NULL`,
		source).Scan(&open); err != nil {
		return res, err
	}
	b := &pgx.Batch{}
	for _, m := range ms {
		if m.Source != source {
			return res, fmt.Errorf("mission %s belongs to %s, not %s", m.ID, m.Source, source)
		}
		b.Queue(`INSERT INTO missions (id, source, kind, title, url, currency, reward_min, reward_max,
				pays_cash, opens_at, closes_at, scope_count, asset_types, first_seen, last_seen)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$14)
			ON CONFLICT (id) DO UPDATE SET
				kind = EXCLUDED.kind, title = EXCLUDED.title, url = EXCLUDED.url,
				currency = EXCLUDED.currency, reward_min = EXCLUDED.reward_min,
				reward_max = EXCLUDED.reward_max, pays_cash = EXCLUDED.pays_cash,
				opens_at = EXCLUDED.opens_at, closes_at = EXCLUDED.closes_at,
				scope_count = EXCLUDED.scope_count, asset_types = EXCLUDED.asset_types,
				last_seen = EXCLUDED.last_seen, closed_at = NULL`,
			m.ID, m.Source, m.Kind, m.Title, m.URL, m.Currency, m.RewardMin, m.RewardMax,
			m.PaysCash, m.OpensAt, m.ClosesAt, m.ScopeCount, m.AssetTypes, started)
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return res, err
	}
	if len(ms)*2 < open {
		res.Held = true
	} else {
		tag, err := tx.Exec(ctx, `UPDATE missions SET closed_at = $2
			WHERE source = $1 AND closed_at IS NULL AND last_seen < $2`, source, started)
		if err != nil {
			return res, err
		}
		res.Closed = int(tag.RowsAffected())
	}
	return res, tx.Commit(ctx)
}

// RecordRun logs one import of one source.
func (s *Store) RecordRun(ctx context.Context, source string, started time.Time, res ImportResult, runErr error) error {
	msg := ""
	if runErr != nil {
		msg = runErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
	} else if res.Held {
		msg = "held: new list under half the open missions, nothing closed"
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO import_runs (source, started_at, rows_in, closed, error)
		VALUES ($1, $2, $3, $4, $5)`, source, started, res.Rows, res.Closed, msg)
	return err
}

// --- reading missions ----------------------------------------------------------

// SourceStats is the public summary of one source.
type SourceStats struct {
	Source       string     `json:"source"`
	Open         int        `json:"open"`
	Paying       int        `json:"paying"`
	TopReward    *int64     `json:"top_reward,omitempty"`
	TopCurrency  string     `json:"top_currency,omitempty"`
	LastImported *time.Time `json:"last_imported,omitempty"`
}

// Stats returns one row per source with open missions, and the time of each
// source's last import that did not fail.
func (s *Store) Stats(ctx context.Context) ([]SourceStats, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.source, count(*), count(*) FILTER (WHERE m.pays_cash),
			top.reward_max, coalesce(top.currency, ''),
			(SELECT max(finished_at) FROM import_runs r WHERE r.source = m.source AND r.error = '')
		FROM missions m
		LEFT JOIN LATERAL (
			SELECT reward_max, currency FROM missions t
			WHERE t.source = m.source AND t.closed_at IS NULL AND t.reward_max IS NOT NULL
			ORDER BY t.reward_max DESC LIMIT 1) top ON true
		WHERE m.closed_at IS NULL
		GROUP BY m.source, top.reward_max, top.currency
		ORDER BY count(*) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SourceStats{}
	for rows.Next() {
		var st SourceStats
		if err := rows.Scan(&st.Source, &st.Open, &st.Paying, &st.TopReward, &st.TopCurrency, &st.LastImported); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// Filter selects open missions.
type Filter struct {
	Source   string // empty: every source
	PaysCash bool   // only missions that pay cash
	MinMax   int64  // reward_max at least this (any currency)
	Asset    string // one asset kind (web, api, mobile, source, hardware, other)
	Query    string // case-insensitive substring of the title
	Sort     string // "reward" (default) or "new"
	Limit    int
	Offset   int
}

// MissionRow is a mission as the list shows it.
type MissionRow struct {
	sources.Mission
	FirstSeen time.Time `json:"first_seen"`
}

// ListMissions returns one page of open missions and the total that match.
func (s *Store) ListMissions(ctx context.Context, f Filter) ([]MissionRow, int, error) {
	where := []string{"closed_at IS NULL"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Source != "" {
		add("source = $%d", f.Source)
	}
	if f.PaysCash {
		where = append(where, "pays_cash")
	}
	if f.MinMax > 0 {
		add("reward_max >= $%d", f.MinMax)
	}
	if f.Asset != "" {
		add("$%d = ANY(asset_types)", f.Asset)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		add("title ILIKE '%%' || $%d || '%%'", q)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM missions WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := "reward_max DESC NULLS LAST, pays_cash DESC, title"
	if f.Sort == "new" {
		order = "first_seen DESC, title"
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT id, source, kind, title, url, currency, reward_min,
			reward_max, pays_cash, opens_at, closes_at, scope_count, asset_types, first_seen
		FROM missions WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, cond, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []MissionRow{}
	for rows.Next() {
		var m MissionRow
		if err := rows.Scan(&m.ID, &m.Source, &m.Kind, &m.Title, &m.URL, &m.Currency, &m.RewardMin,
			&m.RewardMax, &m.PaysCash, &m.OpensAt, &m.ClosesAt, &m.ScopeCount, &m.AssetTypes, &m.FirstSeen); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// Samples returns up to n open, paying missions with the largest rewards, at
// most two per source, for the public landing page.
func (s *Store) Samples(ctx context.Context, n int) ([]MissionRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, source, kind, title, url, currency, reward_min,
			reward_max, pays_cash, opens_at, closes_at, scope_count, asset_types, first_seen
		FROM (SELECT *, row_number() OVER (PARTITION BY source ORDER BY reward_max DESC) AS rn
			FROM missions WHERE closed_at IS NULL AND pays_cash AND reward_max IS NOT NULL) t
		WHERE rn <= 2 ORDER BY reward_max DESC, title LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MissionRow{}
	for rows.Next() {
		var m MissionRow
		if err := rows.Scan(&m.ID, &m.Source, &m.Kind, &m.Title, &m.URL, &m.Currency, &m.RewardMin,
			&m.RewardMax, &m.PaysCash, &m.OpensAt, &m.ClosesAt, &m.ScopeCount, &m.AssetTypes, &m.FirstSeen); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
