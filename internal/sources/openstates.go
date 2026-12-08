package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

var openStatesAPI = "https://v3.openstates.org" // a var so tests can serve it

// ErrNoKey is returned by sources that need an API key the user has not set.
var ErrNoKey = errors.New("needs a free Open States API key")

// ErrKeyRejected is returned when Open States does not accept the API key.
var ErrKeyRejected = errors.New("Open States rejected the API key")

// OpenStatesJurisdiction returns the OCD jurisdiction id for a state.
func OpenStatesJurisdiction(code string) string {
	c := strings.ToLower(code)
	if c == "dc" {
		return "ocd-jurisdiction/country:us/district:dc/government"
	}
	return "ocd-jurisdiction/country:us/state:" + c + "/government"
}

type osBill struct {
	ID               string   `json:"id"`
	Session          string   `json:"session"`
	Identifier       string   `json:"identifier"`
	Title            string   `json:"title"`
	Classification   []string `json:"classification"`
	Subject          []string `json:"subject"`
	FromOrganization struct {
		Name string `json:"name"`
	} `json:"from_organization"`
	UpdatedAt               string `json:"updated_at"`
	CreatedAt               string `json:"created_at"`
	OpenstatesURL           string `json:"openstates_url"`
	FirstActionDate         string `json:"first_action_date"`
	LatestActionDate        string `json:"latest_action_date"`
	LatestActionDescription string `json:"latest_action_description"`
	Abstracts               []struct {
		Abstract string `json:"abstract"`
	} `json:"abstracts"`
	Sources []struct {
		URL string `json:"url"`
	} `json:"sources"`
	Versions []struct {
		Note  string `json:"note"`
		Date  string `json:"date"`
		Links []struct {
			URL       string `json:"url"`
			MediaType string `json:"media_type"`
		} `json:"links"`
	} `json:"versions"`
	Sponsorships []struct {
		Name    string `json:"name"`
		Primary bool   `json:"primary"`
		Person  *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"person"`
	} `json:"sponsorships"`
	Actions []struct {
		Description  string `json:"description"`
		Date         string `json:"date"`
		Organization struct {
			Name string `json:"name"`
		} `json:"organization"`
	} `json:"actions"`
	Votes []struct {
		MotionText   string `json:"motion_text"`
		StartDate    string `json:"start_date"`
		Result       string `json:"result"`
		Organization struct {
			Name string `json:"name"`
		} `json:"organization"`
		Counts []struct {
			Option string `json:"option"`
			Value  int    `json:"value"`
		} `json:"counts"`
		Votes []struct {
			Option    string `json:"option"`
			VoterName string `json:"voter_name"`
			Voter     *struct {
				ID string `json:"id"`
			} `json:"voter"`
		} `json:"votes"`
	} `json:"votes"`
}

// osIncludes asks Open States for everything the app shows of a bill.
var osIncludes = []string{"abstracts", "sources", "versions", "sponsorships", "actions", "votes"}

var enacted = regexp.MustCompile(`(?i)chaptered|signed by (the )?governor|became law|enacted|approved by (the )?governor|act no\.`)

func (f *Fetcher) openStatesGet(ctx context.Context, key, path string, q url.Values, v any) error {
	if strings.TrimSpace(key) == "" {
		return ErrNoKey
	}
	b, err := f.Get(ctx, openStatesAPI+path+"?"+q.Encode(), map[string]string{
		"X-API-KEY": strings.TrimSpace(key),
		"Accept":    "application/json",
	})
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "HTTP 403") {
			return ErrKeyRejected
		}
		return err
	}
	return json.Unmarshal(b, v)
}

// CheckOpenStatesKey asks Open States whether it accepts a key, with the
// smallest request the API offers.
func (f *Fetcher) CheckOpenStatesKey(ctx context.Context, key string) error {
	q := url.Values{}
	q.Set("classification", "state")
	q.Set("per_page", "1")
	var r struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := f.openStatesGet(ctx, key, "/jurisdictions", q, &r); err != nil {
		return err
	}
	if len(r.Results) == 0 {
		return errors.New("Open States sent an unexpected reply")
	}
	return nil
}

// openStatesBills returns every bill in a state legislature updated since a
// time, oldest change first, reading at most maxPages pages of 20. next is
// where the following read should start: the latest change read, or since
// when nothing was read. done reports that every page was read.
func (f *Fetcher) openStatesBills(ctx context.Context, key string, st policy.State, since time.Time, maxPages int) (out []*policy.Policy, next time.Time, done bool, err error) {
	next = since
	for page := 1; page <= maxPages; page++ {
		q := url.Values{}
		q.Set("jurisdiction", OpenStatesJurisdiction(st.Code))
		q.Set("sort", "updated_asc")
		q.Set("updated_since", since.UTC().Format("2006-01-02T15:04:05"))
		q.Set("per_page", "20")
		q.Set("page", itoa(page))
		for _, inc := range osIncludes {
			q.Add("include", inc)
		}
		var r struct {
			Results    []osBill `json:"results"`
			Pagination struct {
				MaxPage int `json:"max_page"`
			} `json:"pagination"`
		}
		if gerr := f.openStatesGet(ctx, key, "/bills", q, &r); gerr != nil {
			if len(out) > 0 {
				return out, next, false, nil // keep what was read; go on next time
			}
			return nil, since, false, gerr
		}
		for _, b := range r.Results {
			p := b.toPolicy(st)
			out = append(out, p)
			if t := parseDate(b.UpdatedAt); t.After(next) {
				next = t
			}
		}
		if page >= r.Pagination.MaxPage || len(r.Results) == 0 {
			return out, next, true, nil
		}
	}
	return out, next, false, nil
}

func (b *osBill) toPolicy(st policy.State) *policy.Policy {
	p := &policy.Policy{
		ID:         "os:" + b.ID,
		Source:     "openstates",
		SourceName: st.Name + " Legislature · Open States",
		Level:      "state",
		State:      st.Code,
		Kind:       policy.KindBill,
		Number:     b.Identifier,
		Title:      b.Title,
		Agency:     b.FromOrganization.Name,
		Status:     b.LatestActionDescription,
		Topics:     b.Subject,
		URL:        b.OpenstatesURL,
		FetchedAt:  time.Now(),
	}
	if p.Agency == "" {
		p.Agency = st.Name + " Legislature"
	}
	if b.Session != "" {
		p.Agency += " · " + b.Session + " session"
	}
	if len(b.Abstracts) > 0 {
		p.Abstract = b.Abstracts[0].Abstract
	}
	for _, c := range b.Classification {
		if c == "resolution" || c == "joint resolution" || c == "concurrent resolution" {
			p.Status = strings.TrimSpace("Resolution · " + p.Status)
		}
	}
	if enacted.MatchString(b.LatestActionDescription) {
		p.Kind = policy.KindLaw
	}
	if len(b.Sources) > 0 && b.Sources[0].URL != "" {
		p.URL = b.Sources[0].URL
	}
	// newest version with an HTML rendition
	for i := len(b.Versions) - 1; i >= 0 && p.TextURL == ""; i-- {
		for _, l := range b.Versions[i].Links {
			if strings.Contains(l.MediaType, "html") {
				p.TextURL = l.URL
				break
			}
		}
	}
	p.Published = parseDate(b.LatestActionDate)
	if p.Published.IsZero() {
		p.Published = parseDate(b.FirstActionDate)
	}
	if p.Published.IsZero() {
		p.Published = parseDate(b.CreatedAt)
	}
	p.Updated = parseDate(b.UpdatedAt)
	if p.Updated.IsZero() {
		p.Updated = p.Published
	}
	for _, sp := range b.Sponsorships {
		s := policy.Sponsor{Name: sp.Name, Primary: sp.Primary}
		if sp.Person != nil {
			s.PersonID = sp.Person.ID
			if s.Name == "" {
				s.Name = sp.Person.Name
			}
		}
		if s.Name != "" {
			p.Sponsors = append(p.Sponsors, s)
		}
	}
	for _, a := range b.Actions {
		p.Actions = append(p.Actions, policy.Action{Date: day10(a.Date), Org: a.Organization.Name, Text: a.Description})
	}
	sort.SliceStable(p.Actions, func(i, j int) bool { return p.Actions[i].Date < p.Actions[j].Date })
	for _, v := range b.Votes {
		pv := policy.Vote{Date: day10(v.StartDate), Org: v.Organization.Name, Motion: v.MotionText, Result: v.Result}
		for _, c := range v.Counts {
			switch strings.ToLower(c.Option) {
			case "yes":
				pv.Yes += c.Value
			case "no":
				pv.No += c.Value
			default:
				pv.Other += c.Value
			}
		}
		for _, x := range v.Votes {
			vr := policy.Voter{Name: x.VoterName, Option: strings.ToLower(x.Option)}
			if x.Voter != nil {
				vr.PersonID = x.Voter.ID
			}
			pv.Voters = append(pv.Voters, vr)
		}
		p.Votes = append(p.Votes, pv)
	}
	sort.SliceStable(p.Votes, func(i, j int) bool { return p.Votes[i].Date < p.Votes[j].Date })
	return p
}

// OpenStatesSponsoredBills returns the bills a legislator sponsored or
// co-sponsored most recently.
func (f *Fetcher) OpenStatesSponsoredBills(ctx context.Context, key string, st policy.State, personID string, max int) ([]*policy.Policy, error) {
	q := url.Values{}
	q.Set("jurisdiction", OpenStatesJurisdiction(st.Code))
	q.Set("sponsor", personID)
	q.Set("sort", "latest_action_desc")
	q.Set("per_page", itoa(min(max, 20)))
	for _, inc := range osIncludes {
		q.Add("include", inc)
	}
	var r struct {
		Results []osBill `json:"results"`
	}
	if err := f.openStatesGet(ctx, key, "/bills", q, &r); err != nil {
		return nil, err
	}
	var out []*policy.Policy
	for _, b := range r.Results {
		out = append(out, b.toPolicy(st))
	}
	return out, nil
}

// OpenStatesBill reads one bill again, by its Open States id.
func (f *Fetcher) OpenStatesBill(ctx context.Context, key string, st policy.State, id string) (*policy.Policy, error) {
	q := url.Values{}
	for _, inc := range osIncludes {
		q.Add("include", inc)
	}
	var b osBill
	if err := f.openStatesGet(ctx, key, "/bills/"+strings.TrimPrefix(id, "os:"), q, &b); err != nil {
		return nil, err
	}
	if b.ID == "" {
		return nil, errors.New("Open States has no such bill")
	}
	return b.toPolicy(st), nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
