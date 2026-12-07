package httpapi

// Sign-in by a 6-digit code typed on the same screen. Codes live 10 minutes,
// survive 5 wrong guesses, are single use, and only the newest one of an
// address counts. They are stored as an HMAC bound to the address. The code
// request answers the same for any valid address, so it never tells whether
// an account exists.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"time"

	mailer "github.com/Bount-ing/Bount.ing/api/internal/mail"
	"github.com/Bount-ing/Bount.ing/api/internal/store"
)

const (
	codeTTL    = 10 * time.Minute
	cookieName = "bt_session"
)

func validEmail(e string) bool {
	if len(e) < 3 || len(e) > 254 || strings.ContainsAny(e, " \t\r\n<>") {
		return false
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e {
		return false
	}
	at := strings.LastIndexByte(e, '@')
	return at > 0 && strings.Contains(e[at+1:], ".")
}

func (s *server) codeHash(email, code string) string {
	h := hmac.New(sha256.New, s.opts.Secret)
	h.Write([]byte("code\x00" + email + "\x00" + code))
	return hex.EncodeToString(h.Sum(nil))
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (s *server) requestCode(w http.ResponseWriter, r *http.Request) {
	if s.mail == nil {
		writeErr(w, http.StatusServiceUnavailable, "signin_unavailable", "Sign-in is not available right now.")
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(email) {
		writeErr(w, http.StatusBadRequest, "invalid_email", "That does not look like an email address.")
		return
	}
	now := s.opts.Now()
	if !s.lim.allow("code-email:"+email, 3, 15*time.Minute, now) ||
		!s.lim.allow("code-client:"+clientKey(r), 10, time.Hour, now) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Too many codes asked. Try again in a few minutes.")
		return
	}
	code, err := newCode()
	if err != nil {
		s.internal(w, "new code", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.st.SaveCode(ctx, email, s.codeHash(email, code), now.Add(codeTTL)); err != nil {
		s.internal(w, "save code", err)
		return
	}
	subject, html, text := mailer.CodeMessage(code)
	if err := s.mail.Send(ctx, email, subject, html, text); err != nil {
		s.log.Error("send code", "err", err)
		writeErr(w, http.StatusBadGateway, "send_failed", "The code could not be sent. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) verifyCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	code := strings.TrimSpace(in.Code)
	now := s.opts.Now()
	if !s.lim.allow("verify-client:"+clientKey(r), 30, time.Hour, now) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Too many tries. Try again later.")
		return
	}
	if !validEmail(email) || len(code) != 6 {
		writeErr(w, http.StatusBadRequest, "wrong_code", "That code is not right.")
		return
	}
	ok, left, err := s.st.CheckCode(r.Context(), email, s.codeHash(email, code), now)
	if err != nil {
		s.internal(w, "check code", err)
		return
	}
	if !ok {
		if left == 0 {
			writeErr(w, http.StatusGone, "expired", "This code has expired. Ask for a new one.")
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "wrong_code", "message": "That code is not right.", "left": left})
		return
	}
	u, created, err := s.st.UserFor(r.Context(), email)
	if err != nil {
		s.internal(w, "user for", err)
		return
	}
	token, err := s.st.NewSession(r.Context(), u.ID, s.opts.SessionTTL)
	if err != nil {
		s.internal(w, "new session", err)
		return
	}
	s.setCookie(w, token, s.opts.SessionTTL)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "new": created, "work_optin": u.WorkOptinAt != nil})
}

func (s *server) setCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	c := &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: s.opts.CookieSecure, SameSite: http.SameSiteLaxMode,
	}
	if ttl > 0 {
		c.MaxAge = int(ttl.Seconds())
	} else {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

type userHandler func(http.ResponseWriter, *http.Request, store.User)

// signedIn runs next with the session's account, or answers 401.
func (s *server) signedIn(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || c.Value == "" {
			writeErr(w, http.StatusUnauthorized, "signin_required", "Sign in to see the missions.")
			return
		}
		u, err := s.st.SessionUser(r.Context(), c.Value)
		if errors.Is(err, store.ErrNotFound) {
			s.setCookie(w, "", 0)
			writeErr(w, http.StatusUnauthorized, "signin_required", "Sign in to see the missions.")
			return
		}
		if err != nil {
			s.internal(w, "session", err)
			return
		}
		next(w, r, u)
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		if err := s.st.EndSession(r.Context(), c.Value); err != nil {
			s.internal(w, "end session", err)
			return
		}
	}
	s.setCookie(w, "", 0)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) account(w http.ResponseWriter, _ *http.Request, u store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"email": u.Email, "created_at": u.CreatedAt, "work_optin": u.WorkOptinAt != nil, "work_optin_at": u.WorkOptinAt})
}

func (s *server) setWork(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Optin *bool `json:"optin"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Optin == nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "optin must be true or false.")
		return
	}
	at, err := s.st.SetWorkOptin(r.Context(), u.ID, *in.Optin)
	if err != nil {
		s.internal(w, "set work optin", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_optin": at != nil, "work_optin_at": at})
}

func (s *server) deleteAccount(w http.ResponseWriter, r *http.Request, u store.User) {
	if err := s.st.DeleteUser(r.Context(), u); err != nil {
		s.internal(w, "delete user", err)
		return
	}
	s.setCookie(w, "", 0)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
