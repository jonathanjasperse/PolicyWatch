package policy

import (
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Search finds policies by any of their words: title, number, sponsors,
// topics, agency, abstract, status, summary and the full text the app has
// read. It is forgiving: a word matches the start of longer words ("priv"
// finds "privacy"), a one-letter typo ("privcy"), and a few related terms
// ("privacy" also finds "personal data" and "surveillance"). Each result
// carries the passage that matched when it is not in the title.

// Fields of a policy, in the order their weights are listed.
const (
	fTitle = iota
	fNumber
	fSponsor // the primary sponsor
	fPeople  // co-sponsors and the place a bill is about
	fTopics
	fAbout // agency, abstract, status
	fSummary
	fText
	nFields
)

var fieldWeight = [nFields]float64{3, 3, 2.5, 1.2, 2, 1, 1, 0.5}

// maxIndexedText is how much of a document's full text is searched.
const maxIndexedText = 120_000

// docIndex is the index of one policy. The store replaces a policy rather
// than change it (a new summary is a new Summary), so the index is current
// while it was built from the same policy, summary and text.
type docIndex struct {
	src   *Policy
	sum   *Summary
	gen   int
	terms map[string][nFields]uint16
}

type searchIndex struct {
	mu      sync.Mutex
	docs    map[string]*docIndex
	vocab   map[string]int // term -> documents holding it
	textGen map[string]int // bumped when a document's text changes
}

func newSearchIndex() *searchIndex {
	return &searchIndex{docs: map[string]*docIndex{}, vocab: map[string]int{}, textGen: map[string]int{}}
}

// index returns the index of a policy, building it when it is missing or
// out of date. The caller holds ix.mu.
func (ix *searchIndex) index(p *Policy, text func(string) string) *docIndex {
	gen := ix.textGen[p.ID]
	if d, ok := ix.docs[p.ID]; ok && d.src == p && d.sum == p.Summary && d.gen == gen {
		return d
	}
	ix.drop(p.ID)
	d := &docIndex{src: p, sum: p.Summary, gen: gen, terms: map[string][nFields]uint16{}}
	bump := func(f int, t string) {
		c := d.terms[t]
		if c[f] < math.MaxUint16 {
			c[f]++
		}
		d.terms[t] = c
	}
	phrases := relatedPhrases()
	add := func(f int, s string) {
		toks := Tokens(s)
		for i, t := range toks {
			bump(f, t)
			// two-word phrases searched as related terms, kept whole
			if i > 0 {
				if pair := toks[i-1] + " " + t; phrases[pair] {
					bump(f, pair)
				}
			}
		}
	}
	add(fTitle, p.Title)
	add(fNumber, p.Number)
	for _, num := range []string{p.Number, p.Docket} {
		for _, n := range numberKeys(num) {
			bump(fNumber, n)
		}
	}
	for _, sp := range p.Sponsors {
		if sp.Primary {
			add(fSponsor, sp.Name)
		} else {
			add(fPeople, sp.Name)
		}
	}
	add(fPeople, p.Locality)
	add(fTopics, strings.Join(p.Topics, " "))
	add(fAbout, p.Agency+" "+p.Abstract+" "+p.Status)
	if p.Summary != nil {
		add(fSummary, p.Summary.Text)
	}
	if t := text(p.ID); t != "" {
		if len(t) > maxIndexedText {
			t = t[:maxIndexedText]
		}
		add(fText, t)
	}
	for t := range d.terms {
		ix.vocab[t]++
	}
	ix.docs[p.ID] = d
	return d
}

// drop removes a document from the index. The caller holds ix.mu.
func (ix *searchIndex) drop(id string) {
	old, ok := ix.docs[id]
	if !ok {
		return
	}
	for t := range old.terms {
		if ix.vocab[t]--; ix.vocab[t] <= 0 {
			delete(ix.vocab, t)
		}
	}
	delete(ix.docs, id)
}

// forget removes a document that is no longer kept.
func (ix *searchIndex) forget(id string) {
	ix.mu.Lock()
	ix.drop(id)
	ix.mu.Unlock()
}

// textChanged makes the next search read a document's text again.
func (ix *searchIndex) textChanged(id string) {
	ix.mu.Lock()
	ix.textGen[id]++
	ix.mu.Unlock()
}

// numberKeys gives the search terms of a bill number: written as one word,
// and without leading zeros when it has them ("HB 0012" is "hb0012" and
// "hb12").
func numberKeys(n string) []string {
	c := compactNumber(n)
	if c == "" {
		return nil
	}
	out := []string{c}
	if m := leadingZeroRe.FindStringSubmatch(c); m != nil {
		out = append(out, m[1]+m[2])
	}
	return out
}

var leadingZeroRe = regexp.MustCompile(`^([a-z]+)0+(\d+)$`)

// compactNumber writes a bill number as one search term: "H.4267" and
// "H 4267" are both "h4267". Numbers without letters and digits give "".
func compactNumber(n string) string {
	var b strings.Builder
	letters, digits := false, false
	for _, r := range strings.ToLower(n) {
		switch {
		case unicode.IsLetter(r):
			letters = true
			b.WriteRune(r)
		case unicode.IsDigit(r):
			digits = true
			b.WriteRune(r)
		}
	}
	if !letters || !digits || b.Len() > 16 {
		return ""
	}
	return b.String()
}

var billNumberRe = regexp.MustCompile(`^[a-z]{1,4}\d{1,6}$`)

// billRefRe finds a bill number in a query however it is written: "H.4267",
// "h 4267", "HB 1815", "H.R. 1234", "S. 1720", "House Bill 214", "SD.1818".
// The letters must be a known prefix (billPrefixes).
var billRefRe = regexp.MustCompile(`\b(house\s+bill|senate\s+bill|house\s+docket|senate\s+docket|house|senate|[a-z](?:\.?[a-z]){0,6})\.?\s*(?:no\.?\s*|#\s*)?(\d{1,6})\b`)

// billPrefixes gives the terms a bill number prefix is searched as. The
// Massachusetts "H.214" is often written "HB 214", and another state's
// "HB 214" may be written "H 214", so each finds the other.
var billPrefixes = map[string][]string{
	"h": {"h", "hb"}, "hb": {"hb", "h"}, "house": {"h", "hb"}, "housebill": {"h", "hb"},
	"s": {"s", "sb"}, "sb": {"sb", "s"}, "senate": {"s", "sb"}, "senatebill": {"s", "sb"},
	"hd": {"hd"}, "sd": {"sd"}, "housedocket": {"hd"}, "senatedocket": {"sd"},
	"hr": {"hr"}, "hres": {"hres"}, "sres": {"sres"}, "hjres": {"hjres"}, "sjres": {"sjres"},
	"hconres": {"hconres"}, "sconres": {"sconres"},
	"ab": {"ab"}, "ajr": {"ajr"}, "acr": {"acr"}, "sr": {"sr"}, "hjr": {"hjr"}, "sjr": {"sjr"},
	"hcr": {"hcr"}, "scr": {"scr"}, "hf": {"hf"}, "sf": {"sf"}, "lb": {"lb"}, "ld": {"ld"},
}

// titles are left out of a query that names a bill: in "S.118 (Sen.
// DiDomenico)" the name says who, "Sen." nothing.
var titles = map[string]bool{"sen": true, "sens": true, "rep": true, "reps": true, "senator": true, "representative": true}

// ---------------------------------------------------------------------------
// Queries
// ---------------------------------------------------------------------------

// alt is one way to match a word of the query: all its terms must be present.
type alt struct {
	terms []string
	w     float64
}

// clause is a word of the query; a policy matches it by any of its alts.
type clause []alt

// related lists terms searched along with a word, at a lower weight. Keys and
// terms are written plainly; they are tokenised like everything else.
var related = map[string][]string{
	"privacy":      {"personal information", "personal data", "data protection", "data broker", "surveillance", "confidentiality", "biometric", "consumer data", "location data", "tracking"},
	"surveillance": {"privacy", "monitoring", "facial recognition"},
	"gun":          {"firearm", "firearms", "weapon", "ammunition"},
	"firearm":      {"gun", "weapon"},
	"abortion":     {"reproductive", "pregnancy"},
	"marijuana":    {"cannabis"},
	"cannabis":     {"marijuana"},
	"climate":      {"greenhouse", "emission", "carbon", "clean energy"},
	"housing":      {"rent", "tenant", "eviction", "zoning", "affordable housing"},
	"rent":         {"tenant", "landlord", "housing"},
	"immigration":  {"immigrant", "asylum", "visa", "deportation"},
	"ai":           {"artificial intelligence", "algorithm", "automated decision", "machine learning"},
	"police":       {"law enforcement", "policing"},
	"healthcare":   {"health care", "medicaid", "medicare", "health insurance"},
	"education":    {"school", "student", "teacher"},
	"school":       {"education", "student"},
	"voting":       {"election", "ballot", "voter"},
	"election":     {"voting", "ballot", "voter"},
	"tax":          {"taxation", "revenue"},
	"childcare":    {"child care", "early education"},
	"transit":      {"mbta", "transportation", "bus", "rail"},
	"internet":     {"broadband", "online"},
	"veteran":      {"veterans", "military"},
	"wage":         {"minimum wage", "pay", "salary"},
}

// relatedTerms gives each word's related terms; a two-word phrase is one
// term ("personal data") that matches only the words side by side.
var relatedTerms = sync.OnceValue(func() map[string][][]string {
	out := map[string][][]string{}
	for k, vs := range related {
		key := Tokens(k)
		if len(key) != 1 {
			continue
		}
		for _, v := range vs {
			switch ts := Tokens(v); {
			case len(ts) == 2:
				out[key[0]] = append(out[key[0]], []string{ts[0] + " " + ts[1]})
			case len(ts) > 0:
				out[key[0]] = append(out[key[0]], ts)
			}
		}
	}
	return out
})

// relatedPhrases are the two-word related terms, which documents index.
var relatedPhrases = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, alts := range relatedTerms() {
		for _, a := range alts {
			if len(a) == 1 && strings.Contains(a[0], " ") {
				out[a[0]] = true
			}
		}
	}
	return out
})

