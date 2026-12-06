package llm

import "unsafe"

// Repacked K-quant formats. They hold exactly the same values as the GGUF
// Q4_K / Q5_K / Q6_K blocks, rearranged so that AVX2 can unpack a 32-weight
// block with a handful of instructions and apply the 6-bit sub-block scales
// in the integer domain (see asmgen/gen_kquant.py for the layout).
const (
	kindK4 = iota + 2
	kindK5
	kindK6
)

// decoded super-block: unsigned quants plus scales.
type kblock struct {
	u   [256]uint8
	d   float32
	dm  float32
	sc  [8]uint8 // K4/K5 sub-block scales
	mn  [8]uint8 // K4/K5 sub-block mins
	s16 [16]int16
}

func decodeQ4K(blk []byte, kb *kblock) {
	kb.d, kb.dm = f16(blk), f16(blk[2:])
	scales := blk[4:16]
	q := blk[16:144]
	for j := 0; j < 4; j++ {
		for half := 0; half < 2; half++ {
			sub := 2*j + half
			kb.sc[sub], kb.mn[sub] = getScaleMinK4(sub, scales)
			for l := 0; l < 32; l++ {
				v := q[j*32+l]
				if half == 0 {
					v &= 0xF
				} else {
					v >>= 4
				}
				kb.u[sub*32+l] = v
			}
		}
	}
}

func decodeQ5K(blk []byte, kb *kblock) {
	kb.d, kb.dm = f16(blk), f16(blk[2:])
	scales := blk[4:16]
	qh := blk[16:48]
	ql := blk[48:176]
	var u1, u2 byte = 1, 2
	for j := 0; j < 4; j++ {
		kb.sc[2*j], kb.mn[2*j] = getScaleMinK4(2*j, scales)
		kb.sc[2*j+1], kb.mn[2*j+1] = getScaleMinK4(2*j+1, scales)
		for l := 0; l < 32; l++ {
			lo := ql[j*32+l] & 0xF
			hi := ql[j*32+l] >> 4
			if qh[l]&u1 != 0 {
				lo += 16
			}
			if qh[l]&u2 != 0 {
				hi += 16
			}
			kb.u[j*64+l] = lo
			kb.u[j*64+32+l] = hi
		}
		u1 <<= 2
		u2 <<= 2
	}
}

func decodeQ6K(blk []byte, kb *kblock) {
	ql := blk[0:128]
	qh := blk[128:192]
	sc := blk[192:208]
	kb.d = f16(blk[208:])
	for g := 0; g < 16; g++ {
		kb.s16[g] = int16(int8(sc[g]))
	}
	for n := 0; n < 256; n += 128 {
		for l := 0; l < 32; l++ {
			kb.u[n+l] = (ql[l] & 0xF) | ((qh[l]>>0)&3)<<4
			kb.u[n+l+32] = (ql[l+32] & 0xF) | ((qh[l]>>2)&3)<<4
			kb.u[n+l+64] = (ql[l] >> 4) | ((qh[l]>>4)&3)<<4
			kb.u[n+l+96] = (ql[l+32] >> 4) | ((qh[l]>>6)&3)<<4
		}
		ql = ql[64:]
		qh = qh[32:]
	}
}

// packNibbles writes the low 4 bits of u in the kernel block layout.
func packNibbles(u *[256]uint8, ql []byte) {
	for i := 0; i < 8; i++ {
		for j := 0; j < 16; j++ {
			ql[i*16+j] = (u[i*32+j] & 0xF) | (u[i*32+j+16]&0xF)<<4
		}
	}
}

