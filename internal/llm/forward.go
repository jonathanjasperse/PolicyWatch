package llm

import (
	"math"
)

// MaxBatch is the number of prompt tokens processed together. Batching lets
// every weight row be reused across tokens while it sits in cache, which turns
// prompt processing from memory-bound into compute-bound.
const MaxBatch = 64

// State is the per-sequence inference state: a KV cache for attention layers
// and convolution + recurrent states for Gated DeltaNet layers.
type State struct {
	m      *Model
	Pos    int
	Tokens []int32
	K, V   [][]float32
	capTok int
	Conv   [][]float32
	SSM    [][]float32
}

// NewState allocates an empty sequence state.
func (m *Model) NewState() *State {
	c := m.Cfg
	s := &State{m: m}
	s.K = make([][]float32, m.nKV)
	s.V = make([][]float32, m.nKV)
	s.Conv = make([][]float32, m.nSSM)
	s.SSM = make([][]float32, m.nSSM)
	channels := 2*c.SSMKHeads*c.SSMKDim + c.SSMVHeads*c.SSMVDim
	for i := 0; i < m.nSSM; i++ {
		s.Conv[i] = make([]float32, channels*(c.SSMConv-1))
		s.SSM[i] = make([]float32, c.SSMVHeads*c.SSMVDim*c.SSMKDim)
	}
	return s
}

func (s *State) kvDim() int { return s.m.Cfg.NHeadKV * s.m.Cfg.HeadDim }

func (s *State) ensure(n int) {
	if n <= s.capTok {
		return
	}
	nc := s.capTok * 2
	if nc < 512 {
		nc = 512
	}
	for nc < n {
		nc *= 2
	}
	kd := s.kvDim()
	for i := range s.K {
		k := make([]float32, nc*kd)
		v := make([]float32, nc*kd)
		copy(k, s.K[i][:s.Pos*kd])
		copy(v, s.V[i][:s.Pos*kd])
		s.K[i], s.V[i] = k, v
	}
	s.capTok = nc
}

// Reset clears the sequence.
func (s *State) Reset() {
	s.Pos = 0
	s.Tokens = s.Tokens[:0]
	for i := range s.Conv {
		clear(s.Conv[i])
		clear(s.SSM[i])
	}
}

// Snapshot captures the recurrent part of the state at the current position.
// KV entries are not copied: they stay valid as long as the state's token
// history still begins with the snapshot's tokens.
type Snapshot struct {
	Pos    int
	Tokens []int32
	Conv   [][]float32
	SSM    [][]float32
}

// Snapshot copies the current state.
func (s *State) Snapshot() *Snapshot {
	sn := &Snapshot{Pos: s.Pos, Tokens: append([]int32(nil), s.Tokens...)}
	sn.Conv = make([][]float32, len(s.Conv))
	sn.SSM = make([][]float32, len(s.SSM))
	for i := range s.Conv {
		sn.Conv[i] = append([]float32(nil), s.Conv[i]...)
		sn.SSM[i] = append([]float32(nil), s.SSM[i]...)
	}
	return sn
}

// CanRestore reports whether the snapshot is consistent with the KV cache.
func (s *State) CanRestore(sn *Snapshot) bool {
	if sn == nil || sn.Pos > s.Pos || sn.Pos > len(s.Tokens) {
		return false
	}
	for i := 0; i < sn.Pos; i++ {
		if s.Tokens[i] != sn.Tokens[i] {
			return false
		}
	}
	return true
}

// Restore rewinds the state to the snapshot. Call CanRestore first.
func (s *State) Restore(sn *Snapshot) {
	s.Pos = sn.Pos
	s.Tokens = append(s.Tokens[:0], sn.Tokens...)
	for i := range s.Conv {
		copy(s.Conv[i], sn.Conv[i])
		copy(s.SSM[i], sn.SSM[i])
	}
}

// RewindTo truncates an attention-only state to n tokens. Models with
// recurrent layers cannot rewind without a snapshot; it reports false then.
func (s *State) RewindTo(n int) bool {
	if n > s.Pos {
		return false
	}
	if len(s.Conv) > 0 && n != s.Pos {
		return false
	}
	s.Pos = n
	s.Tokens = s.Tokens[:n]
	return true
}

type work struct {
	B                      int
	x, h, proj             []float32
	actD, actF             []*QAct
	qkv, z, alpha, beta, o []float32
	q, k, v                []float32
	gate, up               []float32
	last                   []float32
	logits                 []float32
}

