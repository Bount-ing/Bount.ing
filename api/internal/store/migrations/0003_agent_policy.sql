-- 0003_agent_policy.sql: for every mission, who decides the work is good and
-- what its source says about work done by an AI agent, with the text that
-- says it and the day that text was read. The importer fills these in; a
-- mission not imported since keeps the defaults.

ALTER TABLE missions
  ADD COLUMN checked_by        TEXT NOT NULL DEFAULT 'source'
    CHECK (checked_by IN ('machine', 'source', 'poster')),
  ADD COLUMN agents            TEXT NOT NULL DEFAULT 'not_stated'
    CHECK (agents IN ('allowed', 'human_review', 'human_review_disclosed', 'forbidden', 'not_stated')),
  ADD COLUMN agents_source_url TEXT NOT NULL DEFAULT '',
  ADD COLUMN agents_read_at    DATE;
