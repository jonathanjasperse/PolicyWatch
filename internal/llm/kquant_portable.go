package llm

import "encoding/binary"

// Portable K-quant kernels, used where the AVX2 path is not available
// (Apple Silicon and other arm64 CPUs, old x86).
//
// Go has no SIMD intrinsics, so these kernels put four 16-bit lanes in a
// 64-bit word and let one integer multiply do four multiply-adds. With the
// weights w0..w3 in lanes 0..3 of W and the activations x0..x3 in lanes 3..0
// of X, bits 48..63 of W*X are exactly w0*x0 + w1*x1 + w2*x2 + w3*x3: the
// other products land in lower lanes or above bit 63. Weights are at most 63
// and activations are offset by +128 into 0..255, so no lane can overflow
// (4*63*255 < 65536). The offset is removed with one constant per 256-weight
// super-block (QMat.KC), computed when the weights are loaded.
//
// Activations are packed once per matmul (QAct.XP): every 8 values become
// two words, one with the even-indexed values and one with the odd-indexed
// values, which matches how the weight nibbles fall out of a 64-bit load.

// kPortable reports whether the portable kernels are in use; the amd64 init
// clears it when the AVX2 kernels take over. It decides whether loading
// computes QMat.KC and whether quantizing fills QAct.XP.
var kPortable = true

const (
	lane4 = 0x000F000F000F000F // low nibble of bytes 0, 2, 4, 6
	lane6 = 0x0030003000300030 // bits 4-5 of each 16-bit lane
	off8  = 0x80
)

// UsePortableKernels switches every kernel to its portable version, the
// path Apple Silicon takes. It affects models loaded afterwards. Load calls it
// when the environment variable PW_KERNELS is set to "portable", which is
// useful for benchmarking and as a fallback if the SIMD path misbehaves.
func UsePortableKernels() {
	kernelName = "portable"
	kPortable = true
	dotKx1, dotKx4 = dotKx1Portable, dotKx4Portable
	dotQ8, dotQ4, dotF32, dot2F32 = dotQ8Go, dotQ4Go, dotF32Go, dot2F32Go
	axpyF32, scaleAxpy = axpyF32Go, scaleAxpyGo
}

// k5hi[b] places bits 0, 2, 4, 6 of b (even) and 1, 3, 5, 7 (odd) at bit 4
// of lanes 0..3: the fifth bit of eight Q5_K weights.
var k5hi [256][2]uint64

func init() {
	for b := 0; b < 256; b++ {
		for k := 0; k < 4; k++ {
			if b>>(2*k)&1 != 0 {
				k5hi[b][0] |= 1 << (16*k + 4)
			}
			if b>>(2*k+1)&1 != 0 {
				k5hi[b][1] |= 1 << (16*k + 4)
			}
		}
	}
}

// packX fills a.XP from a.Q[:n].
func (a *QAct) packX(n int) {
	for g := 0; g < n/8; g++ {
		q := (*[8]int8)(a.Q[g*8:])
		a.XP[2*g] = uint64(uint8(q[0])^off8)<<48 | uint64(uint8(q[2])^off8)<<32 | uint64(uint8(q[4])^off8)<<16 | uint64(uint8(q[6])^off8)
		a.XP[2*g+1] = uint64(uint8(q[1])^off8)<<48 | uint64(uint8(q[3])^off8)<<32 | uint64(uint8(q[5])^off8)<<16 | uint64(uint8(q[7])^off8)
	}
}

// kOffsetCorrection returns 128 * sum(scale * sum(weights)) for one decoded
// super-block: what the +128 activation offset adds to the integer sum.
func kOffsetCorrection(kind int, kb *kblock) int32 {
	var c int32
	if kind == kindK6 {
		for g := 0; g < 16; g++ {
			var u int32
			for _, v := range kb.u[g*16 : g*16+16] {
				u += int32(v)
			}
			c += int32(kb.s16[g]) * u
		}
	} else {
		for i := 0; i < 8; i++ {
			var u int32
			for _, v := range kb.u[i*32 : i*32+32] {
				u += int32(v)
			}
			c += int32(kb.sc[i]) * u
		}
	}
	return 128 * c
}

