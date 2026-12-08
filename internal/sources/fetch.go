// Package sources scrapes and aggregates laws and policies from public
// government sources.
package sources

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// UserAgent identifies the app to the sites it reads.
const UserAgent = "PolicyWatch/1.0 (The Digital Commons Project; civic information desktop app)"

// Fetcher is a polite HTTP client: it honours robots.txt, spaces requests to
// the same host, retries transient failures and caps response sizes.
type Fetcher struct {
	client   *http.Client
	minGap   time.Duration
	maxBytes int64

	mu     sync.Mutex
	last   map[string]time.Time
	robots map[string]*robotsRules
}

// NewFetcher creates a fetcher.
func NewFetcher() *Fetcher {
	return &Fetcher{
		client:   &http.Client{Timeout: 30 * time.Second},
		minGap:   700 * time.Millisecond,
		maxBytes: 32 << 20, // the Massachusetts list of all bills is about 13 MB
		last:     map[string]time.Time{},
		robots:   map[string]*robotsRules{},
	}
}

// SetMinGap sets the least time between two requests to one host. Tests that
// serve every source from one local server shorten it.
func (f *Fetcher) SetMinGap(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.minGap = d
}

// ErrDisallowed is returned when robots.txt forbids a URL.
var ErrDisallowed = errors.New("blocked by the site's robots.txt")

// Get fetches a URL and returns its body, trying again after a failure the
// server may recover from.
func (f *Fetcher) Get(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	return f.get(ctx, rawURL, headers, 3)
}

// GetOnce fetches a URL with a single try, for asking whether something
// exists.
func (f *Fetcher) GetOnce(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	return f.get(ctx, rawURL, headers, 1)
}

func (f *Fetcher) get(ctx context.Context, rawURL string, headers map[string]string, tries int) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
	if !f.allowed(ctx, u) {
		return nil, ErrDisallowed
	}
	var lastErr error
	for attempt := 0; attempt < tries; attempt++ {
		if err := f.wait(ctx, u.Host); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "application/json, application/rss+xml, application/xml, text/html;q=0.9, */*;q=0.5")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, f.maxBytes))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			lastErr = &HTTPError{Host: u.Host, Code: resp.StatusCode}
			delay := time.Duration(2*(attempt+1)) * time.Second
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		case resp.StatusCode >= 400:
			return nil, &HTTPError{Host: u.Host, Code: resp.StatusCode}
		}
		return body, nil
	}
	return nil, lastErr
}

// HTTPError is a site's answer other than success.
type HTTPError struct {
	Host string
	Code int
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.Host, e.Code) }

// Refused reports that the site turned the app away (access denied, or too
// many requests) rather than failed: asking again soon will not help.
func (e *HTTPError) Refused() bool {
	return e.Code == http.StatusUnauthorized || e.Code == http.StatusForbidden || e.Code == http.StatusTooManyRequests
}

func (f *Fetcher) wait(ctx context.Context, host string) error {
	f.mu.Lock()
	next := f.last[host].Add(f.minGap)
	now := time.Now()
	if next.Before(now) {
		next = now
	}
	f.last[host] = next
	f.mu.Unlock()
	d := time.Until(next)
	if d <= 0 {
		return nil
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ---------------------------------------------------------------------------
// robots.txt
// ---------------------------------------------------------------------------

type robotsRules struct {
	disallow []string
	allow    []string
}

func (f *Fetcher) allowed(ctx context.Context, u *url.URL) bool {
	key := u.Scheme + "://" + u.Host
	f.mu.Lock()
	r, ok := f.robots[key]
	f.mu.Unlock()
	if !ok {
		r = f.loadRobots(ctx, key)
		f.mu.Lock()
		f.robots[key] = r
		f.mu.Unlock()
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	best, allowed := -1, true
	for _, p := range r.disallow {
		if p != "" && robotsMatch(p, path) && len(p) > best {
			best, allowed = len(p), false
		}
	}
	for _, p := range r.allow {
		if robotsMatch(p, path) && len(p) >= best {
			best, allowed = len(p), true
		}
	}
	return allowed
}

func robotsMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	parts := strings.Split(pattern, "*")
	pos := 0
	for i, part := range parts {
		if i == 0 {
			if !strings.HasPrefix(path, part) {
				return false
			}
			pos = len(part)
			continue
		}
		j := strings.Index(path[pos:], part)
		if j < 0 {
			return false
		}
		pos += j + len(part)
	}
	return !anchored || pos == len(path)
}

func (f *Fetcher) loadRobots(ctx context.Context, origin string) *robotsRules {
	rules := &robotsRules{}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, origin+"/robots.txt", nil)
	if err != nil {
		return rules
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		return rules
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return rules
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 512<<10))
	applies := false
	sawAgent := false
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "user-agent":
			if !sawAgent {
				applies = false
			}
			sawAgent = true
			ua := strings.ToLower(v)
			if ua == "*" || strings.Contains(strings.ToLower(UserAgent), ua) {
				applies = true
			}
		case "disallow":
			sawAgent = false
			if applies {
				rules.disallow = append(rules.disallow, v)
			}
		case "allow":
			sawAgent = false
			if applies {
				rules.allow = append(rules.allow, v)
			}
		default:
			sawAgent = false
		}
	}
	return rules
}
