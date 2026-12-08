package main

import (
	"context"
	"errors"
	"runtime"
	"time"

	"policywatchai/internal/sources"
	"policywatchai/internal/update"
)

// Telling the user when a newer Policy Watch is out. The app asks GitHub for
// the list of releases soon after it starts and once a day while it is open,
// and shows the newest one with an installer for this computer.

const (
	updateFirst = 15 * time.Second // after start, so the first refresh goes first
	updateEvery = 24 * time.Hour
	// updateFresh is how long a list is used again when the settings change,
	// before asking GitHub again.
	updateFresh = 6 * time.Hour
)

// UpdateState is what the app knows about newer versions; "update" events
// carry it.
type UpdateState struct {
	Current   string          `json:"current"`
	Enabled   bool            `json:"enabled"` // the daily check is on
	Checking  bool            `json:"checking"`
	CheckedAt string          `json:"checkedAt,omitempty"`
	Available *update.Release `json:"available,omitempty"`
	Skipped   bool            `json:"skipped,omitempty"` // the user said "Not now" to Available
	Error     string          `json:"error,omitempty"`
}

// initUpdate sets up the check. A build whose version is not one releases
// use, such as a test build, does not check.
func (a *App) initUpdate() {
	if v, ok := update.Parse(Version); ok {
		a.upd = update.NewChecker(v, runtime.GOOS, a.agg.F.GetOnce)
	}
}

// GetUpdate returns what the app knows about newer versions.
func (a *App) GetUpdate() UpdateState {
	s := a.cfg.Get()
	st := UpdateState{Current: Version, Enabled: s.UpdateCheck}
	if a.upd == nil {
		st.Error = "This build's version, " + Version + ", is not a release version, so it does not check for new ones."
		return st
	}
	a.mu.Lock()
	st.Checking, st.Error = a.updChecking, a.updErr
	a.mu.Unlock()
	if t := a.upd.Fetched(); !t.IsZero() {
		st.CheckedAt = t.Format(time.RFC3339)
	}
	st.Available = a.upd.Newest(s.UpdateBetas)
	st.Skipped = st.Available != nil && st.Available.Version == s.UpdateSkipped
	return st
}

// CheckForUpdate asks GitHub now, whether or not the daily check is on.
func (a *App) CheckForUpdate() UpdateState {
	a.checkUpdate(true)
	return a.GetUpdate()
}

// SkipUpdate hides a version from the sidebar until a newer one is out.
func (a *App) SkipUpdate(version string) UpdateState {
	s := a.cfg.Get()
	s.UpdateSkipped = version
	_ = a.cfg.Save(s)
	st := a.GetUpdate()
	a.emit("update", st)
	return st
}

// checkUpdate reads the list of releases, unless it was read lately and force
// is not set, and sends an "update" event.
func (a *App) checkUpdate(force bool) {
	if a.upd == nil {
		return
	}
	if !force && time.Since(a.upd.Fetched()) < updateFresh {
		a.emit("update", a.GetUpdate())
		return
	}
	a.mu.Lock()
	if a.updChecking {
		a.mu.Unlock()
		return
	}
	a.updChecking = true
	a.mu.Unlock()
	a.emit("update", a.GetUpdate())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err := a.upd.Fetch(ctx)
	cancel()
	a.mu.Lock()
	a.updChecking, a.updErr = false, ""
	if err != nil {
		a.updErr = updateErrorText(err)
	}
	a.mu.Unlock()
	a.emit("update", a.GetUpdate())
}

// updateLoop checks soon after the app starts, then once a day. It looks
// every hour, so a computer that slept through the day still checks.
func (a *App) updateLoop() {
	if a.upd == nil {
		return
	}
	select {
	case <-a.ctx.Done():
		return
	case <-time.After(updateFirst):
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if a.cfg.Get().UpdateCheck && time.Since(a.upd.Fetched()) >= updateEvery {
			a.checkUpdate(true)
		}
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}

func updateErrorText(err error) string {
	var he *sources.HTTPError
	switch {
	case errors.As(err, &he) && (he.Code == 403 || he.Code == 429):
		return "GitHub is limiting requests from this network right now. The app asks again later."
	case errors.Is(err, update.ErrNoAnswer):
		return "GitHub sent an answer the app could not read."
	default:
		return "Could not reach GitHub."
	}
}
