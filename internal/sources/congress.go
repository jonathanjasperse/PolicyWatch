package sources

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

// Any federal bill by its number. GovInfo publishes the status of every bill
// of Congress as one file per bill, with no key: title, sponsors, history,
// the Congressional Research Service's summary and the printed versions. The
// app reads a bill's file when a search names it, or when the bill is
// opened.

var billStatusURL = "https://www.govinfo.gov/bulkdata/BILLSTATUS"

// federalLabel writes the number prefix of each kind of federal bill, by its
// type in GovInfo.
var federalLabel = map[string]string{
	"hr": "H.R.", "s": "S.", "hres": "H.Res.", "sres": "S.Res.",
	"hjres": "H.J.Res.", "sjres": "S.J.Res.", "hconres": "H.Con.Res.", "sconres": "S.Con.Res.",
}

// FederalRef is a federal bill named in a search.
type FederalRef struct {
	Congress int
	Type     string // GovInfo's: hr, s, hres, sres, hjres, sjres, hconres, sconres
	Number   string
}

// ID is the id the app gives the bill.
func (r FederalRef) ID() string { return fmt.Sprintf("us-bill:%d-%s-%s", r.Congress, r.Type, r.Number) }

// Label writes the bill's number as Congress does: "H.R. 1234".
func (r FederalRef) Label() string { return federalLabel[r.Type] + " " + r.Number }

var congressRe = regexp.MustCompile(`(?i)\b(\d{2,3})(?:st|nd|rd|th)?\s+congress\b`)

// FederalRefs finds the federal bills a search names: in the Congress it
// names ("H.R. 1 118th Congress"), or else in the sitting one, and in the
// first half year of a new Congress also in the last.
func FederalRefs(query string, now time.Time) []FederalRef {
	cur := CurrentCongress(now)
	congresses := []int{cur}
	if m := congressRe.FindStringSubmatch(query); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 93 && n <= cur {
			congresses = []int{n}
		}
	} else if start := 1789 + 2*(cur-1); now.Before(time.Date(start, time.July, 1, 0, 0, 0, 0, time.Local)) {
		congresses = append(congresses, cur-1)
	}
	var out []FederalRef
	for _, r := range policy.BillRefs(query) {
		if _, ok := federalLabel[r.Prefix]; !ok {
			continue
		}
		for _, c := range congresses {
			out = append(out, FederalRef{Congress: c, Type: r.Prefix, Number: r.Number})
		}
	}
	return out
}

// ParseFederalID reads an id the app gives a federal bill
// ("us-bill:119-hr-1234").
func ParseFederalID(id string) (FederalRef, bool) {
	rest, ok := strings.CutPrefix(id, "us-bill:")
	if !ok {
		return FederalRef{}, false
	}
	parts := strings.Split(rest, "-")
	if len(parts) != 3 {
		return FederalRef{}, false
	}
	c, err := strconv.Atoi(parts[0])
	if _, known := federalLabel[parts[1]]; err != nil || !known || parts[2] == "" {
		return FederalRef{}, false
	}
	return FederalRef{Congress: c, Type: parts[1], Number: parts[2]}, true
}

// ErrNoBill is returned for a bill number Congress does not have (yet).
var ErrNoBill = errors.New("no such bill")

// FederalBill reads one federal bill from GovInfo.
func (f *Fetcher) FederalBill(ctx context.Context, r FederalRef) (*policy.Policy, error) {
	u := fmt.Sprintf("%s/%d/%s/BILLSTATUS-%d%s%s.xml", billStatusURL, r.Congress, r.Type, r.Congress, r.Type, r.Number)
	b, err := f.Get(ctx, u, map[string]string{"Accept": "application/xml, text/xml"})
	var he *HTTPError
	if errors.As(err, &he) && he.Code == 404 {
		return nil, ErrNoBill
	}
	if err != nil {
		return nil, err
	}
	var bs billStatus
	if err := xml.Unmarshal(b, &bs); err != nil {
		return nil, err
	}
	p := bs.policy()
	if p == nil {
		return nil, ErrNoBill
	}
	return p, nil
}

