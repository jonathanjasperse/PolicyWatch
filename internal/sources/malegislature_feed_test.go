package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
)

// maServer serves a small copy of the Legislature's API.
func maServer(t *testing.T, hits map[string]int) *Fetcher {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		hits[r.URL.Path]++
		switch r.URL.Path {
		case "/api/SessionLaws/2026":
			w.Write([]byte(`[
				{"Year":2026,"ChapterNumber":"1","Type":"Acts","ApprovalType":"Executive approval (signed)",
				 "Title":"AN ACT AMENDING THE CHARTER OF THE CITY OF MALDEN","Status":"Approved by the Governor, January 15, 2026",
				 "ApprovedDate":"Jan 15 2026","ChapterText":"<p>Be it enacted by the Senate and House of Representatives</p><p>SECTION 1. Sections 16 and 20 of chapter 169 of the acts of 1881 are hereby repealed.</p>"},
				{"Year":2026,"ChapterNumber":"279","Type":"Acts","ApprovalType":"Executive approval (signed)",
				 "Title":"AN ACT DIRECTING THE CITY OF BOSTON POLICE DEPARTMENT TO WAIVE THE MAXIMUM AGE REQUIREMENT",
				 "Status":"Approved by the Governor, December 1, 2026","ApprovedDate":"Dec 01 2026",
				 "ChapterText":"<p><em>Whereas,</em> The deferred operation of this act would tend to defeat its purpose,</p><p><em>Be it enacted by the Senate and House of Representatives in General Court assembled,</em></p><p>&nbsp;SECTION&nbsp;1. Notwithstanding any general or special law to the contrary, the city of Boston police department shall waive the maximum age requirement.</p><p align=\"center\">Approved, December 1, 2026.</p>",
				 "OriginBill":{"BillNumber":"H4267","DocketNumber":"HD4899","Title":"An Act directing the city of Boston Police Department to waive the maximum age requirement",
				   "PrimarySponsor":{"Id":"WFM1","Name":"William F. MacGregor"},"Cosponsors":[{"Id":"WFM1","Name":"William F. MacGregor"},{"Id":"ABC1","Name":"Ann B. Cee"}],"GeneralCourtNumber":194}}]`))
		case "/api/SessionLaws/2025":
			w.Write([]byte(`[{"Year":2025,"ChapterNumber":"400","Type":"Acts","Title":"AN ACT OF LAST YEAR","Status":"Approved","ApprovedDate":"Dec 30 2025"}]`))
		case "/api/Hearings":
			w.Write([]byte(`[{"EventId":30},{"EventId":31},{"EventId":20},{"EventId":10},{"EventId":9},{"EventId":8},{"EventId":7},{"EventId":6}]`))
		case "/api/Hearings/30":
			w.Write([]byte(`{"EventId":30,"Name":"Joint Committee on Housing","Status":"Confirmed","EventDate":"2026-12-10T09:00:00",
				"Description":"Late File Legislation","HearingHost":{"CommitteeCode":"J28"},
				"Location":{"LocationName":"A-2","AddressLine1":"24 Beacon Street","City":"Boston"},
				"HearingAgendas":[{"Topic":"Late files","StartTime":"2026-12-10T09:00:00","EndTime":"2026-12-10T13:00:00","DocumentsInAgenda":[
					{"BillNumber":"H5700","Title":"An Act relative to rent stabilization","PrimarySponsor":{"Id":"AMS3","Name":"Amy Mah Sangiolo"}},
					{"BillNumber":"S3300","Title":"An Act relative to accessory dwelling units","PrimarySponsor":{"Id":"CSC0","Name":"Cynthia Stone Creem"}}]}]}`))
		case "/api/Hearings/31":
			// a commission meeting, not a committee hearing
			w.Write([]byte(`{"EventId":31,"Name":null,"Status":"Confirmed","EventDate":"2026-12-09T11:00:00","Description":"Commission on LGBTQ Aging","HearingHost":null}`))
		case "/api/Hearings/20":
			w.Write([]byte(`{"EventId":20,"Name":"Joint Committee on Public Health","Status":"Completed","EventDate":"2026-12-02T10:00:00","Description":"Public Health Late Files II","HearingHost":{"CommitteeCode":"J16"},"HearingAgendas":[]}`))
		case "/api/Hearings/10", "/api/Hearings/9", "/api/Hearings/8", "/api/Hearings/7", "/api/Hearings/6":
			id := strings.TrimPrefix(r.URL.Path, "/api/Hearings/")
			day := ("0" + id)[len(id)-1:]
			w.Write([]byte(`{"EventId":` + id + `,"Name":"Joint Committee on Ways and Means","Status":"Completed","EventDate":"2026-10-` + day + `T10:00:00","HearingHost":{"CommitteeCode":"J39"}}`))
		case "/api/GeneralCourts/194/Documents":
			w.Write([]byte(`[
				{"BillNumber":"S118","DocketNumber":"SD1818","Title":"An Act lifting kids out of deep poverty","PrimarySponsor":{"Id":"SND0","Name":"Sal N. DiDomenico","ResponseDate":"2025-01-08T10:00:00"},"Cosponsors":[{"Id":"SND0","Name":"Sal N. DiDomenico","ResponseDate":"2025-01-08T10:00:00"}],"GeneralCourtNumber":194},
				{"BillNumber":"H214","DocketNumber":"HD1353","Title":"An Act to lift kids out of deep poverty","PrimarySponsor":{"Id":"MCD1","Name":"Marjorie C. Decker","ResponseDate":"2025-01-14T10:00:00"},"GeneralCourtNumber":194},
				{"BillNumber":"S2619","DocketNumber":null,"Title":"An Act establishing the Massachusetts data privacy act","PrimarySponsor":null,"GeneralCourtNumber":194},
				{"BillNumber":"S3313","DocketNumber":"SD4100","Title":"An Act relative to snow removal","PrimarySponsor":{"Id":"CSC0","Name":"Cynthia Stone Creem","ResponseDate":"2026-12-03T11:04:33.787"},"GeneralCourtNumber":194},
				{"BillNumber":null,"DocketNumber":"","Title":"","GeneralCourtNumber":194}]`))
		case "/api/Documents/SupportedCities":
			w.Write([]byte(`["Acton","Newton","Yarmouth"]`))
		case "/api/Cities/Newton/Documents":
			w.Write([]byte(`[
				{"BillNumber":"S1806","Title":"An Act relative to the appointment of special police officers in the city of Newton","PrimarySponsor":{"Id":"CSC0","Name":"Cynthia Stone Creem","ResponseDate":"2025-01-08T16:26:46"},"GeneralCourtNumber":194},
				{"BillNumber":"S552","Title":"An Act authorizing the city of Newton to prohibit rodenticides","PrimarySponsor":{"Id":"CSC0","Name":"Cynthia Stone Creem","ResponseDate":"2025-01-08T16:26:59"},"GeneralCourtNumber":194}]`))
		case "/api/GeneralCourts/194/Documents/S552", "/api/GeneralCourts/194/Documents/S1806":
			n := strings.TrimPrefix(r.URL.Path, "/api/GeneralCourts/194/Documents/")
			w.Write([]byte(`{"Title":"An Act about Newton ` + n + `","BillNumber":"` + n + `","PrimarySponsor":{"Id":"CSC0","Name":"Cynthia Stone Creem"},"Cosponsors":[],"RollCalls":[]}`))
		case "/api/GeneralCourts/194/Documents/S552/DocumentHistoryActions", "/api/GeneralCourts/194/Documents/S1806/DocumentHistoryActions":
			w.Write([]byte(`[{"Date":"2025-02-27T10:38:52","Branch":"Senate","Action":"Referred to the committee on Municipalities and Regional Government"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := maAPI
	maAPI = srv.URL + "/api"
	t.Cleanup(func() { maAPI = old })
	f := NewFetcher()
	f.SetMinGap(0)
	return f
}

func TestMALaws(t *testing.T) {
	f := maServer(t, map[string]int{})
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	laws, texts, err := f.MALaws(context.Background(), now, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(laws) != 3 {
		t.Fatalf("got %d laws, want 3 (2026 and, as there are few, 2025)", len(laws))
	}
	p := laws[0]
	if p.ID != "ma:acts:2026:279" || p.Kind != policy.KindLaw || p.Source != "malegislature" {
		t.Fatalf("newest law = %s %s %s", p.ID, p.Kind, p.Source)
	}
	if p.Number != "Chapter 279 of the Acts of 2026 (H.4267)" {
		t.Errorf("Number = %q", p.Number)
	}
	if !strings.HasPrefix(p.Title, "An Act directing the city of Boston") {
		t.Errorf("Title = %q, want the bill's title", p.Title)
	}
	if got := p.Published.Format("2006-01-02"); got != "2026-12-01" {
		t.Errorf("Published = %s", got)
	}
	if p.URL != "https://malegislature.gov/Laws/SessionLaws/Acts/2026/Chapter279" {
		t.Errorf("URL = %s", p.URL)
	}
	if len(p.Sponsors) != 2 || !p.Sponsors[0].Primary || p.Sponsors[1].PersonID != "ma:ABC1" {
		t.Errorf("sponsors = %+v", p.Sponsors)
	}
	if !strings.HasPrefix(p.Abstract, "SECTION 1. Notwithstanding") || strings.Contains(p.Abstract, "Whereas") {
		t.Errorf("Abstract = %q, want the law's first section", p.Abstract)
	}
	if !strings.Contains(texts[p.ID], "shall waive the maximum age requirement") {
		t.Errorf("text = %q", texts[p.ID])
	}
	if laws[1].Title != "An Act Amending The Charter Of The City Of Malden" {
		t.Errorf("a title in capitals = %q", laws[1].Title)
	}
	if splitOK := func() bool { _, _, ok := splitMAID(p.ID); return ok }(); splitOK {
		t.Error("a law's id must not read as a bill's")
	}
}

func TestMAHearings(t *testing.T) {
	hits := map[string]int{}
	f := maServer(t, hits)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	skip := map[int]time.Time{}
	hs, texts, err := f.MAHearings(context.Background(), now, 40, nil, skip)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) != 2 {
		t.Fatalf("got %d hearings, want the coming one and the one held this week: %+v", len(hs), hs)
	}
	h := hs[0]
	if h.ID != "ma:hearing:30" || h.Kind != policy.KindHearing || h.HearingAt != "2026-12-10T09:00:00" {
		t.Fatalf("hearing = %s %s %s", h.ID, h.Kind, h.HearingAt)
	}
	if h.Title != "Joint Committee on Housing: Late File Legislation" {
		t.Errorf("Title = %q", h.Title)
	}
	if !h.Published.Equal(now) {
		t.Errorf("a coming hearing is new when first seen; Published = %v", h.Published)
	}
	for _, want := range []string{"Thursday, December 10 at 9:00 AM", "A-2, 24 Beacon Street, Boston", "2 bills on the agenda", "H.5700, An Act relative to rent stabilization"} {
		if !strings.Contains(h.Abstract, want) {
			t.Errorf("Abstract lacks %q: %q", want, h.Abstract)
		}
	}
	if !strings.Contains(texts[h.ID], "S.3300: An Act relative to accessory dwelling units (filed by Cynthia Stone Creem)") {
		t.Errorf("text = %q", texts[h.ID])
	}
	if got := hs[1].Published.Format("2006-01-02"); got != "2026-12-02" {
		t.Errorf("a held hearing is dated when it was held; got %s", got)
	}
	if _, ok := skip[31]; !ok {
		t.Error("the commission meeting should be remembered as not a hearing")
	}
	// reading stops after three older hearings
	if hits["/api/Hearings/7"] != 0 || hits["/api/Hearings/6"] != 0 {
		t.Errorf("read past the last week: %v", hits)
	}

	// next time the commission meeting is not read again
	if _, _, err := f.MAHearings(context.Background(), now, 40, nil, skip); err != nil {
		t.Fatal(err)
	}
	if hits["/api/Hearings/31"] != 1 {
		t.Errorf("commission meeting read %d times", hits["/api/Hearings/31"])
	}
}

func TestMATownBills(t *testing.T) {
	hits := map[string]int{}
	f := maServer(t, hits)
	cached := func(id string) *policy.Policy {
		if id == "ma:194:S1806" {
			return &policy.Policy{ID: id, Title: "Stored", Source: "malegislature", Level: "state", State: "MA"}
		}
		return nil
	}
	bills, err := f.MATownBills(context.Background(), "Newton city", 25, cached, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(bills) != 2 {
		t.Fatalf("got %d bills", len(bills))
	}
	for _, b := range bills {
		if b.Locality != "Newton" || b.Level != "state" {
			t.Errorf("%s: locality %q level %q", b.ID, b.Locality, b.Level)
		}
	}
	if bills[0].ID != "ma:194:S552" || len(bills[0].Actions) != 1 {
		t.Errorf("newest bill = %s with %d actions", bills[0].ID, len(bills[0].Actions))
	}
	if hits["/api/GeneralCourts/194/Documents/S1806"] != 0 {
		t.Error("a bill read recently was read again")
	}

	none, err := f.MATownBills(context.Background(), "Springfield", 25, nil, nil)
	if err != nil || len(none) != 0 {
		t.Errorf("a place without local bills: %d bills, err %v", len(none), err)
	}
}

func TestMASourceOnlyInMassachusetts(t *testing.T) {
	has := func(state string) bool {
		for _, s := range BuiltIn(state) {
			if s.ID == "malegislature" {
				return true
			}
		}
		return false
	}
	if !has("MA") || has("CA") {
		t.Error("the Massachusetts Legislature source belongs to Massachusetts only")
	}

	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	s := config.Defaults()
	s.State, s.Place = "MA", "Newton"
	ids := map[string]bool{}
	for _, j := range a.jobs(s) {
		ids[j.id] = true
	}
	if !ids["malegislature"] || !ids["ma-town"] {
		t.Errorf("jobs = %v", ids)
	}
	s.Sources = map[string]bool{"malegislature": false}
	for _, j := range a.jobs(s) {
		if j.id == "malegislature" || j.id == "ma-town" {
			t.Errorf("%s runs while the source is off", j.id)
		}
	}
}

// Run with PW_LIVE=1 to read the real Legislature.
func TestLiveMALegislature(t *testing.T) {
	if os.Getenv("PW_LIVE") == "" {
		t.Skip("set PW_LIVE=1 to run against the network")
	}
	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	s := config.Defaults()
	s.State, s.Place = "MA", nonEmpty(os.Getenv("PW_PLACE"), "Newton")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	for _, r := range a.RefreshOnly(ctx, s, []string{"malegislature", "ma-town"}, nil) {
		t.Logf("%-14s %-6s count=%-3d new=%-3d %6dms %s", r.Source, r.Status, r.Count, r.New, r.TookMs, r.Error)
		if r.Status != "done" {
			t.Errorf("%s: %s %s", r.Source, r.Status, r.Error)
		}
	}
	for _, k := range []string{policy.KindLaw, policy.KindHearing, policy.KindBill} {
		for _, p := range store.List(policy.Filter{State: "MA", Kinds: []string{k}, Limit: 4}) {
			txt, _ := store.Text(p.ID)
			t.Logf("%-7s %s | %s | %.80s | %s | %s | %.160s | text %d", k, p.Published.Format("2006-01-02"), p.Number, p.Title, p.HearingAt, p.Locality, p.Abstract, len(txt))
		}
	}
	local := store.List(policy.Filter{State: "MA", Level: "local", Limit: 100})
	t.Logf("in the Local tab: %d", len(local))

	// every bill of the session can be found, by number or by words
	sets := store.CatalogSets()
	if n := sets[maCatalogSet(MACourt(time.Now()))]; n < 1000 {
		t.Errorf("catalog sets = %v", sets)
	}
	if r := store.List(policy.Filter{State: "MA", Query: "S.1", Limit: 5}); len(r) != 1 || !strings.HasSuffix(r[0].ID, ":S1") {
		t.Errorf("S.1 finds %d results", len(r))
	}
}