func (m *Model) getWork(B int) *work {
	if m.wk != nil && m.wk.B >= B {
		return m.wk
	}
	c := m.Cfg
	d := c.NEmbd
	w := &work{B: B}
	w.x = make([]float32, B*d)
	w.h = make([]float32, B*d)
	w.proj = make([]float32, B*d)
	inner := c.NFF
	if v := c.NHead * c.HeadDim; v > inner {
		inner = v
	}
	if v := c.SSMVHeads * c.SSMVDim; v > inner {
		inner = v
	}
	if d > inner {
		inner = d
	}
	w.actD = newActBatch(B, d).acts
	w.actF = newActBatch(B, inner).acts
	if m.nSSM > 0 {
		conv := 2*c.SSMKHeads*c.SSMKDim + c.SSMVHeads*c.SSMVDim
		vt := c.SSMVHeads * c.SSMVDim
		w.qkv = make([]float32, B*conv)
		w.z = make([]float32, B*vt)
		w.alpha = make([]float32, B*c.SSMVHeads)
		w.beta = make([]float32, B*c.SSMVHeads)
	}
	qr := c.NHead * c.HeadDim
	if c.AttnGate {
		qr *= 2
	}
	w.q = make([]float32, B*qr)
	w.k = make([]float32, B*c.NHeadKV*c.HeadDim)
	w.v = make([]float32, B*c.NHeadKV*c.HeadDim)
	w.o = make([]float32, B*inner)
	w.gate = make([]float32, B*c.NFF)
	w.up = make([]float32, B*c.NFF)
	w.last = make([]float32, d)
	w.logits = make([]float32, c.Vocab)
	m.wk = w
	return w
}

type mmTask struct {
	w   *QMat
	out []float32 // [B][w.Rows]
}

// matmul computes, for every task, out[b*rows+r] = W[r]·act[b], spreading
// the union of all rows over the worker pool in one parallel region.
func (m *Model) matmul(acts []*QAct, B int, tasks ...mmTask) {
	total := 0
	for _, t := range tasks {
		total += t.w.Rows
	}
	pool := m.pool(B)
	threads := pool.Threads()
	grain := total / (threads * 6)
	if grain < 8 {
		grain = 8
	}
	grain = (grain + 7) &^ 7
	pool.For(total, grain, func(lo, hi int) {
		var tmp [4]float32
		base := 0
		for _, t := range tasks {
			rows := t.w.Rows
			s, e := lo, hi
			if s < base {
				s = base
			}
			if e > base+rows {
				e = base + rows
			}
			kq := t.w.Kind >= kindK4
			for r := s; r < e; r++ {
				rr := r - base
				b := 0
				if kq {
					// four tokens share each unpacked weight block
					for ; b+4 <= B; b += 4 {
						dotKx4(t.w, rr, acts[b:b+4], tmp[:])
						t.out[b*rows+rr] = tmp[0]
						t.out[(b+1)*rows+rr] = tmp[1]
						t.out[(b+2)*rows+rr] = tmp[2]
						t.out[(b+3)*rows+rr] = tmp[3]
					}
				}
				for ; b < B; b++ {
					t.out[b*rows+rr] = t.w.dotRow(rr, acts[b])
				}
			}
			base += rows
		}
	})
}

func (m *Model) quantizeRows(acts []*QAct, src []float32, B, n int) {
	if B == 1 {
		acts[0].quantize(src[:n])
		return
	}
	m.pool(B).For(B, 1, func(lo, hi int) {
		for b := lo; b < hi; b++ {
			acts[b].quantize(src[b*n : (b+1)*n])
		}
	})
}

// Forward feeds tokens into the state and returns the logits of the last
// token when wantLogits is set. The returned slice is reused by later calls.
func (m *Model) Forward(s *State, tokens []int32, wantLogits bool) []float32 {
	var logits []float32
	for len(tokens) > 0 {
		n := len(tokens)
		if n > MaxBatch {
			n = MaxBatch
		}
		last := n == len(tokens)
		logits = m.forwardBatch(s, tokens[:n], wantLogits && last)
		tokens = tokens[n:]
	}
	return logits
}

