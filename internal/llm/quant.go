package llm

import (
	"encoding/binary"
	"fmt"
	"math"
)

// f16Table maps every IEEE half-precision bit pattern to float32.
var f16Table [1 << 16]float32

func init() {
	for i := range f16Table {
		f16Table[i] = f16ToF32Slow(uint16(i))
	}
}

func f16ToF32Slow(h uint16) float32 {
	sign := uint32(h>>15) & 1
	exp := uint32(h>>10) & 0x1f
	mant := uint32(h) & 0x3ff
	var bits uint32
	switch {
	case exp == 0:
		if mant == 0 {
			bits = sign << 31
		} else {
			e := uint32(127 - 15 + 1)
			for mant&0x400 == 0 {
				mant <<= 1
				e--
			}
			mant &= 0x3ff
			bits = sign<<31 | e<<23 | mant<<13
		}
	case exp == 0x1f:
		bits = sign<<31 | 0xff<<23 | mant<<13
	default:
		bits = sign<<31 | (exp+127-15)<<23 | mant<<13
	}
	return math.Float32frombits(bits)
}

func f16(b []byte) float32 { return f16Table[binary.LittleEndian.Uint16(b)] }

// getScaleMinK4 unpacks the 6-bit scale and min for sub-block j of a Q4_K/Q5_K super-block.
func getScaleMinK4(j int, q []byte) (uint8, uint8) {
	if j < 4 {
		return q[j] & 63, q[j+4] & 63
	}
	d := (q[j+4] & 0xF) | ((q[j-4] >> 6) << 4)
	m := (q[j+4] >> 4) | ((q[j] >> 6) << 4)
	return d, m
}

