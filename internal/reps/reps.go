// Package reps finds a person's elected representatives: districts from the
// U.S. Census geocoder, members of Congress from the public
// congress-legislators dataset, and state legislators from Open States'
// public legislator files. None of these needs an API key.
package reps

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"policywatchai/internal/policy"
	"policywatchai/internal/sources"
)

// The public data the lookups read; variables so tests can serve their own.
var (
	legislatorsURL = "https://unitedstates.github.io/congress-legislators/legislators-current.json"
	geocoderURL    = "https://geocoding.geo.census.gov/geocoder/geographies/onelineaddress"
	// Census map layers of legislative districts, with one layer per Congress
	// and per state legislative election year and chamber, so lines other
	// than the geocoder's can be looked up.
	tigerLegislativeURL = "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Legislative/MapServer"
	// Current state legislators, one CSV file per state, published by Open
	// States under CC0. Unlike the Open States API, the files need no key.
	statePeopleURL = "https://data.openstates.org/people/current/%s.csv"
)

// Official is an elected official the user can contact.
type Official struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Office      string `json:"office"`  // "U.S. Senator", "State Senator", ...
	Level       string `json:"level"`   // federal | state
	Chamber     string `json:"chamber"` // senate | house | upper | lower
	District    string `json:"district"`
	Party       string `json:"party"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Address     string `json:"address"`
	ContactForm string `json:"contactForm"`
	Website     string `json:"website"`
	Photo       string `json:"photo"`
	State       string `json:"state,omitempty"`  // for state legislators
	MACode      string `json:"maCode,omitempty"` // Massachusetts member code
}

// Districts are the user's legislative districts.
type Districts struct {
	Matched       string `json:"matched"`
	State         string `json:"state"`
	Congressional string `json:"congressional"`
	Congress      int    `json:"congress"` // whose district lines Congressional is on, e.g. 119
	Upper         string `json:"upper"`
	UpperName     string `json:"upperName"`
	UpperLines    int    `json:"upperLines"` // the election year whose district lines Upper is on, e.g. 2024
	Lower         string `json:"lower"`
	LowerName     string `json:"lowerName"`
	LowerLines    int    `json:"lowerLines"`
	// The city or town and the county, as the Census Bureau names them,
	// e.g. "Newton city" and "Middlesex County".
	Place  string `json:"place,omitempty"`
	County string `json:"county,omitempty"`

	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// Result is a representatives lookup.
type Result struct {
	Districts *Districts `json:"districts,omitempty"`
	Officials []Official `json:"officials"`
	Notes     []string   `json:"notes"`
	At        time.Time  `json:"at"`
}

// Service looks up representatives and caches public datasets on disk.
type Service struct {
	f   *sources.Fetcher
	dir string

	mu   sync.Mutex
	legs []legislator
	at   time.Time

	lmu      sync.Mutex
	layerIdx *mapLayers // which Census map layer has which lines

	now func() time.Time // the clock, which tests set
	cmu sync.Mutex       // one committee download at a time
}

// New creates a service caching into dir.
func New(f *sources.Fetcher, dir string) *Service {
	_ = os.MkdirAll(dir, 0o755)
	return &Service{f: f, dir: dir, now: time.Now}
}

type legislator struct {
	ID struct {
		Bioguide string `json:"bioguide"`
	} `json:"id"`
	Name struct {
		First        string `json:"first"`
		Last         string `json:"last"`
		OfficialFull string `json:"official_full"`
	} `json:"name"`
	Terms []struct {
		Type        string `json:"type"`
		Start       string `json:"start"`
		End         string `json:"end"`
		State       string `json:"state"`
		District    *int   `json:"district"`
		Party       string `json:"party"`
		URL         string `json:"url"`
		ContactForm string `json:"contact_form"`
		Address     string `json:"address"`
		Phone       string `json:"phone"`
		StateRank   string `json:"state_rank"`
	} `json:"terms"`
}

func (s *Service) legislators(ctx context.Context) ([]legislator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.legs != nil && time.Since(s.at) < 24*time.Hour {
		return s.legs, nil
	}
	cache := filepath.Join(s.dir, "legislators-current.json")
	var b []byte
	// A day, so a new Congress shows up soon after it is sworn in.
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 24*time.Hour {
		b, _ = os.ReadFile(cache)
	}
	if b == nil {
		nb, err := s.f.Get(ctx, legislatorsURL, map[string]string{"Accept": "application/json"})
		if err != nil {
			// fall back to a stale cache when offline
			if old, rerr := os.ReadFile(cache); rerr == nil {
				b = old
			} else {
				return nil, err
			}
		} else {
			b = nb
			_ = os.WriteFile(cache, b, 0o644)
		}
	}
	var legs []legislator
	if err := json.Unmarshal(b, &legs); err != nil {
		return nil, err
	}
	s.legs, s.at = legs, time.Now()
	return legs, nil
}

// Federal returns the state's senators and, when the district is known, its
// House member (all of the state's House members otherwise).
func (s *Service) Federal(ctx context.Context, state, district string) ([]Official, error) {
	legs, err := s.legislators(ctx)
	if err != nil {
		return nil, err
	}
	want := -1
	if district != "" {
		if n, err := strconv.Atoi(district); err == nil {
			want = n
		}
	}
	var sens, house []Official
	for _, l := range legs {
		if len(l.Terms) == 0 {
			continue
		}
		t := l.Terms[len(l.Terms)-1]
		if !strings.EqualFold(t.State, state) {
			continue
		}
		name := l.Name.OfficialFull
		if name == "" {
			name = l.Name.First + " " + l.Name.Last
		}
		o := Official{
			ID: "bioguide:" + l.ID.Bioguide, Name: name, Level: "federal", Party: t.Party,
			Phone: t.Phone, Address: t.Address, ContactForm: t.ContactForm, Website: t.URL,
		}
		if l.ID.Bioguide != "" {
			o.Photo = "https://unitedstates.github.io/images/congress/225x275/" + l.ID.Bioguide + ".jpg"
		}
		switch t.Type {
		case "sen":
			o.Office, o.Chamber = "U.S. Senator", "senate"
			if t.StateRank != "" {
				o.District = capFirst(t.StateRank) + " senator"
			}
			sens = append(sens, o)
		case "rep":
			o.Office, o.Chamber = "U.S. Representative", "house"
			d := 0
			if t.District != nil {
				d = *t.District
			}
			if d == 0 {
				o.District = "At large"
			} else {
				o.District = "District " + strconv.Itoa(d)
			}
			if state == "DC" || state == "PR" || state == "GU" || state == "VI" || state == "AS" || state == "MP" {
				o.Office = "Delegate to the U.S. House"
			}
			if want < 0 || d == want || (want <= 1 && d == 0) {
				house = append(house, o)
			}
		}
	}
	sort.Slice(sens, func(i, j int) bool { return sens[i].District < sens[j].District })
	sort.Slice(house, func(i, j int) bool { return districtNum(house[i].District) < districtNum(house[j].District) })
	return append(sens, house...), nil
}

func districtNum(s string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(s, "District "))
	return n
}

// Geocode finds the districts for a street address with the Census geocoder.
func (s *Service) Geocode(ctx context.Context, address string) (*Districts, error) {
	q := url.Values{}
	q.Set("address", address)
	q.Set("benchmark", "Public_AR_Current")
	q.Set("vintage", "Current_Current")
	q.Set("layers", "all")
	q.Set("format", "json")
	b, err := s.f.Get(ctx, geocoderURL+"?"+q.Encode(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r struct {
		Result struct {
			AddressMatches []struct {
				MatchedAddress string `json:"matchedAddress"`
				Coordinates    struct {
					X float64 `json:"x"`
					Y float64 `json:"y"`
				} `json:"coordinates"`
				Geographies map[string][]map[string]any `json:"geographies"`
			} `json:"addressMatches"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if len(r.Result.AddressMatches) == 0 {
		return nil, errors.New("the Census geocoder could not match that address; include street, city, state and ZIP")
	}
	m := r.Result.AddressMatches[0]
	d := &Districts{Matched: m.MatchedAddress, Lat: m.Coordinates.Y, Lon: m.Coordinates.X}
	str := func(g map[string]any, k string) string {
		if v, ok := g[k].(string); ok {
			return v
		}
		return ""
	}
	for layer, gs := range m.Geographies {
		if len(gs) == 0 {
			continue
		}
		g := gs[0]
		switch {
		case layer == "States":
			d.State = str(g, "STUSAB")
		case layer == "Counties":
			d.County = str(g, "NAME")
		case layer == "Incorporated Places":
			d.Place = str(g, "NAME")
		case layer == "County Subdivisions":
			if d.Place == "" && isMunicipal(str(g, "NAME")) {
				d.Place = str(g, "NAME")
			}
		case strings.Contains(layer, "Congressional Districts"):
			d.Congressional = cdNumber(str(g, "BASENAME"))
			d.Congress = layerCongress(layer)
		case strings.Contains(layer, "State Legislative Districts - Upper"):
			d.Upper, d.UpperName = str(g, "BASENAME"), str(g, "NAME")
			d.UpperLines, _, _ = layerStateLines(layer)
		case strings.Contains(layer, "State Legislative Districts - Lower"):
			d.Lower, d.LowerName = str(g, "BASENAME"), str(g, "NAME")
			d.LowerLines, _, _ = layerStateLines(layer)
		}
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Which Congress's district lines
// ---------------------------------------------------------------------------
//
// After an election the Census geocoder switches to the next Congress's
// district lines while the members of the current Congress are still in
// office (until January 3). Where a state has redrawn its map, the district
// number then points at the wrong member. The lookup therefore uses the lines
// of the Congress the member data describes.

// cdNumber turns a Census congressional district code into the district
// number, with "0" for at-large seats and delegates (codes 00, 98 and 99).
func cdNumber(code string) string {
	n, err := strconv.Atoi(strings.TrimSpace(code))
	if err != nil || n >= 98 {
		return "0"
	}
	return strconv.Itoa(n)
}

var congressLayerRe = regexp.MustCompile(`^(\d+)(?:st|nd|rd|th) Congressional Districts`)

// layerCongress reads the Congress from a Census layer name such as
// "120th Congressional Districts"; 0 if the name has none.
func layerCongress(layer string) int {
	m := congressLayerRe.FindStringSubmatch(strings.TrimSpace(layer))
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// ordinal writes 119 as "119th", 121 as "121st".
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// congressStart is the year a Congress is sworn in, on January 3.
func congressStart(n int) int { return 1789 + 2*(n-1) }

// memberCongress is the Congress the member data describes, found from when
// its House members' terms end: a term ending January 3, 2027 belongs to the
// 119th Congress. 0 if it cannot tell.
func memberCongress(legs []legislator) int {
	count := map[int]int{}
	for _, l := range legs {
		if len(l.Terms) == 0 {
			continue
		}
		t := l.Terms[len(l.Terms)-1]
		if t.Type != "rep" || len(t.End) < 4 {
			continue
		}
		if y, err := strconv.Atoi(t.End[:4]); err == nil && y%2 == 1 {
			count[(y-1789)/2]++
		}
	}
	best, most := 0, 0
	for c, k := range count {
		if k > most || (k == most && c > best) {
			best, most = c, k
		}
	}
	return best
}

// mapLayers says which Census map layer has which district lines.
type mapLayers struct {
	congress map[int]int    // Congress -> layer id
	state    map[sldKey]int // state legislative lines -> layer id
}

// sldKey names the state legislative district lines drawn for one chamber's
// elections in a year.
type sldKey struct {
	year  int
	upper bool
}

var stateLayerRe = regexp.MustCompile(`^(\d{4}) State Legislative Districts - (Upper|Lower)`)

// layerStateLines reads the election year and chamber from a Census layer
// name such as "2026 State Legislative Districts - Upper".
func layerStateLines(layer string) (year int, upper, ok bool) {
	m := stateLayerRe.FindStringSubmatch(strings.TrimSpace(layer))
	if m == nil {
		return 0, false, false
	}
	year, _ = strconv.Atoi(m[1])
	return year, m[2] == "Upper", true
}

// layers reads, once, which Census map layer has which district lines.
func (s *Service) layers(ctx context.Context) (*mapLayers, error) {
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if s.layerIdx != nil {
		return s.layerIdx, nil
	}
	b, err := s.f.Get(ctx, tigerLegislativeURL+"?f=json", map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r struct {
		Layers []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if len(r.Layers) == 0 {
		return nil, errors.New("the Census maps listed no layers")
	}
	idx := &mapLayers{congress: map[int]int{}, state: map[sldKey]int{}}
	for _, l := range r.Layers { // the first layer of each; later ones repeat it
		if n := layerCongress(l.Name); n != 0 {
			if _, seen := idx.congress[n]; !seen {
				idx.congress[n] = l.ID
			}
		} else if y, upper, ok := layerStateLines(l.Name); ok {
			if _, seen := idx.state[sldKey{y, upper}]; !seen {
				idx.state[sldKey{y, upper}] = l.ID
			}
		}
	}
	s.layerIdx = idx
	return idx, nil
}

// featureAt reads the attributes of a Census map layer's feature at a point.
func (s *Service) featureAt(ctx context.Context, layer int, lat, lon float64, fields string) (map[string]any, error) {
	q := url.Values{}
	q.Set("geometry", strconv.FormatFloat(lon, 'f', 6, 64)+","+strconv.FormatFloat(lat, 'f', 6, 64))
	q.Set("geometryType", "esriGeometryPoint")
	q.Set("inSR", "4326")
	q.Set("spatialRel", "esriSpatialRelIntersects")
	q.Set("outFields", fields)
	q.Set("returnGeometry", "false")
	q.Set("f", "json")
	b, err := s.f.Get(ctx, fmt.Sprintf("%s/%d/query?%s", tigerLegislativeURL, layer, q.Encode()), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r struct {
		Features []struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"features"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	switch {
	case r.Error != nil:
		return nil, errors.New("the Census maps returned an error: " + r.Error.Message)
	case len(r.Features) == 0:
		return nil, errors.New("the Census maps found no district there")
	}
	return r.Features[0].Attributes, nil
}

// districtAt finds the congressional district at a point on a given
// Congress's lines.
func (s *Service) districtAt(ctx context.Context, congress int, lat, lon float64) (string, error) {
	idx, err := s.layers(ctx)
	if err != nil {
		return "", err
	}
	id, ok := idx.congress[congress]
	if !ok {
		return "", fmt.Errorf("the Census maps have no %s Congress districts", ordinal(congress))
	}
	a, err := s.featureAt(ctx, id, lat, lon, "GEOID")
	if err != nil {
		return "", err
	}
	// GEOID is the state's two-digit code and then the district's.
	geoid, _ := a["GEOID"].(string)
	if len(geoid) != 4 {
		return "", errors.New("the Census maps found no district there")
	}
	return cdNumber(geoid[2:]), nil
}

// matchCongress moves the address's congressional district onto the lines of
// the Congress the member data describes, when the geocoder used another
// Congress's lines. It returns a note when that is not possible.
func (s *Service) matchCongress(ctx context.Context, d *Districts) string {
	legs, err := s.legislators(ctx)
	if err != nil {
		return "" // Federal reports this
	}
	want := memberCongress(legs)
	if want == 0 || d.Congress == 0 || d.Congress == want {
		return ""
	}
	cd, err := s.districtAt(ctx, want, d.Lat, d.Lon)
	if err != nil {
		return fmt.Sprintf("Your congressional district is shown on the %s Congress's district lines, which take effect January 3, %d, so the House member listed may not represent you until then. (Could not check the current lines: %v.)",
			ordinal(d.Congress), congressStart(d.Congress), err)
	}
	d.Congressional, d.Congress = cd, want
	return ""
}

// ---------------------------------------------------------------------------
// Which state legislative district lines
// ---------------------------------------------------------------------------
//
// The geocoder likewise moves to the state legislative lines drawn for an
// election before the legislators elected on them take office, which each
// state does on its own day: Florida's on election day, Michigan's on
// January 1, Texas's on the second Tuesday in January. Open States lists the
// legislators in office, so until a state's new legislators are sworn in the
// lookup uses the lines the sitting ones were elected on.

// electionDay is the general election of a year: the Tuesday after the first
// Monday in November.
func electionDay(year int) time.Time {
	d := time.Date(year, time.November, 2, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Tuesday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// nthWeekday is the nth (from 1) given weekday of a month.
func nthWeekday(year int, m time.Month, wd time.Weekday, n int) time.Time {
	d := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != wd {
		d = d.AddDate(0, 0, 1)
	}
	return d.AddDate(0, 0, 7*(n-1))
}

// dateOf is the calendar day of t, at UTC midnight like the dates here.
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// A seatRule gives the day the legislators elected on an election day take
// office.
type seatRule func(election time.Time) time.Time

// daysAfter is a number of days after election day.
func daysAfter(n int) seatRule {
	return func(e time.Time) time.Time { return e.AddDate(0, 0, n) }
}

// seatYear is the year of a month that follows an election: December of the
// same year, or January of the next.
func seatYear(e time.Time, m time.Month) int {
	if m < e.Month() {
		return e.Year() + 1
	}
	return e.Year()
}

// on is a fixed day, such as December 1.
func on(m time.Month, day int) seatRule {
	return func(e time.Time) time.Time { return time.Date(seatYear(e, m), m, day, 0, 0, 0, 0, time.UTC) }
}

// nth is the nth weekday of a month, such as the second Monday in January.
func nth(n int, wd time.Weekday, m time.Month) seatRule {
	return func(e time.Time) time.Time { return nthWeekday(seatYear(e, m), m, wd, n) }
}

// plus moves a rule's day by a number of days.
func plus(days int, r seatRule) seatRule {
	return func(e time.Time) time.Time { return r(e).AddDate(0, 0, days) }
}

var (
	firstMondayJan = nth(1, time.Monday, time.January)
	// wedAfterFirstMondayJan is the Wednesday after the first Monday in January.
	wedAfterFirstMondayJan = plus(2, firstMondayJan)
)

// seatRules says when each state's legislators take office after a November
// election, from Ballotpedia's "When state legislators assume office after a
// general election" (D.C. and Puerto Rico from their own laws). It leaves out
// the states that elect their legislatures in odd-numbered years: Louisiana,
// Mississippi, New Jersey and Virginia.
var seatRules = map[string]seatRule{
	"AL": daysAfter(1),
	"AK": nth(3, time.Tuesday, time.January),
	"AZ": nth(2, time.Monday, time.January),
	"AR": nth(2, time.Monday, time.January),
	"CA": nth(1, time.Monday, time.December),
	"CO": colorado,
	"CT": wedAfterFirstMondayJan,
	"DE": daysAfter(1),
	"FL": daysAfter(0),
	"GA": nth(2, time.Monday, time.January),
	"HI": daysAfter(0),
	"ID": on(time.December, 1),
	"IL": nth(2, time.Wednesday, time.January),
	"IN": daysAfter(1),
	"IA": on(time.January, 1), // representatives; senators follow iowaSenate
	"KS": nth(2, time.Monday, time.January),
	"KY": on(time.January, 1),
	"ME": plus(-1, nth(1, time.Wednesday, time.December)), // the day before the first Wednesday in December
	"MD": nth(2, time.Wednesday, time.January),
	"MA": nth(1, time.Wednesday, time.January),
	"MI": on(time.January, 1),
	"MN": plus(1, nth(2, time.Monday, time.January)), // the Tuesday after the second Monday in January
	"MO": wedAfterFirstMondayJan,
	"MT": montana,
	"NE": wedAfterFirstMondayJan,
	"NV": daysAfter(1),
	"NH": nth(1, time.Wednesday, time.December),
	"NM": on(time.January, 1),
	"NY": on(time.January, 1),
	"NC": on(time.January, 1),
	"ND": on(time.December, 1),
	"OH": on(time.January, 1),
	"OK": daysAfter(15),
	"OR": nth(2, time.Monday, time.January),
	"PA": on(time.December, 1),
	"RI": nth(1, time.Tuesday, time.January),
	"SC": daysAfter(6), // the Monday after election day
	"SD": nth(2, time.Tuesday, time.January),
	"TN": daysAfter(0),
	"TX": nth(2, time.Tuesday, time.January),
	"UT": on(time.January, 1),
	"VT": wedAfterFirstMondayJan,
	"WA": nth(2, time.Monday, time.January),
	"WV": on(time.December, 1),
	"WI": wisconsin,
	"WY": firstMondayJan,
	"DC": on(time.January, 2),
	"PR": on(time.January, 2),
}

// colorado: terms begin with the session, which starts on a day the
// legislature sets, no later than the second Wednesday in January, and before
// the second Tuesday in the year after a governor's election. It chose the
// day before the second Tuesday for 2023 and 2027.
func colorado(e time.Time) time.Time {
	if e.Year()%4 == 2 {
		return plus(-1, nth(2, time.Tuesday, time.January))(e)
	}
	return nth(2, time.Wednesday, time.January)(e)
}

// montana: the first Monday in January, or the first Wednesday when January 1
// is a Monday.
func montana(e time.Time) time.Time {
	d := firstMondayJan(e)
	if d.Day() == 1 {
		d = d.AddDate(0, 0, 2)
	}
	return d
}

// wisconsin: the first Monday in January, or January 3 when that Monday is
// the 1st or 2nd.
func wisconsin(e time.Time) time.Time {
	d := firstMondayJan(e)
	if d.Day() <= 2 {
		d = time.Date(d.Year(), time.January, 3, 0, 0, 0, 0, time.UTC)
	}
	return d
}

// iowaSenate: the first day of January that is not a Sunday or a legal
// holiday. January 1 is New Year's Day, which is kept on Monday the 2nd when
// it falls on a Sunday.
func iowaSenate(e time.Time) time.Time {
	d := time.Date(e.Year()+1, time.January, 2, 0, 0, 0, 0, time.UTC)
	if d.Weekday() == time.Sunday || d.Weekday() == time.Monday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// electsIn says whether a state elects a chamber, or part of it, in the
// November election of a year. Most elect every two years, all of the
// chamber or half of the senate; these elect a whole chamber every four.
func electsIn(state string, upper bool, year int) bool {
	if year%2 != 0 {
		return false
	}
	switch state {
	case "AL", "MD":
		return year%4 == 2
	case "PR":
		return year%4 == 0
	}
	if upper {
		switch state {
		case "KS", "NM", "SC":
			return year%4 == 0
		case "MI":
			return year%4 == 2
		case "MN": // terms of 2, 4 and 4 years each decade
			d := year % 10
			return d == 0 || d == 2 || d == 6
		}
	}
	return true
}

// seatDay is the day a state's legislators elected in a year's November
// election take office.
func seatDay(state string, upper bool, year int) (time.Time, bool) {
	rule, ok := seatRules[state]
	if !ok {
		return time.Time{}, false
	}
	if upper && state == "IA" {
		rule = iowaSenate
	}
	return rule(electionDay(year)), true
}

// sittingElection is the November election whose winners hold a chamber's
// seats on a day, and the day they took office; 0 for the states left out of
// seatRules.
func sittingElection(state string, upper bool, today time.Time) (int, time.Time) {
	for y := today.Year() - today.Year()%2; y >= today.Year()-8; y -= 2 {
		if !electsIn(state, upper, y) {
			continue
		}
		seated, ok := seatDay(state, upper, y)
		if !ok {
			return 0, time.Time{}
		}
		if !today.Before(seated) {
			return y, seated
		}
	}
	return 0, time.Time{}
}

// stateDistrictAt finds the state legislative district at a point on the
// lines a chamber's sitting legislators were elected on: of the Census's
// lines older than the geocoder's (newer), the first drawn for their election
// (elected) or later.
func (s *Service) stateDistrictAt(ctx context.Context, upper bool, elected, newer int, lat, lon float64) (year int, base, name string, err error) {
	idx, err := s.layers(ctx)
	if err != nil {
		return 0, "", "", err
	}
	layer := -1
	for k, id := range idx.state {
		if k.upper == upper && k.year >= elected && k.year < newer && (layer < 0 || k.year < year) {
			year, layer = k.year, id
		}
	}
	if layer < 0 {
		return 0, "", "", fmt.Errorf("the Census maps have no state legislative districts for %d", elected)
	}
	a, err := s.featureAt(ctx, layer, lat, lon, "BASENAME,NAME")
	if err != nil {
		return 0, "", "", err
	}
	base, _ = a["BASENAME"].(string)
	name, _ = a["NAME"].(string)
	if base == "" {
		return 0, "", "", errors.New("the Census maps found no district there")
	}
	return year, base, name, nil
}

// matchStateLines moves the address's state legislative districts onto the
// lines its sitting legislators were elected on, when the geocoder used lines
// drawn for a later election. It returns a note when that is not possible.
func (s *Service) matchStateLines(ctx context.Context, d *Districts, today time.Time) string {
	var failed error
	var failedUpper bool
	var geocoded int
	for _, ch := range []struct {
		upper      bool
		base, name *string
		lines      *int
	}{{true, &d.Upper, &d.UpperName, &d.UpperLines}, {false, &d.Lower, &d.LowerName, &d.LowerLines}} {
		if *ch.base == "" || *ch.lines == 0 {
			continue
		}
		elected, _ := sittingElection(d.State, ch.upper, today)
		if elected == 0 || elected >= *ch.lines {
			continue // elected on these lines, or on newer ones the Census has not published
		}
		year, base, name, err := s.stateDistrictAt(ctx, ch.upper, elected, *ch.lines, d.Lat, d.Lon)
		if err != nil {
			failed, failedUpper, geocoded = err, ch.upper, *ch.lines
			continue
		}
		*ch.base, *ch.name, *ch.lines = base, name, year
	}
	if failed == nil {
		return ""
	}
	if seated, ok := seatDay(d.State, failedUpper, geocoded); ok && electsIn(d.State, failedUpper, geocoded) && seated.After(today) {
		return fmt.Sprintf("Your state legislative districts are shown on the lines drawn for the %d elections. Legislators elected on them take office %s, so the state legislators listed may not represent you until then. (Could not check the current lines: %v.)",
			geocoded, seated.Format("January 2, 2006"), failed)
	}
	return fmt.Sprintf("Your state legislative districts are shown on the lines drawn for the %d elections, which may not be the lines your state legislators were elected on. (Could not check the current lines: %v.)", geocoded, failed)
}

// newLegislatorsNote warns, for three months after a state's newly elected
// legislators take office, that Open States may still list the ones they
// replaced: it has taken from days to months to catch up.
func newLegislatorsNote(state string, today time.Time) string {
	var latest time.Time
	for _, upper := range []bool{true, false} {
		if _, seated := sittingElection(state, upper, today); seated.After(latest) {
			latest = seated
		}
	}
	if latest.IsZero() || today.Sub(latest) >= 90*24*time.Hour {
		return ""
	}
	who, one := "state legislators in "+policy.StateName(state), "a state legislator"
	switch state {
	case "DC":
		who, one = "D.C. Council members", "a council member"
	case "PR":
		who = "legislators in Puerto Rico"
	}
	return fmt.Sprintf("New %s took office on %s. Open States can take weeks to list them, so %s shown here may have left office.", who, latest.Format("January 2, 2006"), one)
}

// ---------------------------------------------------------------------------
// State legislators
// ---------------------------------------------------------------------------

// statePerson is one row of an Open States legislator file.
type statePerson struct {
	ID, Name, Party, District, Chamber string
	Email, Image, Address, Phone       string
	Links                              []string
	// for profiles
	Bio                                      string
	CapitolAddress, CapitolPhone, CapitolFax string
	DistrictAddress, DistrictPhone           string
	Twitter, Facebook, Instagram, YouTube    string
}

// statePeople returns a state's current legislators. The file is kept on disk
// for a day, and an older copy is used when the network is unavailable.
func (s *Service) statePeople(ctx context.Context, state string) ([]statePerson, error) {
	st := strings.ToLower(state)
	if len(st) != 2 || strings.Trim(st, "abcdefghijklmnopqrstuvwxyz") != "" {
		return nil, fmt.Errorf("unknown state %q", state)
	}
	cache := filepath.Join(s.dir, "openstates-people-"+st+".csv")
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 24*time.Hour {
		if b, err := os.ReadFile(cache); err == nil {
			if ps, err := parseStatePeople(b); err == nil {
				return ps, nil
			}
		}
	}
	b, err := s.f.Get(ctx, fmt.Sprintf(statePeopleURL, st), map[string]string{"Accept": "text/csv"})
	if err == nil {
		var ps []statePerson
		if ps, err = parseStatePeople(b); err == nil {
			_ = os.WriteFile(cache, b, 0o644)
			return ps, nil
		}
	}
	if old, rerr := os.ReadFile(cache); rerr == nil {
		if ps, perr := parseStatePeople(old); perr == nil {
			return ps, nil
		}
	}
	return nil, err
}

// parseStatePeople reads an Open States legislator CSV. Columns are found by
// name, so a reordered file still reads.
func parseStatePeople(b []byte) ([]statePerson, error) {
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	head, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("reading the legislator file: %w", err)
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.TrimSpace(strings.TrimPrefix(h, bom))] = i
	}
	for _, need := range []string{"id", "name", "current_district", "current_chamber"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("the legislator file has no %s column", need)
		}
	}
	var out []statePerson
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading the legislator file: %w", err)
		}
		get := func(k string) string {
			if i, ok := col[k]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		p := statePerson{
			ID: get("id"), Name: get("name"), Party: get("current_party"),
			District: get("current_district"), Chamber: get("current_chamber"),
			Email: get("email"), Image: get("image"),
			Address:        nonEmpty(get("capitol_address"), get("district_address")),
			Phone:          nonEmpty(get("capitol_voice"), get("district_voice")),
			Bio:            get("biography"),
			CapitolAddress: get("capitol_address"), CapitolPhone: get("capitol_voice"), CapitolFax: get("capitol_fax"),
			DistrictAddress: get("district_address"), DistrictPhone: get("district_voice"),
			Twitter: get("twitter"), Facebook: get("facebook"), Instagram: get("instagram"), YouTube: get("youtube"),
		}
		for _, l := range strings.Split(get("links"), ";") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
				p.Links = append(p.Links, l)
			}
		}
		if p.Name != "" && p.District != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the legislator file lists no one")
	}
	return out, nil
}

var (
	ordinalWords = map[string]string{"first": "1st", "second": "2nd", "third": "3rd", "fourth": "4th",
		"fifth": "5th", "sixth": "6th", "seventh": "7th", "eighth": "8th", "ninth": "9th", "tenth": "10th",
		"eleventh": "11th", "twelfth": "12th"}
	fillerWords = map[string]bool{"and": true, "district": true, "senatorial": true}
	wordRe      = regexp.MustCompile(`[a-z]+`)
	digitsRe    = regexp.MustCompile(`[0-9]+`)
	nonKeyRe    = regexp.MustCompile(`[^a-z0-9]+`)
)

// districtKey reduces a district name to a form on which the Census and Open
// States spellings agree. "Berkshire-Hampden-Franklin-Hampshire District" and
// "Berkshire, Hampden, Franklin and Hampshire" both become
// "berkshirehampdenfranklinhampshire"; "037" becomes "37".
func districtKey(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "&", " and "))
	s = wordRe.ReplaceAllStringFunc(s, func(w string) string {
		if fillerWords[w] {
			return " "
		}
		if o, ok := ordinalWords[w]; ok {
			return o
		}
		return w
	})
	s = digitsRe.ReplaceAllStringFunc(s, func(n string) string {
		if t := strings.TrimLeft(n, "0"); t != "" {
			return t
		}
		return "0"
	})
	return nonKeyRe.ReplaceAllString(s, "")
}

// isAtLarge reports whether a district key names a seat elected by the whole
// jurisdiction: the D.C. Council's at-large members and chair, or Puerto
// Rico's at-large legislators.
func isAtLarge(k string) bool { return k == "atlarge" || k == "chairman" || k == "chair" }

// seatsFor returns one chamber's legislators for a Census district, given its
// names (the BASENAME and NAME the geocoder returns), and those elected at
// large in that chamber.
func seatsFor(people []statePerson, upper bool, names ...string) (district, atLarge []statePerson) {
	var keys []string
	for _, n := range names {
		if k := districtKey(n); k != "" {
			keys = append(keys, k)
		}
	}
	var seats []statePerson
	for _, p := range people {
		// Nebraska's unicameral legislature and the D.C. Council are filed as
		// "legislature"; the Census treats their districts as upper ones.
		inUpper := p.Chamber == "upper" || p.Chamber == "legislature"
		if (upper && !inUpper) || (!upper && p.Chamber != "lower") {
			continue
		}
		k := districtKey(p.District)
		switch {
		case isAtLarge(k):
			atLarge = append(atLarge, p)
		case slices.Contains(keys, k):
			district = append(district, p)
		case seatOf(k, keys):
			seats = append(seats, p)
		}
	}
	if len(district) == 0 {
		district = seats
	}
	return district, atLarge
}

// seatOf reports whether k is a district in keys plus a seat letter: Idaho
// elects seats 1A and 1B in House district 1.
func seatOf(k string, keys []string) bool {
	last := func(s string) byte { return s[len(s)-1] }
	for _, d := range keys {
		if len(k) == len(d)+1 && strings.HasPrefix(k, d) &&
			last(d) >= '0' && last(d) <= '9' && last(k) >= 'a' && last(k) <= 'z' {
			return true
		}
	}
	return false
}

// stateOffice is the title a state legislator goes by.
func stateOffice(state, chamber string) string {
	switch {
	case state == "DC":
		return "Councilmember"
	case state == "PR" && chamber == "upper":
		return "Senator"
	case state == "PR":
		return "Representative"
	case chamber != "lower":
		return "State Senator" // Nebraska's legislators are senators too
	}
	switch state {
	case "CA", "NV", "NY", "WI", "NJ":
		return "Assemblymember"
	case "MD", "VA", "WV":
		return "Delegate"
	}
	return "State Representative"
}

// bom is the byte order mark some CSV writers put before the first column.
var bom = string(rune(0xFEFF))

var plainDistrict = regexp.MustCompile(`^([0-9]+[A-Za-z]?|[A-Za-z]{1,2})$`)

// districtLabel writes "District 12" for a bare number or code, and leaves
// named districts ("7th Hampden", "Ward 1") as they are.
func districtLabel(d string) string {
	if plainDistrict.MatchString(d) {
		return "District " + d
	}
	return d
}

func (p statePerson) official(state string) Official {
	o := Official{
		ID: p.ID, Name: p.Name, Level: "state", Chamber: p.Chamber, Party: p.Party,
		Email: p.Email, Phone: p.Phone, Address: p.Address, Photo: p.Image,
		Office: stateOffice(state, p.Chamber), District: districtLabel(p.District),
	}
	if len(p.Links) > 0 {
		o.Website = p.Links[0]
	}
	o.State = strings.ToUpper(state)
	if o.State == "MA" {
		o.MACode = sources.MACodeFromLinks(p.Links)
	}
	if o.Party == "Democratic" {
		o.Party = "Democrat" // as the congress-legislators data writes it
	}
	switch k := districtKey(p.District); {
	case k == "chairman" || k == "chair":
		o.Office, o.District = "Council Chair", "Citywide"
	case k == "atlarge":
		o.District = "At large"
	}
	return o
}

// stateLegislators finds the state legislators for the address's districts.
// missing names districts nobody is listed for, which are usually vacant.
func (s *Service) stateLegislators(ctx context.Context, state string, d *Districts) (out []Official, missing []string, err error) {
	people, err := s.statePeople(ctx, state)
	if err != nil {
		return nil, nil, err
	}
	for _, ch := range []struct {
		upper      bool
		base, name string
	}{{true, d.Upper, d.UpperName}, {false, d.Lower, d.LowerName}} {
		if ch.base == "" || strings.Contains(strings.ToLower(ch.base), "not defined") {
			continue
		}
		dist, atLarge := seatsFor(people, ch.upper, ch.base, ch.name)
		if len(dist) == 0 {
			missing = append(missing, nonEmpty(ch.name, "district "+ch.base))
		}
		sort.SliceStable(atLarge, func(i, j int) bool {
			// the chair first, then by name
			ci, cj := districtKey(atLarge[i].District) != "atlarge", districtKey(atLarge[j].District) != "atlarge"
			if ci != cj {
				return ci
			}
			return atLarge[i].Name < atLarge[j].Name
		})
		for _, p := range append(dist, atLarge...) {
			out = append(out, p.official(state))
		}
	}
	return out, missing, nil
}

// Lookup finds everyone representing the address (or the state when the
// address is empty).
func (s *Service) Lookup(ctx context.Context, state, address string) (*Result, error) {
	res := &Result{At: time.Now(), Officials: []Official{}, Notes: []string{}}
	district := ""
	if strings.TrimSpace(address) != "" {
		d, err := s.Geocode(ctx, address)
		if err != nil {
			return nil, err
		}
		res.Districts = d
		if d.State != "" {
			state = d.State
		}
		if note := s.matchCongress(ctx, d); note != "" {
			res.Notes = append(res.Notes, note)
		}
		if note := s.matchStateLines(ctx, d, dateOf(s.now())); note != "" {
			res.Notes = append(res.Notes, note)
		}
		district = d.Congressional
	}
	fed, err := s.Federal(ctx, state, district)
	if err != nil {
		res.Notes = append(res.Notes, "Could not load members of Congress: "+err.Error())
	}
	if res.Districts == nil {
		// Without an address only the senators are certain.
		for _, o := range fed {
			if o.Chamber == "senate" || strings.HasPrefix(o.Office, "Delegate") {
				res.Officials = append(res.Officials, o)
			}
		}
		res.Notes = append(res.Notes, "Add your street address to find your own member of the House and your state legislators.")
		return res, nil
	}
	res.Officials = append(res.Officials, fed...)

	check := "."
	if st, ok := policy.StateByCode(state); ok && st.Legislature != "" {
		check = ": " + st.Legislature
	}
	sl, missing, err := s.stateLegislators(ctx, state, res.Districts)
	if err != nil {
		res.Notes = append(res.Notes, fmt.Sprintf("Could not load your state legislators (%v). You can look them up on your legislature's website%s", err, check))
		return res, nil
	}
	res.Officials = append(res.Officials, sl...)
	if note := newLegislatorsNote(state, dateOf(s.now())); note != "" && len(sl) > 0 {
		res.Notes = append(res.Notes, note)
	}
	for _, m := range missing {
		res.Notes = append(res.Notes, fmt.Sprintf("No one is listed for %s right now; the seat may be vacant. Check your legislature's website%s", m, check))
	}
	if state == "NH" && len(sl) > 0 {
		res.Notes = append(res.Notes, "Many New Hampshire towns also share a floterial House district with neighboring towns. Its representatives are not shown here; see gencourt.state.nh.us.")
	}
	return res, nil
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func nonEmpty(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}
