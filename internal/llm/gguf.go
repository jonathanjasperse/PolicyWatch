package llm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

// GGMLType identifies the storage format of a tensor inside a GGUF file.
type GGMLType uint32

const (
	TypeF32  GGMLType = 0
	TypeF16  GGMLType = 1
	TypeQ4_0 GGMLType = 2
	TypeQ4_1 GGMLType = 3
	TypeQ5_0 GGMLType = 6
	TypeQ5_1 GGMLType = 7
	TypeQ8_0 GGMLType = 8
	TypeQ8_1 GGMLType = 9
	TypeQ2_K GGMLType = 10
	TypeQ3_K GGMLType = 11
	TypeQ4_K GGMLType = 12
	TypeQ5_K GGMLType = 13
	TypeQ6_K GGMLType = 14
	TypeQ8_K GGMLType = 15
	TypeBF16 GGMLType = 30
)

// typeInfo returns (elements per block, bytes per block).
func (t GGMLType) typeInfo() (int, int, bool) {
	switch t {
	case TypeF32:
		return 1, 4, true
	case TypeF16, TypeBF16:
		return 1, 2, true
	case TypeQ4_0:
		return 32, 18, true
	case TypeQ4_1:
		return 32, 20, true
	case TypeQ5_0:
		return 32, 22, true
	case TypeQ5_1:
		return 32, 24, true
	case TypeQ8_0:
		return 32, 34, true
	case TypeQ8_1:
		return 32, 36, true
	case TypeQ2_K:
		return 256, 84, true
	case TypeQ3_K:
		return 256, 110, true
	case TypeQ4_K:
		return 256, 144, true
	case TypeQ5_K:
		return 256, 176, true
	case TypeQ6_K:
		return 256, 210, true
	case TypeQ8_K:
		return 256, 292, true
	}
	return 0, 0, false
}

func (t GGMLType) String() string {
	names := map[GGMLType]string{
		TypeF32: "F32", TypeF16: "F16", TypeQ4_0: "Q4_0", TypeQ4_1: "Q4_1", TypeQ5_0: "Q5_0",
		TypeQ5_1: "Q5_1", TypeQ8_0: "Q8_0", TypeQ8_1: "Q8_1", TypeQ2_K: "Q2_K", TypeQ3_K: "Q3_K",
		TypeQ4_K: "Q4_K", TypeQ5_K: "Q5_K", TypeQ6_K: "Q6_K", TypeQ8_K: "Q8_K", TypeBF16: "BF16",
	}
	if n, ok := names[t]; ok {
		return n
	}
	return fmt.Sprintf("type(%d)", uint32(t))
}

// TensorInfo describes one tensor stored in the file. Dims are in GGML order:
// Dims[0] is the contiguous (row) dimension.
type TensorInfo struct {
	Name   string
	Dims   []int64
	Type   GGMLType
	Offset int64
	Data   []byte
}

// Elements returns the total element count.
func (t *TensorInfo) Elements() int64 {
	n := int64(1)
	for _, d := range t.Dims {
		n *= d
	}
	return n
}

// Cols is the length of one row (Dims[0]).
func (t *TensorInfo) Cols() int { return int(t.Dims[0]) }

// Rows is the number of rows (product of the remaining dims).
func (t *TensorInfo) Rows() int {
	if len(t.Dims) == 0 {
		return 0
	}
	return int(t.Elements() / t.Dims[0])
}

// RowBytes is the byte length of a single row in the stored format.
func (t *TensorInfo) RowBytes() int {
	bs, ts, _ := t.Type.typeInfo()
	return t.Cols() / bs * ts
}

// GGUF is a parsed, memory-mapped GGUF model file.
type GGUF struct {
	Path      string
	Version   uint32
	Meta      map[string]any
	Tensors   map[string]*TensorInfo
	Order     []string
	Alignment int64
	data      []byte
	unmap     func() error
}

type ggufReader struct {
	b   []byte
	pos int
	err error
}

func (r *ggufReader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if r.pos+n > len(r.b) || n < 0 {
		r.err = errors.New("gguf: unexpected end of file")
		return false
	}
	return true
}

func (r *ggufReader) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.pos]
	r.pos++
	return v
}
func (r *ggufReader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.pos:])
	r.pos += 2
	return v
}
func (r *ggufReader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.pos:])
	r.pos += 4
	return v
}
func (r *ggufReader) u64() uint64 {
	if !r.need(8) {
		return 0
	}
	v := binary.LittleEndian.Uint64(r.b[r.pos:])
	r.pos += 8
	return v
}
func (r *ggufReader) str() string {
	n := int(r.u64())
	if !r.need(n) {
		return ""
	}
	s := string(r.b[r.pos : r.pos+n])
	r.pos += n
	return s
}

