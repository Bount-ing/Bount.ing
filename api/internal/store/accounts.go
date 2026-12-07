package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CodeMaxAttempts is how many wrong guesses a code survives.
const CodeMaxAttempts = 5

// User is an account.
type User struct {
	ID          int64      `json:"-"`
	Email       string     `json:"email"`
	CreatedAt   time.Time  `json:"created_at"`
	WorkOptinAt *time.Time `json:"work_optin_at,omitempty"`
}

// SaveCode stores a new code hash for an address and retires every earlier
// unused one, so only the newest code counts.
func (s *Store) SaveCode(ctx context.Context, email, hash string, expires time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE login_codes SET used_at = now()
		WHERE email = $1 AND used_at IS NULL`, email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO login_codes (email, code_hash, expires_at)
		VALUES ($1, $2, $3)`, email, hash, expires); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CheckCode settles one guess against the newest live code of the address,
// under a row lock so two parallel guesses cannot spend the same try. left is
// the tries remaining; ok=false with left=0 means there is no live code.
func (s *Store) CheckCode(ctx context.Context, email, hash string, now time.Time) (ok bool, left int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id int64
	var stored string
	var attempts int
	err = tx.QueryRow(ctx, `SELECT id, code_hash, attempts FROM login_codes
		WHERE email = $1 AND used_at IS NULL AND expires_at > $2
		ORDER BY id DESC LIMIT 1 FOR UPDATE`, email, now).Scan(&id, &stored, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(hash)) == 1 {
		if _, err := tx.Exec(ctx, `UPDATE login_codes SET used_at = $2 WHERE id = $1`, id, now); err != nil {
			return false, 0, err
		}
		return true, 0, tx.Commit(ctx)
	}
	attempts++
	if attempts >= CodeMaxAttempts {
		_, err = tx.Exec(ctx, `UPDATE login_codes SET attempts = $2, used_at = $3 WHERE id = $1`, id, attempts, now)
	} else {
		_, err = tx.Exec(ctx, `UPDATE login_codes SET attempts = $2 WHERE id = $1`, id, attempts)
	}
	if err != nil {
		return false, 0, err
	}
	return false, CodeMaxAttempts - attempts, tx.Commit(ctx)
}

// UserFor returns the account of an address, creating it when absent.
// created tells whether it was new.
func (s *Store) UserFor(ctx context.Context, email string) (u User, created bool, err error) {
	err = s.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ($1)
		ON CONFLICT (email) DO UPDATE SET last_seen_at = now()
		RETURNING id, email, created_at, work_optin_at, (xmax = 0)`, email).
		Scan(&u.ID, &u.Email, &u.CreatedAt, &u.WorkOptinAt, &created)
	return u, created, err
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// NewSession issues a session token for a user. Only its hash is stored.
func (s *Store) NewSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)`, tokenHash(token), userID, time.Now().Add(ttl))
	return token, err
}

// SessionUser returns the account behind a live session token.
func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `SELECT u.id, u.email, u.created_at, u.work_optin_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash(token)).
		Scan(&u.ID, &u.Email, &u.CreatedAt, &u.WorkOptinAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// EndSession deletes one session.
func (s *Store) EndSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash(token))
	return err
}

// SetWorkOptin records or withdraws consent to receive paid-work mail.
func (s *Store) SetWorkOptin(ctx context.Context, userID int64, optin bool) (*time.Time, error) {
	var at *time.Time
	err := s.pool.QueryRow(ctx, `UPDATE users SET work_optin_at =
			CASE WHEN $2 THEN coalesce(work_optin_at, now()) ELSE NULL END
		WHERE id = $1 RETURNING work_optin_at`, userID, optin).Scan(&at)
	return at, err
}

// DeleteUser removes an account, its sessions and its codes.
func (s *Store) DeleteUser(ctx context.Context, u User) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM login_codes WHERE email = $1`, u.Email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PurgeExpired deletes spent or expired codes and sessions.
func (s *Store) PurgeExpired(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM login_codes
		WHERE expires_at < now() - interval '1 day'`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
	return err
}

// RecordVisit upserts a visit, keeping the furthest step reached. A visit
// older than a day is no longer updated.
func (s *Store) RecordVisit(ctx context.Context, visitID, ref string, step int) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO visits (visit_id, ref, screen_max) VALUES ($1, $2, $3)
		ON CONFLICT (visit_id) DO UPDATE SET
			ref        = CASE WHEN visits.ref = '' THEN EXCLUDED.ref ELSE visits.ref END,
			screen_max = GREATEST(visits.screen_max, EXCLUDED.screen_max),
			updated_at = now()
		WHERE visits.created_at > now() - interval '1 day'`, visitID, ref, step)
	return err
}
