package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"policywatchai/internal/policy"
)

// Every bill changed since the last read is listed, page after page, and a
// read cut short resumes where it stopped.
func TestOpenStatesReadsEveryBill(t *testing.T) {
	const total = 95 // five pages of 20
	var since []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bills" {
			http.NotFound(w, r) // robots.txt
			return
		}
		q := r.URL.Query()
		if q.Get("sort") != "updated_asc" {
			t.Errorf("sort = %q", q.Get("sort"))
		}
		since = append(since, q.Get("updated_since"))
		page, _ := strconv.Atoi(q.Get("page"))
		var res []string
		for i := (page-1)*20 + 1; i <= total && i <= page*20; i++ {
			res = append(res, fmt.Sprintf(`{"id":"ocd-bill/%d","identifier":"AB %d","title":"Bill %d","updated_at":"2026-12-%02dT10:00:00"}`, i, i, i, 1+i/20))
		}
		fmt.Fprintf(w, `{"results":[%s],"pagination":{"max_page":5}}`, strings.Join(res, ","))
	}))
	defer srv.Close()
	old := openStatesAPI
	openStatesAPI = srv.URL
	defer func() { openStatesAPI = old }()

	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	a.F.SetMinGap(0)
	st, _ := policy.StateByCode("CA")

	// a run that may read only three pages
	items, next, done, err := a.F.openStatesBills(context.Background(), "k", st, time.Now().Add(-osFirstLook), 3)
	if err != nil || done || len(items) != 60 {
		t.Fatalf("capped run: %d items, done %v, err %v", len(items), done, err)
	}
	if next.Format("2006-01-02") != "2026-12-04" {
		t.Errorf("resume from %v, want the last change read", next)
	}

	// the job reads all five pages and keeps where to start next time
	got, err := a.openStatesJob("k", st)(context.Background())
	if err != nil || len(got) != total {
		t.Fatalf("job: %d items, err %v; want all %d", len(got), err, total)
	}
	if store.Meta("openstates-since:CA") == "" {
		t.Error("the next start was not kept")
	}
}

func TestMAListedBill(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	ref := func(n, filed string) maBillRef {
		num := n
		return maBillRef{BillNumber: &num, Title: "An Act " + n, PrimarySponsor: &maPerson{ID: "CSC0", Name: "Cynthia Stone Creem", ResponseDate: filed}}
	}
	p := maListedBill(ref("S3313", "2026-12-03T11:04:33.787"), 194)
	if p == nil || p.ID != "ma:194:S3313" || p.Number != "S.3313" || p.Published.Format("2006-01-02") != "2026-12-03" || p.Status != "Filed December 3, 2026" || !maRecent(p, now) {
		t.Fatalf("new bill = %+v", p)
	}
	if old := maListedBill(ref("H1", "2025-01-10T10:00:00"), 194); old == nil || maRecent(old, now) {
		t.Error("a bill filed last year is listed but not recent")
	}
	// a bill with the docket it was filed under; one with no sponsor or date
	num := "S118"
	b := maListedBill(maBillRef{BillNumber: &num, DocketNumber: "SD1818", Title: " An Act lifting kids\n out of deep poverty "}, 194)
	if b == nil || b.Docket != "SD.1818" || b.Title != "An Act lifting kids out of deep poverty" || !b.Published.IsZero() || b.Status != "" {
		t.Errorf("S118 = %+v", b)
	}
	// a docket not yet given a bill number
	if d := maListedBill(maBillRef{DocketNumber: "HD4569", Title: "An Act"}, 194); d == nil || d.ID != "ma:194:HD4569" || d.Number != "HD.4569" || d.Docket != "" {
		t.Errorf("docket = %+v", d)
	}
	if maListedBill(maBillRef{Title: "An Act"}, 194) != nil {
		t.Error("an entry with no number")
	}
}

// Every bill of the session is searchable; only new ones are in the feed.
func TestMAEveryBillSearchable(t *testing.T) {
	hits := map[string]int{}
	f := maServer(t, hits)
	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	a.F = f
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	_ = store.SetCatalog("ma-193", []*policy.Policy{{ID: "ma:193:S1", Level: "state", State: "MA", Title: "An Act of the last court"}})

	feed := a.maNewBills(context.Background(), now)
	if ids := policyIDs(feed); ids != "ma:194:S3313" {
		t.Errorf("feed = %s", ids)
	}
	store.Upsert(feed)
	for q, want := range map[string]string{"S.118": "ma:194:S118", "HB 214": "ma:194:H214", "SD1818": "ma:194:S118", "S.3313": "ma:194:S3313", "S.1": ""} {
		if got := policyIDs(store.List(policy.Filter{State: "MA", Query: q})); got != want {
			t.Errorf("%q: %s, want %s", q, got, want)
		}
	}
	if _, ok := store.CatalogSets()["ma-193"]; ok {
		t.Error("the bills of an older court were kept")
	}
	// read again within hours: nothing is read
	if a.maNewBills(context.Background(), now.Add(time.Hour)) != nil || hits["/api/GeneralCourts/194/Documents"] != 1 {
		t.Errorf("the list was read %d times", hits["/api/GeneralCourts/194/Documents"])
	}
	if !maKeepPrevious(195, time.Date(2027, 3, 1, 0, 0, 0, 0, time.Local)) || maKeepPrevious(195, time.Date(2027, 8, 1, 0, 0, 0, 0, time.Local)) {
		t.Error("the last court's bills are kept through June of a new court")
	}
}

func policyIDs(ps []*policy.Policy) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return strings.Join(out, ",")
}