// dequantize converts len(dst) elements of raw tensor data into float32.
func dequantize(t GGMLType, src []byte, dst []float32) error {
	n := len(dst)
	switch t {
	case TypeF32:
		for i := 0; i < n; i++ {
			dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(src[i*4:]))
		}
	case TypeF16:
		for i := 0; i < n; i++ {
			dst[i] = f16Table[binary.LittleEndian.Uint16(src[i*2:])]
		}
	case TypeBF16:
		for i := 0; i < n; i++ {
			dst[i] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(src[i*2:])) << 16)
		}
	case TypeQ8_0:
		for b := 0; b < n/32; b++ {
			blk := src[b*34:]
			d := f16(blk)
			for i := 0; i < 32; i++ {
				dst[b*32+i] = d * float32(int8(blk[2+i]))
			}
		}
	case TypeQ4_0:
		for b := 0; b < n/32; b++ {
			blk := src[b*18:]
			d := f16(blk)
			for i := 0; i < 16; i++ {
				q := blk[2+i]
				dst[b*32+i] = d * float32(int(q&0xF)-8)
				dst[b*32+i+16] = d * float32(int(q>>4)-8)
			}
		}
	case TypeQ4_1:
		for b := 0; b < n/32; b++ {
			blk := src[b*20:]
			d, m := f16(blk), f16(blk[2:])
			for i := 0; i < 16; i++ {
				q := blk[4+i]
				dst[b*32+i] = d*float32(q&0xF) + m
				dst[b*32+i+16] = d*float32(q>>4) + m
			}
		}
	case TypeQ5_0:
		for b := 0; b < n/32; b++ {
			blk := src[b*22:]
			d := f16(blk)
			qh := binary.LittleEndian.Uint32(blk[2:])
			for j := 0; j < 16; j++ {
				xh0 := byte((qh>>uint(j))<<4) & 0x10
				xh1 := byte(qh>>uint(j+12)) & 0x10
				q := blk[6+j]
				dst[b*32+j] = d * float32(int((q&0x0F)|xh0)-16)
				dst[b*32+j+16] = d * float32(int((q>>4)|xh1)-16)
			}
		}
	case TypeQ5_1:
		for b := 0; b < n/32; b++ {
			blk := src[b*24:]
			d, m := f16(blk), f16(blk[2:])
			qh := binary.LittleEndian.Uint32(blk[4:])
			for j := 0; j < 16; j++ {
				xh0 := byte((qh>>uint(j))<<4) & 0x10
				xh1 := byte(qh>>uint(j+12)) & 0x10
				q := blk[8+j]
				dst[b*32+j] = d*float32((q&0x0F)|xh0) + m
				dst[b*32+j+16] = d*float32((q>>4)|xh1) + m
			}
		}
	case TypeQ4_K:
		for b := 0; b < n/256; b++ {
			blk := src[b*144:]
			d, dmin := f16(blk), f16(blk[2:])
			scales := blk[4:16]
			q := blk[16:144]
			y := dst[b*256:]
			is := 0
			for j := 0; j < 256; j += 64 {
				sc, m := getScaleMinK4(is, scales)
				d1, m1 := d*float32(sc), dmin*float32(m)
				sc, m = getScaleMinK4(is+1, scales)
				d2, m2 := d*float32(sc), dmin*float32(m)
				for l := 0; l < 32; l++ {
					y[j+l] = d1*float32(q[l]&0xF) - m1
					y[j+32+l] = d2*float32(q[l]>>4) - m2
				}
				q = q[32:]
				is += 2
			}
		}
	case TypeQ5_K:
		for b := 0; b < n/256; b++ {
			blk := src[b*176:]
			d, dmin := f16(blk), f16(blk[2:])
			scales := blk[4:16]
			qh := blk[16:48]
			ql := blk[48:176]
			y := dst[b*256:]
			is := 0
			var u1, u2 byte = 1, 2
			for j := 0; j < 256; j += 64 {
				sc, m := getScaleMinK4(is, scales)
				d1, m1 := d*float32(sc), dmin*float32(m)
				sc, m = getScaleMinK4(is+1, scales)
				d2, m2 := d*float32(sc), dmin*float32(m)
				for l := 0; l < 32; l++ {
					h1, h2 := 0, 0
					if qh[l]&u1 != 0 {
						h1 = 16
					}
					if qh[l]&u2 != 0 {
						h2 = 16
					}
					y[j+l] = d1*float32(int(ql[l]&0xF)+h1) - m1
					y[j+32+l] = d2*float32(int(ql[l]>>4)+h2) - m2
				}
				ql = ql[32:]
				is += 2
				u1 <<= 2
				u2 <<= 2
			}
		}
	case TypeQ6_K:
		for b := 0; b < n/256; b++ {
			blk := src[b*210:]
			ql := blk[0:128]
			qh := blk[128:192]
			sc := blk[192:208]
			d := f16(blk[208:])
			y := dst[b*256:]
			for nn := 0; nn < 256; nn += 128 {
				for l := 0; l < 32; l++ {
					is := l / 16
					q1 := int((ql[l]&0xF)|((qh[l]>>0)&3)<<4) - 32
					q2 := int((ql[l+32]&0xF)|((qh[l]>>2)&3)<<4) - 32
					q3 := int((ql[l]>>4)|((qh[l]>>4)&3)<<4) - 32
					q4 := int((ql[l+32]>>4)|((qh[l]>>6)&3)<<4) - 32
					y[nn+l] = d * float32(int8(sc[is])) * float32(q1)
					y[nn+l+32] = d * float32(int8(sc[is+2])) * float32(q2)
					y[nn+l+64] = d * float32(int8(sc[is+4])) * float32(q3)
					y[nn+l+96] = d * float32(int8(sc[is+6])) * float32(q4)
				}
				ql = ql[64:]
				qh = qh[32:]
				sc = sc[8:]
			}
		}
	default:
		return fmt.Errorf("unsupported tensor type %s", t)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Runtime weight formats.
//
// Every 2-D weight is repacked at load time into one of two layouts whose
// blocks hold 32 weights:
//
//	kindQ8: int8 quants + one float32 scale            w = d*q
//	kindQ4: packed nibbles + float32 scale and min     w = d*q - m
//
// Q4_K / Q4_0 / Q4_1 map losslessly onto kindQ4. Everything else is rounded to
// kindQ8 (absmax / 127 per block). Scales live in separate arrays so the SIMD
// kernels stream quants without misaligned headers.
// ---------------------------------------------------------------------------

const (
	kindQ8 = iota
	kindQ4
)

// QMat is a quantized row-major matrix (Rows x Cols).
type QMat struct {
	Kind int
	Rows int
	Cols int
	NB   int // blocks of 32 per row
	// kindQ8 / kindQ4
	D  []float32
	M  []float32
	Q8 []int8
	Q4 []byte
	// kindK4 / kindK5 / kindK6 (per 256-weight super-block)
	SD  []float32
	SC  []byte
	S16 []int16
	QL  []byte
	QH  []byte
	KC  []int32 // portable kernels only: activation offset correction per super-block
}

// Bytes reports the memory used by the weights.
func (m *QMat) Bytes() int64 {
	return int64(len(m.D)+len(m.M)+len(m.SD))*4 + int64(len(m.Q8)) + int64(len(m.Q4)) +
		int64(len(m.SC)) + int64(len(m.S16))*2 + int64(len(m.QL)) + int64(len(m.QH)) + int64(len(m.KC))*4
}

