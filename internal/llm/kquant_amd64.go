//go:build amd64

package llm

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotK4x1(sd *float32, sc *byte, ql *byte, xq *int8, xd *float32, bs *int16, nsb int) float32

//go:noescape
func dotK5x1(sd *float32, sc *byte, ql *byte, qh *byte, xq *int8, xd *float32, bs *int16, nsb int) float32

//go:noescape
func dotK6x1(sd *float32, sc *int16, ql *byte, qh *byte, xq *int8, xd *float32, bs *int16, nsb int) float32

//go:noescape
func dotK4x4(sd *float32, sc *byte, ql *byte, act *byte, stride, offD, offB, nsb int, out *float32)

//go:noescape
func dotK5x4(sd *float32, sc *byte, ql *byte, qh *byte, act *byte, stride, offD, offB, nsb int, out *float32)

//go:noescape
func dotK6x4(sd *float32, sc *int16, ql *byte, qh *byte, act *byte, stride, offD, offB, nsb int, out *float32)

func init() {
	if !(cpu.X86.HasAVX2 && cpu.X86.HasFMA) {
		return
	}
	kPortable = false
	dotKx1 = func(m *QMat, r int, a *QAct) float32 {
		nsb := m.Cols / 256
		o := r * nsb
		switch m.Kind {
		case kindK4:
			return dotK4x1(&m.SD[o*2], &m.SC[o*16], &m.QL[o*128], &a.Q[0], &a.D[0], &a.BS[0], nsb)
		case kindK5:
			return dotK5x1(&m.SD[o*2], &m.SC[o*16], &m.QL[o*128], &m.QH[o*32], &a.Q[0], &a.D[0], &a.BS[0], nsb)
		default:
			return dotK6x1(&m.SD[o], &m.S16[o*16], &m.QL[o*128], &m.QH[o*64], &a.Q[0], &a.D[0], &a.BS[0], nsb)
		}
	}
	dotKx4 = func(m *QMat, r int, acts []*QAct, out []float32) {
		a0 := acts[0]
		ab := a0.batch
		if ab == nil || acts[3].batch != ab || acts[3].index != a0.index+3 {
			dotKx4Ref(m, r, acts, out)
			return
		}
		nsb := m.Cols / 256
		o := r * nsb
		base := (*byte)(unsafe.Pointer(&a0.Q[0]))
		switch m.Kind {
		case kindK4:
			dotK4x4(&m.SD[o*2], &m.SC[o*16], &m.QL[o*128], base, ab.stride, ab.offD, ab.offB, nsb, &out[0])
		case kindK5:
			dotK5x4(&m.SD[o*2], &m.SC[o*16], &m.QL[o*128], &m.QH[o*32], base, ab.stride, ab.offD, ab.offB, nsb, &out[0])
		default:
			dotK6x4(&m.SD[o], &m.S16[o*16], &m.QL[o*128], &m.QH[o*64], base, ab.stride, ab.offD, ab.offB, nsb, &out[0])
		}
	}
}
