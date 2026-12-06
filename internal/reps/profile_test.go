package reps

import "testing"

func TestParseCommittee(t *testing.T) {
	c, ok := parseCommittee(`id: ocd-organization/1
name: Agriculture and Fisheries
chamber: legislature
links:
- url: https://malegislature.gov/Committees/Detail/J38
  note: homepage
members:
- name: Dylan Fernandes
  role: chair
  person_id: ocd-person/a
- name: 'Paul O''Brien'
  person_id: ocd-person/b
`)
	if !ok || c.Name != "Agriculture and Fisheries" || c.Chamber != "legislature" || c.URL != "https://malegislature.gov/Committees/Detail/J38" || len(c.Members) != 2 {
		t.Fatalf("parsed %+v", c)
	}
	if m := c.Members[1]; m.Name != "Paul O'Brien" || m.PersonID != "ocd-person/b" || m.Role != "" {
		t.Errorf("member %+v", m)
	}
}

func TestPlaces(t *testing.T) {
	if n, k := splitPlace("Newton city"); n != "Newton" || k != "city" {
		t.Errorf("splitPlace = %q %q", n, k)
	}
	if !isMunicipal("Brookline town") || isMunicipal("Placer CCD") {
		t.Error("isMunicipal")
	}
}