func quantizeBlockQ8(x []float32, q []int8) float32 {
	amax := float32(0)
	for _, v := range x[:32] {
		if v < 0 {
			v = -v
		}
		if v > amax {
			amax = v
		}
	}
	if amax == 0 {
		for i := range q[:32] {
			q[i] = 0
		}
		return 0
	}
	d := amax / 127
	id := 1 / d
	for i := 0; i < 32; i++ {
		v := x[i] * id
		// round half away from zero
		if v >= 0 {
			v += 0.5
		} else {
			v -= 0.5
		}
		iv := int32(v)
		if iv > 127 {
			iv = 127
		} else if iv < -127 {
			iv = -127
		}
		q[i] = int8(iv)
	}
	return d
}

// newQMat converts a GGUF tensor into a runtime matrix, using the pool to spread work.
func newQMat(t *TensorInfo, pool *Pool) (*QMat, error) {
	if len(t.Dims) < 2 {
		return nil, fmt.Errorf("tensor %s is not a matrix", t.Name)
	}
	cols, rows := t.Cols(), t.Rows()
	if cols%32 != 0 {
		return nil, fmt.Errorf("tensor %s: row length %d is not a multiple of 32", t.Name, cols)
	}
	bs, _, ok := t.Type.typeInfo()
	if !ok || cols%bs != 0 {
		return nil, fmt.Errorf("tensor %s: unsupported type %s", t.Name, t.Type)
	}
	m := &QMat{Rows: rows, Cols: cols, NB: cols / 32}
	rowBytes := t.RowBytes()
	kind := kindForType(t.Type, cols)
	if forceQ8 {
		kind = kindQ8
	}
	switch kind {
	case kindK4, kindK5, kindK6:
		allocK(m, kind)
	case kindQ4:
		m.Kind = kindQ4
		m.D = make([]float32, rows*m.NB)
		m.M = make([]float32, rows*m.NB)
		m.Q4 = make([]byte, rows*cols/2)
	default:
		m.Kind = kindQ8
		m.D = make([]float32, rows*m.NB)
		m.Q8 = make([]int8, rows*cols)
	}
	var firstErr error
	pool.For(rows, 64, func(lo, hi int) {
		var tmp []float32
		if m.Kind == kindQ8 {
			tmp = make([]float32, cols)
		}
		for r := lo; r < hi; r++ {
			src := t.Data[r*rowBytes : (r+1)*rowBytes]
			if m.Kind >= kindK4 {
				repackK(t.Type, m.Kind, src, m, r)
				continue
			}
			if m.Kind == kindQ4 {
				repackQ4Row(t.Type, src, m.Q4[r*cols/2:(r+1)*cols/2], m.D[r*m.NB:(r+1)*m.NB], m.M[r*m.NB:(r+1)*m.NB])
				continue
			}
			if err := dequantize(t.Type, src, tmp); err != nil {
				firstErr = err
				return
			}
			for b := 0; b < m.NB; b++ {
				m.D[r*m.NB+b] = quantizeBlockQ8(tmp[b*32:], m.Q8[r*cols+b*32:])
			}
		}
	})
	if firstErr != nil {
		return nil, fmt.Errorf("tensor %s: %w", t.Name, firstErr)
	}
	return m, nil
}

// repackQ4Row converts one row of a 4-bit GGUF tensor into kindQ4 blocks.
// Output nibble layout per block: byte j holds value j (low) and value j+16 (high).
func repackQ4Row(t GGMLType, src []byte, q []byte, d []float32, mn []float32) {
	switch t {
	case TypeQ4_0:
		for b := 0; b < len(d); b++ {
			blk := src[b*18:]
			s := f16(blk)
			d[b] = s
			mn[b] = 8 * s
			copy(q[b*16:b*16+16], blk[2:18])
		}
	case TypeQ4_1:
		for b := 0; b < len(d); b++ {
			blk := src[b*20:]
			d[b] = f16(blk)
			mn[b] = -f16(blk[2:])
			copy(q[b*16:b*16+16], blk[4:20])
		}
	case TypeQ4_K:
		nsb := len(d) / 8
		for sb := 0; sb < nsb; sb++ {
			blk := src[sb*144:]
			dd, dmin := f16(blk), f16(blk[2:])
			scales := blk[4:16]
			qs := blk[16:144]
			for j := 0; j < 4; j++ {
				chunk := qs[j*32 : j*32+32]
				for half := 0; half < 2; half++ {
					sub := j*2 + half
					sc, m := getScaleMinK4(sub, scales)
					bi := sb*8 + sub
					d[bi] = dd * float32(sc)
					mn[bi] = dmin * float32(m)
					out := q[bi*16 : bi*16+16]
					for l := 0; l < 16; l++ {
						var lo, hi byte
						if half == 0 {
							lo, hi = chunk[l]&0xF, chunk[l+16]&0xF
						} else {
							lo, hi = chunk[l]>>4, chunk[l+16]>>4
						}
						out[l] = lo | hi<<4
					}
				}
			}
		}
	}
}

