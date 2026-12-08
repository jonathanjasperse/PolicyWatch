package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"policywatchai/internal/assistant"
	"policywatchai/internal/config"
	"policywatchai/internal/llm"
	"policywatchai/internal/mail"
	"policywatchai/internal/modelmgr"
	"policywatchai/internal/policy"
	"policywatchai/internal/reps"
	"policywatchai/internal/sources"
	"policywatchai/internal/update"
)

// Version is the application version. Release builds set it from the release
// tag, such as 1.0.0-beta.1 (-ldflags "-X main.Version=..."); the update check
// compares it with newer releases.
var Version = "1.0.0"

// App is bound to the frontend; its exported methods are callable from
// TypeScript.
type App struct {
	ctx     context.Context
	dataDir string
	cfg     *config.Store
	store   *policy.Store
	agg     *sources.Aggregator
	reps    *reps.Service
	asst    *assistant.Assistant

	mu            sync.Mutex
	eng           *llm.Engine
	model         ModelStatus
	genCancel     context.CancelFunc
	refreshCancel context.CancelFunc
	refreshing    bool
	// sources asked for while a refresh ran, such as "following" after the
	// user followed someone; they run when it ends
	pendingRefresh []string
	lastRefresh    time.Time
	lookup         *reps.Result
	dlCancel       context.CancelFunc
	initErr        error
	// bills whose history was read when they were opened
	billReads map[string]time.Time
	// counts searches, so a lookup for one the user typed past is dropped
	lookupGen int

	upd         *update.Checker // nil for a build that does not check
	updChecking bool
	updErr      string

	fitOnce sync.Once // fits the window to the screen once the page first loads
}

// NewApp creates the application.
func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.init(); err != nil {
		a.initErr = err
		return
	}
	go a.autoLoadModel()
	go a.refreshLoop()
	go a.updateLoop()
}

func (a *App) init() error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	if d := os.Getenv("PW_DATA_DIR"); d != "" {
		dir = d
		_ = os.MkdirAll(dir, 0o755)
	}
	a.dataDir = dir
	if a.cfg, err = config.Open(dir); err != nil {
		return err
	}
	if a.store, err = policy.OpenStore(filepath.Join(dir, "policies")); err != nil {
		return err
	}
	a.store.Prune(400 * 24 * time.Hour)
	go a.store.WarmSearch()
	a.agg = sources.NewAggregator(a.store)
	a.reps = reps.New(a.agg.F, filepath.Join(dir, "cache"))
	a.agg.MANames = a.reps.MANames
	a.asst = assistant.New(a.store, a.agg, dir)
	a.asst.Temp = a.cfg.Get().Temperature
	a.model = ModelStatus{State: "missing", Name: modelmgr.DefaultName}
	a.initUpdate()
	return nil
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	if a.genCancel != nil {
		a.genCancel()
	}
	if a.refreshCancel != nil {
		a.refreshCancel()
	}
	if a.dlCancel != nil {
		a.dlCancel()
	}
	a.mu.Unlock()
	if a.store != nil {
		_ = a.store.Flush()
	}
}

func (a *App) emit(name string, data any) {
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, name, data)
	}
}

// ---------------------------------------------------------------------------
// Bootstrap and settings
// ---------------------------------------------------------------------------

// Bootstrap is everything the UI needs on launch.
type Bootstrap struct {
	Version   string                      `json:"version"`
	Platform  string                      `json:"platform"`
	DataDir   string                      `json:"dataDir"`
	Settings  config.Settings             `json:"settings"`
	States    []policy.State              `json:"states"`
	Sources   []sources.Info              `json:"sources"`
	LastRun   map[string]sources.Progress `json:"lastRun"`
	Model     ModelStatus                 `json:"model"`
	Stats     Stats                       `json:"stats"`
	Reps      *reps.Result                `json:"reps"`
	SMTPReady bool                        `json:"smtpReady"`
	Update    UpdateState                 `json:"update"`
	Error     string                      `json:"error,omitempty"`
}

