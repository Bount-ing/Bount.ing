-- 0001_missions.sql: every mission read from a source. A mission that leaves
-- its source is closed (closed_at), never deleted, so its history stays.

CREATE TABLE missions (
  id           TEXT PRIMARY KEY CHECK (length(id) BETWEEN 3 AND 200),
  source       TEXT NOT NULL,
  kind         TEXT NOT NULL,
  title        TEXT NOT NULL,
  url          TEXT NOT NULL,
  currency     TEXT NOT NULL DEFAULT '',
  reward_min   BIGINT,
  reward_max   BIGINT,
  pays_cash    BOOLEAN NOT NULL,
  opens_at     TIMESTAMPTZ,
  closes_at    TIMESTAMPTZ,
  scope_count  INTEGER NOT NULL DEFAULT 0,
  asset_types  TEXT[] NOT NULL DEFAULT '{}',
  first_seen   TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen    TIMESTAMPTZ NOT NULL DEFAULT now(),
  closed_at    TIMESTAMPTZ
);
CREATE INDEX idx_missions_open ON missions(source) WHERE closed_at IS NULL;
CREATE INDEX idx_missions_reward ON missions(reward_max DESC NULLS LAST) WHERE closed_at IS NULL;

-- One row per import of one source: what came in and what failed.
CREATE TABLE import_runs (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  source      TEXT NOT NULL,
  started_at  TIMESTAMPTZ NOT NULL,
  finished_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  rows_in     INTEGER NOT NULL DEFAULT 0,
  closed      INTEGER NOT NULL DEFAULT 0,
  error       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_import_runs_source ON import_runs(source, finished_at DESC);
