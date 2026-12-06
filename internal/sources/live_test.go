package sources

import (
	"context"
	"os"
	"testing"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
)

// Run with PW_LIVE=1 to hit the real sources.
func TestLiveRefresh(t *testing.T) {
	if os.Getenv("PW_LIVE") == "" {
		t.Skip("set PW_LIVE=1 to run against the network")
	}
	dir := t.TempDir()
	store, err := policy.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	s := config.Defaults()
	s.State = os.Getenv("PW_STATE")
	if s.State == "" {
		s.State = "CA"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res := a.Refresh(ctx, s, nil)
	for _, r := range res {
		t.Logf("%-16s %-8s count=%-4d new=%-4d %5dms %s", r.Source, r.Status, r.Count, r.New, r.TookMs, r.Error)
	}
	list := store.List(policy.Filter{State: s.State, Limit: 400})
	kinds := map[string]int{}
	for _, p := range list {
		kinds[p.Level+"/"+p.Kind]++
	}
	t.Logf("total %d: %v", len(list), kinds)
	for _, p := range store.List(policy.Filter{State: s.State, Level: "state", Limit: 8}) {
		t.Logf("STATE %s | %s | %s | %s | %s", p.Published.Format("2006-01-02"), p.Kind, p.Number, p.Title, p.Status)
	}
	for _, p := range store.List(policy.Filter{State: s.State, Level: "federal", Limit: 8}) {
		t.Logf("FED   %s | %s | %s | %.90s | %s | %s", p.Published.Format("2006-01-02"), p.Kind, p.Number, p.Title, p.Status, p.Agency)
	}
	for _, p := range store.List(policy.Filter{State: s.State, Kinds: []string{policy.KindBill}, Limit: 2}) {
		txt, err := a.FetchText(ctx, p)
		t.Logf("TEXT %s err=%v len=%d head=%.300q", p.ID, err, len(txt), txt)
	}
}
