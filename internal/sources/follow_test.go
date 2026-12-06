package sources

import (
	"reflect"
	"testing"
	"time"

	"policywatchai/internal/policy"
)

func TestMACourt(t *testing.T) {
	for d, want := range map[string]int{"2025-06-01": 194, "2026-12-05": 194, "2027-01-05": 194, "2027-01-06": 195, "2028-03-01": 195} {
		tm, _ := time.Parse("2006-01-02", d)
		if got := MACourt(tm); got != want {
			t.Errorf("MACourt(%s) = %d, want %d", d, got, want)
		}
	}
}

func TestMAHelpers(t *testing.T) {
	if c := MACodeFromLinks([]string{"https://example.org", "https://malegislature.gov/Legislators/Profile/CSC0"}); c != "CSC0" {
		t.Errorf("MACodeFromLinks = %q", c)
	}
	for _, l := range []string{"https://malegislature.gov/Legislators/Profile/L M0", "https://malegislature.gov/Legislators/Profile/L%20M0"} {
		if c := MACodeFromLinks([]string{l}); c != "L M0" {
			t.Errorf("MACodeFromLinks(%q) = %q, want the code with its space", l, c)
		}
	}
	if maPretty("S4") != "S.4" || maPretty("HD4569") != "HD.4569" {
		t.Errorf("maPretty: %q %q", maPretty("S4"), maPretty("HD4569"))
	}
	if c, n, ok := splitMAID("ma:194:S4"); !ok || c != 194 || n != "S4" {
		t.Errorf("splitMAID = %d %q %v", c, n, ok)
	}
	as := []policy.Action{{Date: "2026-05-20", Org: "Senate", Text: "Amendment 422 rejected (See Senate Roll Call #158)"},
		{Date: "2026-05-21", Org: "Senate", Text: "Amendment #423 adopted - yeas 39 to nays 0 [Roll Call 159]"}}
	if d := rollCallDate(as, "Senate", 159); d != "2026-05-21" {
		t.Errorf("rollCallDate = %q", d)
	}
	if d := rollCallDate(as, "Senate", 15); d != "" {
		t.Errorf("roll call 15 matched %q", d)
	}
}

func TestLegistarCandidates(t *testing.T) {
	if got := LegistarCandidates("Boston city", "MA"); !reflect.DeepEqual(got, []string{"boston", "bostonma"}) {
		t.Errorf("got %v", got)
	}
	if got := LegistarCandidates("St. Paul city", "MN"); got[0] != "stpaul" {
		t.Errorf("got %v", got)
	}
}