// repackK converts one row of a K-quant GGUF tensor into the runtime layout.
func repackK(t GGMLType, kind int, src []byte, m *QMat, r int) {
	nsb := m.Cols / 256
	var kb kblock
	for s := 0; s < nsb; s++ {
		idx := r*nsb + s
		switch t {
		case TypeQ4_K:
			decodeQ4K(src[s*144:], &kb)
		case TypeQ5_K:
			decodeQ5K(src[s*176:], &kb)
		case TypeQ6_K:
			decodeQ6K(src[s*210:], &kb)
		}
		packNibbles(&kb.u, m.QL[idx*128:(idx+1)*128])
		if m.KC != nil {
			m.KC[idx] = kOffsetCorrection(kind, &kb)
		}
		switch kind {
		case kindK4, kindK5:
			m.SD[idx*2] = kb.d
			m.SD[idx*2+1] = kb.dm
			copy(m.SC[idx*16:idx*16+8], kb.sc[:])
			copy(m.SC[idx*16+8:idx*16+16], kb.mn[:])
			if kind == kindK5 {
				qh := m.QH[idx*32 : (idx+1)*32]
				clear(qh)
				for v := 0; v < 256; v++ {
					if kb.u[v]&16 != 0 {
						i, j := v/32, v%32
						qh[i*4+j/8] |= 1 << (j % 8)
					}
				}
			}
		case kindK6:
			m.SD[idx] = kb.d
			copy(m.S16[idx*16:(idx+1)*16], kb.s16[:])
			qh := m.QH[idx*64 : (idx+1)*64]
			clear(qh)
			for v := 0; v < 256; v++ {
				i, j := v/32, v%32
				qh[i*8+j%8] |= ((kb.u[v] >> 4) & 3) << (2 * (j / 8))
			}
		}
	}
}

func kindForType(t GGMLType, cols int) int {
	if cols%256 == 0 {
		switch t {
		case TypeQ4_K:
			return kindK4
		case TypeQ5_K:
			return kindK5
		case TypeQ6_K:
			return kindK6
		}
	}
	switch t {
	case TypeQ4_0, TypeQ4_1:
		return kindQ4
	}
	return kindQ8
}

func allocK(m *QMat, kind int) {
	nsb := m.Rows * m.Cols / 256
	m.Kind = kind
	m.QL = make([]byte, nsb*128)
	if kPortable {
		m.KC = make([]int32, nsb)
	}
	switch kind {
	case kindK4:
		m.SD = make([]float32, nsb*2)
		m.SC = make([]byte, nsb*16)
	case kindK5:
		m.SD = make([]float32, nsb*2)
		m.SC = make([]byte, nsb*16)
		m.QH = make([]byte, nsb*32)
	case kindK6:
		m.SD = make([]float32, nsb)
		m.S16 = make([]int16, nsb*16)
		m.QH = make([]byte, nsb*64)
	}
}

// ---------------------------------------------------------------------------
// Reference kernels: the definition the faster paths are tested against.
// ---------------------------------------------------------------------------

func dotK45Ref(k5 bool, sd []float32, sc, ql, qh []byte, xq []int8, xd []float32, bs []int16, nsb int) float32 {
	var sum float32
	for s := 0; s < nsb; s++ {
		var isum, msum int32
		for i := 0; i < 8; i++ {
			q := ql[s*128+i*16 : s*128+i*16+16]
			x := xq[s*256+i*32 : s*256+i*32+32]
			var t int32
			if k5 {
				h := qh[s*32+i*4 : s*32+i*4+4]
				for j := 0; j < 16; j++ {
					lo := int32(q[j]&15) | int32((h[j/8]>>(j%8))&1)<<4
					j2 := j + 16
					hi := int32(q[j]>>4) | int32((h[j2/8]>>(j2%8))&1)<<4
					t += lo*int32(x[j]) + hi*int32(x[j2])
				}
			} else {
				for j := 0; j < 16; j++ {
					t += int32(q[j]&15)*int32(x[j]) + int32(q[j]>>4)*int32(x[j+16])
				}
			}
			isum += int32(sc[s*16+i]) * t
			msum += int32(sc[s*16+8+i]) * (int32(bs[s*16+2*i]) + int32(bs[s*16+2*i+1]))
		}
		xdd := xd[s*8]
		sum += sd[2*s]*xdd*float32(isum) - sd[2*s+1]*xdd*float32(msum)
	}
	return sum
}

func dotK6Ref(sd []float32, sc []int16, ql, qh []byte, xq []int8, xd []float32, bs []int16, nsb int) float32 {
	var sum float32
	for s := 0; s < nsb; s++ {
		var isum int32
		for i := 0; i < 8; i++ {
			q := ql[s*128+i*16 : s*128+i*16+16]
			h := qh[s*64+i*8 : s*64+i*8+8]
			x := xq[s*256+i*32 : s*256+i*32+32]
			var ta, tb int32
			for j := 0; j < 32; j++ {
				var lo byte
				if j < 16 {
					lo = q[j] & 15
				} else {
					lo = q[j-16] >> 4
				}
				u := int32(lo) | int32((h[j%8]>>(2*(j/8)))&3)<<4
				if j < 16 {
					ta += u * int32(x[j])
				} else {
					tb += u * int32(x[j])
				}
			}
			isum += int32(sc[s*16+2*i])*ta + int32(sc[s*16+2*i+1])*tb
		}
		var corr int32
		for g := 0; g < 16; g++ {
			corr += int32(sc[s*16+g]) * int32(bs[s*16+g])
		}
		isum -= 32 * corr
		sum += sd[s] * xd[s*8] * float32(isum)
	}
	return sum
}

