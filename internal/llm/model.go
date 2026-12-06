package llm

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

// Config holds model hyper-parameters read from GGUF metadata.
type Config struct {
	Arch      string
	Name      string
	NLayers   int
	NEmbd     int
	NFF       int
	NHead     int
	NHeadKV   int
	HeadDim   int
	RopeDims  int
	RopeTheta float64
	Eps       float32
	CtxTrain  int
	Vocab     int

	// Gated DeltaNet (qwen35 linear-attention layers)
	SSMConv   int // conv kernel size
	SSMKDim   int // key head dim (state size)
	SSMKHeads int // key heads (group count)
	SSMVHeads int // value heads (time step rank)
	SSMVDim   int // value head dim
	FullEvery int // full attention every N layers

	AttnGate bool // q projection carries an output gate (qwen35)
}

// Layer weights. A layer is either full attention or Gated DeltaNet.
type Layer struct {
	Linear bool

	AttnNorm []float32
	PostNorm []float32

	// full attention
	Wq, Wk, Wv, Wo *QMat
	Bq, Bk, Bv     []float32
	QNorm, KNorm   []float32
	kvIndex        int // index into the KV cache

	// gated delta net
	Wqkv, Wz, Walpha, Wbeta, Wout *QMat
	ConvW                         []float32 // [channels][kernel]
	A, DtBias, SSMNorm            []float32
	ssmIndex                      int

	// feed-forward
	Wgate, Wup, Wdown *QMat
}

// Model is a loaded model ready for inference.
type Model struct {
	Cfg    Config
	Tok    *Tokenizer
	Layers []Layer
	Embd   *QMat
	Out    *QMat
	OutNrm []float32
	Pool   *Pool // prompt processing and loading
	DPool  *Pool // single-token generation

	nKV  int // number of attention layers
	nSSM int // number of linear layers

	invFreq   []float32
	wk        *work
	bytes     int64
	LoadTime  time.Duration
	Path      string
	ChatStyle string
}

// LoadOptions configures model loading.
type LoadOptions struct {
	Threads       int // prompt processing threads (0 = all logical CPUs)
	DecodeThreads int // generation threads (0 = automatic)
	Progress      func(done, total int)
}