// Weights of the looser ways a word matches.
const (
	wPrefix  = 0.7
	wTypo    = 0.5
	wRelated = 0.45
	wNumber  = 1.8 // a bill number, at least
)

// parseQuery turns a query into clauses, using the vocabulary of the store
// to find words that start with, or are a typo away from, a query word.
func parseQuery(query string, vocab map[string]int) []clause {
	low := fold(strings.ToLower(strings.TrimSpace(query)))
	out, rest := billClauses(low)
	if len(out) == 0 {
		if n := compactNumber(low); n != "" && billNumberRe.MatchString(n) {
			return []clause{{{terms: []string{n}, w: 2}}}
		}
	}
	seen := map[string]bool{}
	for _, raw := range rawWords(rest) {
		toks := Tokens(raw)
		if len(toks) == 0 || seen[toks[0]] || (len(out) > 0 && titles[raw]) {
			continue
		}
		t := toks[0]
		seen[t] = true
		c := clause{{terms: []string{t}, w: 1}}
		have := map[string]bool{t: true}
		known := vocab[t] > 0
		// The start of a longer word: from 4 letters, or from 3 when the
		// word itself is not a word anywhere ("pri" is not, "tax" is).
		prefix := utf8.RuneCountInString(raw) >= 4 || (!known && utf8.RuneCountInString(raw) >= 3)
		// A typo only when the word is found nowhere as written.
		typo := !known && len(t) >= 5
		if prefix || typo {
			for v := range vocab {
				if have[v] {
					continue
				}
				switch {
				// the word as typed, not its stem: "housing" must not
				// reach "house"
				case prefix && strings.HasPrefix(v, raw):
					c = append(c, alt{terms: []string{v}, w: wPrefix})
					have[v] = true
				case typo && abs(len(v)-len(t)) <= 1 && within1(v, t):
					c = append(c, alt{terms: []string{v}, w: wTypo})
					have[v] = true
				}
			}
		}
		for _, r := range relatedTerms()[t] {
			c = append(c, alt{terms: r, w: wRelated})
		}
		out = append(out, c)
	}
	return out
}