// kernel hooks; the amd64 init replaces these with AVX2 versions.
var (
	dotKx1 = dotKx1Portable
	dotKx4 = dotKx4Portable
)

func dotKx1Ref(m *QMat, r int, a *QAct) float32 {
	nsb := m.Cols / 256
	o := r * nsb
	switch m.Kind {
	case kindK4:
		return dotK45Ref(false, m.SD[o*2:], m.SC[o*16:], m.QL[o*128:], nil, a.Q, a.D, a.BS, nsb)
	case kindK5:
		return dotK45Ref(true, m.SD[o*2:], m.SC[o*16:], m.QL[o*128:], m.QH[o*32:], a.Q, a.D, a.BS, nsb)
	default:
		return dotK6Ref(m.SD[o:], m.S16[o*16:], m.QL[o*128:], m.QH[o*64:], a.Q, a.D, a.BS, nsb)
	}
}

func dotKx4Ref(m *QMat, r int, acts []*QAct, out []float32) {
	for i := 0; i < 4; i++ {
		out[i] = dotKx1Ref(m, r, acts[i])
	}
}

// ---------------------------------------------------------------------------
// Activation batches laid out contiguously so the x4 kernels can address
// four activations with one base pointer and a stride.
// ---------------------------------------------------------------------------

// actBatch owns the memory of several activations of equal capacity.
type actBatch struct {
	buf    []byte
	stride int
	offD   int
	offB   int
	acts   []*QAct
}

func newActBatch(B, capacity int) *actBatch {
	offD := capacity
	offB := offD + capacity/32*4
	stride := offB + capacity/16*2
	stride = (stride + 63) &^ 63
	ab := &actBatch{stride: stride, offD: offD, offB: offB}
	ab.buf = make([]byte, B*stride+64)
	base := 0
	if p := uintptr(unsafe.Pointer(&ab.buf[0])) & 63; p != 0 {
		base = int(64 - p)
	}
	for i := 0; i < B; i++ {
		blk := ab.buf[base+i*stride : base+(i+1)*stride]
		a := &QAct{
			Q:     unsafe.Slice((*int8)(unsafe.Pointer(&blk[0])), capacity),
			D:     unsafe.Slice((*float32)(unsafe.Pointer(&blk[offD])), capacity/32),
			BS:    unsafe.Slice((*int16)(unsafe.Pointer(&blk[offB])), capacity/16),
			S:     make([]float32, capacity/32),
			batch: ab,
			index: i,
		}
		if kPortable {
			a.XP = make([]uint64, capacity/4)
		}
		ab.acts = append(ab.acts, a)
	}
	return ab
}

// rowF32K dequantizes a K-format row.
func (m *QMat) rowF32K(r int, dst []float32) {
	nsb := m.Cols / 256
	for s := 0; s < nsb; s++ {
		idx := r*nsb + s
		ql := m.QL[idx*128 : (idx+1)*128]
		y := dst[s*256 : (s+1)*256]
		for i := 0; i < 8; i++ {
			for j := 0; j < 32; j++ {
				var u int32
				if j < 16 {
					u = int32(ql[i*16+j] & 15)
				} else {
					u = int32(ql[i*16+j-16] >> 4)
				}
				switch m.Kind {
				case kindK5:
					h := m.QH[idx*32+i*4:]
					u |= int32((h[j/8]>>(j%8))&1) << 4
				case kindK6:
					h := m.QH[idx*64+i*8:]
					u |= int32((h[j%8]>>(2*(j/8)))&3) << 4
				}
				if m.Kind == kindK6 {
					y[i*32+j] = m.SD[idx] * float32(m.S16[idx*16+i*2+j/16]) * float32(u-32)
				} else {
					y[i*32+j] = m.SD[idx*2]*float32(m.SC[idx*16+i])*float32(u) - m.SD[idx*2+1]*float32(m.SC[idx*16+8+i])
				}
			}
		}
	}
}