func (m *Model) forwardBatch(s *State, tokens []int32, wantLogits bool) []float32 {
	c := m.Cfg
	B := len(tokens)
	d := c.NEmbd
	w := m.getWork(MaxBatch)
	s.ensure(s.Pos + B)

	for b, t := range tokens {
		m.Embd.RowF32(int(t), w.x[b*d:(b+1)*d])
	}

	for li := range m.Layers {
		L := &m.Layers[li]
		for b := 0; b < B; b++ {
			rmsNorm(w.h[b*d:(b+1)*d], w.x[b*d:(b+1)*d], L.AttnNorm, c.Eps)
		}
		m.quantizeRows(w.actD, w.h, B, d)
		if L.Linear {
			m.deltaNet(s, L, w, B)
		} else {
			m.attention(s, L, w, B)
		}
		for i := 0; i < B*d; i++ {
			w.x[i] += w.proj[i]
		}

		// feed-forward
		for b := 0; b < B; b++ {
			rmsNorm(w.h[b*d:(b+1)*d], w.x[b*d:(b+1)*d], L.PostNorm, c.Eps)
		}
		m.quantizeRows(w.actD, w.h, B, d)
		ff := c.NFF
		m.matmul(w.actD, B, mmTask{L.Wgate, w.gate}, mmTask{L.Wup, w.up})
		for i := 0; i < B*ff; i++ {
			w.gate[i] = silu(w.gate[i]) * w.up[i]
		}
		m.quantizeRows(w.actF, w.gate, B, ff)
		m.matmul(w.actF, B, mmTask{L.Wdown, w.proj})
		for i := 0; i < B*d; i++ {
			w.x[i] += w.proj[i]
		}
	}

	s.Pos += B
	s.Tokens = append(s.Tokens, tokens...)
	if !wantLogits {
		return nil
	}
	rmsNorm(w.last, w.x[(B-1)*d:B*d], m.OutNrm, c.Eps)
	w.actD[0].quantize(w.last)
	m.matmul(w.actD[:1], 1, mmTask{m.Out, w.logits})
	return w.logits
}

// deltaNet runs a Gated DeltaNet (linear attention) block for B tokens.
// Input: quantized normed hidden states in w.actD. Output: w.proj.
func (m *Model) deltaNet(s *State, L *Layer, w *work, B int) {
	c := m.Cfg
	nk, nv := c.SSMKHeads, c.SSMVHeads
	dk, dv := c.SSMKDim, c.SSMVDim
	keyDim := nk * dk
	vt := nv * dv
	channels := 2*keyDim + vt
	K := c.SSMConv

	m.matmul(w.actD, B,
		mmTask{L.Wqkv, w.qkv}, mmTask{L.Wz, w.z},
		mmTask{L.Walpha, w.alpha}, mmTask{L.Wbeta, w.beta})

	// depthwise causal convolution + SiLU, sequential in time per channel
	conv := s.Conv[L.ssmIndex]
	convGrain := 256
	if B == 1 {
		convGrain = channels // too little work to be worth a parallel region
	}
	m.pool(B).For(channels, convGrain, func(lo, hi int) {
		for ch := lo; ch < hi; ch++ {
			wt := L.ConvW[ch*K : (ch+1)*K]
			st := conv[ch*(K-1) : (ch+1)*(K-1)]
			for b := 0; b < B; b++ {
				in := w.qkv[b*channels+ch]
				y := wt[K-1] * in
				for j := 0; j < K-1; j++ {
					y += wt[j] * st[j]
				}
				copy(st, st[1:])
				st[K-2] = in
				w.qkv[b*channels+ch] = silu(y)
			}
		}
	})

	// L2-normalise q and k once per key head (shared by rep value heads).
	scale := float32(1 / math.Sqrt(float64(dk)))
	m.pool(B).For(B*nk, 2*nk, func(lo, hi int) {
		for t := lo; t < hi; t++ {
			b, kh := t/nk, t%nk
			row := w.qkv[b*channels : (b+1)*channels]
			q := row[kh*dk : (kh+1)*dk]
			k := row[keyDim+kh*dk : keyDim+(kh+1)*dk]
			l2Norm(q, 1e-6)
			l2Norm(k, 1e-6)
			for i := range q {
				q[i] *= scale
			}
		}
	})

	ssm := s.SSM[L.ssmIndex]
	rep := nv / nk
	m.pool(B).For(nv, 1, func(lo, hi int) {
		for h := lo; h < hi; h++ {
			kh := h / rep
			S := ssm[h*dv*dk : (h+1)*dv*dk]
			for b := 0; b < B; b++ {
				row := w.qkv[b*channels : (b+1)*channels]
				q := row[kh*dk : (kh+1)*dk]
				k := row[keyDim+kh*dk : keyDim+(kh+1)*dk]
				v := row[2*keyDim+h*dv : 2*keyDim+(h+1)*dv]
				beta := sigmoid(w.beta[b*nv+h])
				g := L.A[h] * softplus(w.alpha[b*nv+h]+L.DtBias[h])
				decay := float32(math.Exp(float64(g)))
				kq := dotF32(k, q)
				o := w.o[b*vt+h*dv : b*vt+(h+1)*dv]
				for j := 0; j < dv; j++ {
					Sj := S[j*dk : (j+1)*dk]
					kv, qv := dot2F32(Sj, k, q)
					delta := (v[j] - decay*kv) * beta
					scaleAxpy(decay, delta, k, Sj)
					o[j] = decay*qv + delta*kq
				}
				// gated RMS norm
				z := w.z[b*vt+h*dv : b*vt+(h+1)*dv]
				rmsNorm(o, o, L.SSMNorm, c.Eps)
				for j := range o {
					o[j] *= silu(z[j])
				}
			}
		}
	})

	m.quantizeRows(w.actF, w.o, B, vt)
	m.matmul(w.actF, B, mmTask{L.Wout, w.proj})
}

