package sources

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"policywatchai/internal/policy"
)

// The Massachusetts Legislature as a source of its own: the laws it has
// enacted, its committees' public hearings and the bills it has on the user's
// city or town. The bills of followed members and saved bills are read by
// the following job (follow.go).

const (
	maLawsMax       = 60                 // newest session laws kept
	maHearingsMax   = 40                 // hearings read per refresh, newest first
	maHearingsSince = 7 * 24 * time.Hour // held hearings stay this long
	maTownMax       = 25                 // newest bills about the city or town
	maTownFresh     = 24 * time.Hour     // a town bill read this recently is not read again
)

const maSourceName = "Massachusetts Legislature"

type maSessionLaw struct {
	Year          int        `json:"Year"`
	ChapterNumber string     `json:"ChapterNumber"`
	Type          string     `json:"Type"` // Acts or Resolves
	ApprovalType  string     `json:"ApprovalType"`
	Title         string     `json:"Title"`
	Status        string     `json:"Status"`
	ApprovedDate  string     `json:"ApprovedDate"` // "Jan 15 2026"
	ChapterText   string     `json:"ChapterText"`  // HTML
	OriginBill    *maBillRef `json:"OriginBill"`
}

// MALaws returns the newest session laws: the acts and resolves that the
// Legislature passed and that became law. Their text, which the Legislature
// publishes with them, comes back by id.
func (f *Fetcher) MALaws(ctx context.Context, now time.Time, max int) ([]*policy.Policy, map[string]string, error) {
	var laws []maSessionLaw
	err := f.maGet(ctx, fmt.Sprintf("/SessionLaws/%d", now.Year()), &laws)
	if len(laws) < max {
		// early in the year, the end of the last one too
		var prev []maSessionLaw
		if perr := f.maGet(ctx, fmt.Sprintf("/SessionLaws/%d", now.Year()-1), &prev); perr == nil {
			laws = append(laws, prev...)
			err = nil
		}
	}
	if err != nil && len(laws) == 0 {
		return nil, nil, err
	}

	type dated struct {
		l   maSessionLaw
		on  time.Time
		num int
	}
	ds := make([]dated, 0, len(laws))
	for _, l := range laws {
		if l.ChapterNumber == "" || l.Year == 0 {
			continue
		}
		on, _ := time.Parse("Jan 2 2006", strings.Join(strings.Fields(l.ApprovedDate), " "))
		n, _ := strconv.Atoi(l.ChapterNumber)
		ds = append(ds, dated{l, on, n})
	}
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if !a.on.Equal(b.on) {
			return a.on.After(b.on)
		}
		if a.l.Year != b.l.Year {
			return a.l.Year > b.l.Year
		}
		return a.num > b.num
	})
	if len(ds) > max {
		ds = ds[:max]
	}

	out := make([]*policy.Policy, 0, len(ds))
	texts := map[string]string{}
	for _, d := range ds {
		p, text := maLawPolicy(d.l, d.on)
		out = append(out, p)
		if text != "" {
			texts[p.ID] = text
		}
	}
	return out, texts, nil
}

