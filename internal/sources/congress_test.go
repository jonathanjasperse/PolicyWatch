package sources

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"policywatchai/internal/policy"
)

// a shortened copy of GovInfo's status file for S. 118 of the 119th Congress
const s118Status = `<?xml version="1.0" encoding="utf-8" standalone="no"?>
<billStatus><version>3.0.0</version><bill>
<number>118</number><type>S</type><introducedDate>2025-01-16</introducedDate><congress>119</congress>
<actions>
 <item><actionDate>2025-03-02</actionDate><sourceSystem><name>Senate</name></sourceSystem><text>Committee on the Judiciary. Hearings held.</text></item>
 <item><actionDate>2025-01-16</actionDate><sourceSystem><name>Senate</name></sourceSystem><text>Read twice and referred to the Committee on the Judiciary.</text></item>
 <item><actionDate>2025-01-16</actionDate><text>Introduced in Senate</text><sourceSystem><code>9</code><name>Library of Congress</name></sourceSystem></item>
 <item><actionDate>2025-01-16</actionDate><text>Introduced in Senate</text><sourceSystem><code>9</code><name>Library of Congress</name></sourceSystem></item>
</actions>
<sponsors><item><bioguideId>C001113</bioguideId><fullName>Sen. Cortez Masto, Catherine [D-NV]</fullName></item></sponsors>
<cosponsors><item><bioguideId>M000133</bioguideId><fullName>Sen. Markey, Edward J. [D-MA]</fullName></item></cosponsors>
<summaries><summary><actionDate>2025-01-16</actionDate><text><![CDATA[<p><strong>Inaugural Committee Transparency Act of 2025</strong></p><p>This bill requires the presidential inaugural committee to disclose to the Federal Election Commission any disbursement of $200 or more.</p>]]></text></summary></summaries>
<title>Inaugural Committee Transparency Act of 2025</title>
<titles>
 <item><titleType>Display Title</titleType><title>Inaugural Committee Transparency Act of 2025</title></item>
 <item><titleType>Short Title(s) as Introduced</titleType><title>Inaugural Committee Transparency Act of 2025</title></item>
 <item><titleType>Popular Title</titleType><title>Inauguration Donor Disclosure Bill</title></item>
</titles>
<textVersions><item><type>Introduced in Senate</type><date>2025-01-16T05:00:00Z</date><formats><item><url>https://www.govinfo.gov/content/pkg/BILLS-119s118is/xml/BILLS-119s118is.xml</url></item></formats></item></textVersions>
<latestAction><actionDate>2025-03-02</actionDate><text>Committee on the Judiciary. Hearings held.</text></latestAction>
</bill></billStatus>`

func TestFederalBillStatus(t *testing.T) {
	var bs billStatus
	if err := xml.Unmarshal([]byte(s118Status), &bs); err != nil {
		t.Fatal(err)
	}
	p := bs.policy()
	if p == nil || p.ID != "us-bill:119-s-118" || p.Number != "S. 118" || p.Title != "Inaugural Committee Transparency Act of 2025" || p.Kind != policy.KindBill {
		t.Fatalf("bill = %+v", p)
	}
	if p.Published.Format("2006-01-02") != "2025-01-16" || p.Updated.Format("2006-01-02") != "2025-03-02" || p.Status != "Committee on the Judiciary. Hearings held." {
		t.Errorf("dates/status: %v %v %q", p.Published, p.Updated, p.Status)
	}
	if !strings.HasPrefix(p.Abstract, "Also known as: Inauguration Donor Disclosure Bill. This bill requires") {
		t.Errorf("abstract = %q", p.Abstract)
	}
	if p.TextURL != "https://www.govinfo.gov/content/pkg/BILLS-119s118is/html/BILLS-119s118is.htm" {
		t.Errorf("text = %s", p.TextURL)
	}
	if len(p.Sponsors) != 2 || !p.Sponsors[0].Primary || p.Sponsors[1].Name != "Sen. Markey, Edward J. [D-MA]" {
		t.Errorf("sponsors = %+v", p.Sponsors)
	}
	// oldest first, each step once
	if len(p.Actions) != 3 || p.Actions[0].Date != "2025-01-16" || p.Actions[2].Text != "Committee on the Judiciary. Hearings held." || p.Actions[2].Org != "Senate" {
		t.Errorf("actions = %+v", p.Actions)
	}
	if p.URL != "https://www.congress.gov/bill/119th-congress/senate-bill/118" {
		t.Errorf("url = %s", p.URL)
	}
}

