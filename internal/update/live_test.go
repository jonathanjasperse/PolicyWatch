package update

import (
	"context"
	"os"
	"testing"
	"time"

	"policywatchai/internal/sources"
)

// TestLiveReleases reads the real list from GitHub with the app's fetcher.
// Run with PW_LIVE=1.
func TestLiveReleases(t *testing.T) {
	if os.Getenv("PW_LIVE") == "" {
		t.Skip("set PW_LIVE=1 to ask GitHub")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	old, _ := Parse("0.0.1")
	c := NewChecker(old, "windows", sources.NewFetcher().GetOnce)
	if err := c.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	r := c.Newest(true)
	if r == nil {
		t.Fatal("no Windows release found")
	}
	t.Logf("newest for an old build: %s (%s, %d bytes) %s", r.Label, r.File, r.Size, r.Download)
	cur, _ := Parse(r.Version)
	if same := NewChecker(cur, "windows", nil); same != nil {
		same.releases = c.releases
		if n := same.Newest(true); n != nil {
			t.Errorf("the newest release is offered to itself: %s", n.Version)
		}
	}
}
