package policy

import (
	"strings"
	"testing"
	"time"
)

func searchStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.Upsert([]*Policy{
		{ID: "a", Level: "federal", Title: "Youth AI Privacy Act", Published: now},
		{ID: "b", Level: "state", State: "MA", Kind: KindBill, Number: "H.4267", Title: "An Act relative to the city of Boston police", Published: now,
			Sponsors: []Sponsor{{Name: "William F. MacGregor", Primary: true}}},
		{ID: "c", Level: "state", State: "MA", Title: "An Act relative to consumer protection", Published: now},
		{ID: "d", Level: "state", State: "MA", Title: "An Act relative to municipal finance", Published: now},
		{ID: "e", Level: "federal", Title: "Housing Supply Act", Published: now},
		{ID: "f", Level: "state", State: "MA", Title: "An Act relative to the House of Representatives", Published: now},
	})
	// the privacy words of c are only in its text
	if err := s.SetText("c", "SECTION 1. A business that sells the personal data of residents shall first obtain consent."); err != nil {
		t.Fatal(err)
	}
	if err := s.SetText("d", "The town may borrow for its water system. Nothing here concerns privacy of records beyond chapter 66."); err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(ps []*Policy) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return strings.Join(out, ",")
}

func TestSearchIsForgiving(t *testing.T) {
	s := searchStore(t)
	cases := []struct{ q, want string }{
		{"privacy", "a,d,c"}, // title, then the word in a text, then a related phrase in a text
		{"Privacy", "a,d,c"}, // any case
		{"privcy", "a,d"},    // a typo
		{"priv", "a,d"},      // the start of a word
		{"h4267", "b"},       // a bill number written together
		{"H 4267", "b"},      // or apart
		{"macgregor", "b"},   // a sponsor
		{"housing", "e"},     // not "House"
	}
	for _, c := range cases {
		if got := ids(s.List(Filter{State: "MA", Query: c.q})); got != c.want {
			t.Errorf("%q: got %s, want %s", c.q, got, c.want)
		}
	}
}

func TestSearchShowsWhereItMatched(t *testing.T) {
	s := searchStore(t)
	r := s.List(Filter{State: "MA", Query: "privacy"})
	for _, p := range r {
		switch p.ID {
		case "a":
			if p.Match != "" {
				t.Errorf("a title match needs no passage: %q", p.Match)
			}
		case "c":
			if !strings.Contains(p.Match, MatchStart+"personal data"+MatchEnd) && !strings.Contains(p.Match, MatchStart+"personal"+MatchEnd) {
				t.Errorf("c passage = %q", p.Match)
			}
		case "d":
			if !strings.Contains(p.Match, MatchStart+"privacy"+MatchEnd+" of records") {
				t.Errorf("d passage = %q", p.Match)
			}
		}
	}
	// the passage is for the result only, never kept
	if p, _ := s.Get("d"); p.Match != "" {
		t.Error("a passage was stored")
	}
}

func TestSearchSeesNewText(t *testing.T) {
	s := searchStore(t)
	if got := ids(s.List(Filter{State: "MA", Query: "aquaculture"})); got != "" {
		t.Fatalf("before: %s", got)
	}
	_ = s.SetText("b", "Officers in aquaculture districts.")
	if got := ids(s.List(Filter{State: "MA", Query: "aquaculture"})); got != "b" {
		t.Errorf("after the text changed: %q", got)
	}
}