func TestFederalRefs(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	cases := map[string]string{
		"H.R. 1234":                 "us-bill:119-hr-1234",
		"hr1234":                    "us-bill:119-hr-1234",
		"S. 118":                    "us-bill:119-s-118",
		"Senate Bill 118":           "us-bill:119-s-118",
		"H.J.Res. 12":               "us-bill:119-hjres-12",
		"S.Con.Res. 3":              "us-bill:119-sconres-3",
		"H.R. 1 118th Congress":     "us-bill:118-hr-1",
		"HB 1815":                   "", // a state bill
		"H.214":                     "", // Massachusetts
		"privacy":                   "",
		"H.R. 1234 and S. 5 please": "us-bill:119-hr-1234,us-bill:119-s-5",
	}
	for q, want := range cases {
		var got []string
		for _, r := range FederalRefs(q, now) {
			got = append(got, r.ID())
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q: %v, want %s", q, got, want)
		}
	}
	// early in a new Congress the last one is looked up too
	var got []string
	for _, r := range FederalRefs("H.R. 5", time.Date(2027, 2, 1, 0, 0, 0, 0, time.Local)) {
		got = append(got, r.ID())
	}
	if strings.Join(got, ",") != "us-bill:120-hr-5,us-bill:119-hr-5" {
		t.Errorf("new Congress: %v", got)
	}
	if r, ok := ParseFederalID("us-bill:119-hjres-12"); !ok || r.Label() != "H.J.Res. 12" {
		t.Errorf("parse = %+v %v", r, ok)
	}
}

// A search for a federal bill the app does not have finds it in Congress.
func TestLookUpFederal(t *testing.T) {
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits[r.URL.Path]++
		if r.URL.Path == "/BILLSTATUS/119/s/BILLSTATUS-119s118.xml" {
			w.Header().Set("Content-Type", "text/xml")
			w.Write([]byte(s118Status))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := billStatusURL
	billStatusURL = srv.URL + "/BILLSTATUS"
	defer func() { billStatusURL = old }()

	store, err := policy.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewAggregator(store)
	a.F.SetMinGap(0)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	refs := FederalRefs("S. 118 and H.R. 99999", now)
	todo := a.FederalToLookUp(refs)
	found, missing, err := a.LookUpFederal(context.Background(), todo)
	if err != nil || strings.Join(found, ",") != "S. 118" || strings.Join(missing, ",") != "H.R. 99999" {
		t.Fatalf("found %v missing %v err %v", found, missing, err)
	}
	// search finds it, by number or by its other name, and it is not news
	for _, q := range []string{"S. 118", "s118", "inauguration donor disclosure"} {
		if got := policyIDs(store.List(policy.Filter{State: "MA", Query: q})); got != "us-bill:119-s-118" {
			t.Errorf("%q: %s", q, got)
		}
	}
	if got := policyIDs(store.List(policy.Filter{State: "MA"})); got != "" {
		t.Errorf("the feed shows %s", got)
	}
	// neither the bill found nor the number missing is asked for again
	if again := a.FederalToLookUp(refs); len(again) != 0 {
		t.Errorf("asked again for %v", again)
	}
	if hits["/BILLSTATUS/119/s/BILLSTATUS-119s118.xml"] != 1 {
		t.Errorf("hits = %v", hits)
	}
}
