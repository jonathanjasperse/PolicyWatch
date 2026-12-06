package policy

import "strings"

// State is a U.S. state or district.
type State struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Legislature string `json:"legislature"` // official legislature website
}

// States lists the 50 states plus the District of Columbia.
var States = []State{
	{"AL", "Alabama", "https://alison.legislature.state.al.us"},
	{"AK", "Alaska", "https://www.akleg.gov"},
	{"AZ", "Arizona", "https://www.azleg.gov"},
	{"AR", "Arkansas", "https://www.arkleg.state.ar.us"},
	{"CA", "California", "https://leginfo.legislature.ca.gov"},
	{"CO", "Colorado", "https://leg.colorado.gov"},
	{"CT", "Connecticut", "https://www.cga.ct.gov"},
	{"DE", "Delaware", "https://legis.delaware.gov"},
	{"DC", "District of Columbia", "https://dccouncil.gov"},
	{"FL", "Florida", "https://www.flsenate.gov"},
	{"GA", "Georgia", "https://www.legis.ga.gov"},
	{"HI", "Hawaii", "https://www.capitol.hawaii.gov"},
	{"ID", "Idaho", "https://legislature.idaho.gov"},
	{"IL", "Illinois", "https://www.ilga.gov"},
	{"IN", "Indiana", "https://iga.in.gov"},
	{"IA", "Iowa", "https://www.legis.iowa.gov"},
	{"KS", "Kansas", "https://www.kslegislature.gov"},
	{"KY", "Kentucky", "https://legislature.ky.gov"},
	{"LA", "Louisiana", "https://legis.la.gov"},
	{"ME", "Maine", "https://legislature.maine.gov"},
	{"MD", "Maryland", "https://mgaleg.maryland.gov"},
	{"MA", "Massachusetts", "https://malegislature.gov"},
	{"MI", "Michigan", "https://www.legislature.mi.gov"},
	{"MN", "Minnesota", "https://www.leg.mn.gov"},
	{"MS", "Mississippi", "https://www.legislature.ms.gov"},
	{"MO", "Missouri", "https://www.mo.gov/government/legislative-branch"},
	{"MT", "Montana", "https://leg.mt.gov"},
	{"NE", "Nebraska", "https://nebraskalegislature.gov"},
	{"NV", "Nevada", "https://www.leg.state.nv.us"},
	{"NH", "New Hampshire", "https://www.gencourt.state.nh.us"},
	{"NJ", "New Jersey", "https://www.njleg.state.nj.us"},
	{"NM", "New Mexico", "https://www.nmlegis.gov"},
	{"NY", "New York", "https://www.nysenate.gov"},
	{"NC", "North Carolina", "https://www.ncleg.gov"},
	{"ND", "North Dakota", "https://www.ndlegis.gov"},
	{"OH", "Ohio", "https://www.legislature.ohio.gov"},
	{"OK", "Oklahoma", "https://www.oklegislature.gov"},
	{"OR", "Oregon", "https://www.oregonlegislature.gov"},
	{"PA", "Pennsylvania", "https://www.palegis.us"},
	{"RI", "Rhode Island", "https://www.rilegislature.gov"},
	{"SC", "South Carolina", "https://www.scstatehouse.gov"},
	{"SD", "South Dakota", "https://sdlegislature.gov"},
	{"TN", "Tennessee", "https://www.capitol.tn.gov"},
	{"TX", "Texas", "https://capitol.texas.gov"},
	{"UT", "Utah", "https://le.utah.gov"},
	{"VT", "Vermont", "https://legislature.vermont.gov"},
	{"VA", "Virginia", "https://virginiageneralassembly.gov"},
	{"WA", "Washington", "https://leg.wa.gov"},
	{"WV", "West Virginia", "https://www.wvlegislature.gov"},
	{"WI", "Wisconsin", "https://legis.wisconsin.gov"},
	{"WY", "Wyoming", "https://wyoleg.gov"},
}

// StateByCode looks up a state by its two-letter code.
func StateByCode(code string) (State, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, s := range States {
		if s.Code == code {
			return s, true
		}
	}
	return State{}, false
}

// StateName returns the full name for a code, or the code itself.
func StateName(code string) string {
	if s, ok := StateByCode(code); ok {
		return s.Name
	}
	return code
}