// Stats are feed counts.
type Stats struct {
	Total       int    `json:"total"`
	Federal     int    `json:"federal"`
	State       int    `json:"state"`
	Starred     int    `json:"starred"`
	Refreshing  bool   `json:"refreshing"`
	LastRefresh string `json:"lastRefresh"`
}

// GetBootstrap returns the initial UI state.
func (a *App) GetBootstrap() Bootstrap {
	if a.initErr != nil {
		return Bootstrap{Version: Version, Error: a.initErr.Error()}
	}
	s := a.cfg.Get()
	a.mu.Lock()
	lookup := a.lookup
	a.mu.Unlock()
	return Bootstrap{
		Version: Version, Platform: runtime.GOOS + "/" + runtime.GOARCH, DataDir: a.dataDir,
		Settings: s, States: policy.States, Sources: sources.BuiltIn(s.State), LastRun: a.agg.LastRun(),
		Model: a.ModelStatus(), Stats: a.GetStats(), Reps: lookup, SMTPReady: mail.Configured(s.SMTP),
		Update: a.GetUpdate(),
	}
}

// GetStats returns feed counts for the current state.
func (a *App) GetStats() Stats {
	s := a.cfg.Get()
	fed, st := a.store.CountFor(s.State)
	starred := len(a.store.List(policy.Filter{Starred: true}))
	a.mu.Lock()
	defer a.mu.Unlock()
	out := Stats{Total: fed + st, Federal: fed, State: st, Starred: starred, Refreshing: a.refreshing}
	if !a.lastRefresh.IsZero() {
		out.LastRefresh = a.lastRefresh.Format(time.RFC3339)
	}
	return out
}

// SaveSettings stores settings and applies what can change live.
func (a *App) SaveSettings(n config.Settings) (config.Settings, error) {
	old := a.cfg.Get()
	n.State = strings.ToUpper(strings.TrimSpace(n.State))
	if _, ok := policy.StateByCode(n.State); !ok {
		return old, errors.New("choose a state")
	}
	// the city or town comes from looking up the address, not from the form
	if old.State != n.State || old.Address != n.Address {
		n.Place = ""
	} else {
		n.Place = old.Place
	}
	n.ModelDownloadPaused = old.ModelDownloadPaused // kept by the app
	n.UpdateSkipped = old.UpdateSkipped
	if err := a.cfg.Save(n); err != nil {
		return old, err
	}
	n = a.cfg.Get()
	a.asst.Temp = n.Temperature
	a.mu.Lock()
	if a.eng != nil {
		a.eng.MaxContext = n.ContextSize
	}
	if old.State != n.State || old.Address != n.Address {
		a.lookup = nil
	}
	a.mu.Unlock()
	if old.State != n.State || old.OpenStatesKey != n.OpenStatesKey || feedsChanged(old.Feeds, n.Feeds) || sourcesChanged(old.Sources, n.Sources) {
		go a.Refresh()
	}
	if old.UpdateCheck != n.UpdateCheck || old.UpdateBetas != n.UpdateBetas {
		if n.UpdateCheck {
			go a.checkUpdate(false) // asks GitHub only when its list is old
		} else {
			a.emit("update", a.GetUpdate())
		}
	}
	return n, nil
}

func feedsChanged(a, b []config.Feed) bool {
	if len(a) != len(b) {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return true
		}
	}
	return false
}

func sourcesChanged(a, b map[string]bool) bool {
	for k, v := range b {
		if a[k] != v {
			return true
		}
	}
	return false
}

// GetSources lists built-in sources for the chosen state with their last run.
func (a *App) GetSources() map[string]any {
	s := a.cfg.Get()
	return map[string]any{"sources": sources.BuiltIn(s.State), "lastRun": a.agg.LastRun()}
}

// ---------------------------------------------------------------------------
// Policies
// ---------------------------------------------------------------------------

