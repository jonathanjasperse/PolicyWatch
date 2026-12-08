package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

// The Massachusetts Legislature publishes its members, bills, histories and
// roll calls through a public API that needs no key.
var maAPI = "https://malegislature.gov/api"

// MACourt is the number of the General Court (the two-year Massachusetts
// legislature) sitting at t: the 194th in 2025 and 2026. A new one is sworn
// in on the first Wednesday of January in odd years.
func MACourt(t time.Time) int {
	y := t.Year()
	if y%2 == 1 && t.Month() == time.January && t.Day() < firstWednesday(y) {
		y--
	}
	return 194 + (y-2025)/2
}

func firstWednesday(y int) int {
	d := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, 1)
	}
	return d.Day()
}

// MAMember is a member of the Massachusetts Legislature.
type MAMember struct {
	Name               string      `json:"Name"`
	LeadershipPosition string      `json:"LeadershipPosition"`
	Branch             string      `json:"Branch"`
	MemberCode         string      `json:"MemberCode"`
	District           string      `json:"District"`
	Party              string      `json:"Party"`
	EmailAddress       string      `json:"EmailAddress"`
	RoomNumber         string      `json:"RoomNumber"`
	PhoneNumber        string      `json:"PhoneNumber"`
	FaxNumber          string      `json:"FaxNumber"`
	SponsoredBills     []maBillRef `json:"SponsoredBills"`
	CoSponsoredBills   []maBillRef `json:"CoSponsoredBills"`
}

type maPerson struct {
	ID           string `json:"Id"`
	Name         string `json:"Name"`
	ResponseDate string `json:"ResponseDate"`
}

type maBillRef struct {
	BillNumber     *string    `json:"BillNumber"`
	DocketNumber   string     `json:"DocketNumber"`
	Title          string     `json:"Title"`
	PrimarySponsor *maPerson  `json:"PrimarySponsor"`
	Cosponsors     []maPerson `json:"Cosponsors"`
	// GeneralCourtNumber is given where bills of several courts are listed.
	GeneralCourtNumber int `json:"GeneralCourtNumber"`
}

func (r maBillRef) number() string {
	if r.BillNumber != nil && *r.BillNumber != "" {
		return *r.BillNumber
	}
	return r.DocketNumber
}

// MACodeFromLinks finds a member code in a link to the member's profile on
// malegislature.gov, e.g. ".../Legislators/Profile/CSC0". A few codes hold a
// space ("L M0"), written as a space or as %20.
func MACodeFromLinks(links []string) string {
	for _, l := range links {
		if m := maProfileRe.FindStringSubmatch(l); m != nil {
			return strings.ReplaceAll(m[1], "%20", " ")
		}
	}
	return ""
}

var maProfileRe = regexp.MustCompile(`(?i)malegislature\.gov/Legislators/Profile/([A-Za-z0-9_]+(?:(?: |%20)[A-Za-z0-9_]+)?)`)

func (f *Fetcher) maGet(ctx context.Context, path string, v any) error {
	b, err := f.Get(ctx, maAPI+path, map[string]string{"Accept": "application/json"})
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// MAMemberInfo reads a member of the sitting General Court.
func (f *Fetcher) MAMemberInfo(ctx context.Context, code string) (*MAMember, error) {
	var m MAMember
	if err := f.maGet(ctx, fmt.Sprintf("/GeneralCourts/%d/LegislativeMembers/%s", MACourt(time.Now()), url.PathEscape(code)), &m); err != nil {
		return nil, err
	}
	if m.Name == "" {
		return nil, fmt.Errorf("the Massachusetts Legislature has no member %s", code)
	}
	return &m, nil
}

// MABills returns a member's most recent bills, with their sponsors, history
// and recorded votes. fresh reports a bill already read recently, which is
// not read again; names gives the name of a member code, for votes.
func (f *Fetcher) MABills(ctx context.Context, code string, sponsored, cosponsored bool, max int,
	fresh func(id string) bool, names func(code string) string) ([]*policy.Policy, error) {
	m, err := f.MAMemberInfo(ctx, code)
	if err != nil {
		return nil, err
	}
	type pick struct {
		ref  maBillRef
		when string
	}
	var picks []pick
	if sponsored {
		for _, r := range m.SponsoredBills {
			if r.PrimarySponsor != nil {
				picks = append(picks, pick{r, r.PrimarySponsor.ResponseDate})
			}
		}
	}
	if cosponsored {
		for _, r := range m.CoSponsoredBills {
			for _, c := range r.Cosponsors {
				if strings.EqualFold(c.ID, code) {
					picks = append(picks, pick{r, c.ResponseDate})
				}
			}
		}
	}
	// newest first, each bill once
	sort.SliceStable(picks, func(i, j int) bool { return picks[i].when > picks[j].when })
	court := MACourt(time.Now())
	seen := map[string]bool{}
	var out []*policy.Policy
	for _, p := range picks {
		n := p.ref.number()
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		if len(seen) > max {
			break
		}
		if fresh != nil && fresh(maID(court, n)) {
			continue
		}
		pol, err := f.MABill(ctx, court, n, names)
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			continue
		}
		out = append(out, pol)
	}
	return out, nil
}

