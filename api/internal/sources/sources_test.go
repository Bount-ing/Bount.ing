package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

func load(t *testing.T, s Source) []Mission {
	t.Helper()
	b, err := os.ReadFile("testdata/" + s.File)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := s.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func byID(ms []Mission) map[string]Mission {
	out := map[string]Mission{}
	for _, m := range ms {
		out[m.ID] = m
	}
	return out
}

func source(name string) Source {
	for _, s := range All {
		if s.Name == name {
			return s
		}
	}
	panic(name)
}

func TestHackerOne(t *testing.T) {
	ms := byID(load(t, source("hackerone")))
	if len(ms) != 3 {
		t.Fatalf("want 3 open programs (paused one dropped), got %d", len(ms))
	}
	if _, ok := ms["h1:closed_fixture"]; ok {
		t.Error("a program not open to submissions was kept")
	}
	if m := ms["h1:verisk_vdp"]; m.PaysCash || m.RewardMax != nil {
		t.Errorf("disclosure program marked as paying: %+v", m)
	}
	m := ms["h1:common_codes"]
	if !m.PaysCash || m.ScopeCount != 3 || !reflect.DeepEqual(m.AssetTypes, []string{"mobile", "web"}) {
		t.Errorf("common_codes: %+v", m)
	}
	if m.Source != "hackerone" || m.Kind != KindStandingProgram || m.URL != "https://hackerone.com/common_codes" {
		t.Errorf("common_codes identity: %+v", m)
	}
}

func TestBugcrowd(t *testing.T) {
	ms := byID(load(t, source("bugcrowd")))
	m := ms["bc:CCData-mbb-og"]
	if !m.PaysCash || m.RewardMax == nil || *m.RewardMax != 7500 || m.Currency != "USD" {
		t.Errorf("CCData: %+v", m)
	}
	if !reflect.DeepEqual(m.AssetTypes, []string{"api"}) {
		t.Errorf("CCData kinds: %v", m.AssetTypes)
	}
	if z := ms["bc:accxia-gmbh"]; z.PaysCash || z.RewardMax != nil {
		t.Errorf("zero payout marked as paying: %+v", z)
	}
}

func TestIntigriti(t *testing.T) {
	ms := byID(load(t, source("intigriti")))
	m := ms["ig:onepassword/1passwordbugbountyprogram"]
	if !m.PaysCash || *m.RewardMax != 30000 || *m.RewardMin != 50 || m.Currency != "USD" {
		t.Errorf("1Password: %+v", m)
	}
	if a := ms["ig:aikido/aikido"]; a.Currency != "EUR" {
		t.Errorf("aikido currency: %+v", a)
	}
	for id, m := range ms {
		if m.Title == "" || m.URL == "" {
			t.Errorf("%s: empty title or url", id)
		}
	}
	var free int
	for _, m := range ms {
		if !m.PaysCash {
			free++
			if m.Currency != "" {
				t.Errorf("unpaid program carries a currency: %+v", m)
			}
		}
	}
	if free != 1 {
		t.Errorf("want 1 unpaid program, got %d", free)
	}
}

func TestYesWeHack(t *testing.T) {
	ms := byID(load(t, source("yeswehack")))
	if len(ms) != 2 {
		t.Fatalf("want 2 (disabled dropped), got %d", len(ms))
	}
	m := ms["ywh:outscale"]
	if *m.RewardMin != 50 || *m.RewardMax != 5000 || m.Currency != "EUR" || m.URL != "https://yeswehack.com/programs/outscale" {
		t.Errorf("outscale: %+v", m)
	}
	if !reflect.DeepEqual(m.AssetTypes, []string{"api", "web"}) {
		t.Errorf("outscale kinds: %v", m.AssetTypes)
	}
}

// Every mission carries who checks the work and what its source says about
// agents; none of the four sources lets an agent deliver alone.
func TestPolicy(t *testing.T) {
	want := map[string]string{
		"hackerone": AgentsHumanReview, "bugcrowd": AgentsHumanReview,
		"intigriti": AgentsHumanReviewDisclosed, "yeswehack": AgentsHumanReview,
	}
	if len(All) != len(want) {
		t.Fatalf("%d sources, %d policies expected", len(All), len(want))
	}
	for _, s := range All {
		ms := load(t, s)
		if len(ms) == 0 {
			t.Fatalf("%s: no missions in the fixture", s.Name)
		}
		for _, m := range ms {
			if m.CheckedBy != CheckedBySource || m.Agents != want[s.Name] {
				t.Errorf("%s: checked_by=%q agents=%q", m.ID, m.CheckedBy, m.Agents)
			}
			if !strings.HasPrefix(m.AgentsSourceURL, "https://") || m.AgentsReadAt != "2026-12-14" {
				t.Errorf("%s: a stated rule needs its text and the day it was read: %+v", m.ID, m.Policy)
			}
		}
	}
	// A source with no rule recorded says so instead of saying nothing.
	bare := Source{Name: "x", parse: func([]byte) ([]Mission, error) { return []Mission{{ID: "x:1"}}, nil }}
	ms, err := bare.Parse(nil)
	if err != nil || ms[0].Agents != AgentsNotStated || ms[0].CheckedBy != CheckedBySource {
		t.Errorf("source without a policy: %+v %v", ms, err)
	}
}

func TestAssetKind(t *testing.T) {
	cases := map[string]string{
		"URL": "web", "WILDCARD": "web", "website": "web", "web-application": "web", "iprange": "web",
		"API": "api", "GOOGLE_PLAY_APP_ID": "mobile", "APPLE_STORE_APP_ID": "mobile", "ios": "mobile",
		"mobile-application-android": "mobile", "SOURCE_CODE": "source", "iot": "hardware",
		"DOWNLOADABLE_EXECUTABLES": "other", "": "",
	}
	for in, want := range cases {
		if got := assetKind(in); got != want {
			t.Errorf("assetKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFetch(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		http.ServeFile(w, r, "testdata"+r.URL.Path)
	}))
	defer srv.Close()
	f := Fetcher{Mirror: srv.URL + "/"}
	ms, err := f.Fetch(context.Background(), source("bugcrowd"))
	if err != nil || len(ms) != 4 {
		t.Fatalf("fetch: %d rows, %v", len(ms), err)
	}
	if ua != UserAgent {
		t.Errorf("user agent %q", ua)
	}
	if _, err := f.Fetch(context.Background(), Source{Name: "x", File: "missing.json", parse: parseBugcrowd}); err == nil {
		t.Error("a 404 must be an error, never an empty list")
	}
}
