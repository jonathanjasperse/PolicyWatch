package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

// Many city and county councils publish their legislation, meetings and
// members through Legistar, whose web API needs no key. Each council has a
// short name, such as "boston".
var legistarAPI = "https://webapi.legistar.com/v1"

var legistarNameRe = regexp.MustCompile(`^[a-z0-9-]{2,40}$`)

// LegistarCandidates are the names a place's council might have in Legistar,
// for a place such as "Boston city" in Massachusetts.
func LegistarCandidates(place, state string) []string {
	base := strings.ToLower(place)
	for _, suf := range []string{" city and borough", " consolidated government", " metropolitan government", " city", " town", " village", " borough", " township", " cdp"} {
		base = strings.TrimSuffix(base, suf)
	}
	base = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, base)
	if base == "" {
		return nil
	}
	return []string{base, base + strings.ToLower(state)}
}

// LegistarExists asks, with one quick request, whether Legistar has a council
// of this name.
func (f *Fetcher) LegistarExists(ctx context.Context, name string) bool {
	if !legistarNameRe.MatchString(name) {
		return false
	}
	b, err := f.GetOnce(ctx, legistarAPI+"/"+name+"/bodies?$top=1", map[string]string{"Accept": "application/json"})
	if err != nil {
		return false
	}
	var bodies []json.RawMessage
	return json.Unmarshal(b, &bodies) == nil && len(bodies) > 0
}

// CouncilMember is a sitting member of a body in Legistar.
type CouncilMember struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Email string `json:"email,omitempty"`
	Until string `json:"until,omitempty"`
}

// LegistarMembers lists who sits on the council now.
func (f *Fetcher) LegistarMembers(ctx context.Context, name string) ([]CouncilMember, error) {
	if !legistarNameRe.MatchString(name) {
		return nil, fmt.Errorf("%q is not a Legistar name", name)
	}
	today := time.Now().Format("2006-01-02")
	q := url.Values{}
	q.Set("$filter", fmt.Sprintf("OfficeRecordEndDate ge datetime'%s' and OfficeRecordStartDate le datetime'%s'", today, today))
	q.Set("$orderby", "OfficeRecordSort")
	b, err := f.Get(ctx, legistarAPI+"/"+name+"/officerecords?"+q.Encode(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var rs []struct {
		FullName string `json:"OfficeRecordFullName"`
		Title    string `json:"OfficeRecordTitle"`
		Body     string `json:"OfficeRecordBodyName"`
		Email    string `json:"OfficeRecordEmail"`
		End      string `json:"OfficeRecordEndDate"`
	}
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	var out []CouncilMember
	seen := map[string]bool{}
	for _, r := range rs {
		// the main council only; committees list the same people again
		if r.FullName == "" || !strings.Contains(strings.ToLower(r.Body), "council") || seen[r.FullName] {
			continue
		}
		seen[r.FullName] = true
		out = append(out, CouncilMember{Name: r.FullName, Title: r.Title, Body: r.Body, Email: r.Email, Until: day10(r.End)})
	}
	return out, nil
}

// LegistarMatters returns a council's most recently changed legislation.
func (f *Fetcher) LegistarMatters(ctx context.Context, name, locality, state string) ([]*policy.Policy, error) {
	if !legistarNameRe.MatchString(name) {
		return nil, fmt.Errorf("%q is not a Legistar name", name)
	}
	q := url.Values{}
	q.Set("$top", "60")
	q.Set("$orderby", "MatterLastModifiedUtc desc")
	b, err := f.Get(ctx, legistarAPI+"/"+name+"/matters?"+q.Encode(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var ms []struct {
		ID         int     `json:"MatterId"`
		GUID       string  `json:"MatterGuid"`
		Modified   string  `json:"MatterLastModifiedUtc"`
		File       string  `json:"MatterFile"`
		Name       *string `json:"MatterName"`
		Title      string  `json:"MatterTitle"`
		Type       string  `json:"MatterTypeName"`
		Status     string  `json:"MatterStatusName"`
		Body       string  `json:"MatterBodyName"`
		Intro      *string `json:"MatterIntroDate"`
		Passed     *string `json:"MatterPassedDate"`
		Enactment  *string `json:"MatterEnactmentDate"`
		EnactmentN *string `json:"MatterEnactmentNumber"`
	}
	if err := json.Unmarshal(b, &ms); err != nil {
		return nil, err
	}
	if locality == "" {
		locality = name
	}
	var out []*policy.Policy
	for _, m := range ms {
		title := strings.TrimSpace(m.Title)
		if m.Name != nil && strings.TrimSpace(*m.Name) != "" && len(title) > 300 {
			title = strings.TrimSpace(*m.Name)
		}
		if title == "" {
			continue
		}
		abstract := ""
		if len(title) > 220 {
			// long titles hold the whole motion; keep a short title
			abstract = title
			title = firstSentence(title, 200)
		}
		p := &policy.Policy{
			ID:         fmt.Sprintf("legistar:%s:%d", name, m.ID),
			Source:     "legistar",
			SourceName: locality + " · Legistar",
			Level:      "local",
			State:      state,
			Locality:   locality,
			Kind:       policy.KindBill,
			Number:     m.File,
			Title:      title,
			Abstract:   abstract,
			Agency:     m.Body,
			Status:     strings.Trim(strings.Join([]string{m.Type, m.Status}, " · "), " ·"),
			URL:        fmt.Sprintf("https://%s.legistar.com/LegislationDetail.aspx?ID=%d&GUID=%s", name, m.ID, m.GUID),
			FetchedAt:  time.Now(),
		}
		if m.Enactment != nil || m.EnactmentN != nil && *m.EnactmentN != "" {
			p.Kind = policy.KindLaw
		}
		if m.Intro != nil {
			p.Published = parseDate(day10(*m.Intro))
		}
		p.Updated = parseDate(day10(m.Modified))
		if p.Published.IsZero() {
			p.Published = p.Updated
		}
		for _, d := range []struct {
			v    *string
			what string
		}{{m.Intro, "Introduced"}, {m.Passed, "Passed"}, {m.Enactment, "Enacted"}} {
			if d.v != nil && *d.v != "" {
				p.Actions = append(p.Actions, policy.Action{Date: day10(*d.v), Org: m.Body, Text: d.what})
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func firstSentence(s string, max int) string {
	if i := strings.IndexAny(s, ".\n"); i > 20 && i < max {
		return s[:i]
	}
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndex(s[:max], " ")
	if cut < max/2 {
		cut = max
	}
	return s[:cut] + "…"
}