func maID(court int, number string) string { return fmt.Sprintf("ma:%d:%s", court, number) }

// MAID returns the id the app gives a Massachusetts bill.
func MAID(court int, number string) string { return maID(court, number) }

// MABill reads one bill with its history and its latest roll calls.
func (f *Fetcher) MABill(ctx context.Context, court int, number string, names func(string) string) (*policy.Policy, error) {
	var d struct {
		Title               string     `json:"Title"`
		BillNumber          *string    `json:"BillNumber"`
		DocketNumber        string     `json:"DocketNumber"`
		PrimarySponsor      *maPerson  `json:"PrimarySponsor"`
		Cosponsors          []maPerson `json:"Cosponsors"`
		LegislationTypeName string     `json:"LegislationTypeName"`
		Pinslip             string     `json:"Pinslip"`
		RollCalls           []struct {
			Branch         string `json:"Branch"`
			RollCallNumber int    `json:"RollCallNumber"`
		} `json:"RollCalls"`
	}
	if err := f.maGet(ctx, fmt.Sprintf("/GeneralCourts/%d/Documents/%s", court, number), &d); err != nil {
		return nil, err
	}
	num := number
	if d.BillNumber != nil && *d.BillNumber != "" {
		num = *d.BillNumber
	}
	p := &policy.Policy{
		ID:         maID(court, number),
		Source:     "malegislature",
		SourceName: "Massachusetts Legislature",
		Level:      "state",
		State:      "MA",
		Kind:       policy.KindBill,
		Number:     maPretty(num),
		Title:      d.Title,
		Abstract:   d.Pinslip,
		Agency:     fmt.Sprintf("Massachusetts Legislature · %s General Court", ordinalN(court)),
		URL:        fmt.Sprintf("https://malegislature.gov/Bills/%d/%s", court, num),
		FetchedAt:  time.Now(),
	}
	if num != d.DocketNumber && d.DocketNumber != "" {
		p.Docket = maPretty(d.DocketNumber)
	}
	if d.LegislationTypeName != "" && !strings.EqualFold(d.LegislationTypeName, "Bill") {
		p.Status = d.LegislationTypeName
	}
	seen := map[string]bool{}
	add := func(x *maPerson, primary bool) {
		if x == nil || x.Name == "" || seen[x.ID] {
			return
		}
		seen[x.ID] = true
		p.Sponsors = append(p.Sponsors, policy.Sponsor{Name: x.Name, PersonID: "ma:" + x.ID, Primary: primary})
	}
	add(d.PrimarySponsor, true)
	for i := range d.Cosponsors {
		add(&d.Cosponsors[i], false)
	}

	var hist []struct {
		Date   string `json:"Date"`
		Branch string `json:"Branch"`
		Action string `json:"Action"`
	}
	if err := f.maGet(ctx, fmt.Sprintf("/GeneralCourts/%d/Documents/%s/DocumentHistoryActions", court, number), &hist); err == nil {
		// The Legislature lists the history in order; some actions have no
		// date, so it is kept as it is rather than sorted by date.
		for _, h := range hist {
			p.Actions = append(p.Actions, policy.Action{Date: day10(h.Date), Org: h.Branch, Text: cleanAction(h.Action)})
		}
	}
	if n := len(p.Actions); n > 0 {
		for _, a := range p.Actions {
			if t := parseDate(a.Date); !t.IsZero() {
				if p.Published.IsZero() {
					p.Published = t
				}
				p.Updated = t
			}
		}
		if p.Status == "" {
			p.Status = p.Actions[n-1].Text
		} else {
			p.Status += " · " + p.Actions[n-1].Text
		}
		if enacted.MatchString(p.Actions[n-1].Text) || strings.Contains(strings.ToLower(p.Actions[n-1].Text), "signed by the governor") {
			p.Kind = policy.KindLaw
		}
	}
	if p.Published.IsZero() {
		p.Published = time.Now()
		p.Updated = p.Published
	}

	// the latest three roll calls
	rcs := d.RollCalls
	if len(rcs) > 3 {
		rcs = rcs[len(rcs)-3:]
	}
	for _, rc := range rcs {
		var r struct {
			QuestionMotion string `json:"QuestionMotion"`
			Yeas           []struct {
				MemberCode string `json:"MemberCode"`
			} `json:"Yeas"`
			Nays []struct {
				MemberCode string `json:"MemberCode"`
			} `json:"Nays"`
			Absent []struct {
				MemberCode string `json:"MemberCode"`
			} `json:"Absent"`
		}
		if err := f.maGet(ctx, fmt.Sprintf("/GeneralCourts/%d/Branches/%s/RollCalls/%d", court, rc.Branch, rc.RollCallNumber), &r); err != nil {
			continue
		}
		v := policy.Vote{Org: rc.Branch, Motion: r.QuestionMotion, Yes: len(r.Yeas), No: len(r.Nays), Other: len(r.Absent),
			Date: rollCallDate(p.Actions, rc.Branch, rc.RollCallNumber)}
		if v.Yes > v.No {
			v.Result = "pass"
		} else {
			v.Result = "fail"
		}
		voter := func(code, option string) {
			name := code
			if names != nil {
				if n := names(code); n != "" {
					name = n
				}
			}
			v.Voters = append(v.Voters, policy.Voter{Name: name, PersonID: "ma:" + code, Option: option})
		}
		for _, x := range r.Yeas {
			voter(x.MemberCode, "yes")
		}
		for _, x := range r.Nays {
			voter(x.MemberCode, "no")
		}
		for _, x := range r.Absent {
			voter(x.MemberCode, "absent")
		}
		p.Votes = append(p.Votes, v)
	}
	sort.SliceStable(p.Votes, func(i, j int) bool { return p.Votes[i].Date < p.Votes[j].Date })
	return p, nil
}