// BillRef is a bill number named in a query.
type BillRef struct {
	Prefix string // as searched: "h", "s", "hr", "hd", "hjres", ...
	Number string // without leading zeros
}

// BillRefs returns the bill numbers a query names, however they are written:
// "H.R. 1234" and "hr1234" are both {hr 1234}, "Senate Bill 118" is {s 118}.
func BillRefs(query string) []BillRef {
	var out []BillRef
	seen := map[BillRef]bool{}
	for _, m := range scanBillRefs(fold(strings.ToLower(query))) {
		r := BillRef{m.vs[0], m.num}
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

type billMatch struct {
	from, to int
	vs       []string // the prefixes searched, the usual one first
	num      string
}

func scanBillRefs(low string) []billMatch {
	var out []billMatch
	for _, m := range billRefRe.FindAllStringSubmatchIndex(low, -1) {
		pre := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return r
			}
			return -1
		}, low[m[2]:m[3]])
		vs, ok := billPrefixes[pre]
		num := strings.TrimLeft(low[m[4]:m[5]], "0")
		if ok && num != "" {
			out = append(out, billMatch{m[0], m[1], vs, num})
		}
	}
	return out
}

// billClauses finds the bill numbers in a query, each a clause that matches
// the bill however its number is written, and returns the rest of the query.
func billClauses(low string) ([]clause, string) {
	var out []clause
	var rest strings.Builder
	seen := map[string]bool{}
	last := 0
	for _, m := range scanBillRefs(low) {
		if !seen[m.vs[0]+m.num] {
			seen[m.vs[0]+m.num] = true
			var c clause
			for i, v := range m.vs {
				w := 2.0
				if i > 0 {
					w = wNumber
				}
				c = append(c, alt{terms: []string{v + m.num}, w: w})
			}
			out = append(out, c)
		}
		rest.WriteString(low[last:m.from])
		rest.WriteByte(' ')
		last = m.to
	}
	rest.WriteString(low[last:])
	return out, rest.String()
}

func rawWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// within1 reports whether two words are at most one edit apart.
func within1(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:] || (i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:])
	}
	return a[i:] == b[i+1:]
}

// ---------------------------------------------------------------------------
// Scoring
// ---------------------------------------------------------------------------

type hit struct {
	p     *Policy
	score float64
	terms []string // the terms that matched, for the passage
}

// search ranks candidates for a query. The caller holds s.mu for reading.
func (s *Store) search(query string, cand []*Policy) []hit {
	ix := s.sidx
	ix.mu.Lock()
	defer ix.mu.Unlock()
	docs := make([]*docIndex, len(cand))
	for i, p := range cand {
		docs[i] = ix.index(p, s.textIfAny)
	}
	clauses := parseQuery(query, ix.vocab)
	if len(clauses) == 0 {
		return nil
	}
	// how many candidates hold each term, for its rarity
	df := map[string]int{}
	for _, c := range clauses {
		for _, a := range c {
			for _, t := range a.terms {
				df[t] = 0
			}
		}
	}
	for _, d := range docs {
		for t := range df {
			if _, ok := d.terms[t]; ok {
				df[t]++
			}
		}
	}
	n := float64(len(docs))
	idf := func(t string) float64 {
		return math.Log(1 + (n-float64(df[t])+0.5)/(float64(df[t])+0.5))
	}
	termScore := func(d *docIndex, t string) float64 {
		c, ok := d.terms[t]
		if !ok {
			return 0
		}
		var s float64
		for f := 0; f < nFields; f++ {
			if c[f] == 0 {
				continue
			}
			x := float64(c[f])
			k := 1.2
			if f == fText {
				k = 4 // long texts repeat words; a title says more
			}
			s += fieldWeight[f] * x / (x + k)
		}
		// a word found in many places adds less and less: a rare word in
		// the title beats a common one found everywhere
		return idf(t) * 3 * s / (s + 2)
	}
	phrase := strings.ToLower(strings.TrimSpace(query))
	var hits []hit
	for i, d := range docs {
		var total, covered float64
		var terms []string
		named := false // the query names the bill by its number
		for _, c := range clauses {
			best, bestW, bestTerms := 0.0, 0.0, []string(nil)
			for _, a := range c {
				sc := math.Inf(1)
				for _, t := range a.terms {
					sc = math.Min(sc, termScore(d, t))
				}
				if sc*a.w > best {
					best, bestW, bestTerms = sc*a.w, a.w, a.terms
				}
			}
			if best > 0 {
				named = named || bestW >= wNumber
				// a word matched as written counts fully; a looser match less
				covered += math.Min(1, bestW)
				total += best
				terms = append(terms, bestTerms...)
			}
		}
		coverage := covered / float64(len(clauses))
		// a long query is about what most of its words say: a bill that
		// shares one word of six with it is not a result
		if covered == 0 || (len(clauses) >= 3 && coverage < 0.34 && !named) {
			continue
		}
		total *= 0.3 + 0.7*coverage*coverage
		if len(clauses) > 1 && strings.Contains(strings.ToLower(cand[i].Title), phrase) {
			total *= 1.5
		}
		hits = append(hits, hit{p: cand[i], score: total, terms: terms})
	}
	sort.SliceStable(hits, func(a, b int) bool {
		if hits[a].score != hits[b].score {
			return hits[a].score > hits[b].score
		}
		return hits[a].p.Published.After(hits[b].p.Published)
	})
	return hits
}

