package reps

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDistrictKeyAgreesAcrossSpellings(t *testing.T) {
	same := [][2]string{
		{"Berkshire-Hampden-Franklin-Hampshire District", "Berkshire, Hampden, Franklin and Hampshire"}, // MA Senate
		{"Chittenden South East", "Chittenden Southeast"},                                               // VT Senate
		{"037", "37"},                 // NM House
		{"Cheshire 01", "Cheshire 1"}, // NH House
		{"First Bristol and Plymouth", "1st Bristol & Plymouth"},
		{"Chittenden South East Senatorial District", "Chittenden Southeast"},
	}
	for _, p := range same {
		if a, b := districtKey(p[0]), districtKey(p[1]); a != b {
			t.Errorf("districtKey(%q) = %q, districtKey(%q) = %q; want equal", p[0], a, p[1], b)
		}
	}
	differ := [][2]string{{"1", "11"}, {"21A", "21B"}, {"Ward 1", "1"}, {"Sandwich", "Swich"}}
	for _, p := range differ {
		if districtKey(p[0]) == districtKey(p[1]) {
			t.Errorf("districtKey(%q) and districtKey(%q) should differ", p[0], p[1])
		}
	}
}

// One state's file per case, as in the app.
var (
	ma = []statePerson{{Name: "Paul Mark", District: "Berkshire, Hampden, Franklin and Hampshire", Chamber: "upper"}}
	id = []statePerson{
		{Name: "Seat A", District: "1A", Chamber: "lower"},
		{Name: "Seat B", District: "1B", Chamber: "lower"},
		{Name: "Senator One", District: "1", Chamber: "upper"},
	}
	dc = []statePerson{
		{Name: "Ward Member", District: "Ward 1", Chamber: "legislature"},
		{Name: "Zed At Large", District: "At-Large", Chamber: "legislature"},
		{Name: "Amy At Large", District: "At-Large", Chamber: "legislature"},
		{Name: "Council Chair", District: "Chairman", Chamber: "legislature"},
	}
	mn = []statePerson{{Name: "Minnesota A", District: "21A", Chamber: "lower"}, {Name: "Senator 21", District: "21", Chamber: "upper"}}
)

func names(ps []statePerson) string {
	var n []string
	for _, p := range ps {
		n = append(n, p.Name)
	}
	return strings.Join(n, ", ")
}

func TestSeatsFor(t *testing.T) {
	cases := []struct {
		people        []statePerson
		upper         bool
		census        []string
		want, atLarge string
	}{
		{ma, true, []string{"Berkshire-Hampden-Franklin-Hampshire", "Berkshire-Hampden-Franklin-Hampshire District"}, "Paul Mark", ""},
		{id, false, []string{"1", "State House District 1"}, "Seat A, Seat B", ""}, // Idaho's lettered seats
		{id, true, []string{"1", "State Senate District 1"}, "Senator One", ""},
		{id, false, []string{"2", "State House District 2"}, "", ""}, // no 2A or 2B: vacant
		{dc, true, []string{"1", "Ward 1"}, "Ward Member", "Zed At Large, Amy At Large, Council Chair"},
		{mn, false, []string{"21A", "State House District 21A"}, "Minnesota A", ""},
		{mn, false, []string{"21B", "State House District 21B"}, "", ""}, // vacant; not filled from 21A or 21
	}
	for _, c := range cases {
		got, at := seatsFor(c.people, c.upper, c.census...)
		if names(got) != c.want || names(at) != c.atLarge {
			t.Errorf("seatsFor(upper=%v, %q) = [%s] + at large [%s]; want [%s] + [%s]", c.upper, c.census, names(got), names(at), c.want, c.atLarge)
		}
	}
}

const sampleCSV = "id,name,current_party,current_district,current_chamber,email,image,links,capitol_address,capitol_voice,district_address,district_voice\n" +
	`ocd-person/1,Ana Ruiz,Democratic,39,upper,ana@senate.example.gov,https://img.example/1.jpg,https://sd39.example.gov/;https://en.wikipedia.org/wiki/Ana,,,"7575 Metropolitan Dr, Suite 100, San Diego, CA",619-555-0100` + "\n" +
	`ocd-person/2,Bo Lee,Republican,3,lower,,,,"1021 O St, Sacramento, CA",916-555-0103,,` + "\n" +
	`ocd-person/3,,Republican,4,lower,,,,,,,` + "\n"

