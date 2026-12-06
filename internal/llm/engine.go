package llm

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// Engine serialises access to a model and keeps a few sequence states alive
// so that follow-up questions and repeated system prompts are not processed
// twice. Every state remembers the exact tokens behind its KV cache; a new
// prompt continues the state whose history is the longest prefix of it, and
// fresh states copy a shared prefix (for example the system prompt) from a
// sibling instead of recomputing it.
type Engine struct {
	mu         sync.Mutex
	m          *Model
	slots      []*slot
	MaxSlots   int
	MaxContext int
}

type slot struct {
	st    *State
	snaps []*Snapshot
	used  time.Time
}

// NewEngine wraps a loaded model.
func NewEngine(m *Model) *Engine {
	return &Engine{m: m, MaxSlots: 3, MaxContext: 16384}
}

// Model returns the underlying model.
func (e *Engine) Model() *Model { return e.m }

// Close releases the model.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.m.Close()
	e.slots = nil
}

// GenOptions configures a generation.
type GenOptions struct {
	MaxTokens int
	Sampler   SamplerParams
	OnPrefill func(done, total int)
	OnToken   func(piece string)
	Stop      []string
	// Checkpoint snapshots the state after the prompt so a regenerated answer
	// starts instantly.
	Checkpoint bool
}

// GenStats describes a finished generation.
type GenStats struct {
	PromptTokens    int           `json:"promptTokens"`
	CachedTokens    int           `json:"cachedTokens"`
	GeneratedTokens int           `json:"generatedTokens"`
	PrefillTime     time.Duration `json:"prefillTime"`
	GenTime         time.Duration `json:"genTime"`
	PrefillTPS      float64       `json:"prefillTps"`
	GenTPS          float64       `json:"genTps"`
	StopReason      string        `json:"stopReason"`
}

// ErrContextFull is returned when a prompt does not fit the context window.
var ErrContextFull = errors.New("prompt is longer than the context window")

func commonPrefix(a, b []int32) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

// prepare selects (or builds) a state whose history is a prefix of prompt.
// It returns the slot and how many prompt tokens are already processed.
func (e *Engine) prepare(prompt []int32) (*slot, int) {
	var best *slot
	var bestSnap *Snapshot
	bestLen := -1
	for _, s := range e.slots {
		if n := len(s.st.Tokens); n <= len(prompt) && commonPrefix(s.st.Tokens, prompt) == n && n > bestLen {
			best, bestSnap, bestLen = s, nil, n
		}
		for _, sn := range s.snaps {
			if sn.Pos <= len(prompt) && sn.Pos > bestLen && commonPrefix(sn.Tokens, prompt) == sn.Pos && s.st.CanRestore(sn) {
				best, bestSnap, bestLen = s, sn, sn.Pos
			}
		}
	}
	if best != nil && bestLen > 0 {
		if bestSnap != nil {
			// Restoring rewinds this slot; keep its longer history only if
			// another slot is free to take the new branch.
			if len(best.st.Tokens) > bestLen && len(e.slots) < e.MaxSlots {
				ns := e.newSlot()
				ns.st.copyPrefix(best.st, bestSnap)
				ns.snaps = []*Snapshot{bestSnap}
				best = ns
			} else {
				best.st.Restore(bestSnap)
			}
		}
		best.used = time.Now()
		return best, bestLen
	}
	// nothing reusable: recycle the least recently used slot
	var s *slot
	if len(e.slots) < e.MaxSlots {
		s = e.newSlot()
	} else {
		s = e.slots[0]
		for _, c := range e.slots {
			if c.used.Before(s.used) {
				s = c
			}
		}
		s.st.Reset()
		s.snaps = nil
	}
	s.used = time.Now()
	return s, 0
}

func (e *Engine) newSlot() *slot {
	s := &slot{st: e.m.NewState(), used: time.Now()}
	e.slots = append(e.slots, s)
	return s
}

// copyPrefix makes s hold src's KV for the snapshot prefix plus the snapshot's
// recurrent state.
func (s *State) copyPrefix(src *State, sn *Snapshot) {
	s.Reset()
	s.ensure(sn.Pos + 1)
	kd := s.kvDim()
	for i := range s.K {
		copy(s.K[i][:sn.Pos*kd], src.K[i][:sn.Pos*kd])
		copy(s.V[i][:sn.Pos*kd], src.V[i][:sn.Pos*kd])
	}
	s.Restore(sn)
}

