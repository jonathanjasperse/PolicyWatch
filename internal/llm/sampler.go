package llm

import (
	"container/heap"
	"math"
	"math/rand"
	"sort"
)

// SamplerParams controls token selection.
type SamplerParams struct {
	Temperature     float32 `json:"temperature"`
	TopK            int     `json:"topK"`
	TopP            float32 `json:"topP"`
	MinP            float32 `json:"minP"`
	RepeatPenalty   float32 `json:"repeatPenalty"`
	PresencePenalty float32 `json:"presencePenalty"`
	RepeatLastN     int     `json:"repeatLastN"`
	Seed            int64   `json:"seed"`
}

// DefaultSampler returns the settings recommended for Qwen in non-thinking mode.
func DefaultSampler() SamplerParams {
	return SamplerParams{Temperature: 0.7, TopK: 20, TopP: 0.8, MinP: 0, RepeatPenalty: 1.05, PresencePenalty: 0.3, RepeatLastN: 256}
}

type cand struct {
	id int32
	l  float32
}

type candHeap []cand

func (h candHeap) Len() int           { return len(h) }
func (h candHeap) Less(i, j int) bool { return h[i].l < h[j].l }
func (h candHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *candHeap) Push(x any)        { *h = append(*h, x.(cand)) }
func (h *candHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// Sampler picks tokens from logits.
type Sampler struct {
	P    SamplerParams
	rng  *rand.Rand
	heap candHeap
	seen map[int32]int
}

// NewSampler creates a sampler.
func NewSampler(p SamplerParams) *Sampler {
	seed := p.Seed
	if seed == 0 {
		seed = rand.Int63()
	}
	return &Sampler{P: p, rng: rand.New(rand.NewSource(seed)), seen: map[int32]int{}}
}

// Sample chooses the next token. recent holds previously generated tokens and
// is used for repetition penalties. logits may be modified.
func (s *Sampler) Sample(logits []float32, recent []int32) int32 {
	p := s.P
	if (p.RepeatPenalty != 0 && p.RepeatPenalty != 1) || p.PresencePenalty != 0 {
		n := p.RepeatLastN
		if n <= 0 || n > len(recent) {
			n = len(recent)
		}
		clear(s.seen)
		for _, t := range recent[len(recent)-n:] {
			s.seen[t]++
		}
		for t := range s.seen {
			if int(t) >= len(logits) {
				continue
			}
			l := logits[t]
			if p.RepeatPenalty > 0 && p.RepeatPenalty != 1 {
				if l > 0 {
					l /= p.RepeatPenalty
				} else {
					l *= p.RepeatPenalty
				}
			}
			l -= p.PresencePenalty
			logits[t] = l
		}
	}
	if p.Temperature <= 0 {
		best := int32(0)
		for i, l := range logits {
			if l > logits[best] {
				best = int32(i)
			}
		}
		return best
	}
	k := p.TopK
	if k <= 0 || k > 256 {
		k = 256
	}
	s.heap = s.heap[:0]
	for i, l := range logits {
		if len(s.heap) < k {
			heap.Push(&s.heap, cand{int32(i), l})
		} else if l > s.heap[0].l {
			s.heap[0] = cand{int32(i), l}
			heap.Fix(&s.heap, 0)
		}
	}
	cs := append([]cand(nil), s.heap...)
	sort.Slice(cs, func(a, b int) bool { return cs[a].l > cs[b].l })
	mx := cs[0].l
	probs := make([]float64, len(cs))
	var sum float64
	for i, c := range cs {
		probs[i] = math.Exp(float64((c.l - mx) / p.Temperature))
		sum += probs[i]
	}
	cut := len(cs)
	var cum float64
	for i := range probs {
		probs[i] /= sum
		if p.MinP > 0 && probs[i] < float64(p.MinP)*probs[0] {
			cut = i
			break
		}
		cum += probs[i]
		if p.TopP > 0 && p.TopP < 1 && cum >= float64(p.TopP) {
			cut = i + 1
			break
		}
	}
	if cut < 1 {
		cut = 1
	}
	var tot float64
	for i := 0; i < cut; i++ {
		tot += probs[i]
	}
	r := s.rng.Float64() * tot
	for i := 0; i < cut; i++ {
		r -= probs[i]
		if r <= 0 {
			return cs[i].id
		}
	}
	return cs[cut-1].id
}
