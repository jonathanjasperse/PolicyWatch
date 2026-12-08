package sources

import (
	"context"
	"errors"
	"strings"
	"time"

	"policywatchai/internal/config"
	"policywatchai/internal/policy"
)

// How many recent bills are read for each followed legislator, and how long
// a bill read from a legislature counts as fresh.
const (
	followBillsPer = 15
	followFresh    = 12 * time.Hour
)

// followJob reads the bills of followed legislators and the latest state of
// saved state bills.
func (a *Aggregator) followJob(s config.Settings) func(context.Context) ([]*policy.Policy, error) {
	return func(ctx context.Context) ([]*policy.Policy, error) {
		fresh := func(id string) bool {
			p, ok := a.Store.Get(id)
			return ok && time.Since(p.FetchedAt) < followFresh
		}
		var names func(string) string
		if a.MANames != nil {
			names = a.MANames(ctx)
		}
		var out []*policy.Policy
		var errs []string
		needKey := false
		for _, l := range s.Follow.Legislators {
			if !l.Sponsored && !l.Cosponsored && !l.Votes {
				continue
			}
			st, ok := policy.StateByCode(l.State)
			if !ok {
				continue
			}
			var ps []*policy.Policy
			var err error
			switch {
			case l.State == "MA" && l.MACode != "":
				ps, err = a.F.MABills(ctx, l.MACode, l.Sponsored || l.Votes, l.Cosponsored, followBillsPer, fresh, names)
			case strings.TrimSpace(s.OpenStatesKey) != "":
				ps, err = a.F.OpenStatesSponsoredBills(ctx, s.OpenStatesKey, st, l.ID, followBillsPer)
			default:
				needKey = true
				continue
			}
			if err != nil {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				errs = append(errs, l.Name+": "+friendlyError(err))
			}
			out = append(out, ps...)
		}
		// saved state bills: read them again for new actions and votes
		for _, p := range a.Store.Select(func(p *policy.Policy) bool {
			return p.Starred && (p.Source == "openstates" || p.Source == "malegislature")
		}) {
			if fresh(p.ID) {
				continue
			}
			var np *policy.Policy
			var err error
			if p.Source == "malegislature" {
				court, num, ok := splitMAID(p.ID)
				if !ok {
					continue
				}
				np, err = a.F.MABill(ctx, court, num, names)
			} else if strings.TrimSpace(s.OpenStatesKey) != "" {
				st, _ := policy.StateByCode(p.State)
				np, err = a.F.OpenStatesBill(ctx, s.OpenStatesKey, st, p.ID)
			} else {
				continue
			}
			if err == nil {
				out = append(out, np)
			} else if ctx.Err() != nil {
				return out, ctx.Err()
			}
		}
		if len(out) == 0 && needKey && len(errs) == 0 {
			return nil, ErrNoKey
		}
		if len(out) == 0 && len(errs) > 0 {
			return nil, errors.New(strings.Join(errs, "; "))
		}
		return out, nil
	}
}

// ReadMABill reads a Massachusetts bill, with its history and latest roll
// calls, by the id the app gives it ("ma:194:H4267").
func (a *Aggregator) ReadMABill(ctx context.Context, id string) (*policy.Policy, error) {
	court, num, ok := splitMAID(id)
	if !ok {
		return nil, errors.New("not a Massachusetts bill")
	}
	var names func(string) string
	if a.MANames != nil {
		names = a.MANames(ctx)
	}
	return a.F.MABill(ctx, court, num, names)
}

func splitMAID(id string) (int, string, bool) {
	parts := strings.SplitN(id, ":", 3)
	if len(parts) != 3 || parts[0] != "ma" {
		return 0, "", false
	}
	n := 0
	for _, r := range parts[1] {
		if r < '0' || r > '9' {
			return 0, "", false
		}
		n = n*10 + int(r-'0')
	}
	return n, parts[2], n > 0
}

// localJob reads the followed city council's legislation.
func (a *Aggregator) localJob(s config.Settings) func(context.Context) ([]*policy.Policy, error) {
	return func(ctx context.Context) ([]*policy.Policy, error) {
		return a.F.LegistarMatters(ctx, s.Follow.Legistar, s.Follow.Locality, s.State)
	}
}

// markLocal makes the items of a feed the user marked as local news or
// agendas local items.
func markLocal(items []*policy.Policy, locality, state string) {
	for _, p := range items {
		p.Level = "local"
		p.Locality = locality
		if state != "" && state != "US" {
			p.State = state
		}
	}
}

func nonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