// Prefix processes tokens and keeps a snapshot at the end so later prompts
// starting with them (a shared system prompt) skip the work.
func (e *Engine) Prefix(ctx context.Context, tokens []int32) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, done := e.prepare(tokens)
	if err := e.feed(ctx, s, tokens[done:], nil, len(tokens)); err != nil {
		return err
	}
	e.addSnap(s)
	return nil
}

func (e *Engine) addSnap(s *slot) {
	for _, sn := range s.snaps {
		if sn.Pos == s.st.Pos {
			return
		}
	}
	s.snaps = append(s.snaps, s.st.Snapshot())
	if len(s.snaps) > 4 {
		s.snaps = s.snaps[1:]
	}
}

// feed runs prompt tokens through the model in batches with progress.
func (e *Engine) feed(ctx context.Context, s *slot, toks []int32, onProgress func(int, int), total int) error {
	base := total - len(toks)
	for len(toks) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := len(toks)
		if n > MaxBatch {
			n = MaxBatch
		}
		e.m.Forward(s.st, toks[:n], false)
		toks = toks[n:]
		if onProgress != nil {
			onProgress(total-len(toks)-base, total-base)
		}
	}
	return nil
}

// Generate continues prompt and streams the reply. The prompt must already
// contain the assistant header.
func (e *Engine) Generate(ctx context.Context, prompt []int32, opt GenOptions) (string, []int32, GenStats, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var st GenStats
	st.PromptTokens = len(prompt)
	if opt.MaxTokens <= 0 {
		opt.MaxTokens = 512
	}
	if len(prompt)+opt.MaxTokens > e.MaxContext {
		if len(prompt) >= e.MaxContext-16 {
			return "", nil, st, ErrContextFull
		}
		opt.MaxTokens = e.MaxContext - len(prompt)
	}
	if len(prompt) == 0 {
		return "", nil, st, errors.New("empty prompt")
	}
	// The last prompt token is always recomputed to obtain logits, so look for
	// a cached state covering everything before it.
	head := prompt[:len(prompt)-1]
	s, done := e.prepare(head)
	st.CachedTokens = done
	t0 := time.Now()
	if done < len(head) {
		if err := e.feed(ctx, s, head[done:], opt.OnPrefill, len(head)); err != nil {
			return "", nil, st, err
		}
	}
	if opt.Checkpoint {
		e.addSnap(s)
	}
	logits := e.m.Forward(s.st, prompt[len(prompt)-1:], true)
	st.PrefillTime = time.Since(t0)
	if n := len(prompt) - done; n > 0 && st.PrefillTime > 0 {
		st.PrefillTPS = float64(n) / st.PrefillTime.Seconds()
	}
	if opt.OnPrefill != nil {
		opt.OnPrefill(len(prompt), len(prompt))
	}

	sampler := NewSampler(opt.Sampler)
	dec := e.m.Tok.NewStreamDecoder()
	var gen []int32
	var text strings.Builder
	t1 := time.Now()
	st.StopReason = "length"
	for len(gen) < opt.MaxTokens {
		if ctx.Err() != nil {
			st.StopReason = "cancelled"
			break
		}
		tok := sampler.Sample(logits, gen)
		if e.m.Tok.EOG[tok] {
			st.StopReason = "stop"
			break
		}
		gen = append(gen, tok)
		piece := dec.Push(tok)
		if piece != "" {
			text.WriteString(piece)
			if opt.OnToken != nil {
				opt.OnToken(piece)
			}
		}
		if stopHit(text.String(), opt.Stop) {
			st.StopReason = "stop"
			break
		}
		logits = e.m.Forward(s.st, []int32{tok}, true)
	}
	if tail := dec.Flush(); tail != "" {
		text.WriteString(tail)
		if opt.OnToken != nil {
			opt.OnToken(tail)
		}
	}
	st.GenTime = time.Since(t1)
	st.GeneratedTokens = len(gen)
	if st.GenTime > 0 && len(gen) > 0 {
		st.GenTPS = float64(len(gen)) / st.GenTime.Seconds()
	}
	out := text.String()
	for _, sw := range opt.Stop {
		if i := strings.Index(out, sw); i >= 0 {
			out = out[:i]
		}
	}
	return out, gen, st, nil
}

func stopHit(s string, stops []string) bool {
	for _, sw := range stops {
		if sw != "" && strings.Contains(s, sw) {
			return true
		}
	}
	return false
}