// k4words unpacks the 32 nibbles of one sub-block (16 bytes) into the eight
// lane words that line up with QAct.XP.
func k4words(q []byte) (w0, w1, w2, w3, w4, w5, w6, w7 uint64) {
	a := binary.LittleEndian.Uint64(q)
	b := binary.LittleEndian.Uint64(q[8:])
	return a & lane4, a >> 8 & lane4, b & lane4, b >> 8 & lane4,
		a >> 4 & lane4, a >> 12 & lane4, b >> 4 & lane4, b >> 12 & lane4
}

func dotKx1Portable(m *QMat, r int, a *QAct) float32 {
	if m.KC == nil || a.XP == nil {
		return dotKx1Ref(m, r, a)
	}
	switch m.Kind {
	case kindK4:
		return dotK4x1Portable(m, r, a)
	case kindK5:
		return dotK5x1Portable(m, r, a)
	default:
		return dotK6x1Portable(m, r, a)
	}
}

// The single-activation kernels (token generation) unpack each weight word
// right before its multiply, so only a few values are live at a time.

// minSum is sum(min_i * (bs[2i] + bs[2i+1])), the Q4_K/Q5_K minimum term.
func minSum(mn *[8]byte, bs *[16]int16) int32 {
	return int32(mn[0])*(int32(bs[0])+int32(bs[1])) + int32(mn[1])*(int32(bs[2])+int32(bs[3])) +
		int32(mn[2])*(int32(bs[4])+int32(bs[5])) + int32(mn[3])*(int32(bs[6])+int32(bs[7])) +
		int32(mn[4])*(int32(bs[8])+int32(bs[9])) + int32(mn[5])*(int32(bs[10])+int32(bs[11])) +
		int32(mn[6])*(int32(bs[12])+int32(bs[13])) + int32(mn[7])*(int32(bs[14])+int32(bs[15]))
}

// scaleSum is sum(sc_g * bs_g) over the 16 groups of a Q6_K super-block.
func scaleSum(sc *[16]int16, bs *[16]int16) int32 {
	s0 := int32(sc[0])*int32(bs[0]) + int32(sc[1])*int32(bs[1]) + int32(sc[2])*int32(bs[2]) + int32(sc[3])*int32(bs[3])
	s1 := int32(sc[4])*int32(bs[4]) + int32(sc[5])*int32(bs[5]) + int32(sc[6])*int32(bs[6]) + int32(sc[7])*int32(bs[7])
	s2 := int32(sc[8])*int32(bs[8]) + int32(sc[9])*int32(bs[9]) + int32(sc[10])*int32(bs[10]) + int32(sc[11])*int32(bs[11])
	s3 := int32(sc[12])*int32(bs[12]) + int32(sc[13])*int32(bs[13]) + int32(sc[14])*int32(bs[14]) + int32(sc[15])*int32(bs[15])
	return s0 + s1 + s2 + s3
}

func dotK4x1Portable(m *QMat, r int, a *QAct) float32 {
	nsb := m.Cols / 256
	o := r * nsb
	var sum float32
	for s := 0; s < nsb; s++ {
		idx := o + s
		ql := (*[128]byte)(m.QL[idx*128:])
		sc := (*[16]byte)(m.SC[idx*16:])
		x := (*[64]uint64)(a.XP[s*64:])
		var isum int32
		for i := 0; i < 8; i++ {
			qa := binary.LittleEndian.Uint64(ql[i*16:])
			qb := binary.LittleEndian.Uint64(ql[i*16+8:])
			xx := (*[8]uint64)(x[i*8:])
			t := (qa&lane4)*xx[0]>>48 + (qa>>8&lane4)*xx[1]>>48
			t += (qb&lane4)*xx[2]>>48 + (qb>>8&lane4)*xx[3]>>48
			t += (qa>>4&lane4)*xx[4]>>48 + (qa>>12&lane4)*xx[5]>>48
			t += (qb>>4&lane4)*xx[6]>>48 + (qb>>12&lane4)*xx[7]>>48
			isum += int32(sc[i]) * int32(t)
		}
		msum := minSum((*[8]byte)(sc[8:]), (*[16]int16)(a.BS[s*16:]))
		xdd := a.D[s*8]
		sum += m.SD[2*idx]*xdd*float32(isum-m.KC[idx]) - m.SD[2*idx+1]*xdd*float32(msum)
	}
	return sum
}