func maLawPolicy(l maSessionLaw, on time.Time) (*policy.Policy, string) {
	kind := nonEmpty(l.Type, "Acts")
	chapter := fmt.Sprintf("Chapter %s of the %s of %d", l.ChapterNumber, kind, l.Year)
	p := &policy.Policy{
		ID:         fmt.Sprintf("ma:%s:%d:%s", strings.ToLower(kind), l.Year, l.ChapterNumber),
		Source:     "malegislature",
		SourceName: maSourceName,
		Level:      "state",
		State:      "MA",
		Kind:       policy.KindLaw,
		Number:     chapter,
		Title:      capsTitle(l.Title),
		Agency:     maSourceName,
		Status:     nonEmpty(l.Status, l.ApprovalType),
		Published:  on,
		Updated:    on,
		URL:        fmt.Sprintf("https://malegislature.gov/Laws/SessionLaws/%s/%d/Chapter%s", url.PathEscape(kind), l.Year, url.PathEscape(l.ChapterNumber)),
		FetchedAt:  time.Now(),
	}
	if p.Published.IsZero() {
		p.Published = time.Date(l.Year, time.January, 1, 0, 0, 0, 0, time.UTC)
		p.Updated = p.Published
	}
	if b := l.OriginBill; b != nil {
		if t := strings.TrimSpace(b.Title); t != "" {
			p.Title = t
		}
		if n := b.number(); n != "" {
			p.Number += " (" + maPretty(n) + ")"
		}
		if b.GeneralCourtNumber > 0 {
			p.Agency = fmt.Sprintf("%s · %s General Court", maSourceName, ordinalN(b.GeneralCourtNumber))
		}
		seen := map[string]bool{}
		add := func(x *maPerson, primary bool) {
			if x == nil || x.Name == "" || seen[x.ID] {
				return
			}
			seen[x.ID] = true
			p.Sponsors = append(p.Sponsors, policy.Sponsor{Name: x.Name, PersonID: "ma:" + x.ID, Primary: primary})
		}
		add(b.PrimarySponsor, true)
		for i := range b.Cosponsors {
			add(&b.Cosponsors[i], false)
		}
	}
	var text string
	if strings.TrimSpace(l.ChapterText) != "" {
		body := HTMLToText([]byte("<html><body>" + l.ChapterText + "</body></html>"))
		p.Abstract = lawExcerpt(body, 320)
		text = strings.TrimSpace(chapter + "\n\n" + p.Title + "\n\n" + body)
	}
	return p, text
}

// lawExcerpt is the start of what a law does, after its preamble ("Whereas,
// ...") and the enacting clause ("Be it enacted ...").
func lawExcerpt(text string, max int) string {
	var parts []string
	for _, para := range strings.Split(text, "\n") {
		para = strings.Join(strings.Fields(para), " ")
		low := strings.ToLower(para)
		if para == "" || strings.HasPrefix(low, "whereas") || strings.HasPrefix(low, "be it enacted") || strings.HasPrefix(low, "approved,") {
			continue
		}
		parts = append(parts, para)
	}
	s := strings.Join(parts, " ")
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndex(s[:max], " ")
	if cut < max/2 {
		cut = max
	}
	return strings.TrimRight(s[:cut], " ,;:") + "…"
}

