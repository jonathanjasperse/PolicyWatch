package policy

import (
	"reflect"
	"testing"
)

func TestMatchTopics(t *testing.T) {
	p := &Policy{Title: "An Act protecting tenants from no-fault evictions", Abstract: "Relative to parents and schools"}
	got := p.MatchTopics([]string{"Housing", "Health care", "Schools and education", "parking"})
	if want := []string{"Housing", "Schools and education"}; !reflect.DeepEqual(got, want) {
		t.Errorf("MatchTopics = %v, want %v", got, want)
	}
	// "rent" must not match "parents"
	if got := (&Policy{Title: "Support for parents"}).MatchTopics([]string{"Housing"}); len(got) != 0 {
		t.Errorf("matched %v", got)
	}
	// a topic of the user's own matches its own word
	if got := (&Policy{Title: "Parking meters downtown"}).MatchTopics([]string{"parking"}); len(got) != 1 {
		t.Errorf("own topic: %v", got)
	}
}