// rollCallDate finds the day of a roll call from the bill's history, which
// mentions it (e.g. "... (See Senate Roll Call #159)").
func rollCallDate(as []policy.Action, branch string, n int) string {
	re := regexp.MustCompile(fmt.Sprintf(`(?i)roll\s*call[^0-9]{0,12}0*%d\b`, n))
	for _, a := range as {
		if (a.Org == "" || strings.EqualFold(a.Org, branch) || strings.EqualFold(a.Org, "Joint")) && re.MatchString(a.Text) {
			return a.Date
		}
	}
	for _, a := range as {
		if re.MatchString(a.Text) {
			return a.Date
		}
	}
	return ""
}

// maPretty writes "S4" as "S.4" and "HD4569" as "HD.4569".
func maPretty(n string) string {
	i := strings.IndexFunc(n, func(r rune) bool { return r >= '0' && r <= '9' })
	if i <= 0 {
		return n
	}
	return n[:i] + "." + n[i:]
}

func day10(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func cleanAction(s string) string {
	return strings.Join(strings.Fields(tagRe.ReplaceAllString(s, " ")), " ")
}

func ordinalN(n int) string {
	suf := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suf = "st"
		case 2:
			suf = "nd"
		case 3:
			suf = "rd"
		}
	}
	return fmt.Sprintf("%d%s", n, suf)
}
