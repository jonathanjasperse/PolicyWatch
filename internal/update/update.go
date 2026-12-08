// Package update tells the user when a newer Policy Watch is published.
//
// It reads the list of releases from GitHub, the same list the Policy Watch
// web page reads to offer downloads, and picks the newest release that has
// an installer for this computer. It only tells; the user downloads and runs
// the installer.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Repo is the GitHub repository Policy Watch is released from.
const Repo = "jonathanjasperse/PolicyWatch"

// apiBase is GitHub's API; tests point it at a local server.
var apiBase = "https://api.github.com"

// downloadPrefix is where every release page and installer of Repo lives.
// Links from anywhere else are never offered.
const downloadPrefix = "https://github.com/" + Repo + "/releases/"

// ---------------------------------------------------------------------------
// Versions
// ---------------------------------------------------------------------------

// Version is a Policy Watch version: 1.2.3, or a test build of one such as
// 1.2.3-beta.2.
type Version struct {
	Major, Minor, Patch int
	Pre                 string // "", "alpha", "beta" or "rc"
	PreN                int    // the 2 of beta.2; 0 when it has none
}

var versionRe = regexp.MustCompile(`(?i)^v?(\d+)\.(\d+)\.(\d+)(?:-(alpha|beta|rc)(?:[.-]?(\d+))?)?$`)

// Parse reads a version or a release tag ("v1.0.0-beta.1"). Labels other than
// alpha, beta and rc, such as "1.0.0-test", are not versions users are
// offered, and do not parse.
func Parse(s string) (Version, bool) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Version{}, false
	}
	n := func(s string) int { i, _ := strconv.Atoi(s); return i }
	return Version{Major: n(m[1]), Minor: n(m[2]), Patch: n(m[3]), Pre: strings.ToLower(m[4]), PreN: n(m[5])}, true
}

// PreRelease says whether it is a test build rather than a full release.
func (v Version) PreRelease() bool { return v.Pre != "" }

var preRank = map[string]int{"alpha": 1, "beta": 2, "rc": 3, "": 4}

// Compare returns -1, 0 or 1 as v is older than, the same as or newer than o.
// A full release is newer than its own alphas, betas and release candidates.
func (v Version) Compare(o Version) int {
	for _, d := range [][2]int{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}, {preRank[v.Pre], preRank[o.Pre]}, {v.PreN, o.PreN}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// String writes the version as its tag does, without the v: "1.0.0-beta.2".
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
		if v.PreN > 0 {
			s += "." + strconv.Itoa(v.PreN)
		}
	}
	return s
}

// Label writes the version for people, as the web page does: "1.0.0 beta 2".
func (v Version) Label() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		name := v.Pre
		if name == "rc" {
			name = "release candidate"
		}
		s += " " + name
		if v.PreN > 0 {
			s += " " + strconv.Itoa(v.PreN)
		}
	}
	return s
}

// ---------------------------------------------------------------------------
// Releases
// ---------------------------------------------------------------------------

// ghRelease is a release as GitHub's API lists it.
type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Published  time.Time `json:"published_at"`
	Page       string    `json:"html_url"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// Release is a newer version the user can install.
type Release struct {
	Version    string `json:"version"` // "1.0.0-beta.2"
	Label      string `json:"label"`   // "1.0.0 beta 2"
	Prerelease bool   `json:"prerelease"`
	Published  string `json:"published,omitempty"`
	Page       string `json:"page"`     // the release's page, with what's new
	Download   string `json:"download"` // the installer for this computer
	File       string `json:"file"`
	Size       int64  `json:"size"`
}

// installers says which files install the app on each system, as the web
// page does.
var installers = map[string]*regexp.Regexp{
	"windows": regexp.MustCompile(`(?i)\.(exe|msi)$`),
	"darwin":  regexp.MustCompile(`(?i)\.(dmg|pkg)$`),
}

// newest picks, from GitHub's list, the newest release newer than current
// that has an installer for goos. Pre-releases count when betas is set or
// when current is one itself, so people trying a beta hear of the next.
func newest(rels []ghRelease, current Version, goos string, betas bool) *Release {
	match := installers[goos]
	if match == nil {
		return nil // no installers are published for this system
	}
	betas = betas || current.PreRelease()
	var best *Release
	var bestV Version
	for _, r := range rels {
		v, ok := Parse(r.Tag)
		if r.Draft || !ok || v.Compare(current) <= 0 || (best != nil && v.Compare(bestV) <= 0) {
			continue
		}
		pre := r.Prerelease || v.PreRelease()
		if pre && !betas {
			continue
		}
		if !strings.HasPrefix(r.Page, downloadPrefix) {
			continue
		}
		// the installer; one that carries the model is only a fallback
		var file, url string
		var size int64
		for _, a := range r.Assets {
			if !match.MatchString(a.Name) || !strings.HasPrefix(a.URL, downloadPrefix+"download/") {
				continue
			}
			if file == "" || (strings.Contains(strings.ToLower(file), "with-model") && !strings.Contains(strings.ToLower(a.Name), "with-model")) {
				file, url, size = a.Name, a.URL, a.Size
			}
		}
		if file == "" {
			continue // not built for this system yet
		}
		best, bestV = &Release{
			Version: v.String(), Label: v.Label(), Prerelease: pre,
			Page: r.Page, Download: url, File: file, Size: size,
		}, v
		if !r.Published.IsZero() {
			best.Published = r.Published.Format(time.RFC3339)
		}
	}
	return best
}

// ---------------------------------------------------------------------------
// Checking
// ---------------------------------------------------------------------------

// GetFunc fetches a URL; the app passes its polite fetcher.
type GetFunc func(ctx context.Context, url string, headers map[string]string) ([]byte, error)

// Checker asks GitHub for Policy Watch's releases and remembers the answer,
// so a change of settings picks again without asking.
type Checker struct {
	Current Version
	GOOS    string
	get     GetFunc

	mu       sync.Mutex
	releases []ghRelease
	fetched  time.Time
}

// NewChecker returns a checker for the running version on goos.
func NewChecker(current Version, goos string, get GetFunc) *Checker {
	return &Checker{Current: current, GOOS: goos, get: get}
}

// ErrNoAnswer is returned when GitHub's answer is not a list of releases.
var ErrNoAnswer = errors.New("GitHub did not send a list of releases")

// Fetch reads the list of releases from GitHub.
func (c *Checker) Fetch(ctx context.Context) error {
	b, err := c.get(ctx, apiBase+"/repos/"+Repo+"/releases?per_page=30", map[string]string{
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	})
	if err != nil {
		return err
	}
	var rels []ghRelease
	if err := json.Unmarshal(b, &rels); err != nil {
		return ErrNoAnswer
	}
	c.mu.Lock()
	c.releases, c.fetched = rels, time.Now()
	c.mu.Unlock()
	return nil
}

// Fetched is when the list was last read; zero before the first time.
func (c *Checker) Fetched() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetched
}

// Newest is the newest release the user can install, from the list last
// read, or nil when they have it.
func (c *Checker) Newest(betas bool) *Release {
	c.mu.Lock()
	defer c.mu.Unlock()
	return newest(c.releases, c.Current, c.GOOS, betas)
}
