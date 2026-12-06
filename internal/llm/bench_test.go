package llm

import (
	"os"
	"testing"
	"time"
)

// go test ./internal/llm -run TestMatvecBandwidth -v  (needs PW_MODEL)
func TestMatvecBandwidth(t *testing.T) {
	path := os.Getenv("PW_MODEL")
	if path == "" {
		t.Skip("PW_MODEL not set")
	}
	m, err := Load(path, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	w := m.getWork(1)
	x := make([]float32, m.Cfg.NEmbd)
	for i := range x {
		x[i] = float32(i%7) - 3
	}
	w.actD[0].quantize(x)
	run := func(name string, mat *QMat, out []float32) {
		m.matmul(w.actD[:1], 1, mmTask{mat, out})
		const N = 20
		t0 := time.Now()
		for i := 0; i < N; i++ {
			m.matmul(w.actD[:1], 1, mmTask{mat, out})
		}
		el := time.Since(t0) / N
		t.Logf("%-10s kind=%d rows=%d: %v per matvec, %.1f GB/s", name, mat.Kind, mat.Rows, el, float64(mat.Bytes())/el.Seconds()/1e9)
	}
	run("output", m.Out, w.logits)
	L := &m.Layers[0]
	run("ffn_gate", L.Wgate, w.gate)
	run("ffn_up", L.Wup, w.up)
	run("attn_qkv", L.Wqkv, w.qkv)
	// whole-token decode timing
	st := m.NewState()
	m.Forward(st, []int32{1, 2, 3, 4}, true)
	t0 := time.Now()
	for i := 0; i < 20; i++ {
		m.Forward(st, []int32{5}, true)
	}
	el := time.Since(t0) / 20
	t.Logf("decode step: %v (%.1f tok/s), weights %.2f GB -> %.1f GB/s", el, 1/el.Seconds(), float64(m.MemoryBytes())/1e9, float64(m.MemoryBytes())/el.Seconds()/1e9)
}

// go test ./internal/llm -run TestKernelPaths -v  (needs PW_MODEL)
// Decode and prefill speed with the active kernels, the portable kernels
// (the Apple Silicon path) and the reference kernels.
func TestKernelPaths(t *testing.T) {
	path := os.Getenv("PW_MODEL")
	if path == "" {
		t.Skip("PW_MODEL not set")
	}
	savedPortable, savedName := kPortable, kernelName
	savedK1, savedK4 := dotKx1, dotKx4
	savedQ8, savedQ4, savedF, savedF2, savedAx, savedSAx := dotQ8, dotQ4, dotF32, dot2F32, axpyF32, scaleAxpy
	defer func() {
		kPortable, kernelName = savedPortable, savedName
		dotKx1, dotKx4 = savedK1, savedK4
		dotQ8, dotQ4, dotF32, dot2F32, axpyF32, scaleAxpy = savedQ8, savedQ4, savedF, savedF2, savedAx, savedSAx
	}()
	run := func(label string) {
		m, err := Load(path, LoadOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer m.Close()
		st := m.NewState()
		m.Forward(st, []int32{1, 2, 3, 4}, true)
		t0 := time.Now()
		for i := 0; i < 8; i++ {
			m.Forward(st, []int32{5}, true)
		}
		dec := time.Since(t0) / 8
		prompt := make([]int32, 64)
		for i := range prompt {
			prompt[i] = int32(100 + i)
		}
		t1 := time.Now()
		m.Forward(m.NewState(), prompt, true)
		pf := time.Since(t1)
		t.Logf("%-9s decode %6.1f tok/s, prefill %6.1f tok/s", label, 1/dec.Seconds(), 64/pf.Seconds())
	}
	run(kernelName)
	if !savedPortable {
		UsePortableKernels()
		run("portable")
	}
	kPortable = false
	dotKx1, dotKx4 = dotKx1Ref, dotKx4Ref
	run("reference")
}
