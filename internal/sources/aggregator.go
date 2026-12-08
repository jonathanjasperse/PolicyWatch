package sources

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
)

// Info describes a built-in source for the Sources screen.
type Info struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Level       string `json:"level"`
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	NeedsKey    bool   `json:"needsKey"`
	Available   bool   `json:"available"` // false when it has nothing for the chosen state
}

// BuiltIn lists the built-in sources for a state.
func BuiltIn(state string) []Info {
	st, _ := policy.StateByCode(state)
	_, hasGov := GovernorFeeds[st.Code]
	list := []Info{
		{ID: "federalregister", Name: "Federal Register", Level: "federal", Homepage: "https://www.federalregister.gov",
			Description: "Final rules, proposed rules open for comment, executive orders and proclamations.", Available: true},
		{ID: "govinfo-bills", Name: "Congressional bills", Level: "federal", Homepage: "https://www.govinfo.gov/app/collection/bills",
			Description: "Newly printed House and Senate bill versions from the Government Publishing Office.", Available: true},
		{ID: "govinfo-laws", Name: "Public laws", Level: "federal", Homepage: "https://www.govinfo.gov/app/collection/plaw",
			Description: "Bills that became law, as published slip laws.", Available: true},
		{ID: "fr-state", Name: "Federal actions in " + st.Name, Level: "federal", Homepage: "https://www.federalregister.gov",
			Description: "Federal Register documents naming " + st.Name + ": air plan approvals, disaster declarations, permits, rules.", Available: st.Code != ""},
		{ID: "openstates", Name: st.Name + " legislature (Open States)", Level: "state", Homepage: "https://openstates.org",
			Description: "Bills moving through the " + st.Name + " legislature, via Open States.", NeedsKey: true, Available: st.Code != ""},
		{ID: "governor", Name: "Governor's newsroom", Level: "state", Homepage: GovernorFeeds[st.Code],
			Description: governorDescription(st, hasGov), Available: hasGov},
		{ID: "following", Name: "Legislators and bills you follow", Level: "state", Homepage: "https://openstates.org",
			Description: "Bills your followed state legislators sponsor and co-sponsor, with their history and roll calls, and the latest on saved state bills. No key needed in Massachusetts; other states use the Open States key.", Available: true},
		{ID: "local", Name: "City or town council", Level: "local", Homepage: "https://webapi.legistar.com",
			Description: "Ordinances, orders and resolutions from your council, where it publishes them through Legistar. Set it up under Representatives.", Available: true},
	}
	if st.Code == "MA" {
		// before the Open States entry, which needs a key
		ma := Info{ID: "malegislature", Name: "Massachusetts Legislature", Level: "state", Homepage: "https://malegislature.gov",
			Description: "From the Legislature's own site: new laws with their full text, committee hearings coming up and the bills on them, newly filed bills, and bills about your city or town (found from the address under Representatives). Search finds every bill and docket of the session. No key needed.",
			Available:   true}
		list = append(list[:4], append([]Info{ma}, list[4:]...)...)
	}
	return list
}

func governorDescription(st policy.State, ok bool) string {
	if ok {
		return "Press releases, signed bills and executive orders from the Office of the Governor of " + st.Name + "."
	}
	return "No verified newsroom feed for " + st.Name + " yet. Add the governor's RSS feed or news page as a custom source."
}

// Progress reports one source's state during a refresh.
type Progress struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	Status string `json:"status"` // running | done | error | skipped
	Count  int    `json:"count"`
	New    int    `json:"new"`
	Error  string `json:"error,omitempty"`
	TookMs int64  `json:"tookMs"`
}

// Aggregator refreshes the policy store from all enabled sources.
type Aggregator struct {
	F     *Fetcher
	Store *policy.Store
	// MANames, when set, gives the names of Massachusetts member codes, for
	// the roll calls of followed bills.
	MANames func(context.Context) func(code string) string

	mu   sync.Mutex
	last map[string]Progress
	// maSkip holds the dates of Massachusetts events that are not committee
	// hearings, so they are not read again.
	maSkip map[int]time.Time
	// refused holds sources a site turned away, and when to ask again
	refused map[string]refusal
	// missing holds federal bill numbers Congress did not have, by id, and
	// when that was found
	missing map[string]time.Time
}

// refusal is a site turning a source away.
type refusal struct {
	until time.Time
	msg   string
}