// capsTitle softens a title written in capitals ("AN ACT RELATIVE TO ...")
// for display; other titles are kept as they are.
func capsTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if strings.ToUpper(s) != s {
		return s
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// ---------------------------------------------------------------------------
// Jobs
// ---------------------------------------------------------------------------

// openStatesJob reads every bill of a state that changed since the last
// read. A read stopped early (the page cap, a limit on requests) picks up
// where it left off next time.
func (a *Aggregator) openStatesJob(key string, st policy.State) func(context.Context) ([]*policy.Policy, error) {
	return func(ctx context.Context) ([]*policy.Policy, error) {
		metaKey := "openstates-since:" + st.Code
		now := time.Now()
		since := now.Add(-osFirstLook)
		if t, err := time.Parse(time.RFC3339, a.Store.Meta(metaKey)); err == nil {
			since = t
		}
		if since.Before(now.Add(-osLongestLook)) {
			since = now.Add(-osLongestLook)
		}
		items, next, done, err := a.F.openStatesBills(ctx, key, st, since, osPagesPerRun)
		if err != nil {
			return nil, err
		}
		if done {
			// a little overlap, for changes recorded late
			next = maxTime(next, now.Add(-time.Hour))
			if next.After(now) {
				next = now
			}
		}
		_ = a.Store.SetMeta(metaKey, next.Format(time.RFC3339))
		return items, nil
	}
}

// How far back Open States is read: on the first run, and at most after the
// app was closed a long time; and how many pages of 20 one run reads.
const (
	osFirstLook   = 30 * 24 * time.Hour
	osLongestLook = 60 * 24 * time.Hour
	osPagesPerRun = 40
)

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// maJob reads the Legislature's new laws and its committees' hearings.
func (a *Aggregator) maJob() func(context.Context) ([]*policy.Policy, error) {
	return func(ctx context.Context) ([]*policy.Policy, error) {
		now := time.Now()
		laws, texts, lawErr := a.F.MALaws(ctx, now, maLawsMax)
		a.saveTexts(texts)

		// a hearing read two days after it was held will not change
		settled := func(id string) *policy.Policy {
			p, ok := a.Store.Get(id)
			if !ok {
				return nil
			}
			if t := hearingTime(p.HearingAt); !t.IsZero() && p.FetchedAt.After(t.Add(48*time.Hour)) {
				return p
			}
			return nil
		}
		a.mu.Lock()
		if a.maSkip == nil {
			a.maSkip = map[int]time.Time{}
		}
		skip := a.maSkip
		a.mu.Unlock()
		hearings, htexts, hearErr := a.F.MAHearings(ctx, now, maHearingsMax, settled, skip)
		a.saveTexts(htexts)

		out := append(laws, hearings...)
		out = append(out, a.maNewBills(ctx, now)...)
		switch {
		case ctx.Err() != nil && len(out) == 0:
			return nil, ctx.Err()
		case lawErr != nil && hearErr != nil:
			return nil, fmt.Errorf("laws: %s; hearings: %s", friendlyError(lawErr), friendlyError(hearErr))
		}
		return out, nil
	}
}

// maTownJob reads the bills the Legislature has on the user's city or town.
func (a *Aggregator) maTownJob(place string) func(context.Context) ([]*policy.Policy, error) {
	return func(ctx context.Context) ([]*policy.Policy, error) {
		cached := func(id string) *policy.Policy {
			if p, ok := a.Store.Get(id); ok && time.Since(p.FetchedAt) < maTownFresh {
				return p
			}
			return nil
		}
		var names func(string) string
		if a.MANames != nil {
			names = a.MANames(ctx)
		}
		return a.F.MATownBills(ctx, place, maTownMax, cached, names)
	}
}

// saveTexts caches document text a source publishes with its items.
func (a *Aggregator) saveTexts(texts map[string]string) {
	for id, t := range texts {
		if old, ok := a.Store.Text(id); ok && old == t {
			continue
		}
		_ = a.Store.SetText(id, t)
	}
}

// ---------------------------------------------------------------------------
// Hearings
// ---------------------------------------------------------------------------

type maHearing struct {
	EventID     int    `json:"EventId"`
	Name        string `json:"Name"`
	Status      string `json:"Status"`
	EventDate   string `json:"EventDate"` // Boston time, no zone
	Description string `json:"Description"`
	HearingHost *struct {
		CommitteeCode string `json:"CommitteeCode"`
	} `json:"HearingHost"`
	Location *struct {
		LocationName string `json:"LocationName"`
		AddressLine1 string `json:"AddressLine1"`
		City         string `json:"City"`
	} `json:"Location"`
	HearingAgendas []struct {
		Topic             string      `json:"Topic"`
		StartTime         string      `json:"StartTime"`
		EndTime           string      `json:"EndTime"`
		DocumentsInAgenda []maBillRef `json:"DocumentsInAgenda"`
	} `json:"HearingAgendas"`
}

// MAHearingID is the id the app gives a Massachusetts hearing.
func MAHearingID(eventID int) string { return fmt.Sprintf("ma:hearing:%d", eventID) }

// MAHearings returns the public hearings of the Legislature's committees
// that are coming up or were held in the last week, with the bills on their
// agendas. The Legislature lists hearings newest first; reading stops at the
// first few older ones. settled gives a hearing already read after it was
// held, which is not read again; skip holds the dates of events that are not
// committee hearings (commission meetings), kept by the caller between
// refreshes.
func (f *Fetcher) MAHearings(ctx context.Context, now time.Time, max int,
	settled func(id string) *policy.Policy, skip map[int]time.Time) ([]*policy.Policy, map[string]string, error) {
	var list []struct {
		EventID int `json:"EventId"`
	}
	if err := f.maGet(ctx, "/Hearings", &list); err != nil {
		return nil, nil, err
	}
	since := now.Add(-maHearingsSince)
	var out []*policy.Policy
	texts := map[string]string{}
	read, older := 0, 0
	for _, e := range list {
		if read >= max || older >= 3 {
			break
		}
		id := MAHearingID(e.EventID)
		var when time.Time
		if p := settledHearing(settled, id); p != nil {
			when = hearingTime(p.HearingAt)
		} else if t, ok := skip[e.EventID]; ok {
			when = t
		} else {
			read++
			var h maHearing
			if err := f.maGet(ctx, fmt.Sprintf("/Hearings/%d", e.EventID), &h); err != nil || h.EventID == 0 {
				if ctx.Err() != nil {
					return out, texts, ctx.Err()
				}
				continue
			}
			when = hearingTime(h.EventDate)
			p, text := maHearingPolicy(h, now)
			switch {
			case p == nil:
				if skip != nil {
					skip[e.EventID] = when
				}
			case !when.Before(since):
				out = append(out, p)
				texts[id] = text
			}
		}
		if !when.IsZero() && when.Before(since) {
			older++
		} else {
			older = 0
		}
	}
	return out, texts, nil
}

func settledHearing(settled func(string) *policy.Policy, id string) *policy.Policy {
	if settled == nil {
		return nil
	}
	return settled(id)
}

// hearingTime reads a Legislature time ("2026-12-10T09:00:00"), which is
// Boston time; the user's clock is taken to be on it.
func hearingTime(s string) time.Time {
	if len(s) > 19 {
		s = s[:19]
	}
	t, _ := time.ParseInLocation("2006-01-02T15:04:05", s, time.Local)
	return t
}

// maHearingPolicy makes a committee hearing an item; other events, such as
// commission meetings, give nil.
func maHearingPolicy(h maHearing, now time.Time) (*policy.Policy, string) {
	name := strings.TrimSpace(h.Name)
	if h.HearingHost == nil || h.HearingHost.CommitteeCode == "" || name == "" {
		return nil, ""
	}
	when := hearingTime(h.EventDate)
	desc := cleanAction(h.Description)
	title := name + " hearing"
	if desc != "" && len(desc) <= 110 {
		title = name + ": " + desc
	}
	var where []string
	if l := h.Location; l != nil {
		for _, s := range []string{l.LocationName, l.AddressLine1, l.City} {
			if s = strings.TrimSpace(s); s != "" {
				where = append(where, s)
			}
		}
	}

	type bill struct{ num, title, sponsor string }
	var bills []bill
	seen := map[string]bool{}
	var agenda strings.Builder
	for _, a := range h.HearingAgendas {
		if t := cleanAction(a.Topic); t != "" {
			fmt.Fprintf(&agenda, "\n%s", t)
			if st := hearingTime(a.StartTime); !st.IsZero() {
				fmt.Fprintf(&agenda, " (%s", st.Format("3:04 PM"))
				if et := hearingTime(a.EndTime); !et.IsZero() {
					fmt.Fprintf(&agenda, " to %s", et.Format("3:04 PM"))
				}
				agenda.WriteString(")")
			}
			agenda.WriteString("\n")
		}
		for _, d := range a.DocumentsInAgenda {
			n := d.number()
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			b := bill{num: maPretty(n), title: strings.Join(strings.Fields(d.Title), " ")}
			if d.PrimarySponsor != nil {
				b.sponsor = d.PrimarySponsor.Name
			}
			bills = append(bills, b)
			fmt.Fprintf(&agenda, "- %s: %s", b.num, b.title)
			if b.sponsor != "" {
				fmt.Fprintf(&agenda, " (filed by %s)", b.sponsor)
			}
			agenda.WriteString("\n")
		}
	}

	var abs strings.Builder
	if !when.IsZero() {
		abs.WriteString(when.Format("Monday, January 2 at 3:04 PM"))
	}
	if len(where) > 0 {
		if abs.Len() > 0 {
			abs.WriteString(", ")
		}
		abs.WriteString(strings.Join(where, ", "))
	}
	if abs.Len() > 0 {
		abs.WriteString(". ")
	}
	if desc != "" && !strings.Contains(title, desc) {
		abs.WriteString(truncWords(desc, 200) + " ")
	}
	switch len(bills) {
	case 0:
	case 1:
		fmt.Fprintf(&abs, "On the agenda: %s, %s.", bills[0].num, bills[0].title)
	default:
		fmt.Fprintf(&abs, "%d bills on the agenda, including ", len(bills))
		for i, b := range bills[:min(3, len(bills))] {
			if i > 0 {
				abs.WriteString("; ")
			}
			fmt.Fprintf(&abs, "%s, %s", b.num, truncWords(b.title, 90))
		}
		abs.WriteString(".")
	}

	pub := now
	if !when.IsZero() && when.Before(now) {
		pub = when
	}
	p := &policy.Policy{
		ID:         MAHearingID(h.EventID),
		Source:     "malegislature",
		SourceName: maSourceName,
		Level:      "state",
		State:      "MA",
		Kind:       policy.KindHearing,
		Title:      title,
		Abstract:   strings.TrimSpace(abs.String()),
		Agency:     name,
		Status:     strings.TrimSpace(h.Status),
		Published:  pub,
		Updated:    pub,
		URL:        fmt.Sprintf("https://malegislature.gov/Events/Hearings/Detail/%d", h.EventID),
		FetchedAt:  time.Now(),
	}
	if !when.IsZero() {
		p.HearingAt = when.Format("2006-01-02T15:04:05")
	}

	var text strings.Builder
	fmt.Fprintf(&text, "%s\n\n", title)
	if !when.IsZero() {
		fmt.Fprintf(&text, "When: %s\n", when.Format("Monday, January 2, 2006 at 3:04 PM"))
	}
	if len(where) > 0 {
		fmt.Fprintf(&text, "Where: %s\n", strings.Join(where, ", "))
	}
	if p.Status != "" {
		fmt.Fprintf(&text, "Status: %s\n", p.Status)
	}
	if desc != "" {
		fmt.Fprintf(&text, "\n%s\n", desc)
	}
	if agenda.Len() > 0 {
		fmt.Fprintf(&text, "\nAgenda\n%s", agenda.String())
	}
	return p, strings.TrimSpace(text.String())
}

func truncWords(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndex(s[:max], " ")
	if cut < max/2 {
		cut = max
	}
	return strings.TrimRight(s[:cut], " ,;:") + "…"
}

// ---------------------------------------------------------------------------
// Bills about a city or town
// ---------------------------------------------------------------------------

// MATownBills returns the newest bills the Legislature lists for a city or
// town (home rule petitions and other local bills), with their history and
// votes, marked with the place. cached gives a bill read recently, which is
// not read again; names gives the name of a member code, for votes.
func (f *Fetcher) MATownBills(ctx context.Context, place string, max int,
	cached func(id string) *policy.Policy, names func(string) string) ([]*policy.Policy, error) {
	city, err := f.maCity(ctx, place)
	if err != nil || city == "" {
		return nil, err
	}
	var refs []maBillRef
	if err := f.maGet(ctx, "/Cities/"+url.PathEscape(city)+"/Documents", &refs); err != nil {
		return nil, err
	}
	filed := func(r maBillRef) string {
		if r.PrimarySponsor != nil {
			return r.PrimarySponsor.ResponseDate
		}
		return ""
	}
	sort.SliceStable(refs, func(i, j int) bool { return filed(refs[i]) > filed(refs[j]) })
	court := MACourt(time.Now())
	var out []*policy.Policy
	seen := map[string]bool{}
	for _, r := range refs {
		n := r.number()
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		if len(seen) > max {
			break
		}
		c := court
		if r.GeneralCourtNumber > 0 {
			c = r.GeneralCourtNumber
		}
		if cached != nil {
			if p := cached(maID(c, n)); p != nil {
				p.Locality = city
				out = append(out, p)
				continue
			}
		}
		p, err := f.MABill(ctx, c, n, names)
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			continue
		}
		p.Locality = city
		out = append(out, p)
	}
	return out, nil
}