// ListPolicies returns the feed for a filter.
func (a *App) ListPolicies(f policy.Filter) []*policy.Policy {
	if f.State == "" {
		f.State = a.cfg.Get().State
	}
	// every item the feed has; the list is drawn a part at a time
	if f.Limit <= 0 || f.Limit > 20000 {
		f.Limit = 20000
	}
	// a search can match thousands of bills; the best ones are enough
	if strings.TrimSpace(f.Query) != "" && f.Limit > maxSearchResults {
		f.Limit = maxSearchResults
	}
	ps := a.store.List(f)
	for i, p := range ps {
		ps[i] = p.Brief()
	}
	if strings.TrimSpace(f.Query) != "" {
		a.lookUpNumbers(f.Query)
	}
	return ps
}

// LookupState is sent with "lookup" events while bills a search names by
// number are looked up at their source.
type LookupState struct {
	Query   string   `json:"query"`
	Looking []string `json:"looking,omitempty"` // "H.R. 1234"
	Done    bool     `json:"done"`
	Found   []string `json:"found,omitempty"`
	Missing []string `json:"missing,omitempty"` // numbers the source does not have
	Error   string   `json:"error,omitempty"`
}

// lookupPause is how long a search must stay as it is before the bills it
// names are looked up, so typing "H.R. 1234" does not look up H.R. 1, 12
// and 123 on the way.
const lookupPause = 700 * time.Millisecond

// lookUpNumbers looks up the federal bills a search names by number that the
// app does not have, once the user stops typing. Those found join the
// search; a "lookup" event reports progress.
func (a *App) lookUpNumbers(query string) {
	a.mu.Lock()
	a.lookupGen++
	gen := a.lookupGen
	a.mu.Unlock()
	refs := sources.FederalRefs(query, time.Now())
	if len(refs) == 0 {
		return
	}
	go func() {
		time.Sleep(lookupPause)
		a.mu.Lock()
		later := gen != a.lookupGen
		a.mu.Unlock()
		if later {
			return
		}
		todo := a.agg.FederalToLookUp(refs)
		if len(todo) == 0 {
			return
		}
		var labels []string
		for _, r := range todo {
			labels = append(labels, r.Label())
		}
		a.emit("lookup", LookupState{Query: query, Looking: labels})
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		found, missing, err := a.agg.LookUpFederal(ctx, todo)
		st := LookupState{Query: query, Done: true, Found: found, Missing: missing}
		if err != nil {
			st.Error = err.Error()
		}
		a.emit("lookup", st)
	}()
}

// maxSearchResults is how many search results the feed gets.
const maxSearchResults = 2000

// PolicyDetail is one policy with extra context.
type PolicyDetail struct {
	Policy    *policy.Policy `json:"policy"`
	StateName string         `json:"stateName"`
	HasText   bool           `json:"hasText"`
}

// GetPolicy returns one policy.
func (a *App) GetPolicy(id string) (*PolicyDetail, error) {
	p, ok := a.store.Get(id)
	if !ok {
		return nil, errors.New("not found")
	}
	_, has := a.store.Text(id)
	a.readBillHistory(p)
	return &PolicyDetail{Policy: p, StateName: policy.StateName(p.State), HasText: has}, nil
}

// readBillHistory reads a bill's record again when it is opened, in the
// background, once an hour at most: the history and roll calls of a
// Massachusetts bill that has none yet, such as one found among all the
// session's bills, and the sponsors, history and summary of a federal bill.
// A "policy" event says when it is read.
func (a *App) readBillHistory(p *policy.Policy) {
	_, federal := sources.ParseFederalID(p.ID)
	if federal {
		if len(p.Actions) > 0 && time.Since(p.FetchedAt) < time.Hour {
			return // just read
		}
	} else if p.Source != "malegislature" || p.Kind != policy.KindBill || len(p.Actions) > 0 {
		return
	}
	a.mu.Lock()
	if a.billReads == nil {
		a.billReads = map[string]time.Time{}
	}
	if t, ok := a.billReads[p.ID]; ok && time.Since(t) < time.Hour {
		a.mu.Unlock()
		return
	}
	a.billReads[p.ID] = time.Now()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		read := a.agg.ReadMABill
		if federal {
			read = a.agg.ReadFederalBill
		}
		np, err := read(ctx, p.ID)
		if err != nil {
			return
		}
		if len(np.Actions) == 0 {
			// nothing has happened to it yet: it is as new as the day it was filed
			np.Published, np.Updated = p.Published, p.Updated
			if np.Status == "" {
				np.Status = p.Status
			}
		}
		a.store.Upsert([]*policy.Policy{np})
		a.emit("policy", np.ID)
	}()
}

