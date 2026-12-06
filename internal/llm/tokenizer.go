package llm

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Token attribute values stored in tokenizer.ggml.token_type.
const (
	tokNormal      = 1
	tokUnknown     = 2
	tokControl     = 3
	tokUserDefined = 4
	tokUnused      = 5
	tokByte        = 6
)

// Tokenizer is a GPT-2 style byte-level BPE tokenizer (the format used by
// Qwen, Llama 3 and most current open models).
type Tokenizer struct {
	vocab     []string
	types     []int32
	ids       map[string]int32
	ranks     map[string]int32
	pre       string
	withMarks bool

	specials   map[rune][]int32 // first rune -> special token ids, longest first
	byteToRune [256]rune
	runeToByte map[rune]byte

	EOS   int32
	EOG   map[int32]bool
	cache sync.Map // piece -> []int32
}

// NewTokenizerFromGGUF builds the tokenizer stored in a GGUF file.
func NewTokenizerFromGGUF(g *GGUF) (*Tokenizer, error) {
	model, _ := g.String("tokenizer.ggml.model")
	if model != "gpt2" {
		return nil, errors.New("tokenizer: only byte-level BPE (gpt2) vocabularies are supported, got " + model)
	}
	t := &Tokenizer{
		vocab: g.Strings("tokenizer.ggml.tokens"),
		ids:   map[string]int32{},
		ranks: map[string]int32{},
		EOG:   map[int32]bool{},
	}
	if len(t.vocab) == 0 {
		return nil, errors.New("tokenizer: empty vocabulary")
	}
	t.pre, _ = g.String("tokenizer.ggml.pre")
	t.withMarks = t.pre == "qwen35"
	types := g.Ints("tokenizer.ggml.token_type")
	t.types = make([]int32, len(t.vocab))
	for i := range t.types {
		t.types[i] = tokNormal
		if i < len(types) {
			t.types[i] = int32(types[i])
		}
	}
	for i, s := range t.vocab {
		t.ids[s] = int32(i)
	}
	for i, m := range g.Strings("tokenizer.ggml.merges") {
		t.ranks[m] = int32(i)
	}
	// byte <-> unicode mapping from GPT-2.
	t.runeToByte = map[rune]byte{}
	n := 0
	for b := 0; b < 256; b++ {
		if (b >= '!' && b <= '~') || (b >= 0xA1 && b <= 0xAC) || (b >= 0xAE && b <= 0xFF) {
			t.byteToRune[b] = rune(b)
		} else {
			t.byteToRune[b] = rune(256 + n)
			n++
		}
		t.runeToByte[t.byteToRune[b]] = byte(b)
	}
	// special tokens
	t.specials = map[rune][]int32{}
	for i, s := range t.vocab {
		if (t.types[i] == tokControl || t.types[i] == tokUserDefined) && s != "" {
			r, _ := utf8.DecodeRuneInString(s)
			t.specials[r] = append(t.specials[r], int32(i))
		}
	}
	for r, list := range t.specials {
		sort.Slice(list, func(a, b int) bool { return len(t.vocab[list[a]]) > len(t.vocab[list[b]]) })
		t.specials[r] = list
	}
	if eos, ok := g.Uint("tokenizer.ggml.eos_token_id"); ok {
		t.EOS = int32(eos)
		t.EOG[t.EOS] = true
	}
	for _, s := range []string{"<|im_end|>", "<|endoftext|>", "<|eot_id|>", "<|end|>"} {
		if id, ok := t.ids[s]; ok {
			t.EOG[id] = true
		}
	}
	return t, nil
}

// VocabSize returns the number of tokens.
func (t *Tokenizer) VocabSize() int { return len(t.vocab) }

// TokenID looks up a token by its exact vocabulary string.
func (t *Tokenizer) TokenID(s string) (int32, bool) {
	id, ok := t.ids[s]
	return id, ok
}

// IsSpecial reports whether id is a control token.
func (t *Tokenizer) IsSpecial(id int32) bool {
	if id < 0 || int(id) >= len(t.types) {
		return false
	}
	return t.types[id] == tokControl
}