// attention runs a full (optionally gated) attention block for B tokens.
func (m *Model) attention(s *State, L *Layer, w *work, B int) {
	c := m.Cfg
	hd := c.HeadDim
	nh, nkv := c.NHead, c.NHeadKV
	kd := nkv * hd
	qStride := nh * hd
	if c.AttnGate {
		qStride *= 2
	}
	m.matmul(w.actD, B, mmTask{L.Wq, w.q}, mmTask{L.Wk, w.k}, mmTask{L.Wv, w.v})

	Kc := s.K[L.kvIndex]
	Vc := s.V[L.kvIndex]
	half := c.RopeDims / 2
	for b := 0; b < B; b++ {
		pos := s.Pos + b
		qrow := w.q[b*qStride : (b+1)*qStride]
		krow := w.k[b*kd : (b+1)*kd]
		vrow := w.v[b*kd : (b+1)*kd]
		if L.Bq != nil {
			for i := range qrow {
				qrow[i] += L.Bq[i]
			}
			for i := range krow {
				krow[i] += L.Bk[i]
				vrow[i] += L.Bv[i]
			}
		}
		for h := 0; h < nh; h++ {
			var qh []float32
			if c.AttnGate {
				qh = qrow[h*2*hd : h*2*hd+hd]
			} else {
				qh = qrow[h*hd : (h+1)*hd]
			}
			if L.QNorm != nil {
				rmsNorm(qh, qh, L.QNorm, c.Eps)
			}
			m.rope(qh, pos, half)
		}
		for h := 0; h < nkv; h++ {
			kh := krow[h*hd : (h+1)*hd]
			if L.KNorm != nil {
				rmsNorm(kh, kh, L.KNorm, c.Eps)
			}
			m.rope(kh, pos, half)
		}
		copy(Kc[pos*kd:(pos+1)*kd], krow)
		copy(Vc[pos*kd:(pos+1)*kd], vrow)
	}

	scale := float32(1 / math.Sqrt(float64(hd)))
	group := nh / nkv
	out := w.o
	attnGrain := 1
	if B == 1 && s.Pos < 192 {
		attnGrain = nh // short context: a parallel region costs more than the work
	}
	m.pool(B).For(B*nh, attnGrain, func(lo, hi int) {
		for task := lo; task < hi; task++ {
			b, h := task/nh, task%nh
			pos := s.Pos + b
			kvh := h / group
			var qh, gate []float32
			if c.AttnGate {
				qh = w.q[b*qStride+h*2*hd : b*qStride+h*2*hd+hd]
				gate = w.q[b*qStride+h*2*hd+hd : b*qStride+(h+1)*2*hd]
			} else {
				qh = w.q[b*qStride+h*hd : b*qStride+(h+1)*hd]
			}
			o := out[b*nh*hd+h*hd : b*nh*hd+(h+1)*hd]
			clear(o)
			mx := float32(math.Inf(-1))
			var sum float32
			for j := 0; j <= pos; j++ {
				kj := Kc[j*kd+kvh*hd : j*kd+(kvh+1)*hd]
				sc := dotF32(qh, kj) * scale
				vj := Vc[j*kd+kvh*hd : j*kd+(kvh+1)*hd]
				if sc > mx {
					corr := float32(math.Exp(float64(mx - sc)))
					sum = sum*corr + 1
					scaleAxpy(corr, 1, vj, o)
					mx = sc
				} else {
					p := float32(math.Exp(float64(sc - mx)))
					sum += p
					axpyF32(p, vj, o)
				}
			}
			inv := 1 / sum
			for i := range o {
				o[i] *= inv
			}
			if gate != nil {
				for i := range o {
					o[i] *= sigmoid(gate[i])
				}
			}
		}
	})
	m.quantizeRows(w.actF, w.o, B, nh*hd)
	m.matmul(w.actF, B, mmTask{L.Wo, w.proj})
}

// rope applies NEOX-style rotary embedding to the first 2*half dims of x.
func (m *Model) rope(x []float32, pos int, half int) {
	for i := 0; i < half; i++ {
		ang := float64(pos) * float64(m.invFreq[i])
		sn, cs := math.Sincos(ang)
		x0, x1 := x[i], x[i+half]
		x[i] = x0*float32(cs) - x1*float32(sn)
		x[i+half] = x0*float32(sn) + x1*float32(cs)
	}
}
