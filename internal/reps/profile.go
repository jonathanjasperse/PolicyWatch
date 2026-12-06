package reps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"policywatchai/internal/policy"
	"policywatchai/internal/sources"
)

// Profile is everything the app knows about a state legislator.
type Profile struct {
	Official
	Biography  string   `json:"biography,omitempty"`
	Offices    []Office `json:"offices"`
	Social     []Link   `json:"social"`
	Links      []string `json:"links"`
	Leadership string   `json:"leadership,omitempty"` // e.g. "Majority Leader" (Massachusetts)
	Room       string   `json:"room,omitempty"`
	Notes      []string `json:"notes"`
}

// Office is a legislator's office.
type Office struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Fax     string `json:"fax,omitempty"`
}

// Link is a labelled link.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// CommitteeSeat is a legislator's seat on a committee.
type CommitteeSeat struct {
	Committee string `json:"committee"`
	Chamber   string `json:"chamber"` // upper, lower or legislature (joint)
	Role      string `json:"role"`    // chair, vice chair, member, ...
	URL       string `json:"url,omitempty"`
}

// StateLegislators lists a state's sitting legislators, for following any
// of them.
func (s *Service) StateLegislators(ctx context.Context, state string) ([]Official, error) {
	people, err := s.statePeople(ctx, state)
	if err != nil {
		return nil, err
	}
	out := make([]Official, 0, len(people))
	for _, p := range people {
		out = append(out, p.official(state))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Chamber != out[j].Chamber {
			return out[i].Chamber > out[j].Chamber // upper first
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Profile reads a state legislator's profile.
func (s *Service) Profile(ctx context.Context, state, id string) (*Profile, error) {
	people, err := s.statePeople(ctx, state)
	if err != nil {
		return nil, err
	}
	var p *statePerson
	for i := range people {
		if people[i].ID == id {
			p = &people[i]
			break
		}
	}
	if p == nil {
		return nil, fmt.Errorf("no sitting legislator in %s has the id %s", state, id)
	}
	pr := &Profile{Official: p.official(state), Biography: p.Bio, Links: p.Links, Offices: []Office{}, Social: []Link{}, Notes: []string{}}
	if p.CapitolAddress != "" || p.CapitolPhone != "" {
		pr.Offices = append(pr.Offices, Office{Name: "Capitol office", Address: p.CapitolAddress, Phone: p.CapitolPhone, Fax: p.CapitolFax})
	}
	if p.DistrictAddress != "" || p.DistrictPhone != "" {
		pr.Offices = append(pr.Offices, Office{Name: "District office", Address: p.DistrictAddress, Phone: p.DistrictPhone})
	}
	for _, sl := range []struct{ label, handle, base string }{
		{"X (Twitter)", p.Twitter, "https://x.com/"}, {"Facebook", p.Facebook, "https://www.facebook.com/"},
		{"Instagram", p.Instagram, "https://www.instagram.com/"}, {"YouTube", p.YouTube, "https://www.youtube.com/"},
	} {
		h := strings.TrimSpace(sl.handle)
		if h == "" {
			continue
		}
		u := h
		if !strings.HasPrefix(h, "http") {
			u = sl.base + url.PathEscape(strings.TrimPrefix(h, "@"))
		}
		pr.Social = append(pr.Social, Link{Label: sl.label, URL: u})
	}
	if pr.MACode != "" {
		if m, err := s.f.MAMemberInfo(ctx, pr.MACode); err == nil {
			pr.Leadership = strings.TrimSpace(m.LeadershipPosition)
			if m.RoomNumber != "" {
				pr.Room = "Room " + m.RoomNumber + ", State House"
			}
			phone := m.PhoneNumber
			if len(phone) == 10 && strings.Trim(phone, "0123456789") == "" {
				phone = phone[:3] + "-" + phone[3:6] + "-" + phone[6:]
			}
			if len(pr.Offices) == 0 || pr.Offices[0].Name != "Capitol office" {
				pr.Offices = append([]Office{{Name: "State House office"}}, pr.Offices...)
			}
			o := &pr.Offices[0]
			if o.Address == "" {
				o.Address = pr.Room + ", 24 Beacon St, Boston, MA 02133"
			}
			if o.Phone == "" {
				o.Phone = phone
			}
			if o.Fax == "" {
				o.Fax = m.FaxNumber
			}
			if pr.Email == "" {
				pr.Email = m.EmailAddress
			}
		} else {
			pr.Notes = append(pr.Notes, "Could not reach the Massachusetts Legislature for leadership roles: "+err.Error())
		}
	}
	return pr, nil
}

// MANames gives the names of Massachusetts member codes, from the links in
// the Open States legislator file.
func (s *Service) MANames(ctx context.Context) func(string) string {
	people, err := s.statePeople(ctx, "MA")
	names := map[string]string{}
	if err == nil {
		for _, p := range people {
			if c := sources.MACodeFromLinks(p.Links); c != "" {
				names[strings.ToUpper(c)] = p.Name
			}
		}
	}
	return func(code string) string { return names[strings.ToUpper(code)] }
}

// ---------------------------------------------------------------------------
// Committees
// ---------------------------------------------------------------------------
//
// Open States keeps every legislature's committees and their members in a
// public repository on GitHub, read here without a key through jsDelivr's
// file list and GitHub's raw file host. A state's committees are kept on disk
// for a week.

var (
	peopleFilesURL = "https://data.jsdelivr.com/v1/packages/gh/openstates/people@main?structure=flat"
	peopleRawURL   = "https://raw.githubusercontent.com/openstates/people/main"
)

type committee struct {
	Name    string `json:"name"`
	Chamber string `json:"chamber"`
	URL     string `json:"url,omitempty"`
	Members []struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		PersonID string `json:"personId"`
	} `json:"members"`
}

// Committees returns a legislator's committee seats.
func (s *Service) Committees(ctx context.Context, state, personID, name string) ([]CommitteeSeat, error) {
	cs, err := s.stateCommittees(ctx, state)
	if err != nil {
		return nil, err
	}
	out := []CommitteeSeat{}
	for _, c := range cs {
		for _, m := range c.Members {
			if m.PersonID == personID || m.PersonID == "" && strings.EqualFold(m.Name, name) {
				role := m.Role
				if role == "" {
					role = "member"
				}
				out = append(out, CommitteeSeat{Committee: c.Name, Chamber: c.Chamber, Role: role, URL: c.URL})
			}
		}
	}
	rank := func(r string) int {
		r = strings.ToLower(r)
		switch {
		case r == "chair" || r == "co-chair" || r == "chairman" || r == "chairperson":
			return 0
		case strings.Contains(r, "vice"):
			return 1
		case strings.Contains(r, "ranking"):
			return 2
		case r == "member":
			return 4
		}
		return 3
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i].Role) != rank(out[j].Role) {
			return rank(out[i].Role) < rank(out[j].Role)
		}
		return out[i].Committee < out[j].Committee
	})
	return out, nil
}

