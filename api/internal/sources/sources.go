// Package sources reads public, funded security missions from the places that
// publish them under terms that allow reuse, and turns each into one Mission.
//
// Only the fields a hunter needs to decide whether to look are kept: name,
// link, reward range, currency, scope size and asset kinds. Scope details stay
// on the platform; every mission links back to it.
package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// DefaultMirror is bounty-targets-data (MIT, refreshed hourly), which mirrors
// the public programs of HackerOne, Bugcrowd, Intigriti and YesWeHack.
const DefaultMirror = "https://raw.githubusercontent.com/arkadiyt/bounty-targets-data/main/data/"

// UserAgent identifies the importer to the sources.
const UserAgent = "bounting-importer/0.1 (+https://bount.ing)"

// Kinds of mission. Only standing programs come from the sources today.
const (
	KindStandingProgram = "standing_program"
	KindContest         = "contest"
	KindOneOff          = "one_off"
)

// Mission is one funded (or unfunded disclosure) offer of work.
type Mission struct {
	ID         string     `json:"id"`
	Source     string     `json:"source"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	URL        string     `json:"url"`
	Currency   string     `json:"currency,omitempty"`
	RewardMin  *int64     `json:"reward_min,omitempty"`
	RewardMax  *int64     `json:"reward_max,omitempty"`
	PaysCash   bool       `json:"pays_cash"`
	OpensAt    *time.Time `json:"opens_at,omitempty"`
	ClosesAt   *time.Time `json:"closes_at,omitempty"`
	ScopeCount int        `json:"scope_count"`
	AssetTypes []string   `json:"asset_types"`
	Policy
}

// Who decides that the work on a mission is good.
const (
	CheckedByMachine = "machine" // a test, a proof checker, a leaderboard
	CheckedBySource  = "source"  // the platform's own triage
	CheckedByPoster  = "poster"
)

// What a source says about work done by an AI agent.
const (
	AgentsAllowed              = "allowed"                // may do the work and deliver it alone
	AgentsHumanReview          = "human_review"           // a person checks the result before delivery
	AgentsHumanReviewDisclosed = "human_review_disclosed" // the same, and the delivery says how AI was used
	AgentsForbidden            = "forbidden"
	AgentsNotStated            = "not_stated"
)

// Policy is who checks the work of a mission and what its source says about
// agents, with the text that says it and the day that text was read.
type Policy struct {
	CheckedBy       string `json:"checked_by"`
	Agents          string `json:"agents"`
	AgentsSourceURL string `json:"agents_source_url,omitempty"`
	AgentsReadAt    string `json:"agents_read_at,omitempty"` // YYYY-MM-DD
}

// Source is one place missions are read from.
type Source struct {
	Name  string // stable key stored with each mission
	Label string // shown to people
	File  string // file name under the mirror
	// Policy applies to every mission of the source: each platform states its
	// rule on AI once, in its code of conduct, for all its programs.
	Policy Policy
	parse  func([]byte) ([]Mission, error)
}

// All lists the sources the importer reads, in display order.
//
// Left out on purpose: Immunefi (its terms of use forbid automated access and
// republishing), Cantina (robots.txt disallows its API). Code4rena and Sherlock
// publish contest feeds; they are not read yet.
var All = []Source{
	{Name: "hackerone", Label: "HackerOne", File: "hackerone_data.json", parse: parseHackerOne,
		Policy: Policy{CheckedBySource, AgentsHumanReview, "https://www.hackerone.com/policies/code-of-conduct", policyRead}},
	{Name: "bugcrowd", Label: "Bugcrowd", File: "bugcrowd_data.json", parse: parseBugcrowd,
		Policy: Policy{CheckedBySource, AgentsHumanReview, "https://www.bugcrowd.com/resources/hacker-resources/code-of-conduct/", policyRead}},
	{Name: "intigriti", Label: "Intigriti", File: "intigriti_data.json", parse: parseIntigriti,
		Policy: Policy{CheckedBySource, AgentsHumanReviewDisclosed, "https://kb.intigriti.com/en/articles/5247238-community-code-of-conduct", policyRead}},
	{Name: "yeswehack", Label: "YesWeHack", File: "yeswehack_data.json", parse: parseYesWeHack,
		Policy: Policy{CheckedBySource, AgentsHumanReview, "https://helpcenter.yeswehack.io/code-of-conduct", policyRead}},
}

// policyRead is the day the four codes of conduct were last read. None of
// them accepts work delivered by an agent alone.
const policyRead = "2026-12-14"

// Fetcher downloads source files.
type Fetcher struct {
	Mirror string // base URL ending in "/"; empty means DefaultMirror
	Client *http.Client
}

// Fetch downloads and parses one source.
func (f Fetcher) Fetch(ctx context.Context, s Source) ([]Mission, error) {
	base := f.Mirror
	if base == "" {
		base = DefaultMirror
	}
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+s.File, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", s.Name, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<20))
	if err != nil {
		return nil, err
	}
	return s.Parse(body)
}

// Parse turns a source file into missions.
func (s Source) Parse(body []byte) ([]Mission, error) {
	ms, err := s.parse(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Name, err)
	}
	for i := range ms {
		ms[i].Source = s.Name
		ms[i].Policy = s.Policy
		if ms[i].CheckedBy == "" {
			ms[i].CheckedBy = CheckedBySource
		}
		if ms[i].Agents == "" {
			ms[i].Agents = AgentsNotStated
		}
		if ms[i].Kind == "" {
			ms[i].Kind = KindStandingProgram
		}
		ms[i].Title = strings.TrimSpace(ms[i].Title)
		if ms[i].AssetTypes == nil {
			ms[i].AssetTypes = []string{}
		}
	}
	return ms, nil
}

// assetKind maps each platform's scope type to one of: web, api, mobile,
// source, hardware, other.
func assetKind(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch {
	case t == "":
		return ""
	case t == "api":
		return "api"
	case strings.Contains(t, "android"), strings.Contains(t, "ios"), strings.Contains(t, "apple"),
		strings.Contains(t, "google_play"), strings.Contains(t, "mobile"), t == "other_apk", t == "testflight":
		return "mobile"
	case t == "source_code":
		return "source"
	case t == "hardware", t == "iot", t == "device":
		return "hardware"
	case t == "url", t == "wildcard", t == "website", t == "web-application", t == "application",
		t == "ip_address", t == "cidr", t == "network", t == "iprange":
		return "web"
	default:
		return "other"
	}
}

func kinds(types []string) []string {
	set := map[string]bool{}
	for _, t := range types {
		if k := assetKind(t); k != "" {
			set[k] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func i64(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}

// --- HackerOne ---------------------------------------------------------------

func parseHackerOne(b []byte) ([]Mission, error) {
	var rows []struct {
		Handle         string `json:"handle"`
		Name           string `json:"name"`
		URL            string `json:"url"`
		OffersBounties bool   `json:"offers_bounties"`
		State          string `json:"submission_state"`
		Targets        struct {
			InScope []struct {
				Type string `json:"asset_type"`
			} `json:"in_scope"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	out := make([]Mission, 0, len(rows))
	for _, p := range rows {
		if p.State != "open" || p.Handle == "" {
			continue
		}
		types := make([]string, 0, len(p.Targets.InScope))
		for _, t := range p.Targets.InScope {
			types = append(types, t.Type)
		}
		out = append(out, Mission{
			ID: "h1:" + p.Handle, Title: p.Name, URL: p.URL, PaysCash: p.OffersBounties,
			ScopeCount: len(p.Targets.InScope), AssetTypes: kinds(types),
		})
	}
	return out, nil
}