// SetStarred saves or unsaves a policy.
func (a *App) SetStarred(id string, v bool) {
	a.store.SetStarred(id, v)
}

// ---------------------------------------------------------------------------
// Refresh
// ---------------------------------------------------------------------------

// RefreshState is sent with "refresh" events.
type RefreshState struct {
	Running  bool               `json:"running"`
	Progress []sources.Progress `json:"progress"`
	At       string             `json:"at"`
	New      int                `json:"new"`
}

// Refresh scrapes all enabled sources in the background.
func (a *App) Refresh() error { return a.refresh(nil) }

// refresh runs every source, or only the named ones.
func (a *App) refresh(only []string) error {
	a.mu.Lock()
	if a.refreshing {
		for _, id := range only {
			if !slices.Contains(a.pendingRefresh, id) {
				a.pendingRefresh = append(a.pendingRefresh, id)
			}
		}
		a.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	a.refreshing, a.refreshCancel = true, cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		s := a.cfg.Get()
		var mu sync.Mutex
		prog := map[string]sources.Progress{}
		var order []string
		snapshot := func(running bool) RefreshState {
			mu.Lock()
			defer mu.Unlock()
			rs := RefreshState{Running: running}
			for _, k := range order {
				rs.Progress = append(rs.Progress, prog[k])
				rs.New += prog[k].New
			}
			return rs
		}
		a.emit("refresh", snapshot(true))
		run := a.agg.Refresh
		if only != nil {
			run = func(ctx context.Context, s config.Settings, cb func(sources.Progress)) []sources.Progress {
				return a.agg.RefreshOnly(ctx, s, only, cb)
			}
		}
		run(ctx, s, func(p sources.Progress) {
			mu.Lock()
			if _, ok := prog[p.Source]; !ok {
				order = append(order, p.Source)
			}
			prog[p.Source] = p
			mu.Unlock()
			a.emit("refresh", snapshot(true))
		})
		stopped := ctx.Err() != nil
		a.mu.Lock()
		a.refreshing, a.refreshCancel = false, nil
		a.lastRefresh = time.Now()
		next := a.pendingRefresh
		a.pendingRefresh = nil
		a.mu.Unlock()
		rs := snapshot(false)
		rs.At = time.Now().Format(time.RFC3339)
		a.emit("refresh", rs)
		a.emit("stats", a.GetStats())
		if len(next) > 0 && !stopped {
			_ = a.refresh(next)
		}
	}()
	return nil
}

// CancelRefresh stops a running refresh.
func (a *App) CancelRefresh() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pendingRefresh = nil
	if a.refreshCancel != nil {
		a.refreshCancel()
	}
}

func (a *App) refreshLoop() {
	if a.store.Count() == 0 {
		_ = a.Refresh()
	} else {
		time.Sleep(4 * time.Second)
		_ = a.Refresh()
	}
	// check the sources every 20 minutes while the app is open
	t := time.NewTicker(20 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			_ = a.Refresh()
		}
	}
}

// ---------------------------------------------------------------------------
// Model
// ---------------------------------------------------------------------------

// ModelStatus describes the local model.
type ModelStatus struct {
	State          string             `json:"state"` // missing | found | loading | ready | downloading | error
	Name           string             `json:"name"`
	Path           string             `json:"path"`
	SizeBytes      int64              `json:"sizeBytes"`
	MemoryBytes    int64              `json:"memoryBytes"`
	Threads        int                `json:"threads"`
	DecodeThreads  int                `json:"decodeThreads"`
	LoadMs         int64              `json:"loadMs"`
	LoadProgress   float64            `json:"loadProgress"`
	Describe       string             `json:"describe"`
	Error          string             `json:"error,omitempty"`
	Download       *modelmgr.Progress `json:"download,omitempty"`
	LastPrefillTps float64            `json:"lastPrefillTps"`
	LastGenTps     float64            `json:"lastGenTps"`
	Busy           string             `json:"busy"` // "", summary, chat, letter
	BusyKey        string             `json:"busyKey"`
}

