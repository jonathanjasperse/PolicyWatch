// Package policy holds the aggregated laws and policies and searches them.
package policy

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Kinds of documents.
const (
	KindBill           = "bill"
	KindLaw            = "law"
	KindRule           = "rule"
	KindProposedRule   = "proposed_rule"
	KindExecutiveOrder = "executive_order"
	KindNotice         = "notice"
	KindPress          = "press"
	KindHearing        = "hearing" // a legislative committee's public hearing
)

// Summary is a model-written explanation of a policy.
type Summary struct {
	Text      string    `json:"text"`
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"createdAt"`
}

// Policy is one law, bill, rule or executive action.
type Policy struct {
	ID            string    `json:"id"`
	Source        string    `json:"source"`
	SourceName    string    `json:"sourceName"`
	Level         string    `json:"level"` // federal | state | local
	State         string    `json:"state"` // jurisdiction for state items
	States        []string  `json:"states,omitempty"`
	Kind          string    `json:"kind"`
	Number        string    `json:"number"`
	Title         string    `json:"title"`
	Abstract      string    `json:"abstract"`
	Agency        string    `json:"agency"`
	Status        string    `json:"status"`
	Published     time.Time `json:"published"`
	Updated       time.Time `json:"updated"`
	EffectiveOn   string    `json:"effectiveOn,omitempty"`
	CommentsClose string    `json:"commentsClose,omitempty"`
	URL           string    `json:"url"`
	TextURL       string    `json:"textUrl,omitempty"`
	Topics        []string  `json:"topics,omitempty"`
	Summary       *Summary  `json:"summary,omitempty"`
	Starred       bool      `json:"starred"`
	FetchedAt     time.Time `json:"fetchedAt"`

	// Locality names the city, town or county of a local item, or the one a
	// state bill is about.
	Locality string `json:"locality,omitempty"`
	// HearingAt is when a hearing meets, local time ("2006-01-02T15:04:05").
	HearingAt string `json:"hearingAt,omitempty"`
	// Sponsors, Actions and Votes are known for some bills: state bills
	// from Open States or a legislature's own data.
	Sponsors []Sponsor `json:"sponsors,omitempty"`
	Actions  []Action  `json:"actions,omitempty"` // oldest first
	Votes    []Vote    `json:"votes,omitempty"`   // oldest first
}

// Sponsor is a legislator who sponsored or co-sponsored a bill.
type Sponsor struct {
	Name     string `json:"name"`
	PersonID string `json:"personId,omitempty"` // Open States person id, or "ma:" and a Massachusetts member code
	Primary  bool   `json:"primary"`
}

// Action is a step in a bill's history.
type Action struct {
	Date string `json:"date"` // YYYY-MM-DD
	Org  string `json:"org,omitempty"`
	Text string `json:"text"`
}

// Vote is a recorded vote on a bill.
type Vote struct {
	Date   string  `json:"date"`
	Org    string  `json:"org,omitempty"` // chamber
	Motion string  `json:"motion"`
	Result string  `json:"result,omitempty"`
	Yes    int     `json:"yes"`
	No     int     `json:"no"`
	Other  int     `json:"other"`
	Voters []Voter `json:"voters,omitempty"`
}

// Voter is how one legislator voted.
type Voter struct {
	Name     string `json:"name"`
	PersonID string `json:"personId,omitempty"`
	Option   string `json:"option"` // yes, no, absent, not voting, ...
}

// Filter selects policies for the feed.
type Filter struct {
	State   string   `json:"state"` // include federal + this state's items
	Level   string   `json:"level"` // "", federal, state, local
	Kinds   []string `json:"kinds"` // empty = all
	Query   string   `json:"query"`
	Starred bool     `json:"starred"`
	Limit   int      `json:"limit"`
}

// Store keeps policies in memory and on disk.
type Store struct {
	mu       sync.RWMutex
	dir      string
	items    map[string]*Policy
	dirty    bool
	saveTick *time.Timer
}

// OpenStore loads the store from dir.
func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir, items: map[string]*Policy{}}
	if err := os.MkdirAll(filepath.Join(dir, "texts"), 0o755); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "policies.json"))
	if err == nil {
		var list []*Policy
		if json.Unmarshal(b, &list) == nil {
			for _, p := range list {
				s.items[p.ID] = p
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

// Upsert inserts or refreshes policies, keeping user state (stars, summaries).
// It returns how many were new.
func (s *Store) Upsert(ps []*Policy) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	added := 0
	for _, p := range ps {
		if p == nil || p.ID == "" || p.Title == "" {
			continue
		}
		p.Title = cleanSpace(p.Title)
		p.Abstract = cleanSpace(p.Abstract)
		if old, ok := s.items[p.ID]; ok {
			p.Starred = old.Starred
			if p.Summary == nil {
				p.Summary = old.Summary
			}
			if p.Abstract == "" {
				p.Abstract = old.Abstract
			}
			// a source that does not report sponsors, history or votes
			// keeps what another one found
			if len(p.Sponsors) == 0 {
				p.Sponsors = old.Sponsors
			}
			if len(p.Actions) == 0 {
				p.Actions = old.Actions
			}
			if len(p.Votes) == 0 {
				p.Votes = old.Votes
			}
			if p.Locality == "" {
				p.Locality = old.Locality
			}
			p.States = mergeStates(old.States, p.States)
		} else {
			added++
		}
		s.items[p.ID] = p
	}
	s.markDirty()
	return added
}

func mergeStates(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range append(append([]string{}, a...), b...) {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// Get returns a copy of one policy.
func (s *Store) Get(id string) (*Policy, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.items[id]
	if !ok {
		return nil, false
	}
	c := *p
	return &c, true
}

// SetSummary stores a summary.
func (s *Store) SetSummary(id string, sum *Summary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.items[id]; ok {
		p.Summary = sum
		s.markDirty()
	}
}

// SetStarred toggles the star flag.
func (s *Store) SetStarred(id string, v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.items[id]; ok {
		p.Starred = v
		s.markDirty()
	}
}

// Count returns the number of stored policies.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}

// CountFor returns counts of federal and state items for a state.
func (s *Store) CountFor(state string) (federal, st int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.items {
		if p.Level == "federal" {
			federal++
		} else if p.State == state {
			st++
		}
	}
	return
}

func (p *Policy) relevantTo(state string) bool {
	if state == "" {
		return true
	}
	if p.Level == "state" || p.Level == "local" {
		return p.State == state
	}
	return true
}

// Select returns copies of the policies pred accepts, most recently active
// first.
func (s *Store) Select(pred func(*Policy) bool) []*Policy {
	s.mu.RLock()
	var out []*Policy
	for _, p := range s.items {
		if pred(p) {
			c := *p
			out = append(out, &c)
		}
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].LastActive(), out[j].LastActive()
		if !a.Equal(b) {
			return a.After(b)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Brief is a copy of the policy without its sponsors, actions and votes, which
// lists do not show and which can be long (a roll call names every member).
func (p *Policy) Brief() *Policy {
	c := *p
	c.Sponsors, c.Actions, c.Votes = nil, nil, nil
	return &c
}

// LastActive is the date of a policy's latest action or vote, or else when it
// was published.
func (p *Policy) LastActive() time.Time {
	t := p.Published
	if p.Updated.After(t) {
		t = p.Updated
	}
	for _, d := range []string{lastDate(p.Actions), lastVoteDate(p.Votes)} {
		if v, err := time.Parse("2006-01-02", d); err == nil && v.After(t) {
			t = v
		}
	}
	return t
}

func lastDate(as []Action) string {
	if len(as) == 0 {
		return ""
	}
	return as[len(as)-1].Date
}

func lastVoteDate(vs []Vote) string {
	if len(vs) == 0 {
		return ""
	}
	return vs[len(vs)-1].Date
}

// List returns policies matching the filter, newest first (or by relevance
// when a query is given).
func (s *Store) List(f Filter) []*Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	kinds := map[string]bool{}
	for _, k := range f.Kinds {
		kinds[k] = true
	}
	var cand []*Policy
	for _, p := range s.items {
		if !p.relevantTo(f.State) {
			continue
		}
		if f.Level == "state" {
			// state view: state items plus federal items tied to the state
			if !(p.Level == "state" || contains(p.States, f.State)) {
				continue
			}
		} else if f.Level == "local" {
			// local items, and state bills about the user's city or town
			if p.Level != "local" && p.Locality == "" {
				continue
			}
		} else if f.Level == "federal" && p.Level != f.Level {
			continue
		}
		if len(kinds) > 0 && !kinds[p.Kind] {
			continue
		}
		if f.Starred && !p.Starred {
			continue
		}
		cand = append(cand, p)
	}
	q := strings.TrimSpace(f.Query)
	var out []*Policy
	if q != "" {
		scored := rank(q, cand, func(p *Policy) string {
			t := p.Title + " " + p.Title + " " + p.Number + " " + p.Agency + " " + p.Abstract + " " + strings.Join(p.Topics, " ")
			if p.Summary != nil {
				t += " " + p.Summary.Text
			}
			return t
		})
		for _, sp := range scored {
			out = append(out, sp)
		}
	} else {
		out = cand
		sort.Slice(out, func(i, j int) bool {
			if !out[i].Published.Equal(out[j].Published) {
				return out[i].Published.After(out[j].Published)
			}
			return out[i].ID < out[j].ID
		})
	}
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	res := make([]*Policy, len(out))
	for i, p := range out {
		c := *p
		res[i] = &c
	}
	return res
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// Search ranks policies relevant to a question, for chat retrieval.
func (s *Store) Search(query, state string, limit int) []*Policy {
	return s.List(Filter{State: state, Query: query, Limit: limit})
}

// ---------------------------------------------------------------------------
// Full-text cache
// ---------------------------------------------------------------------------

func (s *Store) textPath(id string) string {
	h := sha1.Sum([]byte(id))
	return filepath.Join(s.dir, "texts", hex.EncodeToString(h[:])+".txt")
}

// Text returns cached full text for a policy.
func (s *Store) Text(id string) (string, bool) {
	b, err := os.ReadFile(s.textPath(id))
	if err != nil {
		return "", false
	}
	return string(b), true
}

// SetText caches full text.
func (s *Store) SetText(id, text string) error {
	return os.WriteFile(s.textPath(id), []byte(text), 0o644)
}

// ---------------------------------------------------------------------------
// Persistence
// ---------------------------------------------------------------------------

func (s *Store) markDirty() {
	s.dirty = true
	if s.saveTick == nil {
		s.saveTick = time.AfterFunc(2*time.Second, func() { _ = s.Flush() })
	} else {
		s.saveTick.Reset(2 * time.Second)
	}
}

// Flush writes the store to disk if it changed.
func (s *Store) Flush() error {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	list := make([]*Policy, 0, len(s.items))
	for _, p := range s.items {
		list = append(list, p)
	}
	s.dirty = false
	s.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, "policies.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Prune drops unstarred items older than the given age that have no summary.
func (s *Store) Prune(maxAge time.Duration) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-maxAge)
	n := 0
	for id, p := range s.items {
		if !p.Starred && p.Summary == nil && p.LastActive().Before(cut) {
			delete(s.items, id)
			n++
		}
	}
	if n > 0 {
		s.markDirty()
	}
	return n
}

// ---------------------------------------------------------------------------
// BM25 ranking
// ---------------------------------------------------------------------------

var stop = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "or": true, "of": true, "to": true, "in": true,
	"for": true, "on": true, "is": true, "are": true, "be": true, "by": true, "with": true, "that": true,
	"this": true, "what": true, "which": true, "how": true, "does": true, "do": true, "it": true, "as": true,
	"at": true, "from": true, "about": true, "any": true, "there": true, "new": true, "i": true, "my": true,
	"me": true, "can": true, "will": true, "would": true, "should": true, "their": true, "its": true,
}

// Tokens splits text into lower-case search terms.
func Tokens(s string) []string {
	var out []string
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range f {
		if len(w) < 2 || stop[w] {
			continue
		}
		out = append(out, stem(w))
	}
	return out
}

// stem is a light suffix stripper so "regulations" matches "regulation".
func stem(w string) string {
	for _, suf := range []string{"ations", "ation", "ments", "ment", "ings", "ing", "ies", "es", "s"} {
		if len(w) > len(suf)+3 && strings.HasSuffix(w, suf) {
			if suf == "ies" {
				return w[:len(w)-3] + "y"
			}
			return w[:len(w)-len(suf)]
		}
	}
	return w
}

func rank[T any](query string, docs []T, text func(T) string) []T {
	q := Tokens(query)
	if len(q) == 0 || len(docs) == 0 {
		return nil
	}
	type doc struct {
		tf  map[string]int
		len int
	}
	ds := make([]doc, len(docs))
	df := map[string]int{}
	total := 0
	for i, d := range docs {
		toks := Tokens(text(d))
		tf := map[string]int{}
		for _, t := range toks {
			tf[t]++
		}
		for t := range tf {
			df[t]++
		}
		ds[i] = doc{tf, len(toks)}
		total += len(toks)
	}
	avg := float64(total) / float64(len(docs))
	const k1, b = 1.4, 0.75
	n := float64(len(docs))
	type sc struct {
		i int
		s float64
	}
	var scores []sc
	for i, d := range ds {
		var s float64
		for _, t := range q {
			f := float64(d.tf[t])
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (n-float64(df[t])+0.5)/(float64(df[t])+0.5))
			s += idf * f * (k1 + 1) / (f + k1*(1-b+b*float64(d.len)/avg))
		}
		if s > 0 {
			scores = append(scores, sc{i, s})
		}
	}
	sort.Slice(scores, func(a, b int) bool { return scores[a].s > scores[b].s })
	out := make([]T, len(scores))
	for i, x := range scores {
		out[i] = docs[x.i]
	}
	return out
}

// RankChunks returns the chunks most relevant to the query, in document order.
func RankChunks(query string, chunks []string, max int) []int {
	idx := make([]int, len(chunks))
	for i := range idx {
		idx[i] = i
	}
	ranked := rank(query, idx, func(i int) string { return chunks[i] })
	if len(ranked) > max {
		ranked = ranked[:max]
	}
	sort.Ints(ranked)
	return ranked
}

func cleanSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