// forceQ8 makes every matrix use the simple int8 layout (debug / comparison).
var forceQ8 = false

// RowF32 dequantizes row r into dst.
func (m *QMat) RowF32(r int, dst []float32) {
	if m.Kind >= kindK4 {
		m.rowF32K(r, dst)
		return
	}
	if m.Kind == kindQ8 {
		for b := 0; b < m.NB; b++ {
			d := m.D[r*m.NB+b]
			q := m.Q8[r*m.Cols+b*32:]
			for i := 0; i < 32; i++ {
				dst[b*32+i] = d * float32(q[i])
			}
		}
		return
	}
	for b := 0; b < m.NB; b++ {
		d, mn := m.D[r*m.NB+b], m.M[r*m.NB+b]
		q := m.Q4[r*m.Cols/2+b*16:]
		for i := 0; i < 16; i++ {
			dst[b*32+i] = d*float32(q[i]&0xF) - mn
			dst[b*32+i+16] = d*float32(q[i]>>4) - mn
		}
	}
}

// QAct is an activation vector quantized to int8. Vectors whose length is a
// multiple of 256 share one scale per 256 values (D is still stored per 32).
type QAct struct {
	N     int
	Q     []int8
	D     []float32 // scale per 32 values
	S     []float32 // D * sum(Q) per 32 values (kindQ4 min correction)
	BS    []int16   // sum(Q) per 16 values (K-quant corrections)
	XP    []uint64  // portable kernels only: Q packed in 16-bit lanes (see kquant_portable.go)
	batch *actBatch
	index int
}

func newQAct(n int) *QAct {
	return newActBatch(1, n).acts[0]
}

// quantize fills the activation from x (len(x) must be a multiple of 32 and
// no larger than the capacity the activation was created with).
func (a *QAct) quantize(x []float32) {
	n := len(x)
	a.N = n
	if n%256 == 0 {
		for sb := 0; sb < n/256; sb++ {
			xs := x[sb*256 : (sb+1)*256]
			amax := float32(0)
			for _, v := range xs {
				if v < 0 {
					v = -v
				}
				if v > amax {
					amax = v
				}
			}
			var d, id float32
			if amax > 0 {
				d = amax / 127
				id = 1 / d
			}
			q := a.Q[sb*256 : (sb+1)*256]
			for i, v := range xs {
				v *= id
				if v >= 0 {
					v += 0.5
				} else {
					v -= 0.5
				}
				iv := int32(v)
				if iv > 127 {
					iv = 127
				} else if iv < -127 {
					iv = -127
				}
				q[i] = int8(iv)
			}
			for b := 0; b < 8; b++ {
				a.D[sb*8+b] = d
			}
		}
	} else {
		for b := 0; b < n/32; b++ {
			a.D[b] = quantizeBlockQ8(x[b*32:], a.Q[b*32:])
		}
	}
	for g := 0; g < n/16; g++ {
		s := int32(0)
		for _, v := range a.Q[g*16 : g*16+16] {
			s += int32(v)
		}
		a.BS[g] = int16(s)
	}
	for b := 0; b < n/32; b++ {
		a.S[b] = a.D[b] * float32(int32(a.BS[2*b])+int32(a.BS[2*b+1]))
	}
	if a.XP != nil {
		a.packX(n)
	}
}

// dotRow computes row r of m dotted with the activation.
func (m *QMat) dotRow(r int, a *QAct) float32 {
	nb := m.NB
	if m.Kind >= kindK4 {
		return dotKx1(m, r, a)
	}
	if m.Kind == kindQ8 {
		return dotQ8(m.Q8[r*m.Cols:(r+1)*m.Cols], m.D[r*nb:(r+1)*nb], a.Q, a.D)
	}
	s := dotQ4(m.Q4[r*m.Cols/2:(r+1)*m.Cols/2], m.D[r*nb:(r+1)*nb], a.Q, a.D)
	return s - dotF32(m.M[r*nb:(r+1)*nb], a.S)
}
