package policy

import "strings"

// Topic is a subject people can follow. A policy is on a topic when one of
// the topic's words appears in its title, abstract, subjects or summary.
type Topic struct {
	Name  string   `json:"name"`
	Words []string `json:"words"`
}

// Topics are the subjects offered to follow; people can add their own, which
// match on their own words.
var Topics = []Topic{
	{"Housing", []string{"housing", "rent", "renter", "tenant", "landlord", "eviction", "zoning", "mortgage", "homeless", "affordable housing", "homeowner"}},
	{"Schools and education", []string{"school", "education", "student", "teacher", "college", "university", "tuition", "curriculum", "charter school", "student loan"}},
	{"Health care", []string{"health", "medicaid", "medicare", "hospital", "insurance", "prescription", "drug pricing", "mental health", "public health", "vaccine"}},
	{"Environment and climate", []string{"environment", "climate", "emission", "pollution", "clean air", "clean water", "toxic", "wildlife", "conservation", "epa"}},
	{"Energy and utilities", []string{"energy", "electricity", "utility", "solar", "wind", "natural gas", "pipeline", "oil", "nuclear", "grid"}},
	{"Taxes and budget", []string{"tax", "budget", "appropriation", "revenue", "income tax", "property tax", "sales tax", "tax credit", "fiscal year"}},
	{"Jobs and wages", []string{"wage", "employment", "worker", "labor", "union", "unemployment", "overtime", "paid leave", "workforce"}},
	{"Public safety and courts", []string{"police", "crime", "criminal", "court", "prison", "sentencing", "firearm", "gun", "public safety", "corrections"}},
	{"Immigration", []string{"immigration", "immigrant", "visa", "asylum", "border", "deportation", "refugee", "citizenship"}},
	{"Transportation", []string{"transportation", "transit", "highway", "road", "bridge", "rail", "airport", "vehicle", "traffic", "mbta"}},
	{"Civil rights and voting", []string{"civil rights", "discrimination", "voting", "election", "ballot", "voter", "equal", "disability", "accessibility"}},
	{"Privacy and technology", []string{"privacy", "data", "cybersecurity", "artificial intelligence", "internet", "broadband", "surveillance", "social media", "technology"}},
	{"Families and children", []string{"child", "children", "family", "families", "child care", "foster", "parent", "youth", "early education"}},
	{"Seniors and veterans", []string{"senior", "elder", "aging", "retirement", "social security", "pension", "veteran", "nursing home"}},
	{"Agriculture and food", []string{"agriculture", "farm", "farmer", "food", "nutrition", "snap", "fisheries", "livestock"}},
}

// TopicWords returns the words a followed topic matches: the preset's words,
// or the name itself for a topic of the user's own.
func TopicWords(name string) []string {
	for _, t := range Topics {
		if strings.EqualFold(t.Name, name) {
			return t.Words
		}
	}
	if w := strings.ToLower(strings.TrimSpace(name)); w != "" {
		return []string{w}
	}
	return nil
}

// MatchTopics returns which of the followed topics a policy is on.
func (p *Policy) MatchTopics(followed []string) []string {
	if len(followed) == 0 {
		return nil
	}
	text := " " + strings.ToLower(p.Title+" "+p.Abstract+" "+strings.Join(p.Topics, " ")+" "+p.Agency) + " "
	if p.Summary != nil {
		// only the "In short" line, so a passing mention does not count
		first, _, _ := strings.Cut(p.Summary.Text, "\n")
		text += strings.ToLower(first) + " "
	}
	text = wordSpaces(text)
	var out []string
	for _, name := range followed {
		for _, w := range TopicWords(name) {
			if strings.Contains(text, " "+wordSpaces(w)) {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// wordSpaces replaces punctuation with spaces, so words can be matched at
// their start ("tenant" matches "tenants" but "rent" does not match "parent").
func wordSpaces(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ' ' {
			return r
		}
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return ' '
	}, s)
}