// ModelStatus returns the model state.
func (a *App) ModelStatus() ModelStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.model
}

func (a *App) setModel(fn func(m *ModelStatus)) {
	a.mu.Lock()
	fn(&a.model)
	st := a.model
	a.mu.Unlock()
	a.emit("model", st)
}

func (a *App) autoLoadModel() {
	s := a.cfg.Get()
	c := modelmgr.Find(a.dataDir, s.ModelPath)
	if len(c) == 0 {
		a.setModel(func(m *ModelStatus) { m.State = "missing" })
		// The installer leaves the model out: fetch it now, unless the user
		// paused the download or pointed the app at a file of their own.
		if s.ModelPath == "" && !s.ModelDownloadPaused {
			_ = a.DownloadModel()
		}
		return
	}
	_ = a.loadModel(c[0].Path)
}

// LoadModel loads the configured or bundled model.
func (a *App) LoadModel() error {
	s := a.cfg.Get()
	c := modelmgr.Find(a.dataDir, s.ModelPath)
	if len(c) == 0 {
		return errors.New("no model file found")
	}
	return a.loadModel(c[0].Path)
}

func (a *App) loadModel(path string) error {
	a.mu.Lock()
	if a.model.State == "loading" || a.model.Busy != "" {
		a.mu.Unlock()
		return errors.New("the model is busy")
	}
	old := a.eng
	a.eng = nil
	a.mu.Unlock()
	a.asst.SetEngine(nil, "")
	if old != nil {
		old.Close()
	}
	fi, err := os.Stat(path)
	if err != nil {
		a.setModel(func(m *ModelStatus) { m.State, m.Error = "error", err.Error() })
		return err
	}
	name := modelmgr.DisplayName(filepath.Base(path))
	a.setModel(func(m *ModelStatus) {
		*m = ModelStatus{State: "loading", Name: name, Path: path, SizeBytes: fi.Size()}
	})
	s := a.cfg.Get()
	t0 := time.Now()
	var lastEmit time.Time
	m, err := llm.Load(path, llm.LoadOptions{
		Threads: s.Threads, DecodeThreads: s.DecodeThreads,
		Progress: func(done, total int) {
			if time.Since(lastEmit) < 100*time.Millisecond {
				return
			}
			lastEmit = time.Now()
			a.setModel(func(m *ModelStatus) { m.LoadProgress = float64(done) / float64(max(total, 1)) })
		},
	})
	if err != nil {
		a.setModel(func(ms *ModelStatus) { ms.State, ms.Error = "error", err.Error() })
		return err
	}
	eng := llm.NewEngine(m)
	eng.MaxContext = s.ContextSize
	a.mu.Lock()
	a.eng = eng
	a.mu.Unlock()
	a.asst.SetEngine(eng, name)
	a.setModel(func(ms *ModelStatus) {
		ms.State, ms.Error, ms.LoadProgress = "ready", "", 1
		ms.LoadMs = time.Since(t0).Milliseconds()
		ms.MemoryBytes = m.MemoryBytes()
		ms.Describe = m.Describe()
		ms.Threads, ms.DecodeThreads = m.Pool.Threads(), m.DPool.Threads()
	})
	// Warm the shared system prompt so the first question starts faster.
	go func() {
		tok := m.Tok
		sys := llm.AppendTurn(tok, nil, llm.Message{Role: "system", Content: assistantSystemWarmup(s.State)})
		_ = eng.Prefix(context.Background(), sys)
	}()
	return nil
}

func assistantSystemWarmup(state string) string {
	return assistant.SystemPrompt(state, time.Now())
}

// UnloadModel frees the model's memory.
func (a *App) UnloadModel() {
	a.StopGeneration()
	a.mu.Lock()
	eng := a.eng
	a.eng = nil
	a.mu.Unlock()
	a.asst.SetEngine(nil, "")
	if eng != nil {
		eng.Close()
	}
	a.setModel(func(m *ModelStatus) { m.State, m.MemoryBytes = "found", 0 })
}

