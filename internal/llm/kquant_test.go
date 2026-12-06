package llm

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

func f32ToF16(f float32) uint16 {
	// adequate for test scale values (normal range only)
	for h := uint16(0); ; h++ {
		if f16Table[h] >= f {
			return h
		}
		if h == 0x7bff {
			return h
		}
	}
}

func randKTensor(r *rand.Rand, t GGMLType, rows, cols int) *TensorInfo {
	_, bsz, _ := t.typeInfo()
	nsb := cols / 256
	data := make([]byte, rows*nsb*bsz)
	r.Read(data)
	for i := 0; i < rows*nsb; i++ {
		blk := data[i*bsz : (i+1)*bsz]
		d := f32ToF16(0.001 + r.Float32()*0.01)
		dm := f32ToF16(0.001 + r.Float32()*0.01)
		switch t {
		case TypeQ4_K, TypeQ5_K:
			binary.LittleEndian.PutUint16(blk[0:], d)
			binary.LittleEndian.PutUint16(blk[2:], dm)
		case TypeQ6_K:
			binary.LittleEndian.PutUint16(blk[208:], d)
		}
	}
	return &TensorInfo{Name: "t", Dims: []int64{int64(cols), int64(rows)}, Type: t, Data: data}
}

func TestKQuantKernels(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	pool := NewPool(4)
	defer pool.Close()
	rows, cols := 8, 1024
	for _, typ := range []GGMLType{TypeQ4_K, TypeQ5_K, TypeQ6_K} {
		ti := randKTensor(r, typ, rows, cols)
		m, err := newQMat(ti, pool)
		if err != nil {
			t.Fatal(err)
		}
		if m.Kind < kindK4 {
			t.Fatalf("%s: expected K kind, got %d", typ, m.Kind)
		}
		ab := newActBatch(4, cols)
		xs := make([][]float32, 4)
		for i := 0; i < 4; i++ {
			xs[i] = randF32(r, cols)
			ab.acts[i].quantize(xs[i])
		}
		ref := make([]float32, cols)
		got := make([]float32, cols)
		for row := 0; row < rows; row++ {
			// RowF32 must match GGUF dequantization exactly
			if err := dequantize(typ, ti.Data[row*ti.RowBytes():(row+1)*ti.RowBytes()], ref); err != nil {
				t.Fatal(err)
			}
			m.RowF32(row, got)
			for i := range got {
				if !close32(got[i], ref[i], 1e-5) {
					t.Fatalf("%s row %d value %d: %v vs %v", typ, row, i, got[i], ref[i])
				}
			}
			var x4 [4]float32
			dotKx4(m, row, ab.acts, x4[:])
			for i := 0; i < 4; i++ {
				a := ab.acts[i]
				simd := dotKx1(m, row, a)
				goref := dotKx1Ref(m, row, a)
				// float reference using dequantized activations
				var fl float32
				for j := 0; j < cols; j++ {
					fl += ref[j] * a.D[j/32] * float32(a.Q[j])
				}
				if !close32(simd, goref, 1e-4) || !close32(x4[i], goref, 1e-4) || !close32(goref, fl, 1e-3) {
					t.Fatalf("%s row %d act %d: simd=%v x4=%v ref=%v float=%v", typ, row, i, simd, x4[i], goref, fl)
				}
			}
		}
	}
}

// The portable kernels must give bit-identical results to the reference
// kernels: they compute the same integer sums and combine them the same way.
func TestPortableKKernels(t *testing.T) {
	saved := kPortable
	kPortable = true
	defer func() { kPortable = saved }()
	r := rand.New(rand.NewSource(7))
	pool := NewPool(4)
	defer pool.Close()
	rows, cols := 6, 2048
	for _, typ := range []GGMLType{TypeQ4_K, TypeQ5_K, TypeQ6_K} {
		ti := randKTensor(r, typ, rows, cols)
		m, err := newQMat(ti, pool)
		if err != nil {
			t.Fatal(err)
		}
		if m.KC == nil {
			t.Fatalf("%s: offset corrections not computed", typ)
		}
		ab := newActBatch(4, cols)
		for i := 0; i < 4; i++ {
			x := randF32(r, cols)
			if i == 3 {
				// extremes: every value at the clamp limits
				for j := range x {
					x[j] = float32(1 - 2*(j%2))
				}
			}
			ab.acts[i].quantize(x)
		}
		for row := 0; row < rows; row++ {
			var x4 [4]float32
			dotKx4Portable(m, row, ab.acts, x4[:])
			for i := 0; i < 4; i++ {
				want := dotKx1Ref(m, row, ab.acts[i])
				if got := dotKx1Portable(m, row, ab.acts[i]); got != want {
					t.Fatalf("%s row %d act %d: x1 %v, want %v", typ, row, i, got, want)
				}
				if x4[i] != want {
					t.Fatalf("%s row %d act %d: x4 %v, want %v", typ, row, i, x4[i], want)
				}
			}
		}
	}
}
