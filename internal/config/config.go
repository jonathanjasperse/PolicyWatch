// Package config stores user settings for Policy Watch.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AppName is used for the data directory.
const AppName = "PolicyWatch"

// oldAppName is the data directory of builds from before the app was renamed
// from "Policy Watch AI".
const oldAppName = "PolicyWatchAI"

// Feed is a user-configured source: an RSS/Atom feed or a web page whose
// links are scraped.
type Feed struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	URL     string `json:"url"`
	State   string `json:"state"` // two-letter code, or "US" for federal
	Kind    string `json:"kind"`  // "rss" or "page"
	Enabled bool   `json:"enabled"`
	Local   bool   `json:"local"` // news or agendas of a city, town or county
}

// Follow is what the user follows beyond their state's feed.
type Follow struct {
	Legislators []FollowedLegislator `json:"legislators"`
	Topics      []string             `json:"topics"`
	// Legistar is the Legistar name of the city council whose legislation
	// is followed, e.g. "boston"; Locality is the place's name.
	Legistar string `json:"legistar"`
	Locality string `json:"locality"`
}

// FollowedLegislator is a state legislator whose work is followed.
type FollowedLegislator struct {
	ID       string `json:"id"` // Open States person id
	Name     string `json:"name"`
	State    string `json:"state"`
	Chamber  string `json:"chamber"`
	District string `json:"district"`
	Party    string `json:"party"`
	MACode   string `json:"maCode,omitempty"` // Massachusetts member code, from their profile link
	// What to follow.
	Sponsored   bool `json:"sponsored"`
	Cosponsored bool `json:"cosponsored"`
	Votes       bool `json:"votes"`
}

// SMTP holds optional outgoing mail settings.
type SMTP struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	TLS      bool   `json:"tls"` // implicit TLS (port 465); otherwise STARTTLS when offered
}

// Settings is everything the user can change.
type Settings struct {
	State         string `json:"state"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Address       string `json:"address"`
	District      string `json:"district"`
	OpenStatesKey string `json:"openStatesKey"`
	// Place is the city or town of the address, from the last lookup of
	// representatives ("Newton"). The app keeps it; it is not edited.
	Place string `json:"place,omitempty"`

	ModelPath     string  `json:"modelPath"`
	Threads       int     `json:"threads"`
	DecodeThreads int     `json:"decodeThreads"`
	ContextSize   int     `json:"contextSize"`
	Temperature   float32 `json:"temperature"`
	AutoSummarize bool    `json:"autoSummarize"`

	Sources map[string]bool `json:"sources"` // built-in source id -> enabled
	Feeds   []Feed          `json:"feeds"`
	SMTP    SMTP            `json:"smtp"`
	Follow  Follow          `json:"follow"`

	OnboardingDone bool `json:"onboardingDone"`
	// ModelDownloadPaused is set when the user pauses the model download, so
	// the app does not start it again by itself at launch.
	ModelDownloadPaused bool `json:"modelDownloadPaused,omitempty"`

	// UpdateCheck asks GitHub once a day whether a newer version is out.
	UpdateCheck bool `json:"updateCheck"`
	// UpdateBetas also tells of betas when the app is a full release; a beta
	// always hears of the next one.
	UpdateBetas bool `json:"updateBetas"`
	// UpdateSkipped is the version the user said "Not now" to, so it is not
	// shown again. The app keeps it; it is not edited.
	UpdateSkipped string `json:"updateSkipped,omitempty"`
}

// Defaults returns first-run settings.
func Defaults() Settings {
	return Settings{
		State:       "CA",
		ContextSize: 16384,
		Temperature: 0.7,
		Sources: map[string]bool{
			"federalregister": true,
			"govinfo-bills":   true,
			"govinfo-laws":    true,
			"fr-state":        true,
			"openstates":      true,
			"governor":        true,
		},
		SMTP:        SMTP{Port: 587},
		UpdateCheck: true,
	}
}

// Store persists settings as JSON in the user's config directory.
type Store struct {
	mu   sync.Mutex
	dir  string
	path string
	cur  Settings
}

// DataDir returns (and creates) the application data directory.
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return dataDirIn(base)
}

// dataDirIn returns the data directory inside base. On the first run after
// the rename it moves the old directory, with its settings, saved policies
// and chats, to the new name; if the move fails the old one stays in use.
func dataDirIn(base string) (string, error) {
	dir := filepath.Join(base, AppName)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		old := filepath.Join(base, oldAppName)
		if fi, err := os.Stat(old); err == nil && fi.IsDir() {
			if os.Rename(old, dir) != nil {
				return old, nil
			}
		}
	}
	return dir, os.MkdirAll(dir, 0o755)
}

// Open loads settings, creating defaults on first run.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, path: filepath.Join(dir, "settings.json"), cur: Defaults()}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	loaded := Defaults()
	if err := json.Unmarshal(b, &loaded); err != nil {
		// keep defaults rather than failing to start
		return s, nil
	}
	for k, v := range Defaults().Sources {
		if _, ok := loaded.Sources[k]; !ok {
			if loaded.Sources == nil {
				loaded.Sources = map[string]bool{}
			}
			loaded.Sources[k] = v
		}
	}
	s.cur = loaded
	return s, nil
}

// Dir is the data directory.
func (s *Store) Dir() string { return s.dir }

// Get returns a copy of the current settings.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cur
	c.Sources = map[string]bool{}
	for k, v := range s.cur.Sources {
		c.Sources[k] = v
	}
	c.Feeds = append([]Feed{}, s.cur.Feeds...)
	c.Follow.Legislators = append([]FollowedLegislator{}, s.cur.Follow.Legislators...)
	c.Follow.Topics = append([]string{}, s.cur.Follow.Topics...)
	return c
}

// Save replaces and writes the settings atomically.
func (s *Store) Save(n Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n.ContextSize < 2048 {
		n.ContextSize = 2048
	}
	if n.ContextSize > 65536 {
		n.ContextSize = 65536
	}
	if n.Temperature < 0 {
		n.Temperature = 0
	}
	if n.Temperature > 1.5 {
		n.Temperature = 1.5
	}
	n.Follow = cleanFollow(n.Follow)
	b, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.cur = n
	return nil
}

// cleanFollow drops blank and repeated entries.
func cleanFollow(f Follow) Follow {
	seen := map[string]bool{}
	var ls []FollowedLegislator
	for _, l := range f.Legislators {
		if l.ID == "" || seen[l.ID] {
			continue
		}
		seen[l.ID] = true
		ls = append(ls, l)
	}
	f.Legislators = ls
	var ts []string
	seen = map[string]bool{}
	for _, t := range f.Topics {
		t = strings.TrimSpace(t)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		ts = append(ts, t)
	}
	f.Topics = ts
	f.Legistar = strings.ToLower(strings.TrimSpace(f.Legistar))
	return f
}