// ChooseModelFile lets the user pick a GGUF file.
func (a *App) ChooseModelFile() (string, error) {
	p, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:   "Choose a GGUF model",
		Filters: []wruntime.FileFilter{{DisplayName: "GGUF models (*.gguf)", Pattern: "*.gguf"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	s := a.cfg.Get()
	s.ModelPath = p
	if err := a.cfg.Save(s); err != nil {
		return "", err
	}
	go func() { _ = a.loadModel(p) }()
	return p, nil
}

// DownloadModel downloads the default model into the data directory.
func (a *App) DownloadModel() error {
	a.mu.Lock()
	if a.dlCancel != nil {
		a.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.dlCancel = cancel
	a.mu.Unlock()
	a.setDownloadPaused(false)
	a.setModel(func(m *ModelStatus) {
		m.State, m.Error = "downloading", ""
		m.Download = &modelmgr.Progress{Total: modelmgr.DefaultSize, Phase: "downloading"}
	})
	go func() {
		defer func() {
			a.mu.Lock()
			a.dlCancel = nil
			a.mu.Unlock()
			cancel()
		}()
		var lastEmit time.Time
		path, err := modelmgr.Download(ctx, filepath.Join(a.dataDir, "models"), func(p modelmgr.Progress) {
			if time.Since(lastEmit) < 200*time.Millisecond && p.Phase == "downloading" {
				return
			}
			lastEmit = time.Now()
			a.setModel(func(m *ModelStatus) { pp := p; m.Download = &pp })
		})
		if err != nil {
			a.setModel(func(m *ModelStatus) {
				m.Download = nil
				if errors.Is(err, context.Canceled) {
					m.State, m.Error = "missing", ""
				} else {
					m.State, m.Error = "error", "Download failed: "+err.Error()
				}
			})
			return
		}
		a.setModel(func(m *ModelStatus) { m.Download = nil })
		_ = a.loadModel(path)
	}()
	return nil
}

// CancelDownload stops a model download (it can resume later).
func (a *App) CancelDownload() {
	a.mu.Lock()
	cancel := a.dlCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
		a.setDownloadPaused(true)
	}
}

// setDownloadPaused remembers whether the user paused the model download.
func (a *App) setDownloadPaused(v bool) {
	if s := a.cfg.Get(); s.ModelDownloadPaused != v {
		s.ModelDownloadPaused = v
		_ = a.cfg.Save(s)
	}
}

// ---------------------------------------------------------------------------
// Generation
// ---------------------------------------------------------------------------

// GenEvent streams model output to the UI.
type GenEvent struct {
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Text  string `json:"text,omitempty"`
	Done  int    `json:"done,omitempty"`
	Total int    `json:"total,omitempty"`
}

func (a *App) beginGen(kind, key string) (context.Context, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		if a.model.State == "loading" {
			return nil, errors.New("the model is still loading")
		}
		return nil, assistant.ErrNoModel
	}
	if a.model.Busy != "" {
		return nil, errors.New("the model is busy with another answer; stop it first")
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.genCancel = cancel
	a.model.Busy, a.model.BusyKey = kind, key
	st := a.model
	go a.emit("model", st)
	return ctx, nil
}

func (a *App) endGen(stats *llm.GenStats) {
	a.setModel(func(m *ModelStatus) {
		m.Busy, m.BusyKey = "", ""
		if stats != nil && stats.GeneratedTokens > 0 {
			if stats.PrefillTPS > 0 {
				m.LastPrefillTps = stats.PrefillTPS
			}
			m.LastGenTps = stats.GenTPS
		}
	})
	a.mu.Lock()
	if a.genCancel != nil {
		a.genCancel()
		a.genCancel = nil
	}
	a.mu.Unlock()
}

func (a *App) streamers(kind, key string) (func(string), func(int, int)) {
	tok := func(s string) { a.emit("gen:token", GenEvent{Kind: kind, Key: key, Text: s}) }
	var last time.Time
	pre := func(done, total int) {
		if done < total && time.Since(last) < 120*time.Millisecond {
			return
		}
		last = time.Now()
		a.emit("gen:prefill", GenEvent{Kind: kind, Key: key, Done: done, Total: total})
	}
	return tok, pre
}

// StopGeneration cancels the running answer.
func (a *App) StopGeneration() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.genCancel != nil {
		a.genCancel()
	}
}

// Summarize writes and stores a plain-language summary of a policy.
func (a *App) Summarize(id string) (*policy.Summary, error) {
	ctx, err := a.beginGen("summary", id)
	if err != nil {
		return nil, err
	}
	tok, pre := a.streamers("summary", id)
	sum, st, err := a.asst.Summarize(ctx, id, tok, pre)
	a.endGen(&st)
	return sum, err
}

// NewConversation starts a chat (about one policy when policyID is set).
func (a *App) NewConversation(policyID string) assistant.Conversation {
	return *a.asst.NewConversation(a.cfg.Get().State, policyID)
}

// Conversations lists chats.
func (a *App) Conversations() []assistant.Conversation { return a.asst.Conversations() }

// GetConversation returns a chat with its messages.
func (a *App) GetConversation(id string) (*assistant.Conversation, error) {
	c, ok := a.asst.Conversation(id)
	if !ok {
		return nil, errors.New("conversation not found")
	}
	return c, nil
}

// DeleteConversation removes a chat.
func (a *App) DeleteConversation(id string) { a.asst.DeleteConversation(id) }

// Ask sends a question in a conversation and returns the full answer; tokens
// stream as "gen:token" events meanwhile.
func (a *App) Ask(convID, question string) (*assistant.Turn, error) {
	ctx, err := a.beginGen("chat", convID)
	if err != nil {
		return nil, err
	}
	tok, pre := a.streamers("chat", convID)
	turn, err := a.asst.Ask(ctx, convID, question, tok, pre)
	var st *llm.GenStats
	if turn != nil {
		st = turn.Stats
	}
	a.endGen(st)
	return turn, err
}

// ---------------------------------------------------------------------------
// Representatives and letters
// ---------------------------------------------------------------------------

// LookupReps finds the user's representatives (address may be empty).
func (a *App) LookupReps(address string) (*reps.Result, error) {
	s := a.cfg.Get()
	if strings.TrimSpace(address) != s.Address {
		s.Address = strings.TrimSpace(address)
		s.Place = ""
		_ = a.cfg.Save(s)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	r, err := a.reps.Lookup(ctx, s.State, s.Address)
	if err != nil {
		return nil, err
	}
	if r.Districts != nil && r.Districts.State != "" && r.Districts.State != s.State {
		r.Notes = append([]string{fmt.Sprintf("That address is in %s; your feed follows %s. Change the state in Settings to follow it.",
			policy.StateName(r.Districts.State), policy.StateName(s.State))}, r.Notes...)
	}
	a.mu.Lock()
	a.lookup = r
	a.mu.Unlock()
	// keep the city or town, for state bills about it
	if d := r.Districts; d != nil && d.State == s.State && d.Place != "" {
		if cur := a.cfg.Get(); cur.Place != d.Place {
			cur.Place = d.Place
			if a.cfg.Save(cur) == nil && cur.State == "MA" {
				_ = a.refresh([]string{"ma-town"})
			}
		}
	}
	if r.Districts != nil && r.Districts.State != "" {
		// read the state's committees now, so profiles open quickly
		go func(st string) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			_, _ = a.reps.Committees(ctx, st, "", "")
		}(r.Districts.State)
	}
	return r, nil
}

// GetReps returns the last lookup, running a state-level one if none.
func (a *App) GetReps() (*reps.Result, error) {
	a.mu.Lock()
	r := a.lookup
	a.mu.Unlock()
	if r != nil {
		return r, nil
	}
	return a.LookupReps(a.cfg.Get().Address)
}

// LetterDraft is a ready-to-edit email.
type LetterDraft struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// LetterTemplate writes a letter without the model.
func (a *App) LetterTemplate(r assistant.LetterRequest) (LetterDraft, error) {
	p, ok := a.store.Get(r.PolicyID)
	if !ok {
		return LetterDraft{}, errors.New("policy not found")
	}
	a.fillSender(&r)
	return LetterDraft{Subject: assistant.LetterSubject(p, r.Stance), Body: assistant.LetterTemplate(p, r)}, nil
}

func (a *App) fillSender(r *assistant.LetterRequest) {
	s := a.cfg.Get()
	if r.SenderName == "" {
		r.SenderName = s.Name
	}
	if r.SenderAddress == "" {
		r.SenderAddress = s.Address
	}
}

// DraftLetter writes the letter with the local model (streams "letter").
func (a *App) DraftLetter(r assistant.LetterRequest) (LetterDraft, error) {
	p, ok := a.store.Get(r.PolicyID)
	if !ok {
		return LetterDraft{}, errors.New("policy not found")
	}
	a.fillSender(&r)
	ctx, err := a.beginGen("letter", r.PolicyID)
	if err != nil {
		return LetterDraft{}, err
	}
	tok, _ := a.streamers("letter", r.PolicyID)
	body, err := a.asst.DraftLetter(ctx, r, tok)
	a.endGen(nil)
	if err != nil && !errors.Is(err, context.Canceled) {
		return LetterDraft{}, err
	}
	return LetterDraft{Subject: assistant.LetterSubject(p, r.Stance), Body: body}, nil
}

// SendEmail sends through the configured SMTP server.
func (a *App) SendEmail(m mail.Message) error {
	return mail.Send(a.cfg.Get().SMTP, m)
}

// OpenInMailApp opens the message in the system mail client.
func (a *App) OpenInMailApp(m mail.Message) error {
	m = m.Clean()
	if len(m.To) == 0 {
		return errors.New("add at least one recipient")
	}
	wruntime.BrowserOpenURL(a.ctx, mail.MailtoURL(m))
	return nil
}

// KeyCheck is the result of checking an Open States API key.
type KeyCheck struct {
	Status  string `json:"status"` // ok | rejected | unreachable
	Message string `json:"message"`
}

// TestOpenStatesKey checks a key with Open States without saving it.
func (a *App) TestOpenStatesKey(key string) KeyCheck {
	key = strings.TrimSpace(key)
	if key == "" {
		return KeyCheck{"rejected", "Paste the key from your Open States profile page first."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch err := a.agg.F.CheckOpenStatesKey(ctx, key); {
	case err == nil:
		return KeyCheck{"ok", "The key works."}
	case errors.Is(err, sources.ErrKeyRejected):
		return KeyCheck{"rejected", "Open States did not accept this key. Copy it again from your profile page; it is one long string of letters and numbers."}
	case strings.Contains(err.Error(), "HTTP 429"):
		return KeyCheck{"unreachable", "Open States is limiting requests right now, so the key could not be checked. Try again in a minute."}
	default:
		return KeyCheck{"unreachable", "Could not reach Open States to check the key (" + err.Error() + ")."}
	}
}

// OpenURL opens a web link in the default browser.
func (a *App) OpenURL(u string) error {
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") {
		return errors.New("only web links can be opened")
	}
	wruntime.BrowserOpenURL(a.ctx, pu.String())
	return nil
}

// CopyText puts text on the clipboard.
func (a *App) CopyText(s string) error {
	return wruntime.ClipboardSetText(a.ctx, s)
}

// ---------------------------------------------------------------------------
// Custom sources
// ---------------------------------------------------------------------------

// TestFeed fetches a custom source once and returns a preview.
func (a *App) TestFeed(f config.Feed) ([]*policy.Policy, error) {
	if _, err := url.ParseRequestURI(f.URL); err != nil || !(strings.HasPrefix(f.URL, "https://") || strings.HasPrefix(f.URL, "http://")) {
		return nil, errors.New("enter a full http(s) address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	items, err := a.agg.TestFeed(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errors.New("no items found at that address")
	}
	if len(items) > 6 {
		items = items[:6]
	}
	return items, nil
}

// NewFeedID returns an id for a custom source.
func (a *App) NewFeedID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}
