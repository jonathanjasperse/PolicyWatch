package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"policywatchai/internal/policy"
)

// A site that turns the app away is not asked again at every refresh.
func TestRefusedSourceWaits(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		hits++
		http.Error(w, "Access Denied", http.StatusForbidden)
	}))
	defer srv.Close()
	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	a.F.SetMinGap(0)
	j := job{"local", "Boston council", func(ctx context.Context) ([]*policy.Policy, error) {
		_, err := a.F.Get(ctx, srv.URL+"/v1/boston/matters", nil)
		return nil, err
	}}
	first := a.run(context.Background(), []job{j}, nil)[0]
	if first.Status != "error" || !strings.Contains(first.Error, "refusing requests") || hits != 1 {
		t.Fatalf("first = %+v, hits %d", first, hits)
	}
	second := a.run(context.Background(), []job{j}, nil)[0]
	if second.Status != "skipped" || !strings.Contains(second.Error, "asks again after") || hits != 1 {
		t.Errorf("second = %+v, hits %d", second, hits)
	}
}
