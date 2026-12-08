package policy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The catalog holds bills kept only so that search can find them: every bill
// of the Massachusetts General Court, not just the new ones the feed shows.
// Catalog bills stay out of the feed and the lists of followed items, and are
// neither summarised nor pruned. They are kept apart on disk, one file per
// set (catalog/ma-194.json). An ordinary item with the same id takes a
// catalog bill's place; saving or summarising a catalog bill makes it one.

var catalogSetRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func (s *Store) catalogPath(set string) string {
	return filepath.Join(s.dir, "catalog", set+".json")
}

func (s *Store) loadCatalog() {
	ents, err := os.ReadDir(filepath.Join(s.dir, "catalog"))
	if err != nil {
		return
	}
	for _, e := range ents {
		set, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !catalogSetRe.MatchString(set) {
			continue
		}
		b, err := os.ReadFile(s.catalogPath(set))
		if err != nil {
			continue
		}
		var list []*Policy
		if json.Unmarshal(b, &list) != nil {
			continue
		}
		m := make(map[string]*Policy, len(list))
		for _, p := range list {
			if p != nil && p.ID != "" && p.Title != "" {
				m[p.ID] = p
			}
		}
		s.catalog[set] = m
	}
	s.indexCatalog()
}

// indexCatalog rebuilds the lookup of catalog bills by id. The caller holds
// s.mu for writing, or owns the store.
func (s *Store) indexCatalog() {
	s.catByID = map[string]*Policy{}
	sets := make([]string, 0, len(s.catalog))
	for set := range s.catalog {
		sets = append(sets, set)
	}
	sort.Strings(sets) // the same bill in two sets: the later set wins
	for _, set := range sets {
		for id, p := range s.catalog[set] {
			s.catByID[id] = p
		}
	}
}

// SetCatalog replaces a set of catalog bills, such as every bill of one
// General Court, and keeps it on disk.
func (s *Store) SetCatalog(set string, ps []*Policy) error {
	if !catalogSetRe.MatchString(set) {
		return os.ErrInvalid
	}
	s.mu.Lock()
	old := s.catalog[set]
	m := make(map[string]*Policy, len(ps))
	for _, p := range ps {
		if p == nil || p.ID == "" || strings.TrimSpace(p.Title) == "" {
			continue
		}
		p.Title = cleanSpace(p.Title)
		// a bill listed as before keeps its place in the search index
		if o, ok := old[p.ID]; ok && sameListing(o, p) {
			p = o
		}
		m[p.ID] = p
	}
	s.catalog[set] = m
	s.indexCatalog()
	list := make([]*Policy, 0, len(m))
	for _, p := range m {
		list = append(list, p)
	}
	s.mu.Unlock()
	for id := range old {
		if _, ok := m[id]; !ok {
			s.sidx.forget(id)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.dir, "catalog"), 0o755); err != nil {
		return err
	}
	path := s.catalogPath(set)
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// sameListing reports whether a bill is listed as it was: same number,
// title, status, date and sponsors.
func sameListing(a, b *Policy) bool {
	if a.Number != b.Number || a.Title != b.Title || a.Status != b.Status || a.Docket != b.Docket ||
		!a.Published.Equal(b.Published) || len(a.Sponsors) != len(b.Sponsors) {
		return false
	}
	for i := range a.Sponsors {
		if a.Sponsors[i] != b.Sponsors[i] {
			return false
		}
	}
	return true
}

// AddToCatalog adds bills to a set, or replaces the ones it has, keeping at
// most max: the ones read most recently.
func (s *Store) AddToCatalog(set string, ps []*Policy, max int) error {
	s.catAddMu.Lock()
	defer s.catAddMu.Unlock()
	byID := map[string]*Policy{}
	s.mu.RLock()
	for id, p := range s.catalog[set] {
		byID[id] = p
	}
	s.mu.RUnlock()
	for _, p := range ps {
		if p != nil && p.ID != "" {
			byID[p.ID] = p
		}
	}
	list := make([]*Policy, 0, len(byID))
	for _, p := range byID {
		list = append(list, p)
	}
	if max > 0 && len(list) > max {
		sort.Slice(list, func(i, j int) bool { return list[i].FetchedAt.After(list[j].FetchedAt) })
		list = list[:max]
	}
	return s.SetCatalog(set, list)
}

// DropCatalog removes a set of catalog bills.
func (s *Store) DropCatalog(set string) {
	s.mu.Lock()
	old, ok := s.catalog[set]
	delete(s.catalog, set)
	s.indexCatalog()
	s.mu.Unlock()
	if !ok {
		return
	}
	for id := range old {
		s.sidx.forget(id)
	}
	if catalogSetRe.MatchString(set) {
		_ = os.Remove(s.catalogPath(set))
	}
}

// CatalogSets lists the sets of catalog bills and how many bills each holds.
func (s *Store) CatalogSets() map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]int, len(s.catalog))
	for set, m := range s.catalog {
		out[set] = len(m)
	}
	return out
}

// ordinary returns the item with an id, making a catalog bill an ordinary
// item first. The caller holds s.mu for writing.
func (s *Store) ordinary(id string) (*Policy, bool) {
	if p, ok := s.items[id]; ok {
		return p, true
	}
	p, ok := s.catByID[id]
	if !ok {
		return nil, false
	}
	c := *p
	s.items[id] = &c
	return &c, true
}

// WarmSearch indexes every policy and catalog bill for search, so the first
// search after a start or a new catalog is quick.
func (s *Store) WarmSearch() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ix := s.sidx
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for _, p := range s.items {
		ix.index(p, s.textIfAny)
	}
	for id, p := range s.catByID {
		if _, ok := s.items[id]; !ok {
			ix.index(p, s.textIfAny)
		}
	}
}