// maCity finds a place among the cities and towns the Legislature lists
// local bills for, or "" when it is not one of them.
func (f *Fetcher) maCity(ctx context.Context, place string) (string, error) {
	want := townKey(place)
	if want == "" {
		return "", nil
	}
	var cities []string
	if err := f.maGet(ctx, "/Documents/SupportedCities", &cities); err != nil {
		return "", err
	}
	for _, c := range cities {
		if townKey(c) == want {
			return strings.TrimSpace(c), nil
		}
	}
	return "", nil
}

// townKey compares place names: "Town of Acton", "Acton town" and "acton"
// are the same.
func townKey(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	for _, pre := range []string{"city of ", "town of "} {
		s = strings.TrimPrefix(s, pre)
	}
	for _, suf := range []string{" city", " town"} {
		s = strings.TrimSuffix(s, suf)
	}
	return s
}

// ---------------------------------------------------------------------------
// Every bill: newly filed ones in the feed, all of them for search
// ---------------------------------------------------------------------------

// How far back newly filed Massachusetts bills are listed in the feed, and
// how often the Legislature's list of all bills (about 13 MB) is read.
const (
	maNewSince  = 90 * 24 * time.Hour
	maListEvery = 6 * time.Hour
)

// maCatalogSet names the catalog set of a General Court's bills.
func maCatalogSet(court int) string { return fmt.Sprintf("ma-%d", court) }

