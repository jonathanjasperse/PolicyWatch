package sources

import (
	"bytes"
	"encoding/xml"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

var skipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "nav": true, "header": true, "footer": true,
	"aside": true, "form": true, "button": true, "svg": true, "iframe": true, "template": true,
}

var blockTags = map[string]bool{
	"p": true, "div": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "pre": true, "section": true, "article": true, "br": true, "td": true,
	"blockquote": true, "dd": true, "dt": true, "table": true, "ul": true, "ol": true,
}

// HTMLToText extracts readable text from an HTML document, preferring the
// <main> or <article> element when present.
func HTMLToText(doc []byte) string {
	root, err := xhtml.Parse(bytes.NewReader(doc))
	if err != nil {
		return ""
	}
	target := findFirst(root, "main")
	if target == nil {
		target = findFirst(root, "article")
	}
	if target == nil || len(strings.TrimSpace(textOf(target))) < 400 {
		target = findFirst(root, "body")
	}
	if target == nil {
		target = root
	}
	return normalizeText(textOf(target))
}

func findFirst(n *xhtml.Node, tag string) *xhtml.Node {
	if n.Type == xhtml.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := findFirst(c, tag); f != nil {
			return f
		}
	}
	return nil
}

func textOf(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node, bool)
	walk = func(n *xhtml.Node, pre bool) {
		switch n.Type {
		case xhtml.TextNode:
			if pre {
				b.WriteString(n.Data)
			} else {
				b.WriteString(strings.Join(strings.Fields(n.Data), " "))
				if strings.HasSuffix(n.Data, " ") || strings.HasSuffix(n.Data, "\n") {
					b.WriteByte(' ')
				}
			}
			return
		case xhtml.ElementNode:
			if skipTags[n.Data] {
				return
			}
			if n.Data == "pre" {
				pre = true
			}
			if blockTags[n.Data] {
				b.WriteByte('\n')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, pre)
		}
		if n.Type == xhtml.ElementNode && blockTags[n.Data] {
			b.WriteByte('\n')
		}
	}
	walk(n, false)
	return b.String()
}

var multiNL = regexp.MustCompile(`\n{3,}`)

func normalizeText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(strings.Join(strings.Fields(l), " "), " ")
	}
	s = strings.Join(lines, "\n")
	s = multiNL.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// StripTags turns an HTML fragment into plain text.
func StripTags(s string) string {
	if !strings.Contains(s, "<") {
		return strings.TrimSpace(html.UnescapeString(s))
	}
	return normalizeText(textOf(parseFragment(s)))
}

func parseFragment(s string) *xhtml.Node {
	n, err := xhtml.Parse(strings.NewReader("<html><body>" + s + "</body></html>"))
	if err != nil {
		return &xhtml.Node{Type: xhtml.TextNode, Data: s}
	}
	return n
}

// Link is an anchor found on a page.
type Link struct {
	Text string
	URL  string
}

// ExtractLinks returns absolute links from a page.
func ExtractLinks(doc []byte, base string) []Link {
	root, err := xhtml.Parse(bytes.NewReader(doc))
	if err != nil {
		return nil
	}
	bu, _ := url.Parse(base)
	seen := map[string]bool{}
	var out []Link
	var walk func(*xhtml.Node, bool)
	walk = func(n *xhtml.Node, skip bool) {
		if n.Type == xhtml.ElementNode && (n.Data == "nav" || n.Data == "footer" || n.Data == "header") {
			skip = true
		}
		if !skip && n.Type == xhtml.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key != "href" {
					continue
				}
				h := strings.TrimSpace(a.Val)
				if h == "" || strings.HasPrefix(h, "#") || strings.HasPrefix(h, "javascript:") || strings.HasPrefix(h, "mailto:") {
					continue
				}
				u, err := url.Parse(h)
				if err != nil {
					continue
				}
				if bu != nil {
					u = bu.ResolveReference(u)
				}
				abs := u.String()
				t := strings.Join(strings.Fields(textOf(n)), " ")
				if t == "" || seen[abs] {
					continue
				}
				seen[abs] = true
				out = append(out, Link{Text: t, URL: abs})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, skip)
		}
	}
	walk(root, false)
	return out
}

// ---------------------------------------------------------------------------
// RSS / Atom
// ---------------------------------------------------------------------------

// FeedItem is one entry of an RSS or Atom feed.
type FeedItem struct {
	Title       string
	Link        string
	GUID        string
	Description string
	Published   time.Time
	Categories  []string
}

type rssDoc struct {
	Channel struct {
		Items []struct {
			Title       string   `xml:"title"`
			Link        string   `xml:"link"`
			GUID        string   `xml:"guid"`
			Description string   `xml:"description"`
			PubDate     string   `xml:"pubDate"`
			Date        string   `xml:"date"`
			Categories  []string `xml:"category"`
		} `xml:"item"`
	} `xml:"channel"`
}

type atomDoc struct {
	Entries []struct {
		Title   string `xml:"title"`
		ID      string `xml:"id"`
		Updated string `xml:"updated"`
		Publish string `xml:"published"`
		Summary string `xml:"summary"`
		Content string `xml:"content"`
		Links   []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

// ParseFeed parses RSS 2.0 or Atom.
func ParseFeed(b []byte) ([]FeedItem, error) {
	dec := func(v any) error {
		d := xml.NewDecoder(bytes.NewReader(b))
		// lenient about stray ampersands and HTML entities, but no HTML
		// auto-closing: RSS <link> elements have content.
		d.Strict = false
		d.Entity = xml.HTMLEntity
		d.CharsetReader = charset.NewReaderLabel
		return d.Decode(v)
	}
	if bytes.Contains(b[:min(len(b), 2048)], []byte("<feed")) {
		var a atomDoc
		if err := dec(&a); err != nil {
			return nil, err
		}
		var out []FeedItem
		for _, e := range a.Entries {
			it := FeedItem{Title: strings.TrimSpace(e.Title), GUID: e.ID, Description: e.Summary}
			if it.Description == "" {
				it.Description = e.Content
			}
			for _, l := range e.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					it.Link = l.Href
					break
				}
			}
			it.Published = parseDate(e.Publish)
			if it.Published.IsZero() {
				it.Published = parseDate(e.Updated)
			}
			out = append(out, it)
		}
		return out, nil
	}
	var r rssDoc
	if err := dec(&r); err != nil {
		return nil, err
	}
	var out []FeedItem
	for _, e := range r.Channel.Items {
		it := FeedItem{
			Title:       strings.TrimSpace(html.UnescapeString(e.Title)),
			Link:        strings.TrimSpace(e.Link),
			GUID:        strings.TrimSpace(e.GUID),
			Description: e.Description,
			Categories:  e.Categories,
		}
		it.Published = parseDate(e.PubDate)
		if it.Published.IsZero() {
			it.Published = parseDate(e.Date)
		}
		out = append(out, it)
	}
	return out, nil
}

var dateLayouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
	"Mon, 02 Jan 2006 15:04:05 -0700", "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02",
	"Mon, 2 Jan 2006", "January 2, 2006", "Jan 2, 2006", "01/02/2006",
}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
