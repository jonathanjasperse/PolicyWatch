package assistant

import "testing"

func TestTrimSummary(t *testing.T) {
	in := "In short: x.\n\nWhat happens next: y.\n\nRules:\n\nIn short: again"
	if got := trimSummary(in); got != "In short: x.\n\nWhat happens next: y." {
		t.Errorf("trimSummary = %q", got)
	}
}
