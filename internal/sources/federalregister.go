package sources

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"policywatchai/internal/policy"
)

const frAPI = "https://www.federalregister.gov/api/v1/documents.json"

var frFields = []string{
	"title", "type", "subtype", "abstract", "document_number", "html_url", "raw_text_url",
	"publication_date", "agencies", "comments_close_on", "effective_on",
	"executive_order_number", "topics", "action",
}

type frDoc struct {
	Title           string `json:"title"`
	Type            string `json:"type"`
	Subtype         string `json:"subtype"`
	Abstract        string `json:"abstract"`
	DocumentNumber  string `json:"document_number"`
	HTMLURL         string `json:"html_url"`
	RawTextURL      string `json:"raw_text_url"`
	PublicationDate string `json:"publication_date"`
	Agencies        []struct {
		Name    string `json:"name"`
		RawName string `json:"raw_name"`
	} `json:"agencies"`
	CommentsCloseOn string          `json:"comments_close_on"`
	EffectiveOn     string          `json:"effective_on"`
	EONumber        json.RawMessage `json:"executive_order_number"`
	Topics          []string        `json:"topics"`
	Action          string          `json:"action"`
}

type frResponse struct {
	Count   int     `json:"count"`
	Results []frDoc `json:"results"`
}

func frURL(types []string, term string, perPage int) string {
	v := url.Values{}
	v.Set("per_page", strconv.Itoa(perPage))
	v.Set("order", "newest")
	for _, t := range types {
		v.Add("conditions[type][]", t)
	}
	if term != "" {
		v.Set("conditions[term]", term)
	}
	for _, f := range frFields {
		v.Add("fields[]", f)
	}
	return frAPI + "?" + v.Encode()
}

func (f *Fetcher) frQuery(ctx context.Context, types []string, term string, perPage int) ([]frDoc, error) {
	b, err := f.Get(ctx, frURL(types, term, perPage), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r frResponse
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return r.Results, nil
}

func (d *frDoc) toPolicy() *policy.Policy {
	p := &policy.Policy{
		ID:            "fr:" + d.DocumentNumber,
		Source:        "federalregister",
		SourceName:    "Federal Register",
		Level:         "federal",
		Number:        "FR Doc. " + d.DocumentNumber,
		Title:         d.Title,
		Abstract:      d.Abstract,
		URL:           d.HTMLURL,
		TextURL:       d.RawTextURL,
		Topics:        d.Topics,
		EffectiveOn:   d.EffectiveOn,
		CommentsClose: d.CommentsCloseOn,
		FetchedAt:     time.Now(),
	}
	if t, err := time.Parse("2006-01-02", d.PublicationDate); err == nil {
		p.Published = t
		p.Updated = t
	}
	var agencies []string
	for _, a := range d.Agencies {
		n := a.Name
		if n == "" {
			n = a.RawName
		}
		if n != "" && !contains(agencies, n) {
			agencies = append(agencies, n)
		}
	}
	p.Agency = strings.Join(agencies, " · ")
	switch d.Type {
	case "Rule":
		p.Kind = policy.KindRule
		p.Status = "Final rule"
		if d.EffectiveOn != "" {
			p.Status = "Final rule · effective " + d.EffectiveOn
		}
	case "Proposed Rule":
		p.Kind = policy.KindProposedRule
		p.Status = "Proposed rule"
		if d.CommentsCloseOn != "" {
			p.Status = "Proposed rule · comments close " + d.CommentsCloseOn
		}
	case "Presidential Document":
		p.Kind = policy.KindExecutiveOrder
		p.Status = d.Subtype
		if p.Status == "" {
			p.Status = "Presidential document"
		}
		if n := strings.Trim(string(d.EONumber), `" `); n != "" && n != "null" {
			p.Number = "Executive Order " + n
		}
	default:
		p.Kind = policy.KindNotice
		p.Status = "Notice"
	}
	if p.Abstract == "" && d.Action != "" {
		p.Abstract = d.Action + "."
	}
	return p
}

// federalRegister returns recent rules, proposed rules and presidential
// documents.
func (f *Fetcher) federalRegister(ctx context.Context) ([]*policy.Policy, error) {
	rules, err := f.frQuery(ctx, []string{"RULE", "PRORULE"}, "", 100)
	if err != nil {
		return nil, err
	}
	pres, err := f.frQuery(ctx, []string{"PRESDOCU"}, "", 40)
	if err != nil {
		return nil, err
	}
	var out []*policy.Policy
	for _, d := range append(rules, pres...) {
		if d.DocumentNumber == "" {
			continue
		}
		out = append(out, d.toPolicy())
	}
	return out, nil
}

// frStateTerm is the search phrase for a state. "Washington" alone matches
// every document with a Washington, DC address, so it gets qualified forms.
func frStateTerm(st policy.State) string {
	switch st.Code {
	case "WA":
		return `"State of Washington" | "Washington State" | "Washington Department"`
	case "DC":
		return `"District of Columbia"`
	}
	return `"` + st.Name + `"`
}

// Routine notices that mention a state only in passing.
var routineNotice = regexp.MustCompile(`(?i)^notice of (intended repatriation|inventory completion|intent to repatriate)|national register of historic places|^self-regulatory organizations|culturally significant objects|information collection|^sunshine act|^combined notice of filings|^privacy act of 1974`)

// StateMentioned reports whether text names the state (careful with
// Washington, DC and West Virginia).
func StateMentioned(st policy.State, text string) bool {
	if text == "" {
		return false
	}
	name := regexp.QuoteMeta(st.Name)
	re := regexp.MustCompile(`\b` + name + `\b`)
	locs := re.FindAllStringIndex(text, -1)
	for _, l := range locs {
		before := text[:l[0]]
		after := text[l[1]:]
		if st.Code == "VA" && strings.HasSuffix(before, "West ") {
			continue
		}
		if st.Code == "WA" {
			a := strings.TrimLeft(after, " ,")
			if strings.HasPrefix(a, "DC") || strings.HasPrefix(a, "D.C") || strings.HasPrefix(a, "District") {
				continue
			}
		}
		return true
	}
	return false
}

// frState finds Federal Register documents that name the state in their
// title or abstract: plan approvals, disaster declarations, permits, etc.
func (f *Fetcher) frState(ctx context.Context, st policy.State) ([]*policy.Policy, error) {
	docs, err := f.frQuery(ctx, []string{"RULE", "PRORULE", "NOTICE", "PRESDOCU"}, frStateTerm(st), 100)
	if err != nil {
		return nil, err
	}
	var out []*policy.Policy
	for _, d := range docs {
		if d.DocumentNumber == "" || routineNotice.MatchString(d.Title) {
			continue
		}
		if !StateMentioned(st, d.Title) && !StateMentioned(st, d.Abstract) {
			continue
		}
		p := d.toPolicy()
		p.States = []string{st.Code}
		out = append(out, p)
	}
	return out, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