// Encode tokenizes text. When allowControl is false, control tokens such as
// <|im_start|> in the text are treated as plain characters (user-defined
// tokens are always recognised, matching llama.cpp).
func (t *Tokenizer) Encode(text string, allowControl bool) []int32 {
	var out []int32
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if cands, ok := t.specials[r]; ok {
			matched := int32(-1)
			for _, id := range cands {
				if !allowControl && t.types[id] == tokControl {
					continue
				}
				if strings.HasPrefix(text[i:], t.vocab[id]) {
					matched = id
					break
				}
			}
			if matched >= 0 {
				out = t.encodeOrdinary(text[start:i], out)
				out = append(out, matched)
				i += len(t.vocab[matched])
				start = i
				continue
			}
		}
		i += size
	}
	return t.encodeOrdinary(text[start:], out)
}

func (t *Tokenizer) encodeOrdinary(text string, out []int32) []int32 {
	if text == "" {
		return out
	}
	for _, piece := range preTokenize(text, t.withMarks) {
		out = append(out, t.bpe(piece)...)
	}
	return out
}

func (t *Tokenizer) bpe(piece string) []int32 {
	if v, ok := t.cache.Load(piece); ok {
		return v.([]int32)
	}
	// map bytes to byte-level runes
	syms := make([]string, 0, len(piece))
	for i := 0; i < len(piece); i++ {
		syms = append(syms, string(t.byteToRune[piece[i]]))
	}
	for len(syms) > 1 {
		best := int32(-1)
		bi := -1
		for i := 0; i+1 < len(syms); i++ {
			if r, ok := t.ranks[syms[i]+" "+syms[i+1]]; ok && (best < 0 || r < best) {
				best, bi = r, i
			}
		}
		if bi < 0 {
			break
		}
		a, b := syms[bi], syms[bi+1]
		merged := a + b
		next := make([]string, 0, len(syms))
		for i := 0; i < len(syms); i++ {
			if i+1 < len(syms) && syms[i] == a && syms[i+1] == b {
				next = append(next, merged)
				i++
				continue
			}
			next = append(next, syms[i])
		}
		syms = next
	}
	ids := make([]int32, 0, len(syms))
	for _, s := range syms {
		if id, ok := t.ids[s]; ok {
			ids = append(ids, id)
			continue
		}
		// fall back to single byte tokens
		for _, r := range s {
			if id, ok := t.ids[string(r)]; ok {
				ids = append(ids, id)
			}
		}
	}
	if len(piece) < 256 {
		t.cache.Store(piece, ids)
	}
	return ids
}

// Decode turns tokens back into text. Control tokens are skipped unless keepSpecial.
func (t *Tokenizer) Decode(ids []int32, keepSpecial bool) string {
	var buf []byte
	for _, id := range ids {
		buf = t.appendTokenBytes(buf, id, keepSpecial)
	}
	return string(buf)
}

func (t *Tokenizer) appendTokenBytes(buf []byte, id int32, keepSpecial bool) []byte {
	if id < 0 || int(id) >= len(t.vocab) {
		return buf
	}
	s := t.vocab[id]
	switch t.types[id] {
	case tokControl:
		if keepSpecial {
			buf = append(buf, s...)
		}
		return buf
	case tokUserDefined:
		return append(buf, s...)
	}
	for _, r := range s {
		if b, ok := t.runeToByte[r]; ok {
			buf = append(buf, b)
		} else {
			buf = utf8.AppendRune(buf, r)
		}
	}
	return buf
}

// StreamDecoder converts a token stream into text without splitting UTF-8
// sequences that straddle token boundaries.
type StreamDecoder struct {
	t       *Tokenizer
	pending []byte
}

// NewStreamDecoder creates a decoder for streaming output.
func (t *Tokenizer) NewStreamDecoder() *StreamDecoder { return &StreamDecoder{t: t} }

