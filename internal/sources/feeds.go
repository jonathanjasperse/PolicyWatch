package sources

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
)

// GovernorFeeds are official governor newsroom feeds that were checked to be
// live RSS. Other states can be added by the user as custom feeds.
var GovernorFeeds = map[string]string{
	"CA": "https://www.gov.ca.gov/feed/",
	"TX": "https://gov.texas.gov/news/rss",
	"AZ": "https://www.azgovernor.gov/rss.xml",
}

func feedID(link string) string {
	h := sha1.Sum([]byte(link))
	return "feed:" + hex.EncodeToString(h[:10])
}

var (
	reExecOrder = regexp.MustCompile(`(?i)executive orders?`)
	reSigns     = regexp.MustCompile(`(?i)signs?.*(bills?|laws?|legislation|act)`)
	reProposed  = regexp.MustCompile(`(?i)proposed rules?|rulemaking`)
	reBill      = regexp.MustCompile(`(?i)(bills?|legislation)`)
)

// classify guesses the kind of a press or feed item from its title.
func classify(title string) string {
	switch {
	case reExecOrder.MatchString(title):
		return policy.KindExecutiveOrder
	case reSigns.MatchString(title):
		return policy.KindLaw
	case reProposed.MatchString(title):
		return policy.KindProposedRule
	case reBill.MatchString(title):
		return policy.KindBill
	}
	return policy.KindPress
}

func levelFor(state string) (level, st string) {
	if state == "" || strings.EqualFold(state, "US") {
		return "federal", ""
	}
	return "state", strings.ToUpper(state)
}

// governor reads the governor's newsroom feed for a state, if known.
func (f *Fetcher) governor(ctx context.Context, st policy.State) ([]*policy.Policy, error) {
	u, ok := GovernorFeeds[st.Code]
	if !ok {
		return nil, nil
	}
	items, err := f.rss(ctx, u)
	if err != nil {
		return nil, err
	}
	var out []*policy.Policy
	for _, it := range items {
		p := feedPolicy(it, "governor", "Office of the Governor of "+st.Name, "state", st.Code)
		p.Agency = "Office of the Governor"
		out = append(out, p)
	}
	return out, nil
}

func (f *Fetcher) rss(ctx context.Context, u string) ([]FeedItem, error) {
	b, err := f.Get(ctx, u, map[string]string{"Accept": "application/rss+xml, application/atom+xml, application/xml, text/xml"})
	if err != nil {
		return nil, err
	}
	return ParseFeed(b)
}

func feedPolicy(it FeedItem, source, sourceName, level, state string) *policy.Policy {
	link := strings.TrimSpace(it.Link)
	if link == "" {
		link = it.GUID
	}
	abs := cleanAbstract(StripTags(it.Description), cleanTitle(it.Title))
	if len(abs) > 1200 {
		abs = abs[:1200] + "…"
	}
	p := &policy.Policy{
		ID:         feedID(link + "|" + it.Title),
		Source:     source,
		SourceName: sourceName,
		Level:      level,
		State:      state,
		Kind:       classify(it.Title),
		Title:      cleanTitle(it.Title),
		Abstract:   abs,
		Published:  it.Published,
		Updated:    it.Published,
		URL:        link,
		TextURL:    link,
		Topics:     it.Categories,
		FetchedAt:  time.Now(),
	}
	if p.Published.IsZero() {
		p.Published = time.Now()
		p.Updated = p.Published
	}
	return p
}

var wpFooter = regexp.MustCompile(`(?s)The post .{1,300} appeared first on .{1,120}?\.?\s*$`)

// cleanAbstract drops feed boilerplate: a repeated title, WordPress footers
// and descriptions that are only a "Source" or "Read more" link.
func cleanAbstract(abs, title string) string {
	abs = strings.TrimSpace(wpFooter.ReplaceAllString(abs, ""))
	if title != "" && strings.HasPrefix(abs, title) {
		abs = strings.TrimSpace(strings.TrimLeft(abs[len(title):], " .:-–—"))
	}
	if len(strings.Fields(abs)) < 6 {
		return ""
	}
	return abs
}

// CustomFeed fetches a user-configured RSS feed or watched page.
func (f *Fetcher) CustomFeed(ctx context.Context, fd config.Feed) ([]*policy.Policy, error) {
	level, state := levelFor(fd.State)
	name := fd.Label
	if name == "" {
		if u, err := url.Parse(fd.URL); err == nil {
			name = u.Host
		}
	}
	if fd.Kind == "page" {
		return f.watchPage(ctx, fd, name, level, state)
	}
	items, err := f.rss(ctx, fd.URL)
	if err != nil {
		return nil, err
	}
	out := make([]*policy.Policy, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Title) == "" {
			continue
		}
		out = append(out, feedPolicy(it, "feed:"+fd.ID, name, level, state))
	}
	return out, nil
}

// watchPage scrapes a listing page (a newsroom, a "recent bills" table) and
// turns its substantive same-site links into items.
func (f *Fetcher) watchPage(ctx context.Context, fd config.Feed, name, level, state string) ([]*policy.Policy, error) {
	b, err := f.Get(ctx, fd.URL, map[string]string{"Accept": "text/html"})
	if err != nil {
		return nil, err
	}
	base, _ := url.Parse(fd.URL)
	var out []*policy.Policy
	for _, l := range ExtractLinks(b, fd.URL) {
		if len(out) >= 40 {
			break
		}
		u, err := url.Parse(l.URL)
		if err != nil || base == nil || u.Host != base.Host {
			continue
		}
		words := len(strings.Fields(l.Text))
		if words < 4 || len(l.Text) > 300 {
			continue
		}
		u.Fragment = ""
		if u.String() == base.String() {
			continue
		}
		out = append(out, feedPolicy(FeedItem{Title: l.Text, Link: u.String()}, "feed:"+fd.ID, name, level, state))
	}
	return out, nil
}
