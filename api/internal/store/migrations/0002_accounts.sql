-- 0002_accounts.sql: accounts opened by an emailed code, their sessions, and a
-- per-visit funnel. Nothing here holds an IP address or free text.

CREATE TABLE users (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email          TEXT NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  -- Set when the person ticks "Send me paid work that matches me", cleared
  -- when they untick it. NULL means no consent: no mail but sign-in codes.
  work_optin_at  TIMESTAMPTZ
);

-- Codes are stored as an HMAC bound to the address, never as digits.
CREATE TABLE login_codes (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email       TEXT NOT NULL,
  code_hash   TEXT NOT NULL,
  attempts    INTEGER NOT NULL DEFAULT 0,
  expires_at  TIMESTAMPTZ NOT NULL,
  used_at     TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_login_codes_email ON login_codes(email, id DESC);

-- Only the SHA-256 of a session token is stored.
CREATE TABLE sessions (
  token_hash  TEXT PRIMARY KEY,
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions(user_id);

-- Funnel steps: 1 landing, 2 email typed, 3 code sent, 4 signed in, 5 work box answered.
CREATE TABLE visits (
  visit_id    TEXT PRIMARY KEY CHECK (length(visit_id) BETWEEN 8 AND 64),
  ref         TEXT NOT NULL DEFAULT '' CHECK (length(ref) <= 40),
  screen_max  INTEGER NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_visits_created ON visits(created_at);
