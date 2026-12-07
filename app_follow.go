package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
	"policywatchai/internal/reps"
)

// ---------------------------------------------------------------------------
// Legislators, following, and the city or town
// ---------------------------------------------------------------------------

// GetProfile reads a state legislator's profile.
func (a *App) GetProfile(state, id string) (*reps.Profile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return a.reps.Profile(ctx, state, id)
}

// GetCommittees returns a state legislator's committee seats. The first call
// for a state downloads its committees, which takes up to a minute.
func (a *App) GetCommittees(state, id, name string) ([]reps.CommitteeSeat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return a.reps.Committees(ctx, state, id, name)
}

// StateLegislators lists every sitting legislator of a state.
func (a *App) StateLegislators(state string) ([]reps.Official, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return a.reps.StateLegislators(ctx, state)
}

// GetLocal describes the city or town and county of the looked-up address.
func (a *App) GetLocal() (*reps.Local, error) {
	a.mu.Lock()
	r := a.lookup
	a.mu.Unlock()
	if r == nil || r.Districts == nil {
		return nil, errors.New("look up your street address first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return a.reps.LocalInfo(ctx, r.Districts, a.cfg.Get().Follow.Legistar), nil
}

// TopicChoices lists the topics offered to follow.
func (a *App) TopicChoices() []policy.Topic { return policy.Topics }

// SetFollow saves what the user follows and reads anything newly followed.
func (a *App) SetFollow(f config.Follow) (config.Follow, error) {
	s := a.cfg.Get()
	before := s.Follow
	s.Follow = f
	if err := a.cfg.Save(s); err != nil {
		return before, err
	}
	saved := a.cfg.Get().Follow
	var run []string
	if followsMore(before, saved) {
		run = append(run, "following")
	}
	if saved.Legistar != "" && saved.Legistar != before.Legistar {
		run = append(run, "local")
	}
	if len(run) > 0 {
		_ = a.refresh(run)
	}
	return saved, nil
}

// followsMore reports a newly followed legislator or a newly ticked option.
func followsMore(before, after config.Follow) bool {
	old := map[string]config.FollowedLegislator{}
	for _, l := range before.Legislators {
		old[l.ID] = l
	}
	for _, l := range after.Legislators {
		o, ok := old[l.ID]
		if !ok || l.Sponsored && !o.Sponsored || l.Cosponsored && !o.Cosponsored || l.Votes && !o.Votes {
			return true
		}
	}
	return false
}

// FollowItem is a policy in the Following view, with why it is there.
type FollowItem struct {
	Policy  *policy.Policy `json:"policy"`
	Reasons []string       `json:"reasons"`
	Kinds   []string       `json:"kinds"` // legislators, topics, bills, local
}

// ListFollowing lists what the user follows: the bills of followed
// legislators, policies on followed topics, saved items and local items.
// kind narrows it to one of those ("" for all).
func (a *App) ListFollowing(kind string) []FollowItem {
	s := a.cfg.Get()
	f := s.Follow
	type why struct{ reasons, kinds []string }
	found := map[string]*why{}
	add := func(id, k, reason string) {
		w := found[id]
		if w == nil {
			w = &why{}
			found[id] = w
		}
		for _, r := range w.reasons {
			if r == reason {
				return
			}
		}
		w.reasons = append(w.reasons, reason)
		for _, x := range w.kinds {
			if x == k {
				return
			}
		}
		w.kinds = append(w.kinds, k)
	}
	matchesPerson := func(l config.FollowedLegislator, personID, name string) bool {
		if personID != "" {
			return personID == l.ID || l.MACode != "" && strings.EqualFold(personID, "ma:"+l.MACode)
		}
		return strings.EqualFold(name, l.Name)
	}
	items := a.store.Select(func(p *policy.Policy) bool {
		// legislators
		for _, l := range f.Legislators {
			if p.State != l.State {
				continue
			}
			for _, sp := range p.Sponsors {
				if matchesPerson(l, sp.PersonID, sp.Name) {
					if sp.Primary && l.Sponsored {
						add(p.ID, "legislators", "Sponsored by "+l.Name)
					} else if !sp.Primary && l.Cosponsored {
						add(p.ID, "legislators", "Co-sponsored by "+l.Name)
					}
				}
			}
			if l.Votes {
				for i := len(p.Votes) - 1; i >= 0; i-- {
					v := p.Votes[i]
					hit := false
					for _, x := range v.Voters {
						if matchesPerson(l, x.PersonID, x.Name) {
							add(p.ID, "legislators", fmt.Sprintf("%s voted %s", l.Name, x.Option))
							hit = true
							break
						}
					}
					if hit {
						break // the latest vote only
					}
				}
			}
		}
		// topics, within the user's state and federal items
		if p.Level == "federal" || p.State == s.State {
			for _, t := range p.MatchTopics(f.Topics) {
				add(p.ID, "topics", "Topic: "+t)
			}
		}
		if p.Starred {
			add(p.ID, "bills", "Saved")
		}
		if (p.Level == "local" || p.Locality != "") && p.State == s.State {
			add(p.ID, "local", "Local: "+nonEmptyStr(p.Locality, "your city or town"))
		}
		w := found[p.ID]
		if w == nil {
			return false
		}
		if kind == "" {
			return true
		}
		for _, k := range w.kinds {
			if k == kind {
				return true
			}
		}
		return false
	})
	if len(items) > 300 {
		items = items[:300]
	}
	out := make([]FollowItem, 0, len(items))
	for _, p := range items {
		w := found[p.ID]
		out = append(out, FollowItem{Policy: p.Brief(), Reasons: w.reasons, Kinds: w.kinds})
	}
	return out
}

// LegislatorBill is a bill in a legislator's record.
type LegislatorBill struct {
	Policy *policy.Policy `json:"policy"`
	Role   string         `json:"role,omitempty"` // sponsor, co-sponsor
	Votes  []PersonVote   `json:"votes"`
}

// PersonVote is how one legislator voted on one motion.
type PersonVote struct {
	Date   string `json:"date"`
	Org    string `json:"org"`
	Motion string `json:"motion"`
	Option string `json:"option"`
	Result string `json:"result"`
}

// LegislatorRecord lists the bills Policy Watch has loaded that a legislator
// sponsored, co-sponsored or voted on.
func (a *App) LegislatorRecord(state, id, maCode, name string) []LegislatorBill {
	l := config.FollowedLegislator{ID: id, MACode: maCode, Name: name, State: state}
	match := func(personID, n string) bool {
		if personID != "" {
			return personID == l.ID || l.MACode != "" && strings.EqualFold(personID, "ma:"+l.MACode)
		}
		return strings.EqualFold(n, l.Name)
	}
	var out []LegislatorBill
	for _, p := range a.store.Select(func(p *policy.Policy) bool { return p.State == state && (len(p.Sponsors) > 0 || len(p.Votes) > 0) }) {
		b := LegislatorBill{Policy: p, Votes: []PersonVote{}}
		for _, sp := range p.Sponsors {
			if match(sp.PersonID, sp.Name) {
				b.Role = "co-sponsor"
				if sp.Primary {
					b.Role = "sponsor"
				}
				break
			}
		}
		for _, v := range p.Votes {
			for _, x := range v.Voters {
				if match(x.PersonID, x.Name) {
					b.Votes = append(b.Votes, PersonVote{Date: v.Date, Org: v.Org, Motion: v.Motion, Option: x.Option, Result: v.Result})
					break
				}
			}
		}
		if b.Role != "" || len(b.Votes) > 0 {
			b.Policy = p.Brief() // the record carries what matters; keep the reply small
			out = append(out, b)
		}
		if len(out) >= 200 {
			break
		}
	}
	return out
}

func nonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
