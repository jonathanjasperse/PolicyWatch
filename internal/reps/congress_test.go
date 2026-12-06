package reps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"policywatchai/internal/sources"
)

func TestCongressHelpers(t *testing.T) {
	for code, want := range map[string]string{"07": "7", "37": "37", "00": "0", "98": "0", "99": "0", "Congressional District (at Large)": "0"} {
		if got := cdNumber(code); got != want {
			t.Errorf("cdNumber(%q) = %q, want %q", code, got, want)
		}
	}
	for name, want := range map[string]int{"120th Congressional Districts": 120, "119th Congressional Districts": 119, "2026 State Legislative Districts - Upper": 0} {
		if got := layerCongress(name); got != want {
			t.Errorf("layerCongress(%q) = %d, want %d", name, got, want)
		}
	}
	for n, want := range map[int]string{119: "119th", 120: "120th", 121: "121st", 122: "122nd", 123: "123rd", 111: "111th", 112: "112th", 113: "113th"} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
	if congressStart(119) != 2025 || congressStart(120) != 2027 {
		t.Errorf("congressStart(119, 120) = %d, %d", congressStart(119), congressStart(120))
	}
}

// legislatorsJSON writes congress-legislators records: House members whose
// current terms end in termEnd, and a senator whose term ends later.
func legislatorsJSON(termEnd string, house map[int]string) []byte {
	type term struct {
		Type     string `json:"type"`
		Start    string `json:"start"`
		End      string `json:"end"`
		State    string `json:"state"`
		District *int   `json:"district,omitempty"`
		Party    string `json:"party"`
	}
	type rec struct {
		ID struct {
			Bioguide string `json:"bioguide"`
		} `json:"id"`
		Name struct {
			OfficialFull string `json:"official_full"`
		} `json:"name"`
		Terms []term `json:"terms"`
	}
	var out []rec
	for d, name := range house {
		d := d
		r := rec{}
		r.ID.Bioguide = fmt.Sprintf("H%03d", d)
		r.Name.OfficialFull = name
		r.Terms = []term{{Type: "rep", Start: "2025-01-03", End: termEnd, State: "TX", District: &d, Party: "Democrat"}}
		out = append(out, r)
	}
	s := rec{}
	s.ID.Bioguide = "S001"
	s.Name.OfficialFull = "A Senator"
	s.Terms = []term{{Type: "sen", Start: "2025-01-03", End: "2031-01-03", State: "TX", Party: "Republican"}}
	out = append(out, s)
	b, _ := json.Marshal(out)
	return b
}

// fake describes the public services fakeServices stands in for.
type fake struct {
	termEnd      string    // when the House members' current terms end
	mapsHave119  bool      // the Census maps have the 119th Congress's lines
	mapsHave2024 bool      // the Census maps have the 2024 state legislative lines
	today        time.Time // the service's clock
}

// fakeCalls counts the point queries of the Census maps.
type fakeCalls struct{ congress, state atomic.Int32 }

