package llm

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// Pool is a fixed set of worker goroutines used for data-parallel loops.
//
// A decode step issues ~150 short parallel regions, so waking sleeping
// threads through the OS scheduler for each one would cost more than the
// work itself. Workers therefore spin on a generation counter for a short
// while after each region and only park on a condition variable when the
// pool has been idle for longer.
type Pool struct {
	n      int
	gen    atomic.Uint64
	cur    atomic.Pointer[poolJob]
	mu     sync.Mutex
	cond   *sync.Cond
	closed atomic.Bool
	sleepy atomic.Int32
}

type poolJob struct {
	next    atomic.Int64
	pending atomic.Int32
	n       int64
	grain   int64
	fn      func(lo, hi int)
}

func (j *poolJob) run() {
	for {
		lo := j.next.Add(j.grain) - j.grain
		if lo >= j.n {
			return
		}
		hi := lo + j.grain
		if hi > j.n {
			hi = j.n
		}
		j.fn(int(lo), int(hi))
	}
}

// DefaultThreads is the thread count for compute-bound work (loading and
// prompt processing): every logical CPU.
func DefaultThreads() int {
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	return n
}

// DefaultDecodeThreads is the thread count for token-by-token generation.
// With the AVX2 kernels generation is bound by memory bandwidth: past a few
// cores, extra threads only add synchronisation cost and contend for the
// memory controller. The portable kernels are bound by arithmetic, so they
// get every physical core.
func DefaultDecodeThreads() int {
	n := runtime.NumCPU()
	phys := n
	if n >= 8 && runtime.GOARCH == "amd64" {
		phys = n / 2 // assume SMT siblings; Apple Silicon has none
	}
	if kPortable {
		return max(phys, 1)
	}
	d := phys * 2 / 3
	if d < 4 {
		d = 4
	}
	if d > phys {
		d = phys
	}
	if d < 1 {
		d = 1
	}
	return d
}

const spinIterations = 200000

// NewPool creates a pool running loops n-way.
func NewPool(n int) *Pool {
	if n < 1 {
		n = 1
	}
	p := &Pool{n: n}
	p.cond = sync.NewCond(&p.mu)
	for i := 0; i < n-1; i++ {
		go p.worker()
	}
	return p
}

func (p *Pool) worker() {
	seen := p.gen.Load()
	for {
		spins := 0
		for {
			g := p.gen.Load()
			if g != seen {
				seen = g
				break
			}
			if p.closed.Load() {
				return
			}
			spins++
			if spins < spinIterations {
				continue
			}
			if spins < spinIterations+64 {
				runtime.Gosched()
				continue
			}
			p.mu.Lock()
			p.sleepy.Add(1)
			for p.gen.Load() == seen && !p.closed.Load() {
				p.cond.Wait()
			}
			p.sleepy.Add(-1)
			p.mu.Unlock()
		}
		if j := p.cur.Load(); j != nil {
			j.run()
			j.pending.Add(-1)
		}
	}
}

// Threads returns the parallelism of the pool.
func (p *Pool) Threads() int { return p.n }

// For runs fn over [0,n) in chunks of grain items, in parallel. It must not
// be called concurrently from several goroutines.
func (p *Pool) For(n, grain int, fn func(lo, hi int)) {
	if n <= 0 {
		return
	}
	if grain < 1 {
		grain = 1
	}
	if p.n == 1 || n <= grain {
		fn(0, n)
		return
	}
	j := &poolJob{n: int64(n), grain: int64(grain), fn: fn}
	j.pending.Store(int32(p.n - 1))
	p.cur.Store(j)
	p.gen.Add(1)
	if p.sleepy.Load() > 0 {
		p.mu.Lock()
		p.cond.Broadcast()
		p.mu.Unlock()
	}
	j.run()
	for spins := 0; j.pending.Load() > 0; spins++ {
		if spins > 1000 {
			runtime.Gosched()
		}
	}
}

// Close stops the workers.
func (p *Pool) Close() {
	p.closed.Store(true)
	p.mu.Lock()
	p.cond.Broadcast()
	p.mu.Unlock()
}