type bsPerson struct {
	ID       string `xml:"bioguideId"`
	FullName string `xml:"fullName"`
}

type billStatus struct {
	Bill struct {
		Number         string `xml:"number"`
		Type           string `xml:"type"`
		Congress       string `xml:"congress"`
		IntroducedDate string `xml:"introducedDate"`
		Title          string `xml:"title"`
		Titles         []struct {
			Type  string `xml:"titleType"`
			Title string `xml:"title"`
		} `xml:"titles>item"`
		Actions []struct {
			Date   string `xml:"actionDate"`
			Text   string `xml:"text"`
			Source string `xml:"sourceSystem>name"`
		} `xml:"actions>item"`
		Sponsors   []bsPerson `xml:"sponsors>item"`
		Cosponsors []bsPerson `xml:"cosponsors>item"`
		Summaries  []struct {
			Date string `xml:"actionDate"`
			Text string `xml:"text"`
		} `xml:"summaries>summary"`
		TextVersions []struct {
			URLs []string `xml:"formats>item>url"`
		} `xml:"textVersions>item"`
		LatestAction struct {
			Date string `xml:"actionDate"`
			Text string `xml:"text"`
		} `xml:"latestAction"`
		Laws []struct {
			Type   string `xml:"type"`
			Number string `xml:"number"`
		} `xml:"laws>item"`
	} `xml:"bill"`
}

// maxFederalAbstract is how much of the Congressional Research Service's
// summary is kept as a bill's abstract.
const maxFederalAbstract = 2400

func (bs billStatus) policy() *policy.Policy {
	b := bs.Bill
	typ := strings.ToLower(b.Type)
	label, ok := federalLabel[typ]
	if !ok || b.Number == "" || b.Congress == "" || strings.TrimSpace(b.Title) == "" {
		return nil
	}
	title := cleanTitle(b.Title)
	p := &policy.Policy{
		ID:         fmt.Sprintf("us-bill:%s-%s-%s", b.Congress, typ, b.Number),
		Source:     "govinfo-bills",
		SourceName: "Congress · GovInfo",
		Level:      "federal",
		Kind:       policy.KindBill,
		Number:     label + " " + b.Number,
		Title:      title,
		Agency:     ordinal(b.Congress) + " Congress",
		Status:     cleanTitle(b.LatestAction.Text),
		Published:  parseDate(b.IntroducedDate),
		Updated:    parseDate(b.LatestAction.Date),
		URL:        fmt.Sprintf("https://www.congress.gov/bill/%s-congress/%s/%s", ordinal(b.Congress), billTypePath[typ], b.Number),
		FetchedAt:  time.Now(),
	}
	if len(b.Laws) > 0 {
		p.Kind = policy.KindLaw
	}
	if p.Updated.IsZero() {
		p.Updated = p.Published
	}

	// the other names it goes by, which search also finds: popular names
	// first, then short titles; not the names of parts of it
	var aka []string
	seen := map[string]bool{strings.ToLower(title): true}
	for _, kind := range []string{"Popular Title", "Short Title"} {
		for _, t := range b.Titles {
			name := cleanTitle(t.Title)
			if strings.Contains(t.Type, kind) && !strings.Contains(t.Type, "portions") && name != "" && !seen[strings.ToLower(name)] {
				seen[strings.ToLower(name)] = true
				aka = append(aka, name)
			}
		}
	}
	abstract := ""
	if len(aka) > 0 {
		abstract = "Also known as: " + strings.Join(aka, "; ") + ". "
	}
	// the latest summary, without the title it starts with
	if n := len(b.Summaries); n > 0 {
		var paras []string
		for _, para := range strings.Split(b.Summaries[n-1].Text, "</p>") {
			s := cleanAction(html.UnescapeString(tagRe.ReplaceAllString(para, " ")))
			if s != "" && !(len(paras) == 0 && seen[strings.ToLower(s)]) {
				paras = append(paras, s)
			}
		}
		abstract += strings.Join(paras, " ")
	}
	p.Abstract = truncWords(strings.TrimSpace(abstract), maxFederalAbstract)

	// the newest printed version, as a web page
	if len(b.TextVersions) > 0 {
		for _, u := range b.TextVersions[0].URLs {
			if strings.HasSuffix(u, ".xml") && strings.Contains(u, "/xml/") {
				p.TextURL = strings.TrimSuffix(strings.Replace(u, "/xml/", "/html/", 1), ".xml") + ".htm"
				break
			}
		}
	}

	add := func(x bsPerson, primary bool) {
		if x.FullName != "" {
			p.Sponsors = append(p.Sponsors, policy.Sponsor{Name: x.FullName, PersonID: "bioguide:" + x.ID, Primary: primary})
		}
	}
	for _, x := range b.Sponsors {
		add(x, true)
	}
	for _, x := range b.Cosponsors {
		add(x, false)
	}

	// The history is listed newest first, some steps twice: once by the
	// chamber, once by the Library of Congress.
	done := map[string]bool{}
	for i := len(b.Actions) - 1; i >= 0; i-- {
		a := b.Actions[i]
		text := cleanAction(a.Text)
		if text == "" || done[a.Date+text] {
			continue
		}
		done[a.Date+text] = true
		org := ""
		switch {
		case strings.Contains(a.Source, "House"):
			org = "House"
		case strings.Contains(a.Source, "Senate"):
			org = "Senate"
		}
		p.Actions = append(p.Actions, policy.Action{Date: day10(a.Date), Org: org, Text: text})
	}
	sort.SliceStable(p.Actions, func(i, j int) bool { return p.Actions[i].Date < p.Actions[j].Date })
	return p
}

