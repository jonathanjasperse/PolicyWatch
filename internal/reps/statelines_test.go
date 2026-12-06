package reps

import (
	"strings"
	"testing"
	"time"
)

func utc(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestLayerStateLines(t *testing.T) {
	type lines struct {
		year      int
		upper, ok bool
	}
	for name, want := range map[string]lines{
		"2026 State Legislative Districts - Upper": {2026, true, true},
		"2024 State Legislative Districts - Lower": {2024, false, true},
		"120th Congressional Districts":            {},
		"BAS 2026":                                 {},
	} {
		y, upper, ok := layerStateLines(name)
		if (lines{y, upper, ok}) != want {
			t.Errorf("layerStateLines(%q) = %d, %v, %v, want %+v", name, y, upper, ok, want)
		}
	}
}

func TestElectionDay(t *testing.T) {
	for y, want := range map[int]string{2022: "2022-11-08", 2024: "2024-11-05", 2026: "2026-11-03", 2028: "2028-11-07", 2030: "2030-11-05"} {
		if got := electionDay(y).Format("2006-01-02"); got != want {
			t.Errorf("electionDay(%d) = %s, want %s", y, got, want)
		}
	}
}

// ballotpediaSeated is the day legislators elected in 2024 and 2026 took
// office, from Ballotpedia's "Swearing-in dates of state legislators elected
// on November 5, 2024" and "... on November 3, 2026" (the representatives'
// day for Iowa). "" marks a state that elected no legislators that year.
var ballotpediaSeated = map[int]map[string]string{
	2024: {
		"AL": "", "AK": "2025-01-21", "AZ": "2025-01-13", "AR": "2025-01-13", "CA": "2024-12-02",
		"CO": "2025-01-08", "CT": "2025-01-08", "DE": "2024-11-06", "FL": "2024-11-05", "GA": "2025-01-13",
		"HI": "2024-11-05", "ID": "2024-12-01", "IL": "2025-01-08", "IN": "2024-11-06", "IA": "2025-01-01",
		"KS": "2025-01-13", "KY": "2025-01-01", "ME": "2024-12-03", "MD": "", "MA": "2025-01-01",
		"MI": "2025-01-01", "MN": "2025-01-14", "MO": "2025-01-08", "MT": "2025-01-06", "NE": "2025-01-08",
		"NV": "2024-11-06", "NH": "2024-12-04", "NM": "2025-01-01", "NY": "2025-01-01", "NC": "2025-01-01",
		"ND": "2024-12-01", "OH": "2025-01-01", "OK": "2024-11-20", "OR": "2025-01-13", "PA": "2024-12-01",
		"RI": "2025-01-07", "SC": "2024-11-11", "SD": "2025-01-14", "TN": "2024-11-05", "TX": "2025-01-14",
		"UT": "2025-01-01", "VT": "2025-01-08", "WA": "2025-01-13", "WV": "2024-12-01", "WI": "2025-01-06",
		"WY": "2025-01-06",
	},
	2026: {
		"AL": "2026-11-04", "AK": "2027-01-19", "AZ": "2027-01-11", "AR": "2027-01-11", "CA": "2026-12-07",
		"CO": "2027-01-11", "CT": "2027-01-06", "DE": "2026-11-04", "FL": "2026-11-03", "GA": "2027-01-11",
		"HI": "2026-11-03", "ID": "2026-12-01", "IL": "2027-01-13", "IN": "2026-11-04", "IA": "2027-01-01",
		"KS": "2027-01-11", "KY": "2027-01-01", "ME": "2026-12-01", "MD": "2027-01-13", "MA": "2027-01-06",
		"MI": "2027-01-01", "MN": "2027-01-12", "MO": "2027-01-06", "MT": "2027-01-04", "NE": "2027-01-06",
		"NV": "2026-11-04", "NH": "2026-12-02", "NM": "2027-01-01", "NY": "2027-01-01", "NC": "2027-01-01",
		"ND": "2026-12-01", "OH": "2027-01-01", "OK": "2026-11-18", "OR": "2027-01-11", "PA": "2026-12-01",
		"RI": "2027-01-05", "SC": "2026-11-09", "SD": "2027-01-12", "TN": "2026-11-03", "TX": "2027-01-12",
		"UT": "2027-01-01", "VT": "2027-01-06", "WA": "2027-01-11", "WV": "2026-12-01", "WI": "2027-01-04",
		"WY": "2027-01-04",
	},
}

func TestSeatDaysMatchBallotpedia(t *testing.T) {
	for year, states := range ballotpediaSeated {
		if len(states) != 46 {
			t.Fatalf("%d: %d states, want 46", year, len(states))
		}
		for st, want := range states {
			if want == "" {
				if electsIn(st, false, year) || electsIn(st, true, year) {
					t.Errorf("%s elects legislators in %d, Ballotpedia says not", st, year)
				}
				continue
			}
			if !electsIn(st, false, year) {
				t.Errorf("%s elects no legislators in %d", st, year)
			}
			if got, ok := seatDay(st, false, year); !ok || got.Format("2006-01-02") != want {
				t.Errorf("%s, %d election: seated %s, want %s", st, year, got.Format("2006-01-02"), want)
			}
		}
	}
	// Iowa's senators start on the first day of January that is not a holiday.
	for year, want := range map[int]string{2024: "2025-01-02", 2026: "2027-01-02"} {
		if got, _ := seatDay("IA", true, year); got.Format("2006-01-02") != want {
			t.Errorf("Iowa senators elected in %d seated %s, want %s", year, got.Format("2006-01-02"), want)
		}
	}
	// Ballotpedia marks these 2026 elections as for the house only.
	for _, st := range []string{"KS", "NM", "SC"} {
		if electsIn(st, true, 2026) || !electsIn(st, true, 2024) {
			t.Errorf("%s's senate is elected in presidential years", st)
		}
	}
	for _, st := range []string{"LA", "MS", "NJ", "VA"} {
		if _, ok := seatDay(st, false, 2026); ok {
			t.Errorf("%s elects its legislature in odd years", st)
		}
	}
}

func TestSittingElection(t *testing.T) {
	for _, c := range []struct {
		state  string
		upper  bool
		today  time.Time
		want   int
		seated string
	}{
		{"MI", true, utc(2026, 12, 4), 2022, "2023-01-01"}, // the whole senate is elected every four years
		{"MI", false, utc(2026, 12, 4), 2024, "2025-01-01"},
		{"MI", true, utc(2027, 1, 1), 2026, "2027-01-01"},
		{"FL", false, utc(2026, 12, 4), 2026, "2026-11-03"},
		{"TX", false, utc(2027, 1, 11), 2024, "2025-01-14"},
		{"TX", false, utc(2027, 1, 12), 2026, "2027-01-12"},
		{"KS", true, utc(2027, 2, 1), 2024, "2025-01-13"},
		{"KS", false, utc(2027, 2, 1), 2026, "2027-01-11"},
		{"PR", true, utc(2026, 12, 4), 2024, "2025-01-02"},
		{"LA", false, utc(2026, 12, 4), 0, "0001-01-01"},
	} {
		got, seated := sittingElection(c.state, c.upper, c.today)
		if got != c.want || seated.Format("2006-01-02") != c.seated {
			t.Errorf("sittingElection(%s, upper %v, %s) = %d, %s; want %d, %s", c.state, c.upper, c.today.Format("2006-01-02"), got, seated.Format("2006-01-02"), c.want, c.seated)
		}
	}
}

// Before Texas's new legislators are sworn in on January 12, 2027, the
// district comes from the 2024 lines the sitting ones were elected on.
func TestStateLinesBeforeSwearingIn(t *testing.T) {
	s, calls := fakeServices(t, fake{termEnd: "2029-01-03", mapsHave2024: true, today: day(2027, time.January, 11)})
	r := lookupCapitol(t, s)
	if got := officials(r, "lower"); got != "Rep For 46 (District 46)" {
		t.Errorf("state representative = %q, want Rep For 46", got)
	}
	if got := officials(r, "upper"); got != "State Senator X (District 14)" {
		t.Errorf("state senator = %q", got)
	}
	d := r.Districts
	if d.Lower != "46" || d.LowerName != "State House District 46" || d.LowerLines != 2024 || d.UpperLines != 2024 {
		t.Errorf("districts = %+v", d)
	}
	if len(r.Notes) != 0 || calls.state.Load() != 2 {
		t.Errorf("notes %q, map queries %d", r.Notes, calls.state.Load())
	}
}

// From the day they are sworn in the 2026 lines are right, and for a while
// the user is told Open States may not list the new legislators yet.
func TestStateLinesAfterSwearingIn(t *testing.T) {
	s, calls := fakeServices(t, fake{termEnd: "2029-01-03", mapsHave2024: true, today: day(2027, time.January, 12)})
	r := lookupCapitol(t, s)
	if got := officials(r, "lower"); got != "Rep For 49 (District 49)" {
		t.Errorf("state representative = %q, want Rep For 49", got)
	}
	if r.Districts.LowerLines != 2026 || calls.state.Load() != 0 {
		t.Errorf("lines %d, map queries %d", r.Districts.LowerLines, calls.state.Load())
	}
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "New state legislators in Texas took office on January 12, 2027") {
		t.Errorf("notes = %q", r.Notes)
	}

	s, _ = fakeServices(t, fake{termEnd: "2029-01-03", today: day(2027, time.April, 12)})
	if r := lookupCapitol(t, s); len(r.Notes) != 0 {
		t.Errorf("three months on, notes = %q", r.Notes)
	}
}

// When the 2024 lines cannot be found, the geocoder's are kept and the user
// is told when the legislators elected on them take office.
func TestStateLinesWarnWhenOldLinesMissing(t *testing.T) {
	s, _ := fakeServices(t, fake{termEnd: "2027-01-03", mapsHave119: true, today: day(2026, time.December, 4)})
	r := lookupCapitol(t, s)
	if got := officials(r, "lower"); got != "Rep For 49 (District 49)" {
		t.Errorf("state representative = %q", got)
	}
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "take office January 12, 2027") {
		t.Errorf("notes = %q", r.Notes)
	}
}
