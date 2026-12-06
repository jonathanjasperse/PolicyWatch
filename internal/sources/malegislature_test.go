package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The Legislature lists a bill's history in order, but some actions have no
// date; the bill must keep that order and take its dates from dated actions.
func TestMABillUndatedAction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/GeneralCourts/194/Documents/H1984":
			w.Write([]byte(`{"Title":"An Act protecting youth during custodial interrogations","BillNumber":"H1984",
				"PrimarySponsor":{"Id":"AMS3","Name":"Amy Mah Sangiolo"},"Cosponsors":[],"RollCalls":[]}`))
		case "/api/GeneralCourts/194/Documents/H1984/DocumentHistoryActions":
			w.Write([]byte(`[
				{"Date":"2025-02-27T10:38:52.3833333","Branch":"House","Action":"Referred to the committee on The Judiciary"},
				{"Date":"2025-02-27T10:38:52.3833333","Branch":"Senate","Action":"Senate concurred"},
				{"Date":"2025-06-05T10:25:09.78","Branch":"Joint","Action":"Hearing scheduled for 06/10/2025 from 01:00 PM-05:00 PM in A-2     "},
				{"Date":null,"Branch":"House","Action":"Reported by committee to Clerk's Office for processing, will accompany a study order"},
				{"Date":"2026-03-26T15:35:40.3933333","Branch":"House","Action":"Accompanied a study order, see  H5281 (under House Rule 27)"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := maAPI
	maAPI = srv.URL + "/api"
	defer func() { maAPI = old }()
	f := NewFetcher()
	f.SetMinGap(0)

	p, err := f.MABill(context.Background(), 194, "H1984", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Published.Format("2006-01-02"); got != "2025-02-27" {
		t.Errorf("Published = %s, want the first dated action, 2025-02-27", got)
	}
	if got := p.Updated.Format("2006-01-02"); got != "2026-03-26" {
		t.Errorf("Updated = %s, want the last dated action, 2026-03-26", got)
	}
	if len(p.Actions) != 5 || p.Actions[3].Date != "" || p.Actions[4].Date != "2026-03-26" {
		t.Fatalf("actions out of the Legislature's order: %+v", p.Actions)
	}
	if time.Since(p.Published) < 24*time.Hour {
		t.Error("Published fell back to now")
	}
}
