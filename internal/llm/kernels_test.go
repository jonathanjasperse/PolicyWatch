package llm

import (
	"math"
	"math/rand"
	"testing"
)

func randF32(r *rand.Rand, n int) []float32 {
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(r.NormFloat64())
	}
	return x
}

func close32(a, b float32, tol float64) bool {
	d := math.Abs(float64(a - b))
	m := math.Max(math.Abs(float64(a)), math.Abs(float64(b)))
	return d <= tol*math.Max(1, m)
}

func TestKernelsMatchReference(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, n := range []int{32, 64, 96, 2048, 6144} {
		nb := n / 32
		w := randF32(r, n)
		x := randF32(r, n)
		wq := make([]int8, n)
		wd := make([]float32, nb)
		for b := 0; b < nb; b++ {
			wd[b] = quantizeBlockQ8(w[b*32:], wq[b*32:])
		}
		a := newQAct(n)
		a.quantize(x)
		got := dotQ8(wq, wd, a.Q, a.D)
		want := dotQ8Go(wq, wd, a.Q, a.D)
		if !close32(got, want, 1e-4) {
			t.Fatalf("dotQ8 n=%d: got %v want %v", n, got, want)
		}

		q4 := make([]byte, n/2)
		for i := range q4 {
			q4[i] = byte(r.Intn(256))
		}
		got = dotQ4(q4, wd, a.Q, a.D)
		want = dotQ4Go(q4, wd, a.Q, a.D)
		if !close32(got, want, 1e-4) {
			t.Fatalf("dotQ4 n=%d: got %v want %v", n, got, want)
		}

		c := randF32(r, n)
		if g, w := dotF32(w, x), dotF32Go(w, x); !close32(g, w, 1e-4) {
			t.Fatalf("dotF32 n=%d: got %v want %v", n, g, w)
		}
		g1, g2 := dot2F32(w, x, c)
		w1, w2 := dot2F32Go(w, x, c)
		if !close32(g1, w1, 1e-4) || !close32(g2, w2, 1e-4) {
			t.Fatalf("dot2F32 n=%d: got %v,%v want %v,%v", n, g1, g2, w1, w2)
		}
		y1 := append([]float32(nil), c...)
		y2 := append([]float32(nil), c...)
		axpyF32(0.37, x, y1)
		axpyF32Go(0.37, x, y2)
		for i := range y1 {
			if !close32(y1[i], y2[i], 1e-5) {
				t.Fatalf("axpy mismatch at %d", i)
			}
		}
		scaleAxpy(0.9, -0.2, x, y1)
		scaleAxpyGo(0.9, -0.2, x, y2)
		for i := range y1 {
			if !close32(y1[i], y2[i], 1e-5) {
				t.Fatalf("scaleAxpy mismatch at %d", i)
			}
		}
	}
	t.Logf("kernel path: %s", KernelName())
}

func TestQ4RepackMatchesDequant(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	// Build a random Q4_K super-block row of 512 values and compare repack vs dequantize.
	n := 512
	raw := make([]byte, n/256*144)
	for i := range raw {
		raw[i] = byte(r.Intn(256))
	}
	for sb := 0; sb < n/256; sb++ {
		// sane f16 scales: 0.01 and 0.005
		raw[sb*144+0], raw[sb*144+1] = 0x1F, 0x21
		raw[sb*144+2], raw[sb*144+3] = 0x1F, 0x1D
	}
	ref := make([]float32, n)
	if err := dequantize(TypeQ4_K, raw, ref); err != nil {
		t.Fatal(err)
	}
	m := &QMat{Kind: kindQ4, Rows: 1, Cols: n, NB: n / 32, D: make([]float32, n/32), M: make([]float32, n/32), Q4: make([]byte, n/2)}
	repackQ4Row(TypeQ4_K, raw, m.Q4, m.D, m.M)
	got := make([]float32, n)
	m.RowF32(0, got)
	for i := range got {
		if !close32(got[i], ref[i], 1e-5) {
			t.Fatalf("value %d: got %v want %v", i, got[i], ref[i])
		}
	}
}