// maNewBills reads the Legislature's list of every bill and docket of the
// session. All of them go in the store's catalog, so a search finds any bill;
// the ones filed recently are returned for the feed. The list has no
// history, so a bill already read with its history (because it is followed,
// saved, opened or about the user's town) is left as it is.
func (a *Aggregator) maNewBills(ctx context.Context, now time.Time) []*policy.Policy {
	const metaKey = "ma-bills-read"
	court := MACourt(now)
	set := maCatalogSet(court)
	defer a.maPreviousCourt(ctx, court, now)
	if t, err := time.Parse(time.RFC3339, a.Store.Meta(metaKey)); err == nil && now.Sub(t) < maListEvery && a.Store.CatalogSets()[set] > 0 {
		return nil
	}
	refs, err := a.F.MADocuments(ctx, court)
	if err != nil || len(refs) == 0 {
		return nil
	}
	_ = a.Store.SetMeta(metaKey, now.Format(time.RFC3339))
	var all, out []*policy.Policy
	for _, r := range refs {
		p := maListedBill(r, court)
		if p == nil {
			continue
		}
		all = append(all, p)
		if !maRecent(p, now) {
			continue
		}
		if old, ok := a.Store.Get(p.ID); ok && len(old.Actions) > 0 {
			continue
		}
		c := *p // the feed item is apart from the catalog bill
		out = append(out, &c)
	}
	_ = a.Store.SetCatalog(set, all)
	a.Store.WarmSearch()
	return out
}

