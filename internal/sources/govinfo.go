package sources

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

const (
	govinfoBills = "https://www.govinfo.gov/rss/bills.xml"
	govinfoLaws  = "https://www.govinfo.gov/rss/plaw.xml"
)

var (
	billPkg   = regexp.MustCompile(`^BILLS-(\d{2,3})(hr|s|hjres|sjres|hconres|sconres|hres|sres)(\d+)([a-z]+)$`)
	billTitle = regexp.MustCompile(`^(.+?)\s*\(([A-Za-z]+)\)\s*-\s*(.+)$`)
	lawPkg    = regexp.MustCompile(`^PLAW-(\d{2,3})(publ|pvtl)(\d+)$`)
	lawTitle  = regexp.MustCompile(`^(?:Public|Private) Law \d+\s*-\s*\d+\s*-\s*(.+)$`)
)

var billTypePath = map[string]string{
	"hr": "house-bill", "s": "senate-bill", "hjres": "house-joint-resolution",
	"sjres": "senate-joint-resolution", "hconres": "house-concurrent-resolution",
	"sconres": "senate-concurrent-resolution", "hres": "house-resolution", "sres": "senate-resolution",
}

// Bill text version codes published by the Government Publishing Office.
var billVersions = map[string]string{
	"IH": "Introduced in House", "IS": "Introduced in Senate",
	"RH": "Reported in House", "RS": "Reported in Senate",
	"RFH": "Referred in House", "RFS": "Referred in Senate",
	"RDH": "Received in House", "RDS": "Received in Senate",
	"EH": "Passed House", "ES": "Passed Senate",
	"EAH": "House amendment to Senate", "EAS": "Senate amendment to House",
	"ENR": "Passed Congress, sent to President",
	"PCS": "Placed on Senate calendar", "PCH": "Placed on House calendar",
	"ATH": "Agreed to in House", "ATS": "Agreed to in Senate",
	"CPH": "Considered and passed House", "CPS": "Considered and passed Senate",
	"RCH": "Reference change in House", "RCS": "Reference change in Senate",
	"PP": "Public print", "IPH": "Indefinitely postponed in House", "IPS": "Indefinitely postponed in Senate",
	"LTH": "Laid on table in House", "LTS": "Laid on table in Senate",
}

// CurrentCongress returns the number of the Congress sitting at t.
func CurrentCongress(t time.Time) int {
	y := t.Year()
	if t.Month() == time.January && t.Day() < 3 {
		y--
	}
	return (y-1789)/2 + 1
}

func ordinal(n string) string {
	switch {
	case strings.HasSuffix(n, "11"), strings.HasSuffix(n, "12"), strings.HasSuffix(n, "13"):
		return n + "th"
	case strings.HasSuffix(n, "1"):
		return n + "st"
	case strings.HasSuffix(n, "2"):
		return n + "nd"
	case strings.HasSuffix(n, "3"):
		return n + "rd"
	}
	return n + "th"
}

func cleanTitle(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// govinfoBillsFeed reads newly published congressional bill versions. A bill
// appears once per printed version, so the newest version wins.
func (f *Fetcher) govinfoBillsFeed(ctx context.Context) ([]*policy.Policy, error) {
	b, err := f.Get(ctx, govinfoBills, nil)
	if err != nil {
		return nil, err
	}
	items, err := ParseFeed(b)
	if err != nil {
		return nil, err
	}
	byID := map[string]*policy.Policy{}
	for _, it := range items {
		pkg := strings.TrimSpace(it.GUID)
		m := billPkg.FindStringSubmatch(pkg)
		if m == nil {
			continue
		}
		congress, typ, num, ver := m[1], m[2], m[3], strings.ToUpper(m[4])
		if c, _ := strconv.Atoi(congress); c < CurrentCongress(time.Now())-1 {
			continue // GPO occasionally republishes decades-old prints
		}
		title := cleanTitle(it.Title)
		number := strings.ToUpper(typ) + " " + num
		if tm := billTitle.FindStringSubmatch(title); tm != nil {
			number, title = tm[1], tm[3]
		}
		status := billVersions[ver]
		if status == "" {
			status = "Version " + ver
		}
		p := &policy.Policy{
			ID:         fmt.Sprintf("us-bill:%s-%s-%s", congress, typ, num),
			Source:     "govinfo-bills",
			SourceName: "Congress · GovInfo",
			Level:      "federal",
			Kind:       policy.KindBill,
			Number:     number,
			Title:      title,
			Agency:     ordinal(congress) + " Congress",
			Status:     status,
			Published:  it.Published,
			Updated:    it.Published,
			URL:        fmt.Sprintf("https://www.congress.gov/bill/%s-congress/%s/%s", ordinal(congress), billTypePath[typ], num),
			TextURL:    fmt.Sprintf("https://www.govinfo.gov/content/pkg/%s/html/%s.htm", pkg, pkg),
			FetchedAt:  time.Now(),
		}
		if old, ok := byID[p.ID]; ok && old.Published.After(p.Published) {
			continue
		}
		byID[p.ID] = p
	}
	out := make([]*policy.Policy, 0, len(byID))
	for _, p := range byID {
		out = append(out, p)
	}
	return out, nil
}

// govinfoLawsFeed reads newly published public and private laws.
func (f *Fetcher) govinfoLawsFeed(ctx context.Context) ([]*policy.Policy, error) {
	b, err := f.Get(ctx, govinfoLaws, nil)
	if err != nil {
		return nil, err
	}
	items, err := ParseFeed(b)
	if err != nil {
		return nil, err
	}
	var out []*policy.Policy
	for _, it := range items {
		pkg := strings.TrimSpace(it.GUID)
		m := lawPkg.FindStringSubmatch(pkg)
		if m == nil {
			continue
		}
		congress, typ, num := m[1], m[2], m[3]
		title := cleanTitle(it.Title)
		if tm := lawTitle.FindStringSubmatch(title); tm != nil {
			title = tm[1]
		}
		kind := "Public Law"
		if typ == "pvtl" {
			kind = "Private Law"
		}
		out = append(out, &policy.Policy{
			ID:         fmt.Sprintf("us-law:%s-%s-%s", congress, typ, num),
			Source:     "govinfo-laws",
			SourceName: "Public laws · GovInfo",
			Level:      "federal",
			Kind:       policy.KindLaw,
			Number:     fmt.Sprintf("%s %s-%s", kind, congress, num),
			Title:      title,
			Agency:     ordinal(congress) + " Congress",
			Status:     "Enacted",
			Published:  it.Published,
			Updated:    it.Published,
			URL:        "https://www.govinfo.gov/app/details/" + pkg,
			TextURL:    fmt.Sprintf("https://www.govinfo.gov/content/pkg/%s/html/%s.htm", pkg, pkg),
			FetchedAt:  time.Now(),
		})
	}
	return out, nil
}
