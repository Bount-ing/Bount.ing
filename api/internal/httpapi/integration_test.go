package httpapi

// Integration tests against a real PostgreSQL. They run only when
// BOUNTING_TEST_DATABASE_URL points at a throwaway database: the tests drop
// and recreate every table.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Bount-ing/Bount.ing/api/internal/importer"
	"github.com/Bount-ing/Bount.ing/api/internal/mail"
	"github.com/Bount-ing/Bount.ing/api/internal/sources"
	"github.com/Bount-ing/Bount.ing/api/internal/store"
)

// fixtures serves the parser test files, with per-source overrides.
type fixtures struct {
	override map[string][]sources.Mission
	fail     map[string]bool
}

func (f fixtures) Fetch(_ context.Context, s sources.Source) ([]sources.Mission, error) {
	if f.fail[s.Name] {
		return nil, errors.New("source down")
	}
	if ms, ok := f.override[s.Name]; ok {
		return ms, nil
	}
	b, err := os.ReadFile("../sources/testdata/" + s.File)
	if err != nil {
		return nil, err
	}
	return s.Parse(b)
}

type env struct {
	t    *testing.T
	srv  *httptest.Server
	st   *store.Store
	mail *mail.Capture
	log  *slog.Logger
	db   string
}

func setup(t *testing.T) *env {
	t.Helper()
	url := os.Getenv("BOUNTING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BOUNTING_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	conn.Close(ctx)
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e := &env{t: t, st: st, mail: &mail.Capture{}, log: log, db: url}
	e.srv = httptest.NewServer(New(st, e.mail, log, Options{Secret: bytes.Repeat([]byte{7}, 32)}))
	t.Cleanup(func() { e.srv.Close(); st.Close() })
	e.importWith(fixtures{})
	return e
}

func (e *env) importWith(f fixtures) {
	importer.Importer{Store: e.st, Fetcher: f, Sources: sources.All, Log: e.log}.RunOnce(context.Background())
}

func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (e *env) do(c *http.Client, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

var codeRe = regexp.MustCompile(`\b(\d{6})\b`)

func (e *env) lastCode(to string) string {
	e.t.Helper()
	for i := len(e.mail.Sent) - 1; i >= 0; i-- {
		if m := e.mail.Sent[i]; strings.EqualFold(m.To, to) {
			return codeRe.FindStringSubmatch(m.Text)[1]
		}
	}
	e.t.Fatalf("no mail to %s", to)
	return ""
}

func (e *env) signIn(c *http.Client, email string) map[string]any {
	e.t.Helper()
	if code, out := e.do(c, "POST", "/api/auth/code", map[string]string{"email": email}); code != 200 {
		e.t.Fatalf("code request: %d %v", code, out)
	}
	code, out := e.do(c, "POST", "/api/auth/verify", map[string]string{"email": email, "code": e.lastCode(email)})
	if code != 200 {
		e.t.Fatalf("verify: %d %v", code, out)
	}
	return out
}

func TestGateAndList(t *testing.T) {
	e := setup(t)
	c := e.client()

	code, stats := e.do(c, "GET", "/api/stats", nil)
	if code != 200 || stats["open"].(float64) != 12 || stats["paying"].(float64) != 9 {
		t.Fatalf("stats: %d %v", code, stats)
	}
	if stats["top_reward"].(float64) != 30000 || stats["updated_at"] == nil {
		t.Errorf("stats top reward / update time: %v", stats)
	}
	for _, k := range []string{"sources", "samples"} {
		if _, leaked := stats[k]; leaked {
			t.Errorf("public stats expose %q before sign-in", k)
		}
	}
	if code, _ := e.do(c, "GET", "/api/missions", nil); code != 401 {
		t.Fatalf("missions without a session: %d, want 401", code)
	}

	out := e.signIn(c, "Hunter@Example.org")
	if out["new"] != true || out["work_optin"] != false {
		t.Errorf("first sign-in: %v", out)
	}
	code, list := e.do(c, "GET", "/api/missions", nil)
	if code != 200 || list["total"].(float64) != 12 {
		t.Fatalf("missions: %d %v", code, list["total"])
	}
	if l := list["sources"].(map[string]any); l["hackerone"] != "HackerOne" {
		t.Errorf("signed-in list carries platform labels: %v", list["sources"])
	}
	first := list["missions"].([]any)[0].(map[string]any)
	if first["id"] != "ig:onepassword/1passwordbugbountyprogram" {
		t.Errorf("default sort is by reward: first = %v", first["id"])
	}
	if first["checked_by"] != "source" || first["agents"] != "human_review_disclosed" ||
		first["agents_read_at"] != "2026-12-14" ||
		first["agents_source_url"] != "https://kb.intigriti.com/en/articles/5247238-community-code-of-conduct" {
		t.Errorf("mission without its agent rule: %v", first)
	}
	for _, m := range list["missions"].([]any) {
		if m := m.(map[string]any); m["checked_by"] == nil || m["agents"] == nil || m["agents"] == "not_stated" {
			t.Errorf("%v: checked_by=%v agents=%v", m["id"], m["checked_by"], m["agents"])
		}
	}
	for q, want := range map[string]float64{
		"?pays=1": 9, "?source=bugcrowd": 4, "?asset=mobile": 1, "?min=5000": 3,
		"?q=outscale": 1, "?q=%25": 0, "?source=bugcrowd&pays=1": 3, "?limit=2": 12,
	} {
		code, l := e.do(c, "GET", "/api/missions"+q, nil)
		if code != 200 || l["total"].(float64) != want {
			t.Errorf("%s: %d total=%v want %v", q, code, l["total"], want)
		}
	}
	if _, l := e.do(c, "GET", "/api/missions?limit=2", nil); len(l["missions"].([]any)) != 2 {
		t.Error("limit not applied")
	}
	for _, q := range []string{"?source=immunefi", "?asset=x", "?sort=x", "?min=-1", "?limit=a"} {
		if code, _ := e.do(c, "GET", "/api/missions"+q, nil); code != 400 {
			t.Errorf("%s: %d, want 400", q, code)
		}
	}

	// Signing in again finds the same account.
	c2 := e.client()
	if out := e.signIn(c2, "hunter@example.org"); out["new"] != false {
		t.Errorf("second sign-in created an account: %v", out)
	}
	if code, _ := e.do(c, "POST", "/api/auth/logout", map[string]any{}); code != 200 {
		t.Fatal("logout")
	}
	if code, _ := e.do(c, "GET", "/api/missions", nil); code != 401 {
		t.Error("session still works after logout")
	}
	if code, _ := e.do(c2, "GET", "/api/missions", nil); code != 200 {
		t.Error("logout ended another device's session")
	}
}

func TestCodeRules(t *testing.T) {
	e := setup(t)
	c := e.client()
	email := "a@example.org"

	if code, out := e.do(c, "POST", "/api/auth/code", map[string]string{"email": "not an email"}); code != 400 {
		t.Errorf("invalid email: %d %v", code, out)
	}
	e.do(c, "POST", "/api/auth/code", map[string]string{"email": email})
	old := e.lastCode(email)
	e.do(c, "POST", "/api/auth/code", map[string]string{"email": email})
	fresh := e.lastCode(email)
	spent := 0
	if old != fresh {
		// The older code no longer works; the guess counts against the new one.
		if code, _ := e.do(c, "POST", "/api/auth/verify", map[string]string{"email": email, "code": old}); code == 200 {
			t.Fatal("an older code still works after a new one was sent")
		}
		spent = 1
	}
	wrong := "000000"
	if fresh == wrong {
		wrong = "111111"
	}
	for spent < 4 {
		spent++
		code, out := e.do(c, "POST", "/api/auth/verify", map[string]string{"email": email, "code": wrong})
		if code != 400 || out["left"].(float64) != float64(5-spent) {
			t.Fatalf("wrong guess %d: %d %v", spent, code, out)
		}
	}
	if code, _ := e.do(c, "POST", "/api/auth/verify", map[string]string{"email": email, "code": wrong}); code != 410 {
		t.Errorf("fifth wrong guess: %d, want 410", code)
	}
	if code, _ := e.do(c, "POST", "/api/auth/verify", map[string]string{"email": email, "code": fresh}); code != 410 {
		t.Errorf("right code after five wrong guesses: %d, want 410", code)
	}
	// Third request inside 15 minutes is the last one allowed.
	if code, _ := e.do(c, "POST", "/api/auth/code", map[string]string{"email": email}); code != 200 {
		t.Errorf("third code request: %d", code)
	}
	if code, _ := e.do(c, "POST", "/api/auth/code", map[string]string{"email": email}); code != 429 {
		t.Errorf("fourth code request: %d, want 429", code)
	}
	// A cross-site form post (no JSON type) is refused.
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/auth/code", bytes.NewBufferString("email=b@example.org"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, _ := c.Do(req)
	if resp.StatusCode != 415 {
		t.Errorf("form post: %d, want 415", resp.StatusCode)
	}
}

func TestWorkOptinAndDelete(t *testing.T) {
	e := setup(t)
	c := e.client()
	e.signIn(c, "w@example.org")
	if code, out := e.do(c, "POST", "/api/account/work", map[string]bool{"optin": true}); code != 200 || out["work_optin"] != true {
		t.Fatalf("opt in: %d %v", code, out)
	}
	_, acct := e.do(c, "GET", "/api/account", nil)
	at := acct["work_optin_at"]
	if acct["work_optin"] != true || at == nil {
		t.Fatalf("account: %v", acct)
	}
	// Ticking again keeps the first consent time.
	_, again := e.do(c, "POST", "/api/account/work", map[string]bool{"optin": true})
	if again["work_optin_at"] != at {
		t.Errorf("consent time moved: %v -> %v", at, again["work_optin_at"])
	}
	if code, _ := e.do(c, "POST", "/api/account/work", map[string]any{}); code != 400 {
		t.Error("optin missing must be 400")
	}
	if _, out := e.do(c, "POST", "/api/account/work", map[string]bool{"optin": false}); out["work_optin"] != false {
		t.Errorf("opt out: %v", out)
	}
	if code, _ := e.do(c, "POST", "/api/account/delete", map[string]any{}); code != 200 {
		t.Fatal("delete")
	}
	if code, _ := e.do(c, "GET", "/api/missions", nil); code != 401 {
		t.Error("session survives account deletion")
	}
	conn, _ := pgx.Connect(context.Background(), e.db)
	defer conn.Close(context.Background())
	var users, codes int
	conn.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM login_codes)`).Scan(&users, &codes)
	if users != 0 || codes != 0 {
		t.Errorf("after delete: %d users, %d codes", users, codes)
	}
}

func TestImportClosesHoldsAndIsolates(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	b, _ := os.ReadFile("../sources/testdata/bugcrowd_data.json")
	bc := sources.All[1]
	all, _ := bc.Parse(b)

	// One program left Bugcrowd: it closes, the others stay. HackerOne is down: untouched.
	e.importWith(fixtures{override: map[string][]sources.Mission{"bugcrowd": all[:3]}, fail: map[string]bool{"hackerone": true}})
	st, _ := e.st.Stats(ctx)
	got := map[string]int{}
	for _, s := range st {
		got[s.Source] = s.Open
	}
	if got["bugcrowd"] != 3 || got["hackerone"] != 3 {
		t.Errorf("after partial import: %v", got)
	}
	// A list under half the open ones closes nothing.
	e.importWith(fixtures{override: map[string][]sources.Mission{"bugcrowd": all[:1]}})
	st, _ = e.st.Stats(ctx)
	for _, s := range st {
		if s.Source == "bugcrowd" && s.Open != 3 {
			t.Errorf("held import closed missions: %d open", s.Open)
		}
	}
	// The program comes back: it reopens.
	e.importWith(fixtures{})
	st, _ = e.st.Stats(ctx)
	for _, s := range st {
		if s.Source == "bugcrowd" && s.Open != 4 {
			t.Errorf("returning program not reopened: %d open", s.Open)
		}
	}
	conn, _ := pgx.Connect(ctx, e.db)
	defer conn.Close(ctx)
	var failed, held int
	conn.QueryRow(ctx, `SELECT count(*) FILTER (WHERE error = 'source down'),
		count(*) FILTER (WHERE error LIKE 'held%') FROM import_runs`).Scan(&failed, &held)
	if failed != 1 || held != 1 {
		t.Errorf("import_runs: %d failed, %d held", failed, held)
	}
}