// maKeepPrevious is how long into a new General Court the bills of the last
// one stay searchable: through June, while most of them are filed again
// under new numbers.
func maKeepPrevious(court int, now time.Time) bool {
	y := 2025 + 2*(court-194) // the year the court was sworn in
	return now.Before(time.Date(y, time.July, 1, 0, 0, 0, 0, time.Local))
}

// maPreviousCourt keeps the last General Court's bills searchable early in a
// new one, reading them once (they no longer change), and lets older courts'
// bills go.
func (a *Aggregator) maPreviousCourt(ctx context.Context, court int, now time.Time) {
	prev := maCatalogSet(court - 1)
	keep := maKeepPrevious(court, now)
	for set := range a.Store.CatalogSets() {
		if strings.HasPrefix(set, "ma-") && set != maCatalogSet(court) && (set != prev || !keep) {
			a.Store.DropCatalog(set)
		}
	}
	if !keep || a.Store.CatalogSets()[prev] > 0 || ctx.Err() != nil {
		return
	}
	refs, err := a.F.MADocuments(ctx, court-1)
	if err != nil || len(refs) == 0 {
		return
	}
	var all []*policy.Policy
	for _, r := range refs {
		if p := maListedBill(r, court-1); p != nil {
			all = append(all, p)
		}
	}
	_ = a.Store.SetCatalog(prev, all)
	a.Store.WarmSearch()
}

