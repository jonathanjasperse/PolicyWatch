//go:build amd64

package llm

import "golang.org/x/sys/cpu"

//go:noescape
func dotQ8AVX2(wq *int8, wd *float32, xq *int8, xd *float32, nb int) float32

//go:noescape
func dotQ4AVX2(wq *byte, wd *float32, xq *int8, xd *float32, nb int) float32

//go:noescape
func dotF32AVX2(a, b *float32, n int) float32

//go:noescape
func dot2F32AVX2(a, b, c *float32, n int) (float32, float32)

//go:noescape
func axpyF32AVX2(a float32, x, y *float32, n int)

//go:noescape
func scaleAxpyAVX2(s, a float32, x, y *float32, n int)

func init() {
	if !(cpu.X86.HasAVX2 && cpu.X86.HasFMA) {
		return
	}
	kernelName = "avx2"
	dotQ8 = func(wq []int8, wd []float32, xq []int8, xd []float32) float32 {
		return dotQ8AVX2(&wq[0], &wd[0], &xq[0], &xd[0], len(wd))
	}
	dotQ4 = func(wq []byte, wd []float32, xq []int8, xd []float32) float32 {
		return dotQ4AVX2(&wq[0], &wd[0], &xq[0], &xd[0], len(wd))
	}
	dotF32 = func(a, b []float32) float32 {
		n := len(a)
		m := n &^ 31
		var s float32
		if m > 0 {
			s = dotF32AVX2(&a[0], &b[0], m)
		}
		for i := m; i < n; i++ {
			s += a[i] * b[i]
		}
		return s
	}
	dot2F32 = func(a, b, c []float32) (float32, float32) {
		n := len(a)
		m := n &^ 15
		var x, y float32
		if m > 0 {
			x, y = dot2F32AVX2(&a[0], &b[0], &c[0], m)
		}
		for i := m; i < n; i++ {
			x += a[i] * b[i]
			y += a[i] * c[i]
		}
		return x, y
	}
	axpyF32 = func(a float32, x, y []float32) {
		n := len(y)
		m := n &^ 31
		if m > 0 {
			axpyF32AVX2(a, &x[0], &y[0], m)
		}
		for i := m; i < n; i++ {
			y[i] += a * x[i]
		}
	}
	scaleAxpy = func(s, a float32, x, y []float32) {
		n := len(y)
		m := n &^ 15
		if m > 0 {
			scaleAxpyAVX2(s, a, &x[0], &y[0], m)
		}
		for i := m; i < n; i++ {
			y[i] = s*y[i] + a*x[i]
		}
	}
}