func TestParseStatePeople(t *testing.T) {
	ps, err := parseStatePeople([]byte(bom + sampleCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("got %d people, want 2 (the nameless row is skipped)", len(ps))
	}
	a := ps[0]
	if a.ID != "ocd-person/1" || a.District != "39" || a.Chamber != "upper" {
		t.Errorf("first row = %+v", a)
	}
	if a.Address != "7575 Metropolitan Dr, Suite 100, San Diego, CA" || a.Phone != "619-555-0100" {
		t.Errorf("district office not used when there is no capitol office: %q %q", a.Address, a.Phone)
	}
	if len(a.Links) != 2 || a.Links[0] != "https://sd39.example.gov/" {
		t.Errorf("links = %q", a.Links)
	}
	if b := ps[1]; b.Phone != "916-555-0103" || b.Address != "1021 O St, Sacramento, CA" {
		t.Errorf("capitol office not used: %+v", b)
	}
	if _, err := parseStatePeople([]byte("<html>Access Denied</html>")); err == nil {
		t.Error("an HTML error page parsed as a legislator file")
	}
}

func TestOfficesAndLabels(t *testing.T) {
	offices := map[[2]string]string{
		{"CA", "lower"}: "Assemblymember", {"MD", "lower"}: "Delegate", {"TX", "lower"}: "State Representative",
		{"TX", "upper"}: "State Senator", {"NE", "legislature"}: "State Senator", {"DC", "legislature"}: "Councilmember",
		{"PR", "upper"}: "Senator", {"PR", "lower"}: "Representative",
	}
	for in, want := range offices {
		if got := stateOffice(in[0], in[1]); got != want {
			t.Errorf("stateOffice(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
	labels := map[string]string{"12": "District 12", "21A": "District 21A", "A": "District A",
		"7th Hampden": "7th Hampden", "Ward 1": "Ward 1", "Chittenden Southeast": "Chittenden Southeast"}
	for in, want := range labels {
		if got := districtLabel(in); got != want {
			t.Errorf("districtLabel(%q) = %q, want %q", in, got, want)
		}
	}
	chair := statePerson{Name: "C", District: "Chairman", Chamber: "legislature"}.official("DC")
	if chair.Office != "Council Chair" || chair.District != "Citywide" {
		t.Errorf("chair = %q, %q", chair.Office, chair.District)
	}
	at := statePerson{Name: "A", District: "At-Large", Chamber: "legislature"}.official("DC")
	if at.Office != "Councilmember" || at.District != "At large" {
		t.Errorf("at large = %q, %q", at.Office, at.District)
	}
}

// stateLegislators reads a fresh cached file, so this runs offline.
func TestStateLegislatorsFromCache(t *testing.T) {
	dir := t.TempDir()
	dc := "id,name,current_party,current_district,current_chamber\n" +
		"p1,Ward Member,Democratic,Ward 1,legislature\n" +
		"p2,Zed At Large,Independent,At-Large,legislature\n" +
		"p3,Amy At Large,Democratic,At-Large,legislature\n" +
		"p4,The Chair,Democratic,Chairman,legislature\n" +
		"p5,Ward Two,Democratic,Ward 2,legislature\n"
	if err := os.WriteFile(filepath.Join(dir, "openstates-people-dc.csv"), []byte(dc), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Service{dir: dir}
	out, missing, err := s.stateLegislators(context.Background(), "DC", &Districts{Upper: "1", UpperName: "Ward 1"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range out {
		got = append(got, o.Name+" ("+o.Office+", "+o.District+")")
	}
	want := "Ward Member (Councilmember, Ward 1); The Chair (Council Chair, Citywide); Amy At Large (Councilmember, At large); Zed At Large (Councilmember, At large)"
	if strings.Join(got, "; ") != want || len(missing) != 0 {
		t.Errorf("got %s, missing %q\nwant %s", strings.Join(got, "; "), missing, want)
	}

	ca := "id,name,current_party,current_district,current_chamber\np1,Someone,Democratic,39,upper\n"
	if err := os.WriteFile(filepath.Join(dir, "openstates-people-ca.csv"), []byte(ca), 0o644); err != nil {
		t.Fatal(err)
	}
	_, missing, err = s.stateLegislators(context.Background(), "CA", &Districts{
		Upper: "10", UpperName: "State Senate District 10", Lower: "3", LowerName: "Assembly District 3"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(missing, "; ") != "State Senate District 10; Assembly District 3" {
		t.Errorf("missing = %q", missing)
	}
	if _, err := s.statePeople(context.Background(), "../x"); err == nil {
		t.Error("a path-like state code was accepted")
	}
}
