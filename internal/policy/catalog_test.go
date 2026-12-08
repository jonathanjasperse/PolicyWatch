package policy

import (
	"strings"
	"testing"
	"time"
)

// catalogStore holds one new bill in the feed and older bills only in the
// catalog, the way every Massachusetts bill of a session is kept.
func catalogStore(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	day := func(m time.Month, d int) time.Time { return time.Date(2025, m, d, 0, 0, 0, 0, time.UTC) }
	bill := func(n, docket, title, sponsor string, on time.Time) *Policy {
		p := &Policy{ID: "ma:194:" + strings.ReplaceAll(n, ".", ""), Source: "malegislature", Level: "state", State: "MA", Kind: KindBill,
			Number: n, Docket: docket, Title: title, Published: on}
		if sponsor != "" {
			p.Sponsors = []Sponsor{{Name: sponsor, Primary: true}}
		}
		return p
	}
	s.Upsert([]*Policy{bill("S.3313", "SD.4100", "An Act relative to snow removal", "Cynthia Stone Creem", time.Now())})
	err = s.SetCatalog("ma-194", []*Policy{
		bill("S.118", "SD.1818", "An Act lifting kids out of deep poverty", "Sal N. DiDomenico", day(1, 8)),
		bill("H.214", "HD.1353", "An Act to lift kids out of deep poverty", "Marjorie C. Decker", day(1, 14)),
		bill("S.1127", "SD.2057", "An Act ensuring access to equitable representation in immigration proceedings", "Adam Gómez", day(1, 16)),
		bill("H.1312", "HD.2576", "An Act relative to Insurance Coverage for Doula Services", "Lindsay N. Sabadosa", day(1, 16)),
		bill("H.4344", "", "An Act relative to insurance coverage for doula services", "Joint Committee on Financial Services", day(7, 25)),
		bill("S.2619", "", "An Act establishing the Massachusetts data privacy act", "", time.Time{}),
		bill("HD.4569", "", "An Act relative to a docket not yet numbered", "Jay D. Livingstone", day(12, 1)),
		bill("H.12", "HD.7", "An Act with a short number", "", day(1, 3)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCatalogBillsAreFoundNotListed(t *testing.T) {
	s := catalogStore(t, t.TempDir())
	if got := ids(s.List(Filter{State: "MA"})); got != "ma:194:S3313" {
		t.Errorf("the feed shows %s; catalog bills belong to search only", got)
	}
	if got := ids(s.List(Filter{State: "CA", Level: "state", Query: "poverty"})); got != "" {
		t.Errorf("another state finds %s", got)
	}
	if p, ok := s.Get("ma:194:S118"); !ok || p.Title == "" {
		t.Error("a catalog bill cannot be opened")
	}
}

func TestSearchFindsBillNumbersAnyWay(t *testing.T) {
	s := catalogStore(t, t.TempDir())
	cases := []struct{ q, want string }{
		{"S.118", "ma:194:S118"},
		{"s118", "ma:194:S118"},
		{"S 118", "ma:194:S118"},
		{"SB 118", "ma:194:S118"},
		{"Senate Bill 118", "ma:194:S118"},
		{"SD.1818", "ma:194:S118"}, // the docket it was filed under
		{"HB 214", "ma:194:H214"},
		{"House Bill 214", "ma:194:H214"},
		{"H. 214", "ma:194:H214"},
		{"HD4569", "ma:194:HD4569"},
		{"H.0012", "ma:194:H12"},
		{"S.3313", "ma:194:S3313"},
		{"H.1312 now H.4344", "ma:194:H1312,ma:194:H4344"},
		{"gomez", "ma:194:S1127"},
		{"Gómez", "ma:194:S1127"},
		{"data privacy", "ma:194:S2619"},
	}
	for _, c := range cases {
		got := ids(s.List(Filter{State: "MA", Query: c.q}))
		if c.q == "H.1312 now H.4344" {
			// both, whatever the order
			if got != c.want && got != "ma:194:H4344,ma:194:H1312" {
				t.Errorf("%q: got %s, want %s", c.q, got, c.want)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%q: got %s, want %s", c.q, got, c.want)
		}
	}
	// a line pasted from an agenda finds both bills first
	r := s.List(Filter{State: "MA", Query: "An Act to Lift Kids Out of Deep Poverty - S.118 (Sen. DiDomenico) and H.214 (Rep. Decker)"})
	if len(r) < 2 || !strings.Contains(r[0].ID+r[1].ID, "S118") || !strings.Contains(r[0].ID+r[1].ID, "H214") {
		t.Errorf("pasted line: %s", ids(r))
	}
	// a word search finds catalog bills along with new ones
	if got := ids(s.List(Filter{State: "MA", Query: "doula"})); !strings.Contains(got, "H1312") || !strings.Contains(got, "H4344") {
		t.Errorf("doula: %s", got)
	}
}

func TestCatalogBillBecomesAnItemWhenSaved(t *testing.T) {
	dir := t.TempDir()
	s := catalogStore(t, dir)
	s.SetStarred("ma:194:H214", true)
	if got := ids(s.List(Filter{State: "MA", Starred: true})); got != "ma:194:H214" {
		t.Errorf("saved: %s", got)
	}
	s.SetSummary("ma:194:S118", &Summary{Text: "Raises cash assistance.", CreatedAt: time.Now()})
	if p, _ := s.Get("ma:194:S118"); p.Summary == nil {
		t.Error("the summary of a catalog bill was lost")
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}

	// both kinds are kept on disk
	s2, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(s2.List(Filter{State: "MA", Query: "S.1127"})); got != "ma:194:S1127" {
		t.Errorf("after reopening, S.1127: %s", got)
	}
	if p, ok := s2.Get("ma:194:H214"); !ok || !p.Starred {
		t.Error("the saved catalog bill was not kept")
	}
	if s2.CatalogSets()["ma-194"] != 8 {
		t.Errorf("sets = %v", s2.CatalogSets())
	}

	// a new list replaces the set; a bill no longer listed is no longer found
	if err := s2.SetCatalog("ma-194", []*Policy{{ID: "ma:194:S118", Level: "state", State: "MA", Number: "S.118", Title: "An Act lifting kids out of deep poverty"}}); err != nil {
		t.Fatal(err)
	}
	if got := ids(s2.List(Filter{State: "MA", Query: "S.1127"})); got != "" {
		t.Errorf("S.1127 is still found: %s", got)
	}
	s2.DropCatalog("ma-194")
	// the saved bill and the summarised one stay
	if got := ids(s2.List(Filter{State: "MA", Query: "deep poverty"})); got != "ma:194:H214,ma:194:S118" && got != "ma:194:S118,ma:194:H214" {
		t.Errorf("after the set was dropped: %s", got)
	}
}
