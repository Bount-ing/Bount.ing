// Package httpapi serves the Bount.ing JSON API.
//
//	GET  /api/healthz
//	GET  /api/stats                 public: numbers only (open, paying, top reward, last update)
//	GET  /api/missions              signed in: the list, filtered and paged
//	POST /api/auth/code    {email}          sends a 6-digit code (always 200 for a valid address)
//	POST /api/auth/verify  {email, code}    signs in, creating the account if new
//	POST /api/auth/logout
//	GET  /api/account               signed in: email, work consent
//	POST /api/account/work {optin}  signed in: give or withdraw consent to paid-work mail
//	POST /api/account/delete        signed in: delete the account
//	POST /api/visits {visit_id, ref, step}  funnel step, no IP stored
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Bount-ing/Bount.ing/api/internal/mail"
	"github.com/Bount-ing/Bount.ing/api/internal/sources"
	"github.com/Bount-ing/Bount.ing/api/internal/store"
)

const maxBody = 8 << 10

// Options are deployment settings.
type Options struct {
	Secret       []byte        // HMAC key for sign-in codes, at least 32 bytes
	CookieSecure bool          // set the Secure flag (production, behind HTTPS)
	SessionTTL   time.Duration // default 90 days
	Now          func() time.Time
}

type server struct {
	st   *store.Store
	mail mail.Sender // nil: sign-in is unavailable
	log  *slog.Logger
	opts Options
	lim  *limiter
}

// New builds the router.
func New(st *store.Store, sender mail.Sender, log *slog.Logger, opts Options) http.Handler {
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 90 * 24 * time.Hour
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	s := &server{st: st, mail: sender, log: log, opts: opts, lim: newLimiter()}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	})
	r.Route("/api", func(r chi.Router) {
		r.Get("/healthz", s.healthz)
		r.Get("/stats", s.stats)
		r.Get("/missions", s.signedIn(s.missions))
		r.Post("/auth/code", s.jsonOnly(s.requestCode))
		r.Post("/auth/verify", s.jsonOnly(s.verifyCode))
		r.Post("/auth/logout", s.jsonOnly(s.logout))
		r.Get("/account", s.signedIn(s.account))
		r.Post("/account/work", s.jsonOnly(s.signedIn(s.setWork)))
		r.Post("/account/delete", s.jsonOnly(s.signedIn(s.deleteAccount)))
		r.Post("/visits", s.jsonOnly(s.visit))
	})
	return r
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, kind, msg string) {
	writeJSON(w, code, map[string]string{"error": kind, "message": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "Body is not valid JSON for this endpoint.")
		return false
	}
	return true
}

// jsonOnly refuses a write without a JSON body type. A cross-site form cannot
// send one without a preflight, so together with the SameSite cookie this
// keeps other sites from acting on a signed-in session.
func (s *server) jsonOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeErr(w, http.StatusUnsupportedMediaType, "json_required", "Send the body as application/json.")
			return
		}
		next(w, r)
	}
}

func (s *server) internal(w http.ResponseWriter, what string, err error) {
	s.log.Error(what, "err", err)
	writeErr(w, http.StatusInternalServerError, "internal", "Something went wrong on our side.")
}

func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "db_down", "Database unreachable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// stats is the public summary: numbers only. Program names, platforms and
// links are shown only to signed-in accounts.
func (s *server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.Stats(r.Context())
	if err != nil {
		s.internal(w, "stats", err)
		return
	}
	var open, paying int
	var top int64
	var topCurrency string
	var updated *time.Time
	for _, x := range st {
		open += x.Open
		paying += x.Paying
		if x.TopReward != nil && *x.TopReward > top {
			top, topCurrency = *x.TopReward, x.TopCurrency
		}
		if x.LastImported != nil && (updated == nil || x.LastImported.After(*updated)) {
			updated = x.LastImported
		}
	}
	out := map[string]any{"open": open, "paying": paying, "updated_at": updated}
	if top > 0 {
		out["top_reward"], out["top_currency"] = top, topCurrency
	}
	writeJSON(w, http.StatusOK, out)
}

var assetKinds = map[string]bool{"web": true, "api": true, "mobile": true, "source": true, "hardware": true, "other": true}

func (s *server) missions(w http.ResponseWriter, r *http.Request, _ store.User) {
	q := r.URL.Query()
	f := store.Filter{Source: q.Get("source"), Asset: q.Get("asset"), Sort: q.Get("sort"), PaysCash: q.Get("pays") == "1"}
	if f.Source != "" {
		known := false
		for _, src := range sources.All {
			known = known || src.Name == f.Source
		}
		if !known {
			writeErr(w, http.StatusBadRequest, "unknown_source", "No such source.")
			return
		}
	}
	if f.Asset != "" && !assetKinds[f.Asset] {
		writeErr(w, http.StatusBadRequest, "unknown_asset", "Asset is one of web, api, mobile, source, hardware, other.")
		return
	}
	if f.Sort != "" && f.Sort != "reward" && f.Sort != "new" {
		writeErr(w, http.StatusBadRequest, "unknown_sort", "Sort is reward or new.")
		return
	}
	if v := q.Get("q"); len(v) > 100 {
		writeErr(w, http.StatusBadRequest, "query_too_long", "Search is at most 100 characters.")
		return
	} else {
		f.Query = v
	}
	for name, dst := range map[string]*int{"limit": &f.Limit, "offset": &f.Offset} {
		if v := q.Get(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 100000 {
				writeErr(w, http.StatusBadRequest, "bad_"+name, name+" must be a small positive number.")
				return
			}
			*dst = n
		}
	}
	if v := q.Get("min"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "bad_min", "min must be a positive number.")
			return
		}
		f.MinMax = n
	}
	rows, total, err := s.st.ListMissions(r.Context(), f)
	if err != nil {
		s.internal(w, "list missions", err)
		return
	}
	labels := map[string]string{}
	for _, src := range sources.All {
		labels[src.Name] = src.Label
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "missions": rows, "sources": labels})
}

func (s *server) visit(w http.ResponseWriter, r *http.Request) {
	if !s.lim.allow("visit:"+clientKey(r), 120, time.Minute, s.opts.Now()) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Too many requests.")
		return
	}
	var in struct {
		VisitID string `json:"visit_id"`
		Ref     string `json:"ref"`
		Step    int    `json:"step"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.VisitID) < 8 || len(in.VisitID) > 64 || len(in.Ref) > 40 || in.Step < 1 || in.Step > 5 {
		writeErr(w, http.StatusBadRequest, "invalid_visit", "visit_id 8-64 chars, ref up to 40, step 1-5.")
		return
	}
	if err := s.st.RecordVisit(r.Context(), in.VisitID, in.Ref, in.Step); err != nil {
		s.internal(w, "record visit", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