func dotK5x1Portable(m *QMat, r int, a *QAct) float32 {
	nsb := m.Cols / 256
	o := r * nsb
	var sum float32
	for s := 0; s < nsb; s++ {
		idx := o + s
		ql := (*[128]byte)(m.QL[idx*128:])
		qh := (*[32]byte)(m.QH[idx*32:])
		sc := (*[16]byte)(m.SC[idx*16:])
		x := (*[64]uint64)(a.XP[s*64:])
		var isum int32
		for i := 0; i < 8; i++ {
			qa := binary.LittleEndian.Uint64(ql[i*16:])
			qb := binary.LittleEndian.Uint64(ql[i*16+8:])
			h := (*[4]byte)(qh[i*4:])
			xx := (*[8]uint64)(x[i*8:])
			h0, h1, h2, h3 := &k5hi[h[0]], &k5hi[h[1]], &k5hi[h[2]], &k5hi[h[3]]
			t := (qa&lane4|h0[0])*xx[0]>>48 + (qa>>8&lane4|h0[1])*xx[1]>>48
			t += (qb&lane4|h1[0])*xx[2]>>48 + (qb>>8&lane4|h1[1])*xx[3]>>48
			t += (qa>>4&lane4|h2[0])*xx[4]>>48 + (qa>>12&lane4|h2[1])*xx[5]>>48
			t += (qb>>4&lane4|h3[0])*xx[6]>>48 + (qb>>12&lane4|h3[1])*xx[7]>>48
			isum += int32(sc[i]) * int32(t)
		}
		msum := minSum((*[8]byte)(sc[8:]), (*[16]int16)(a.BS[s*16:]))
		xdd := a.D[s*8]
		sum += m.SD[2*idx]*xdd*float32(isum-m.KC[idx]) - m.SD[2*idx+1]*xdd*float32(msum)
	}
	return sum
}

func dotK6x1Portable(m *QMat, r int, a *QAct) float32 {
	nsb := m.Cols / 256
	o := r * nsb
	var sum float32
	for s := 0; s < nsb; s++ {
		idx := o + s
		ql := (*[128]byte)(m.QL[idx*128:])
		qh := (*[64]byte)(m.QH[idx*64:])
		sc := (*[16]int16)(m.S16[idx*16:])
		x := (*[64]uint64)(a.XP[s*64:])
		var isum int32
		for i := 0; i < 8; i++ {
			qa := binary.LittleEndian.Uint64(ql[i*16:])
			qb := binary.LittleEndian.Uint64(ql[i*16+8:])
			h := binary.LittleEndian.Uint64(qh[i*8:])
			xx := (*[8]uint64)(x[i*8:])
			ta := (qa&lane4|h<<4&lane6)*xx[0]>>48 + (qa>>8&lane4|h>>4&lane6)*xx[1]>>48
			ta += (qb&lane4|h<<2&lane6)*xx[2]>>48 + (qb>>8&lane4|h>>6&lane6)*xx[3]>>48
			tb := (qa>>4&lane4|h&lane6)*xx[4]>>48 + (qa>>12&lane4|h>>8&lane6)*xx[5]>>48
			tb += (qb>>4&lane4|h>>2&lane6)*xx[6]>>48 + (qb>>12&lane4|h>>10&lane6)*xx[7]>>48
			isum += int32(sc[2*i])*int32(ta) + int32(sc[2*i+1])*int32(tb)
		}
		corr := scaleSum(sc, (*[16]int16)(a.BS[s*16:]))
		sum += m.SD[idx] * a.D[s*8] * float32(isum-(m.KC[idx]+32*corr))
	}
	return sum
}