// textIfAny returns a policy's cached text, or "" when there is none.
func (s *Store) textIfAny(id string) string {
	if !s.hasText(id) {
		return ""
	}
	b, err := os.ReadFile(s.textPath(id))
	if err != nil {
		return ""
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Passages
// ---------------------------------------------------------------------------

// Markers around the matched word in a passage.
const (
	MatchStart = "\x01"
	MatchEnd   = "\x02"
)

// passage finds where a search matched a policy outside its title, as a
// short passage with the matched word marked, or "" when the title matched.
func (s *Store) passage(p *Policy, terms []string) string {
	want := map[string]bool{}
	for _, t := range terms {
		want[t] = true
	}
	if titleHas(p.Title, want) {
		return ""
	}
	var fields []string
	if p.Summary != nil {
		fields = append(fields, p.Summary.Text)
	}
	fields = append(fields, p.Abstract, p.Status)
	var names []string
	for _, sp := range p.Sponsors {
		names = append(names, sp.Name)
	}
	if len(names) > 0 {
		fields = append(fields, "Sponsors: "+strings.Join(names, ", "))
	}
	for _, f := range fields {
		if ps := passageIn(f, want); ps != "" {
			return ps
		}
	}
	if t := s.textIfAny(p.ID); t != "" {
		if len(t) > maxIndexedText {
			t = t[:maxIndexedText]
		}
		return passageIn(t, want)
	}
	return ""
}

func titleHas(title string, want map[string]bool) bool {
	for _, t := range Tokens(title) {
		if want[t] {
			return true
		}
	}
	return false
}

// passageIn returns about 200 characters of text around the first wanted
// term: a word, or a two-word phrase whose words stand side by side.
func passageIn(text string, want map[string]bool) string {
	if text == "" {
		return ""
	}
	type word struct {
		from, to int
		term     string
	}
	low := strings.ToLower(text)
	var prev *word
	for i := 0; i < len(low); {
		r, size := utf8.DecodeRuneInString(low[i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			i += size
			continue
		}
		j := i
		for j < len(low) {
			r2, s2 := utf8.DecodeRuneInString(low[j:])
			if !unicode.IsLetter(r2) && !unicode.IsDigit(r2) {
				break
			}
			j += s2
		}
		w := low[i:j]
		i = j
		if len(w) < 2 || stop[w] {
			continue
		}
		cur := &word{from: j - len(w), to: j, term: stem(fold(w))}
		switch {
		case prev != nil && want[prev.term+" "+cur.term]:
			return cut(text, prev.from, cur.to)
		case want[cur.term]:
			return cut(text, cur.from, cur.to)
		}
		prev = cur
	}
	return ""
}

// cut marks text[start:end] and keeps some words on either side.
func cut(text string, start, end int) string {
	from := wordStart(text, max(0, start-90))
	to := wordEnd(text, min(len(text), end+110))
	out := strings.Join(strings.Fields(text[from:start]), " ")
	if out != "" {
		out += " "
	}
	out += MatchStart + strings.Join(strings.Fields(text[start:end]), " ") + MatchEnd + collapse(text[end:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(text) {
		out += "…"
	}
	return out
}

// collapse joins whitespace but keeps one space at the start when there was
// any, so the word after the match stays apart from it.
func collapse(s string) string {
	lead := s != "" && unicode.IsSpace(rune(s[0]))
	out := strings.Join(strings.Fields(s), " ")
	if lead && out != "" {
		out = " " + out
	}
	return out
}

func wordStart(s string, i int) int {
	for i > 0 && i < len(s) && !unicode.IsSpace(rune(s[i-1])) {
		i--
	}
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return i
}

func wordEnd(s string, i int) int {
	for i < len(s) && !unicode.IsSpace(rune(s[i])) {
		i++
	}
	return i
}