func (s *Service) stateCommittees(ctx context.Context, state string) ([]committee, error) {
	st := strings.ToLower(state)
	if len(st) != 2 || strings.Trim(st, "abcdefghijklmnopqrstuvwxyz") != "" {
		return nil, fmt.Errorf("unknown state %q", state)
	}
	s.cmu.Lock()
	defer s.cmu.Unlock()
	cache := filepath.Join(s.dir, "openstates-committees-"+st+".json")
	var cached []committee
	if b, err := os.ReadFile(cache); err == nil && json.Unmarshal(b, &cached) == nil {
		if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 7*24*time.Hour {
			return cached, nil
		}
	}
	files, err := s.committeeFiles(ctx, st)
	if err != nil {
		if cached != nil {
			return cached, nil
		}
		return nil, err
	}
	var out []committee
	for _, f := range files {
		b, err := s.f.Get(ctx, peopleRawURL+f, nil)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		if c, ok := parseCommittee(string(b)); ok {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		if cached != nil {
			return cached, nil
		}
		return nil, fmt.Errorf("Open States lists no committees for %s", strings.ToUpper(st))
	}
	if b, err := json.Marshal(out); err == nil {
		_ = os.WriteFile(cache, b, 0o644)
	}
	return out, nil
}

// committeeFiles lists the committee files of a state in the repository.
func (s *Service) committeeFiles(ctx context.Context, st string) ([]string, error) {
	b, err := s.f.Get(ctx, peopleFilesURL, map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r struct {
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	prefix := "/data/" + st + "/committees/"
	var out []string
	for _, f := range r.Files {
		if strings.HasPrefix(f.Name, prefix) && strings.HasSuffix(f.Name, ".yml") {
			out = append(out, f.Name)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Open States lists no committees for %s", strings.ToUpper(st))
	}
	return out, nil
}

// parseCommittee reads the few fields the app uses from a committee file,
// which is simple YAML: top-level keys, a links list and a members list.
func parseCommittee(text string) (committee, bool) {
	var c committee
	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		line := strings.TrimSpace(raw)
		if indent == 0 && !strings.HasPrefix(line, "- ") {
			k, v, _ := strings.Cut(line, ":")
			section = k
			switch k {
			case "name":
				c.Name = yamlScalar(v)
			case "chamber":
				c.Chamber = yamlScalar(v)
			}
			continue
		}
		item := strings.HasPrefix(line, "- ")
		line = strings.TrimPrefix(line, "- ")
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = yamlScalar(v)
		switch section {
		case "members":
			if item {
				c.Members = append(c.Members, struct {
					Name     string `json:"name"`
					Role     string `json:"role"`
					PersonID string `json:"personId"`
				}{})
			}
			if n := len(c.Members); n > 0 {
				m := &c.Members[n-1]
				switch k {
				case "name":
					m.Name = v
				case "role":
					m.Role = v
				case "person_id":
					m.PersonID = v
				}
			}
		case "links":
			if k == "url" && c.URL == "" {
				c.URL = v
			}
		}
	}
	return c, c.Name != "" && len(c.Members) > 0
}

func yamlScalar(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '\'' && v[len(v)-1] == '\'') {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		var s string
		if json.Unmarshal([]byte(v), &s) == nil {
			return s
		}
		return v[1 : len(v)-1]
	}
	return v
}

// ---------------------------------------------------------------------------
// City, town and county
// ---------------------------------------------------------------------------

// Local is what the app knows about the user's city or town and county.
type Local struct {
	Place     string                  `json:"place"`               // "Newton"
	PlaceKind string                  `json:"placeKind,omitempty"` // "city", "town", ...
	County    string                  `json:"county"`              // "Middlesex County"
	State     string                  `json:"state"`
	PlaceURL  string                  `json:"placeUrl,omitempty"`
	CountyURL string                  `json:"countyUrl,omitempty"`
	Legistar  string                  `json:"legistar,omitempty"`  // the council followed
	Suggested string                  `json:"suggested,omitempty"` // a Legistar council that may be the place's
	Council   []sources.CouncilMember `json:"council"`
	Notes     []string                `json:"notes"`
}

// isMunicipal tells a county subdivision that is a city or town government
// (as in New England) from a statistical area.
func isMunicipal(name string) bool {
	for _, suf := range []string{" city", " town", " township", " village", " borough", " plantation"} {
		if strings.HasSuffix(name, suf) {
			return true
		}
	}
	return false
}

// splitPlace turns "Newton city" into "Newton" and "city".
func splitPlace(name string) (string, string) {
	for _, suf := range []string{" city", " town", " township", " village", " borough", " plantation", " CDP"} {
		if strings.HasSuffix(name, suf) {
			return strings.TrimSuffix(name, suf), strings.TrimSpace(suf)
		}
	}
	return name, ""
}

// LocalInfo describes the address's city or town and county, with its
// council in Legistar when it publishes there. legistar is the council the user follows, if any.
func (s *Service) LocalInfo(ctx context.Context, d *Districts, legistar string) *Local {
	l := &Local{State: d.State, County: d.County, Council: []sources.CouncilMember{}, Notes: []string{}}
	l.Place, l.PlaceKind = splitPlace(d.Place)
	st, _ := policy.StateByCode(d.State)
	if l.Place != "" && st.Name != "" {
		l.PlaceURL = wikiURL(l.Place + ", " + st.Name)
	}
	if l.County != "" && st.Name != "" {
		l.CountyURL = wikiURL(l.County + ", " + st.Name)
	}
	if legistar != "" {
		l.Legistar = legistar
		if ms, err := s.f.LegistarMembers(ctx, legistar); err == nil {
			l.Council = ms
		} else {
			l.Notes = append(l.Notes, "Could not read the council's members from Legistar: "+err.Error())
		}
		return l
	}
	for _, c := range sources.LegistarCandidates(l.Place, d.State) {
		if s.f.LegistarExists(ctx, c) {
			l.Suggested = c
			break
		}
	}
	if l.Suggested == "" && l.Place != "" {
		l.Notes = append(l.Notes, fmt.Sprintf("%s does not publish its council's legislation through Legistar, the system Policy Watch can read. You can add its news or agenda feed under Sources and mark it as local.", l.Place))
	}
	return l
}

// wikiURL is the address of the Wikipedia article on a place, for the user
// to open; Wikipedia does not allow programs to read its API.
func wikiURL(title string) string {
	return "https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}