// Load reads a GGUF model and prepares it for inference.
func Load(path string, opt LoadOptions) (*Model, error) {
	start := time.Now()
	if os.Getenv("PW_KERNELS") == "portable" && kernelName != "portable" {
		UsePortableKernels()
	}
	g, err := OpenGGUF(path)
	if err != nil {
		return nil, err
	}
	defer g.Close()

	arch, _ := g.String("general.architecture")
	switch arch {
	case "qwen35", "qwen3", "qwen2":
	default:
		return nil, fmt.Errorf("unsupported model architecture %q (supported: qwen35, qwen3, qwen2)", arch)
	}
	u := func(k string) int {
		v, _ := g.Uint(arch + "." + k)
		return int(v)
	}
	c := Config{Arch: arch}
	c.Name, _ = g.String("general.name")
	c.NLayers = u("block_count")
	c.NEmbd = u("embedding_length")
	c.NFF = u("feed_forward_length")
	c.NHead = u("attention.head_count")
	c.NHeadKV = u("attention.head_count_kv")
	if c.NHeadKV == 0 {
		c.NHeadKV = c.NHead
	}
	c.HeadDim = u("attention.key_length")
	if c.HeadDim == 0 && c.NHead > 0 {
		c.HeadDim = c.NEmbd / c.NHead
	}
	c.RopeDims = u("rope.dimension_count")
	if c.RopeDims == 0 {
		c.RopeDims = c.HeadDim
	}
	c.RopeTheta, _ = g.Float(arch + ".rope.freq_base")
	if c.RopeTheta == 0 {
		c.RopeTheta = 10000
	}
	eps, _ := g.Float(arch + ".attention.layer_norm_rms_epsilon")
	if eps == 0 {
		eps = 1e-6
	}
	c.Eps = float32(eps)
	c.CtxTrain = u("context_length")
	if arch == "qwen35" {
		c.SSMConv = u("ssm.conv_kernel")
		c.SSMKDim = u("ssm.state_size")
		c.SSMKHeads = u("ssm.group_count")
		c.SSMVHeads = u("ssm.time_step_rank")
		inner := u("ssm.inner_size")
		if c.SSMVHeads > 0 {
			c.SSMVDim = inner / c.SSMVHeads
		}
		c.FullEvery = u("full_attention_interval")
		if c.FullEvery == 0 {
			c.FullEvery = 4
		}
		c.AttnGate = true
	}
	if c.NLayers == 0 || c.NEmbd == 0 || c.NHead == 0 {
		return nil, errors.New("model metadata incomplete")
	}

	tok, err := NewTokenizerFromGGUF(g)
	if err != nil {
		return nil, err
	}
	c.Vocab = tok.VocabSize()

	threads := opt.Threads
	if threads <= 0 {
		threads = DefaultThreads()
	}
	dthreads := opt.DecodeThreads
	if dthreads <= 0 {
		dthreads = DefaultDecodeThreads()
	}
	if dthreads > threads {
		dthreads = threads
	}
	m := &Model{Cfg: c, Tok: tok, Pool: NewPool(threads), DPool: NewPool(dthreads), Path: path, ChatStyle: "chatml"}

	total := len(g.Tensors)
	done := 0
	tick := func() {
		done++
		if opt.Progress != nil {
			opt.Progress(done, total)
		}
	}
	mat := func(name string) (*QMat, error) {
		t, ok := g.Tensors[name]
		if !ok {
			return nil, fmt.Errorf("missing tensor %s", name)
		}
		q, err := newQMat(t, m.Pool)
		if err == nil {
			m.bytes += q.Bytes()
		}
		tick()
		return q, err
	}
	optMat := func(name string) (*QMat, error) {
		if _, ok := g.Tensors[name]; !ok {
			return nil, nil
		}
		return mat(name)
	}
	vec := func(name string, required bool) ([]float32, error) {
		t, ok := g.Tensors[name]
		if !ok {
			if required {
				return nil, fmt.Errorf("missing tensor %s", name)
			}
			return nil, nil
		}
		out := make([]float32, t.Elements())
		if err := dequantize(t.Type, t.Data, out); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		m.bytes += int64(len(out)) * 4
		tick()
		return out, nil
	}

	if m.Embd, err = mat("token_embd.weight"); err != nil {
		return nil, err
	}
	if m.OutNrm, err = vec("output_norm.weight", true); err != nil {
		return nil, err
	}
	if m.Out, err = optMat("output.weight"); err != nil {
		return nil, err
	}
	if m.Out == nil {
		m.Out = m.Embd // tied embeddings
	}

	m.Layers = make([]Layer, c.NLayers)
	for i := 0; i < c.NLayers; i++ {
		L := &m.Layers[i]
		p := fmt.Sprintf("blk.%d.", i)
		if L.AttnNorm, err = vec(p+"attn_norm.weight", true); err != nil {
			return nil, err
		}
		postName := p + "ffn_norm.weight"
		if _, ok := g.Tensors[p+"post_attention_norm.weight"]; ok {
			postName = p + "post_attention_norm.weight"
		}
		if L.PostNorm, err = vec(postName, true); err != nil {
			return nil, err
		}
		_, hasSSM := g.Tensors[p+"ssm_a"]
		if arch == "qwen35" && hasSSM {
			L.Linear = true
			L.ssmIndex = m.nSSM
			m.nSSM++
			if L.Wqkv, err = mat(p + "attn_qkv.weight"); err != nil {
				return nil, err
			}
			if L.Wz, err = mat(p + "attn_gate.weight"); err != nil {
				return nil, err
			}
			if L.Walpha, err = mat(p + "ssm_alpha.weight"); err != nil {
				return nil, err
			}
			if L.Wbeta, err = mat(p + "ssm_beta.weight"); err != nil {
				return nil, err
			}
			if L.Wout, err = mat(p + "ssm_out.weight"); err != nil {
				return nil, err
			}
			if L.ConvW, err = vec(p+"ssm_conv1d.weight", true); err != nil {
				return nil, err
			}
			if L.A, err = vec(p+"ssm_a", true); err != nil {
				return nil, err
			}
			if L.DtBias, err = vec(p+"ssm_dt.bias", true); err != nil {
				return nil, err
			}
			if L.SSMNorm, err = vec(p+"ssm_norm.weight", true); err != nil {
				return nil, err
			}
		} else {
			L.kvIndex = m.nKV
			m.nKV++
			if L.Wq, err = mat(p + "attn_q.weight"); err != nil {
				return nil, err
			}
			if L.Wk, err = mat(p + "attn_k.weight"); err != nil {
				return nil, err
			}
			if L.Wv, err = mat(p + "attn_v.weight"); err != nil {
				return nil, err
			}
			if L.Wo, err = mat(p + "attn_output.weight"); err != nil {
				return nil, err
			}
			if L.QNorm, err = vec(p+"attn_q_norm.weight", false); err != nil {
				return nil, err
			}
			if L.KNorm, err = vec(p+"attn_k_norm.weight", false); err != nil {
				return nil, err
			}
			if L.Bq, err = vec(p+"attn_q.bias", false); err != nil {
				return nil, err
			}
			if L.Bk, err = vec(p+"attn_k.bias", false); err != nil {
				return nil, err
			}
			if L.Bv, err = vec(p+"attn_v.bias", false); err != nil {
				return nil, err
			}
		}
		if L.Wgate, err = mat(p + "ffn_gate.weight"); err != nil {
			return nil, err
		}
		if L.Wup, err = mat(p + "ffn_up.weight"); err != nil {
			return nil, err
		}
		if L.Wdown, err = mat(p + "ffn_down.weight"); err != nil {
			return nil, err
		}
	}

	// sanity checks on shapes
	if m.Embd.Cols != c.NEmbd {
		return nil, fmt.Errorf("embedding width %d != %d", m.Embd.Cols, c.NEmbd)
	}
	for i := range m.Layers {
		L := &m.Layers[i]
		if L.Linear {
			conv := 2*c.SSMKHeads*c.SSMKDim + c.SSMVHeads*c.SSMVDim
			if L.Wqkv.Rows != conv || len(L.ConvW) != conv*c.SSMConv {
				return nil, fmt.Errorf("layer %d: unexpected delta-net shapes", i)
			}
		} else {
			qRows := c.NHead * c.HeadDim
			if L.Wq.Rows == 2*qRows {
				c.AttnGate = true
			} else if L.Wq.Rows == qRows {
				c.AttnGate = false
			} else {
				return nil, fmt.Errorf("layer %d: unexpected q rows %d", i, L.Wq.Rows)
			}
		}
	}
	m.Cfg = c

	half := c.RopeDims / 2
	m.invFreq = make([]float32, half)
	for i := 0; i < half; i++ {
		m.invFreq[i] = float32(math.Pow(c.RopeTheta, -float64(2*i)/float64(c.RopeDims)))
	}
	m.LoadTime = time.Since(start)
	return m, nil
}

// MemoryBytes is the size of the runtime weights.
func (m *Model) MemoryBytes() int64 { return m.bytes }

// Close releases the worker pools.
func (m *Model) Close() {
	m.Pool.Close()
	m.DPool.Close()
}

func (m *Model) pool(B int) *Pool {
	if B == 1 {
		return m.DPool
	}
	return m.Pool
}

// Describe returns a one-line summary of the model.
func (m *Model) Describe() string {
	c := m.Cfg
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %d layers, d=%d, ff=%d, heads=%d/%d, vocab=%d", c.Name, c.Arch, c.NLayers, c.NEmbd, c.NFF, c.NHead, c.NHeadKV, c.Vocab)
	if m.nSSM > 0 {
		fmt.Fprintf(&b, ", %d delta-net + %d attention layers", m.nSSM, m.nKV)
	}
	fmt.Fprintf(&b, ", %.2f GB weights, kernels=%s, threads=%d/%d", float64(m.bytes)/1e9, KernelName(), m.Pool.Threads(), m.DPool.Threads())
	return b.String()
}