func (r *ggufReader) value(t uint32, depth int) any {
	switch t {
	case 0:
		return r.u8()
	case 1:
		return int8(r.u8())
	case 2:
		return r.u16()
	case 3:
		return int16(r.u16())
	case 4:
		return r.u32()
	case 5:
		return int32(r.u32())
	case 6:
		return math.Float32frombits(r.u32())
	case 7:
		return r.u8() != 0
	case 8:
		return r.str()
	case 9:
		if depth > 2 {
			r.err = errors.New("gguf: nested arrays too deep")
			return nil
		}
		et := r.u32()
		n := int(r.u64())
		if n < 0 || n > len(r.b) {
			r.err = errors.New("gguf: bad array length")
			return nil
		}
		switch et {
		case 8:
			out := make([]string, n)
			for i := range out {
				out[i] = r.str()
			}
			return out
		case 4, 5:
			out := make([]int64, n)
			for i := range out {
				if et == 4 {
					out[i] = int64(r.u32())
				} else {
					out[i] = int64(int32(r.u32()))
				}
			}
			return out
		case 6:
			out := make([]float32, n)
			for i := range out {
				out[i] = math.Float32frombits(r.u32())
			}
			return out
		default:
			out := make([]any, n)
			for i := range out {
				out[i] = r.value(et, depth+1)
			}
			return out
		}
	case 10:
		return r.u64()
	case 11:
		return int64(r.u64())
	case 12:
		return math.Float64frombits(r.u64())
	}
	r.err = fmt.Errorf("gguf: unknown value type %d", t)
	return nil
}

// OpenGGUF memory-maps and parses a GGUF file.
func OpenGGUF(path string) (*GGUF, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() < 32 {
		return nil, errors.New("gguf: file too small")
	}
	data, unmap, err := mmapFile(f, st.Size())
	if err != nil {
		return nil, fmt.Errorf("gguf: mmap: %w", err)
	}
	g := &GGUF{Path: path, data: data, unmap: unmap, Meta: map[string]any{}, Tensors: map[string]*TensorInfo{}, Alignment: 32}
	if err := g.parse(); err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

func (g *GGUF) parse() error {
	r := &ggufReader{b: g.data}
	if string(r.b[:4]) != "GGUF" {
		return errors.New("gguf: bad magic (not a GGUF file)")
	}
	r.pos = 4
	g.Version = r.u32()
	if g.Version < 2 || g.Version > 3 {
		return fmt.Errorf("gguf: unsupported version %d", g.Version)
	}
	nTensors := int(r.u64())
	nKV := int(r.u64())
	for i := 0; i < nKV && r.err == nil; i++ {
		k := r.str()
		t := r.u32()
		g.Meta[k] = r.value(t, 0)
	}
	if a, ok := g.Uint("general.alignment"); ok && a > 0 {
		g.Alignment = int64(a)
	}
	infos := make([]*TensorInfo, 0, nTensors)
	for i := 0; i < nTensors && r.err == nil; i++ {
		ti := &TensorInfo{Name: r.str()}
		nd := int(r.u32())
		if nd > 4 {
			return fmt.Errorf("gguf: tensor %q has %d dims", ti.Name, nd)
		}
		ti.Dims = make([]int64, nd)
		for d := 0; d < nd; d++ {
			ti.Dims[d] = int64(r.u64())
		}
		ti.Type = GGMLType(r.u32())
		ti.Offset = int64(r.u64())
		infos = append(infos, ti)
	}
	if r.err != nil {
		return r.err
	}
	base := (int64(r.pos) + g.Alignment - 1) / g.Alignment * g.Alignment
	for _, ti := range infos {
		bs, ts, ok := ti.Type.typeInfo()
		if !ok {
			// Keep the tensor listed; loading code will complain if it is needed.
			g.Tensors[ti.Name] = ti
			g.Order = append(g.Order, ti.Name)
			continue
		}
		size := ti.Elements() / int64(bs) * int64(ts)
		start := base + ti.Offset
		if start < 0 || start+size > int64(len(g.data)) {
			return fmt.Errorf("gguf: tensor %q out of bounds", ti.Name)
		}
		ti.Data = g.data[start : start+size]
		g.Tensors[ti.Name] = ti
		g.Order = append(g.Order, ti.Name)
	}
	return nil
}

// Close unmaps the file. Tensor data slices become invalid.
func (g *GGUF) Close() error {
	if g.unmap != nil {
		err := g.unmap()
		g.unmap = nil
		g.data = nil
		return err
	}
	return nil
}

// String returns a string metadata value.
func (g *GGUF) String(key string) (string, bool) {
	v, ok := g.Meta[key].(string)
	return v, ok
}

// Uint returns an integer metadata value of any width.
func (g *GGUF) Uint(key string) (uint64, bool) {
	switch v := g.Meta[key].(type) {
	case uint8:
		return uint64(v), true
	case int8:
		return uint64(v), true
	case uint16:
		return uint64(v), true
	case int16:
		return uint64(v), true
	case uint32:
		return uint64(v), true
	case int32:
		return uint64(v), true
	case uint64:
		return v, true
	case int64:
		return uint64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// Float returns a floating point metadata value.
func (g *GGUF) Float(key string) (float64, bool) {
	switch v := g.Meta[key].(type) {
	case float32:
		return float64(v), true
	case float64:
		return v, true
	}
	if u, ok := g.Uint(key); ok {
		return float64(u), true
	}
	return 0, false
}

// Strings returns a string array metadata value.
func (g *GGUF) Strings(key string) []string {
	v, _ := g.Meta[key].([]string)
	return v
}

// Ints returns an integer array metadata value.
func (g *GGUF) Ints(key string) []int64 {
	switch v := g.Meta[key].(type) {
	case []int64:
		return v
	case []any:
		out := make([]int64, 0, len(v))
		for _, x := range v {
			switch n := x.(type) {
			case uint8:
				out = append(out, int64(n))
			case int8:
				out = append(out, int64(n))
			case uint16:
				out = append(out, int64(n))
			case int16:
				out = append(out, int64(n))
			case uint64:
				out = append(out, int64(n))
			case int64:
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}