// --- Bugcrowd ----------------------------------------------------------------

func parseBugcrowd(b []byte) ([]Mission, error) {
	var rows []struct {
		Name      string  `json:"name"`
		URL       string  `json:"url"`
		MaxPayout float64 `json:"max_payout"`
		Targets   struct {
			InScope []struct {
				Type string `json:"type"`
			} `json:"in_scope"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	out := make([]Mission, 0, len(rows))
	for _, p := range rows {
		slug := p.URL[strings.LastIndex(strings.TrimRight(p.URL, "/"), "/")+1:]
		slug = strings.TrimRight(slug, "/")
		if slug == "" {
			continue
		}
		types := make([]string, 0, len(p.Targets.InScope))
		for _, t := range p.Targets.InScope {
			types = append(types, t.Type)
		}
		out = append(out, Mission{
			ID: "bc:" + slug, Title: p.Name, URL: p.URL, Currency: "USD",
			RewardMax: i64(int64(p.MaxPayout)), PaysCash: p.MaxPayout >= 1,
			ScopeCount: len(p.Targets.InScope), AssetTypes: kinds(types),
		})
	}
	return out, nil
}

// --- Intigriti ---------------------------------------------------------------

func parseIntigriti(b []byte) ([]Mission, error) {
	type money struct {
		Value    float64 `json:"value"`
		Currency string  `json:"currency"`
	}
	var rows []struct {
		Handle  string `json:"handle"`
		Company string `json:"company_handle"`
		Name    string `json:"name"`
		URL     string `json:"url"`
		Status  string `json:"status"`
		Min     *money `json:"min_bounty"`
		Max     *money `json:"max_bounty"`
		Targets struct {
			InScope []struct {
				Type *string `json:"type"`
			} `json:"in_scope"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	out := make([]Mission, 0, len(rows))
	for _, p := range rows {
		if p.Status != "open" || p.Handle == "" {
			continue
		}
		m := Mission{ID: "ig:" + p.Company + "/" + p.Handle, Title: p.Name, URL: p.URL}
		if p.Max != nil && p.Max.Value > 0 {
			m.RewardMax, m.Currency, m.PaysCash = i64(int64(p.Max.Value)), p.Max.Currency, true
		}
		if p.Min != nil && p.Min.Value > 0 {
			m.RewardMin = i64(int64(p.Min.Value))
		}
		types := make([]string, 0, len(p.Targets.InScope))
		for _, t := range p.Targets.InScope {
			if t.Type != nil {
				types = append(types, *t.Type)
			}
		}
		m.ScopeCount, m.AssetTypes = len(p.Targets.InScope), kinds(types)
		out = append(out, m)
	}
	return out, nil
}

// --- YesWeHack ---------------------------------------------------------------

// The mirror gives YesWeHack rewards without a currency; YesWeHack programs
// pay in euros.
func parseYesWeHack(b []byte) ([]Mission, error) {
	var rows []struct {
		ID       string  `json:"id"`
		Name     string  `json:"name"`
		Public   bool    `json:"public"`
		Disabled bool    `json:"disabled"`
		Min      float64 `json:"min_bounty"`
		Max      float64 `json:"max_bounty"`
		Targets  struct {
			InScope []struct {
				Type string `json:"type"`
			} `json:"in_scope"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	out := make([]Mission, 0, len(rows))
	for _, p := range rows {
		if p.Disabled || !p.Public || p.ID == "" {
			continue
		}
		types := make([]string, 0, len(p.Targets.InScope))
		for _, t := range p.Targets.InScope {
			types = append(types, t.Type)
		}
		m := Mission{
			ID: "ywh:" + p.ID, Title: p.Name, URL: "https://yeswehack.com/programs/" + p.ID,
			RewardMin: i64(int64(p.Min)), RewardMax: i64(int64(p.Max)), PaysCash: p.Max >= 1,
			ScopeCount: len(p.Targets.InScope), AssetTypes: kinds(types),
		}
		if m.PaysCash {
			m.Currency = "EUR"
		}
		out = append(out, m)
	}
	return out, nil
}