// MADocuments returns every bill and docket of a General Court.
func (f *Fetcher) MADocuments(ctx context.Context, court int) ([]maBillRef, error) {
	var refs []maBillRef
	err := f.maGet(ctx, fmt.Sprintf("/GeneralCourts/%d/Documents", court), &refs)
	return refs, err
}

// maRecent reports a bill filed recently enough for the feed.
func maRecent(p *policy.Policy, now time.Time) bool {
	return !p.Published.IsZero() && !p.Published.Before(now.Add(-maNewSince))
}

// maListedBill makes an item of a bill or docket in the Legislature's list
// of all bills: its number, title, sponsors and the day it was filed (when
// the list gives a sponsor's date), or nil when it has no number or title.
func maListedBill(r maBillRef, court int) *policy.Policy {
	n := r.number()
	title := strings.Join(strings.Fields(r.Title), " ")
	if n == "" || title == "" {
		return nil
	}
	if r.GeneralCourtNumber > 0 {
		court = r.GeneralCourtNumber
	}
	p := &policy.Policy{
		ID:         maID(court, n),
		Source:     "malegislature",
		SourceName: maSourceName,
		Level:      "state",
		State:      "MA",
		Kind:       policy.KindBill,
		Number:     maPretty(n),
		Title:      title,
		Agency:     fmt.Sprintf("%s · %s General Court", maSourceName, ordinalN(court)),
		URL:        fmt.Sprintf("https://malegislature.gov/Bills/%d/%s", court, n),
		FetchedAt:  time.Now(),
	}
	if r.DocketNumber != "" && r.DocketNumber != n {
		p.Docket = maPretty(r.DocketNumber)
	}
	if r.PrimarySponsor != nil {
		if filed := hearingTime(r.PrimarySponsor.ResponseDate); !filed.IsZero() {
			day := time.Date(filed.Year(), filed.Month(), filed.Day(), 0, 0, 0, 0, time.UTC)
			p.Status = "Filed " + filed.Format("January 2, 2006")
			p.Published, p.Updated = day, day
		}
	}
	seen := map[string]bool{}
	add := func(x *maPerson, primary bool) {
		if x == nil || x.Name == "" || seen[x.ID] {
			return
		}
		seen[x.ID] = true
		p.Sponsors = append(p.Sponsors, policy.Sponsor{Name: x.Name, PersonID: "ma:" + x.ID, Primary: primary})
	}
	add(r.PrimarySponsor, true)
	for i := range r.Cosponsors {
		add(&r.Cosponsors[i], false)
	}
	return p
}