// refusedWait is how long a source a site turned away is left alone. Asking
// again every few minutes would not help and could prolong a block.
const refusedWait = 3 * time.Hour

// NewAggregator creates an aggregator.
func NewAggregator(store *policy.Store) *Aggregator {
	return &Aggregator{F: NewFetcher(), Store: store, last: map[string]Progress{}}
}

// LastRun returns the most recent progress per source.
func (a *Aggregator) LastRun() map[string]Progress {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(map[string]Progress, len(a.last))
	for k, v := range a.last {
		out[k] = v
	}
	return out
}

type job struct {
	id, name string
	run      func(context.Context) ([]*policy.Policy, error)
}

func (a *Aggregator) jobs(s config.Settings) []job {
	st, _ := policy.StateByCode(s.State)
	on := func(id string) bool {
		v, ok := s.Sources[id]
		return !ok || v
	}
	var js []job
	if on("federalregister") {
		js = append(js, job{"federalregister", "Federal Register", a.F.federalRegister})
	}
	if on("govinfo-bills") {
		js = append(js, job{"govinfo-bills", "Congressional bills", a.F.govinfoBillsFeed})
	}
	if on("govinfo-laws") {
		js = append(js, job{"govinfo-laws", "Public laws", a.F.govinfoLawsFeed})
	}
	if st.Code != "" && on("fr-state") {
		js = append(js, job{"fr-state", "Federal actions in " + st.Name, func(ctx context.Context) ([]*policy.Policy, error) {
			return a.F.frState(ctx, st)
		}})
	}
	if st.Code == "MA" && on("malegislature") {
		js = append(js, job{"malegislature", "Massachusetts Legislature", a.maJob()})
		if place := nonEmpty(s.Place, s.Follow.Locality); place != "" {
			js = append(js, job{"ma-town", "State bills about " + place, a.maTownJob(place)})
		}
	}
	if st.Code != "" && on("openstates") {
		js = append(js, job{"openstates", st.Name + " legislature", a.openStatesJob(s.OpenStatesKey, st)})
	}
	if _, ok := GovernorFeeds[st.Code]; ok && on("governor") {
		js = append(js, job{"governor", "Governor's newsroom", func(ctx context.Context) ([]*policy.Policy, error) {
			return a.F.governor(ctx, st)
		}})
	}
	if on("following") && (len(s.Follow.Legislators) > 0 || a.Store.Count() > 0) {
		js = append(js, job{"following", "Legislators and bills you follow", a.followJob(s)})
	}
	if on("local") && s.Follow.Legistar != "" {
		name := "City council"
		if s.Follow.Locality != "" {
			name = s.Follow.Locality + " council"
		}
		js = append(js, job{"local", name, a.localJob(s)})
	}
	for _, fd := range s.Feeds {
		if !fd.Enabled || strings.TrimSpace(fd.URL) == "" {
			continue
		}
		fd := fd
		name := fd.Label
		if name == "" {
			name = fd.URL
		}
		locality := s.Follow.Locality
		js = append(js, job{"feed:" + fd.ID, name, func(ctx context.Context) ([]*policy.Policy, error) {
			items, err := a.F.CustomFeed(ctx, fd)
			if fd.Local {
				markLocal(items, nonEmpty(locality, fd.Label), fd.State)
			}
			return items, err
		}})
	}
	return js
}

// Refresh runs every enabled source concurrently. Hosts are rate limited by
// the fetcher, so concurrency only overlaps different sites.
func (a *Aggregator) Refresh(ctx context.Context, s config.Settings, onProgress func(Progress)) []Progress {
	return a.run(ctx, a.jobs(s), onProgress)
}

// RefreshOnly runs the named sources, such as "following" after the user
// follows someone new.
func (a *Aggregator) RefreshOnly(ctx context.Context, s config.Settings, ids []string, onProgress func(Progress)) []Progress {
	var js []job
	for _, j := range a.jobs(s) {
		for _, id := range ids {
			if j.id == id {
				js = append(js, j)
			}
		}
	}
	return a.run(ctx, js, onProgress)
}