// Push adds a token and returns any text that is now complete.
func (d *StreamDecoder) Push(id int32) string {
	d.pending = d.t.appendTokenBytes(d.pending, id, false)
	// emit the longest valid UTF-8 prefix
	n := len(d.pending)
	cut := n
	for i := n - 1; i >= 0 && i >= n-4; i-- {
		c := d.pending[i]
		if c&0xC0 == 0x80 {
			continue // continuation byte
		}
		if c >= 0xC0 { // lead byte: check whether its sequence is complete
			need := 2
			if c >= 0xF0 {
				need = 4
			} else if c >= 0xE0 {
				need = 3
			}
			if n-i < need {
				cut = i
			}
		}
		break
	}
	out := string(d.pending[:cut])
	d.pending = append(d.pending[:0], d.pending[cut:]...)
	return out
}

// Flush returns any remaining bytes.
func (d *StreamDecoder) Flush() string {
	out := string(d.pending)
	d.pending = d.pending[:0]
	return out
}

// ---------------------------------------------------------------------------
// Pre-tokenizer: a hand-written equivalent of the Qwen2/Qwen3.5 split regex
//
//	(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\r\n\p{L}\p{N}]?[\p{L}\p{M}]+|\p{N}|
//	 ?[^\s\p{L}\p{M}\p{N}]+[\r\n]*|\s*[\r\n]+|\s+(?!\S)|\s+
//
// (\p{M} is only part of the letter class for the qwen35 variant). Go's RE2
// engine has no look-ahead, so the alternation is evaluated by hand.
// ---------------------------------------------------------------------------

func preTokenize(s string, withMarks bool) []string {
	rs := []rune(s)
	n := len(rs)
	out := make([]string, 0, n/3+1)
	isL := func(r rune) bool {
		return unicode.IsLetter(r) || (withMarks && unicode.Is(unicode.M, r))
	}
	isN := func(r rune) bool { return unicode.IsNumber(r) }
	isS := func(r rune) bool { return unicode.IsSpace(r) }
	isNL := func(r rune) bool { return r == '\r' || r == '\n' }

	i := 0
	for i < n {
		r := rs[i]
		// 1. contractions
		if r == '\'' && i+1 < n {
			c1 := unicode.ToLower(rs[i+1])
			m := 0
			switch c1 {
			case 's', 't', 'm', 'd':
				m = 2
			case 'r', 'v':
				if i+2 < n && unicode.ToLower(rs[i+2]) == 'e' {
					m = 3
				}
			case 'l':
				if i+2 < n && unicode.ToLower(rs[i+2]) == 'l' {
					m = 3
				}
			}
			if m > 0 {
				out = append(out, string(rs[i:i+m]))
				i += m
				continue
			}
		}
		// 2. optional non-letter/number prefix + letters
		{
			j := i
			if !isL(r) && !isN(r) && !isNL(r) {
				j++
			}
			if j < n && isL(rs[j]) {
				for j < n && isL(rs[j]) {
					j++
				}
				out = append(out, string(rs[i:j]))
				i = j
				continue
			}
		}
		// 3. single number
		if isN(r) {
			out = append(out, string(r))
			i++
			continue
		}
		// 4. optional space + punctuation run + trailing newlines
		{
			j := i
			if r == ' ' {
				j++
			}
			k := j
			for k < n && !isS(rs[k]) && !isL(rs[k]) && !isN(rs[k]) {
				k++
			}
			if k > j {
				for k < n && isNL(rs[k]) {
					k++
				}
				out = append(out, string(rs[i:k]))
				i = k
				continue
			}
		}
		// 5-7. whitespace
		if isS(r) {
			k := i
			for k < n && isS(rs[k]) {
				k++
			}
			last := -1
			for m := k - 1; m >= i; m-- {
				if isNL(rs[m]) {
					last = m
					break
				}
			}
			switch {
			case last >= 0:
				out = append(out, string(rs[i:last+1]))
				i = last + 1
			case k == n:
				out = append(out, string(rs[i:k]))
				i = k
			case k-i >= 2:
				out = append(out, string(rs[i:k-1]))
				i = k - 1
			default:
				out = append(out, string(rs[i:k]))
				i = k
			}
			continue
		}
		out = append(out, string(r))
		i++
	}
	return out
}
