package llm

import "math"

// Kernel entry points. Architecture files replace these with SIMD versions
// at init time when the CPU supports them.
var (
	kernelName = "portable"

	dotQ8     = dotQ8Go
	dotQ4     = dotQ4Go
	dotF32    = dotF32Go
	dot2F32   = dot2F32Go
	axpyF32   = axpyF32Go
	scaleAxpy = scaleAxpyGo
)

// KernelName reports which SIMD path is active.
func KernelName() string { return kernelName }

func dotQ8Go(wq []int8, wd []float32, xq []int8, xd []float32) float32 {
	var sum float32
	for b := range wd {
		w := wq[b*32 : b*32+32]
		x := xq[b*32 : b*32+32]
		var s0, s1, s2, s3 int32
		for i := 0; i < 32; i += 4 {
			s0 += int32(w[i]) * int32(x[i])
			s1 += int32(w[i+1]) * int32(x[i+1])
			s2 += int32(w[i+2]) * int32(x[i+2])
			s3 += int32(w[i+3]) * int32(x[i+3])
		}
		sum += float32(s0+s1+s2+s3) * wd[b] * xd[b]
	}
	return sum
}

func dotQ4Go(wq []byte, wd []float32, xq []int8, xd []float32) float32 {
	var sum float32
	for b := range wd {
		w := wq[b*16 : b*16+16]
		x := xq[b*32 : b*32+32]
		var s0, s1 int32
		for i := 0; i < 16; i++ {
			s0 += int32(w[i]&15) * int32(x[i])
			s1 += int32(w[i]>>4) * int32(x[i+16])
		}
		sum += float32(s0+s1) * wd[b] * xd[b]
	}
	return sum
}

func dotF32Go(a, b []float32) float32 {
	var s0, s1, s2, s3 float32
	n := len(a)
	i := 0
	for ; i+4 <= n; i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < n; i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

func dot2F32Go(a, b, c []float32) (float32, float32) {
	var x, y float32
	for i := range a {
		x += a[i] * b[i]
		y += a[i] * c[i]
	}
	return x, y
}

// axpyF32Go computes y += a*x.
func axpyF32Go(a float32, x, y []float32) {
	for i := range y {
		y[i] += a * x[i]
	}
}

// scaleAxpyGo computes y = s*y + a*x.
func scaleAxpyGo(s, a float32, x, y []float32) {
	for i := range y {
		y[i] = s*y[i] + a*x[i]
	}
}

// ---------------------------------------------------------------------------
// Small vector helpers used by the forward pass.
// ---------------------------------------------------------------------------

func rmsNorm(dst, x, w []float32, eps float32) {
	var ss float32
	for _, v := range x {
		ss += v * v
	}
	inv := float32(1 / math.Sqrt(float64(ss/float32(len(x))+eps)))
	if w == nil {
		for i := range x {
			dst[i] = x[i] * inv
		}
		return
	}
	for i := range x {
		dst[i] = x[i] * inv * w[i]
	}
}

func l2Norm(x []float32, eps float32) {
	var ss float32
	for _, v := range x {
		ss += v * v
	}
	inv := float32(1 / math.Sqrt(float64(ss+eps)))
	for i := range x {
		x[i] *= inv
	}
}

func silu(x float32) float32 { return x / (1 + float32(math.Exp(float64(-x)))) }

func sigmoid(x float32) float32 { return 1 / (1 + float32(math.Exp(float64(-x)))) }

func softplus(x float32) float32 {
	if x > 20 {
		return x
	}
	return float32(math.Log1p(math.Exp(float64(x))))
}

func softmaxInPlace(x []float32) {
	mx := float32(math.Inf(-1))
	for _, v := range x {
		if v > mx {
			mx = v
		}
	}
	var sum float32
	for i, v := range x {
		e := float32(math.Exp(float64(v - mx)))
		x[i] = e
		sum += e
	}
	inv := 1 / sum
	for i := range x {
		x[i] *= inv
	}
}