// fakeServices stands in for the Census geocoder (which answers on the 120th
// Congress's lines and the 2026 state legislative lines), the Census maps,
// congress-legislators and Open States. At the Texas Capitol the
// congressional district is 37 on the 119th Congress's lines and 10 on the
// 120th's, and the state house district is 46 on the 2024 lines and 49 on the
// 2026 lines; the state senate district is 14 on both.
func fakeServices(t *testing.T, f fake) (*Service, *fakeCalls) {
	t.Helper()
	calls := &fakeCalls{}
	mux := http.NewServeMux()
	mux.HandleFunc("/geocoder", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":{"addressMatches":[{"matchedAddress":"1100 CONGRESS AVE, AUSTIN, TX, 78701",
			"coordinates":{"x":-97.740348,"y":30.274665},
			"geographies":{"States":[{"STUSAB":"TX"}],
			"120th Congressional Districts":[{"BASENAME":"10"}],
			"2026 State Legislative Districts - Upper":[{"BASENAME":"14","NAME":"State Senate District 14"}],
			"2026 State Legislative Districts - Lower":[{"BASENAME":"49","NAME":"State House District 49"}]}}]}}`)
	})
	mux.HandleFunc("/legislators.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write(legislatorsJSON(f.termEnd, map[int]string{37: "Member For 37", 10: "Member For 10"}))
	})
	mux.HandleFunc("/maps", func(w http.ResponseWriter, r *http.Request) {
		layers := []string{`{"id":0,"name":"120th Congressional Districts"}`, `{"id":1,"name":"2026 State Legislative Districts - Upper"}`, `{"id":2,"name":"2026 State Legislative Districts - Lower"}`}
		if f.mapsHave119 {
			layers = append(layers, `{"id":4,"name":"119th Congressional Districts"}`, `{"id":8,"name":"119th Congressional Districts"}`)
		}
		if f.mapsHave2024 {
			layers = append(layers, `{"id":5,"name":"2024 State Legislative Districts - Upper"}`, `{"id":6,"name":"2024 State Legislative Districts - Lower"}`,
				`{"id":9,"name":"2024 State Legislative Districts - Upper"}`, `{"id":10,"name":"2024 State Legislative Districts - Lower"}`)
		}
		fmt.Fprintf(w, `{"layers":[%s]}`, strings.Join(layers, ","))
	})
	point := func(r *http.Request) {
		if !strings.HasPrefix(r.URL.Query().Get("geometry"), "-97.740348,30.274665") {
			t.Errorf("queried the wrong point: %q", r.URL.Query().Get("geometry"))
		}
	}
	mux.HandleFunc("/maps/4/query", func(w http.ResponseWriter, r *http.Request) {
		calls.congress.Add(1)
		point(r)
		fmt.Fprint(w, `{"features":[{"attributes":{"GEOID":"4837"}}]}`)
	})
	mux.HandleFunc("/maps/0/query", func(w http.ResponseWriter, r *http.Request) {
		calls.congress.Add(1)
		fmt.Fprint(w, `{"features":[{"attributes":{"GEOID":"4810"}}]}`)
	})
	mux.HandleFunc("/maps/5/query", func(w http.ResponseWriter, r *http.Request) {
		calls.state.Add(1)
		point(r)
		fmt.Fprint(w, `{"features":[{"attributes":{"BASENAME":"14","NAME":"State Senate District 14"}}]}`)
	})
	mux.HandleFunc("/maps/6/query", func(w http.ResponseWriter, r *http.Request) {
		calls.state.Add(1)
		point(r)
		fmt.Fprint(w, `{"features":[{"attributes":{"BASENAME":"46","NAME":"State House District 46"}}]}`)
	})
	mux.HandleFunc("/people/tx.csv", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "id,name,current_party,current_district,current_chamber\n"+
			"p1,State Senator X,Democratic,14,upper\np2,Rep For 49,Democratic,49,lower\np3,Rep For 46,Republican,46,lower\n")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	old := [4]string{geocoderURL, legislatorsURL, tigerLegislativeURL, statePeopleURL}
	geocoderURL, legislatorsURL, tigerLegislativeURL, statePeopleURL = srv.URL+"/geocoder", srv.URL+"/legislators.json", srv.URL+"/maps", srv.URL+"/people/%s.csv"
	t.Cleanup(func() {
		geocoderURL, legislatorsURL, tigerLegislativeURL, statePeopleURL = old[0], old[1], old[2], old[3]
	})
	fetcher := sources.NewFetcher()
	fetcher.SetMinGap(0)
	s := New(fetcher, t.TempDir())
	s.now = func() time.Time { return f.today }
	return s, calls
}

// day is noon on a date, local time, as the app's clock gives it.
func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) }

func lookupCapitol(t *testing.T, s *Service) *Result {
	t.Helper()
	r, err := s.Lookup(context.Background(), "", "1100 Congress Ave, Austin, TX 78701")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// officials lists the officials of a chamber as "Name (District)".
func officials(r *Result, chamber string) string {
	var out []string
	for _, o := range r.Officials {
		if o.Chamber == chamber {
			out = append(out, o.Name+" ("+o.District+")")
		}
	}
	return strings.Join(out, "; ")
}

// Until January 3 the members are the 119th Congress's, so the district must
// come from the 119th Congress's lines, not the geocoder's 120th.
func TestLookupUsesCurrentCongressLines(t *testing.T) {
	s, calls := fakeServices(t, fake{termEnd: "2027-01-03", mapsHave119: true, mapsHave2024: true, today: day(2026, time.December, 4)})
	r := lookupCapitol(t, s)
	if got := officials(r, "house"); got != "Member For 37 (District 37)" {
		t.Errorf("House member = %q, want Member For 37", got)
	}
	if r.Districts.Congressional != "37" || r.Districts.Congress != 119 {
		t.Errorf("districts = %q on the %d, want 37 on the 119th", r.Districts.Congressional, r.Districts.Congress)
	}
	if len(r.Notes) != 0 || calls.congress.Load() != 1 {
		t.Errorf("notes %q, map queries %d", r.Notes, calls.congress.Load())
	}
	if n := len(r.Officials); n != 4 { // a senator, the House member and two state legislators
		t.Errorf("got %d officials: %+v", n, r.Officials)
	}
}

// Once the member data is the 120th Congress's, the geocoder's lines are
// right and the maps are not asked.
func TestLookupAfterNewCongress(t *testing.T) {
	s, calls := fakeServices(t, fake{termEnd: "2029-01-03", mapsHave119: true, mapsHave2024: true, today: day(2027, time.January, 5)})
	r := lookupCapitol(t, s)
	if got := officials(r, "house"); got != "Member For 10 (District 10)" {
		t.Errorf("House member = %q, want Member For 10", got)
	}
	if calls.congress.Load() != 0 || len(r.Notes) != 0 {
		t.Errorf("map queries %d, notes %q", calls.congress.Load(), r.Notes)
	}
}

// When the current lines cannot be found, the geocoder's district is kept and
// the user is told it may not be right until January 3.
func TestLookupWarnsWhenCurrentLinesMissing(t *testing.T) {
	s, _ := fakeServices(t, fake{termEnd: "2027-01-03", mapsHave2024: true, today: day(2026, time.December, 4)})
	r := lookupCapitol(t, s)
	if got := officials(r, "house"); got != "Member For 10 (District 10)" {
		t.Errorf("House member = %q", got)
	}
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "take effect January 3, 2027") {
		t.Errorf("notes = %q", r.Notes)
	}
}