// ---------------------------------------------------------------------------
// Looking bills up for a search
// ---------------------------------------------------------------------------

// foundSet is the catalog set of federal bills looked up for searches, and
// how many it keeps.
const (
	foundSet = "us-found"
	foundMax = 500
)

// missingWait is how long a number Congress does not have is not asked for
// again.
const missingWait = 6 * time.Hour

// FederalToLookUp returns the bills of refs the app has not read, leaving out
// numbers Congress did not have when asked lately.
func (a *Aggregator) FederalToLookUp(refs []FederalRef) []FederalRef {
	var out []FederalRef
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range refs {
		if _, ok := a.Store.Get(r.ID()); ok {
			continue
		}
		if t, ok := a.missing[r.ID()]; ok && time.Since(t) < missingWait {
			continue
		}
		out = append(out, r)
	}
	return out
}

// LookUpFederal reads federal bills named in a search and keeps the ones
// Congress has in the catalog, where search finds them. It returns the
// labels of the bills found and of the numbers Congress does not have.
func (a *Aggregator) LookUpFederal(ctx context.Context, refs []FederalRef) (found, missing []string, err error) {
	var ps []*policy.Policy
	for _, r := range refs {
		p, e := a.F.FederalBill(ctx, r)
		switch {
		case e == nil:
			ps = append(ps, p)
			found = append(found, r.Label())
		case errors.Is(e, ErrNoBill):
			missing = append(missing, r.Label())
			a.mu.Lock()
			if a.missing == nil {
				a.missing = map[string]time.Time{}
			}
			a.missing[r.ID()] = time.Now()
			a.mu.Unlock()
		default:
			err = e
		}
	}
	if len(ps) > 0 {
		if e := a.Store.AddToCatalog(foundSet, ps, foundMax); e != nil && err == nil {
			err = e
		}
	}
	return found, missing, err
}

// ReadFederalBill reads a federal bill again by its id, with its sponsors,
// history and summary.
func (a *Aggregator) ReadFederalBill(ctx context.Context, id string) (*policy.Policy, error) {
	r, ok := ParseFederalID(id)
	if !ok {
		return nil, errors.New("not a federal bill")
	}
	return a.F.FederalBill(ctx, r)
}