// dotKx4Portable dots one weight row with four activations, unpacking each
// weight block once.
func dotKx4Portable(m *QMat, r int, acts []*QAct, out []float32) {
	if m.KC == nil {
		dotKx4Ref(m, r, acts, out)
		return
	}
	for _, a := range acts[:4] {
		if a.XP == nil {
			dotKx4Ref(m, r, acts, out)
			return
		}
	}
	nsb := m.Cols / 256
	o := r * nsb
	var sum [4]float32
	for s := 0; s < nsb; s++ {
		idx := o + s
		ql := m.QL[idx*128 : idx*128+128]
		var xs [4]*[64]uint64
		for p := 0; p < 4; p++ {
			xs[p] = (*[64]uint64)(acts[p].XP[s*64:])
		}
		var isum [4]int32
		switch m.Kind {
		case kindK4, kindK5:
			sc := (*[16]byte)(m.SC[idx*16:])
			var qh []byte
			if m.Kind == kindK5 {
				qh = m.QH[idx*32 : idx*32+32]
			}
			for i := 0; i < 8; i++ {
				w0, w1, w2, w3, w4, w5, w6, w7 := k4words(ql[i*16:])
				if qh != nil {
					h := qh[i*4 : i*4+4]
					w0 |= k5hi[h[0]][0]
					w1 |= k5hi[h[0]][1]
					w2 |= k5hi[h[1]][0]
					w3 |= k5hi[h[1]][1]
					w4 |= k5hi[h[2]][0]
					w5 |= k5hi[h[2]][1]
					w6 |= k5hi[h[3]][0]
					w7 |= k5hi[h[3]][1]
				}
				s8 := int32(sc[i])
				for p := 0; p < 4; p++ {
					xx := (*[8]uint64)(xs[p][i*8:])
					t := w0*xx[0]>>48 + w1*xx[1]>>48 + w2*xx[2]>>48 + w3*xx[3]>>48 +
						w4*xx[4]>>48 + w5*xx[5]>>48 + w6*xx[6]>>48 + w7*xx[7]>>48
					isum[p] += s8 * int32(t)
				}
			}
			for p := 0; p < 4; p++ {
				a := acts[p]
				msum := minSum((*[8]byte)(sc[8:]), (*[16]int16)(a.BS[s*16:]))
				xdd := a.D[s*8]
				sum[p] += m.SD[2*idx]*xdd*float32(isum[p]-m.KC[idx]) - m.SD[2*idx+1]*xdd*float32(msum)
			}
		default:
			sc := (*[16]int16)(m.S16[idx*16:])
			qh := m.QH[idx*64 : idx*64+64]
			for i := 0; i < 8; i++ {
				w0, w1, w2, w3, w4, w5, w6, w7 := k4words(ql[i*16:])
				h := binary.LittleEndian.Uint64(qh[i*8:])
				w0 |= h << 4 & lane6
				w1 |= h >> 4 & lane6
				w2 |= h << 2 & lane6
				w3 |= h >> 6 & lane6
				w4 |= h & lane6
				w5 |= h >> 8 & lane6
				w6 |= h >> 2 & lane6
				w7 |= h >> 10 & lane6
				sa, sb := int32(sc[2*i]), int32(sc[2*i+1])
				for p := 0; p < 4; p++ {
					xx := (*[8]uint64)(xs[p][i*8:])
					ta := w0*xx[0]>>48 + w1*xx[1]>>48 + w2*xx[2]>>48 + w3*xx[3]>>48
					tb := w4*xx[4]>>48 + w5*xx[5]>>48 + w6*xx[6]>>48 + w7*xx[7]>>48
					isum[p] += sa*int32(ta) + sb*int32(tb)
				}
			}
			for p := 0; p < 4; p++ {
				a := acts[p]
				corr := scaleSum(sc, (*[16]int16)(a.BS[s*16:]))
				sum[p] += m.SD[idx] * a.D[s*8] * float32(isum[p]-(m.KC[idx]+32*corr))
			}
		}
	}
	copy(out[:4], sum[:])
}