func (a *Aggregator) run(ctx context.Context, js []job, onProgress func(Progress)) []Progress {
	results := make([]Progress, len(js))
	var wg sync.WaitGroup
	var cbMu sync.Mutex
	report := func(p Progress) {
		a.mu.Lock()
		a.last[p.Source] = p
		a.mu.Unlock()
		if onProgress != nil {
			cbMu.Lock()
			onProgress(p)
			cbMu.Unlock()
		}
	}
	for i, j := range js {
		key := j.id + "|" + j.name
		a.mu.Lock()
		r, waiting := a.refused[key]
		a.mu.Unlock()
		if waiting && time.Now().Before(r.until) {
			results[i] = Progress{Source: j.id, Name: j.name, Status: "skipped",
				Error: r.msg + " Policy Watch asks again after " + r.until.Format("3:04 PM") + "."}
			report(results[i])
			continue
		}
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			t0 := time.Now()
			report(Progress{Source: j.id, Name: j.name, Status: "running"})
			items, err := j.run(ctx)
			p := Progress{Source: j.id, Name: j.name, TookMs: time.Since(t0).Milliseconds()}
			var he *HTTPError
			refused := errors.As(err, &he) && he.Refused()
			a.mu.Lock()
			if refused {
				if a.refused == nil {
					a.refused = map[string]refusal{}
				}
				a.refused[key] = refusal{until: time.Now().Add(refusedWait), msg: friendlyError(err)}
			} else if err == nil {
				delete(a.refused, key)
			}
			a.mu.Unlock()
			switch {
			case errors.Is(err, ErrNoKey):
				p.Status, p.Error = "skipped", err.Error()
			case err != nil:
				p.Status, p.Error = "error", friendlyError(err)
			default:
				a.keepFirstSeen(items)
				p.Status, p.Count = "done", len(items)
				p.New = a.Store.Upsert(items)
			}
			results[i] = p
			report(p)
		}(i, j)
	}
	wg.Wait()
	_ = a.Store.Flush()
	return results
}

// keepFirstSeen stops undated items (watched pages, some feeds) from looking
// new on every refresh.
func (a *Aggregator) keepFirstSeen(items []*policy.Policy) {
	for _, p := range items {
		if !strings.HasPrefix(p.Source, "feed:") && p.Source != "governor" && p.Kind != policy.KindHearing {
			continue
		}
		if old, ok := a.Store.Get(p.ID); ok && !old.Published.IsZero() && old.Published.Before(p.Published) {
			p.Published = old.Published
		}
	}
}

func friendlyError(err error) string {
	msg := err.Error()
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(msg, "Client.Timeout"):
		return "timed out"
	case strings.Contains(msg, "no such host"):
		return "offline or site unreachable"
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch {
		case he.Code == 429:
			return he.Host + " asked for fewer requests (HTTP 429)."
		case he.Refused():
			return he.Host + " is refusing requests right now (HTTP " + strconv.Itoa(he.Code) + ", access denied). This is the site's choice, not a setting in Policy Watch."
		case he.Code == 404:
			return he.Host + " has no such page (HTTP 404)."
		case he.Code >= 500:
			return he.Host + " is having trouble (HTTP " + strconv.Itoa(he.Code) + "). It usually passes."
		}
	}
	return msg
}

// TestFeed fetches a custom feed once without storing anything.
func (a *Aggregator) TestFeed(ctx context.Context, fd config.Feed) ([]*policy.Policy, error) {
	items, err := a.F.CustomFeed(ctx, fd)
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Published.After(items[j].Published) })
	return items, nil
}

// MaxText caps cached document text.
const MaxText = 400_000

// FetchText downloads and extracts the readable text of a policy document.
func (a *Aggregator) FetchText(ctx context.Context, p *policy.Policy) (string, error) {
	if t, ok := a.Store.Text(p.ID); ok && t != "" {
		return t, nil
	}
	u := p.TextURL
	if u == "" {
		u = p.URL
	}
	if u == "" {
		return "", errors.New("no document link")
	}
	if strings.HasSuffix(strings.ToLower(u), ".pdf") {
		return "", errors.New("the document is a PDF; summary uses the abstract")
	}
	b, err := a.F.Get(ctx, u, map[string]string{"Accept": "text/html, text/plain"})
	if err != nil {
		return "", err
	}
	var text string
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("%PDF")) {
		return "", errors.New("the document is a PDF; summary uses the abstract")
	}
	trim := bytes.TrimSpace(b)
	if len(trim) > 0 && trim[0] == '<' {
		text = HTMLToText(b)
	} else {
		text = normalizeText(string(b))
	}
	if len(text) > MaxText {
		text = text[:MaxText]
	}
	if strings.TrimSpace(text) == "" {
		return "", errors.New("no readable text on the page")
	}
	_ = a.Store.SetText(p.ID, text)
	return text, nil
}
