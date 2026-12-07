package rfc822

import (
	"unicode/utf8"

	core "github.com/go-fast-docs/go-fast-core/charset"
)

// CharsetMap takes offsets in text that DecodeCharsetMap returned back to
// offsets in the bytes it was decoded from. It is go-fast-core charset's
// Map where that package decoded the text, and otherwise steps through
// the bytes as the decoding did: an invalid sequence of UTF-8 as one
// U+FFFD (strings.ToValidUTF8), a byte of a set this package does not
// know beyond ASCII as one. It remembers where the last call stopped, so
// offsets asked for in increasing order cost one pass in all. A nil
// CharsetMap is the identity. It is not safe for use by more than one
// goroutine at once.
type CharsetMap struct {
	decoded *core.Map
	src     []byte
	step    func(b []byte, i int) (in, out int)
	in, out int // the place reached: a character boundary, and the text before it
}

func newCharsetMap(b []byte, step func([]byte, int) (int, int), mapped bool) *CharsetMap {
	if !mapped {
		return nil
	}
	return &CharsetMap{src: b, step: step}
}

func decodedMap(m *core.Map, mapped bool) *CharsetMap {
	if !mapped {
		return nil
	}
	return &CharsetMap{decoded: m}
}

// Source returns the offset in the bytes of the character that gave the
// text at offset k; an offset at or past the end of the text gives the end
// of the bytes.
func (m *CharsetMap) Source(k int) int {
	switch {
	case m == nil:
		return k
	case m.decoded != nil:
		return int(m.decoded.Source(k))
	}
	if k < m.out {
		m.in, m.out = 0, 0
	}
	for m.in < len(m.src) {
		in, out := m.step(m.src, m.in)
		if m.out+out > k {
			return m.in
		}
		m.in += in
		m.out += out
	}
	return len(m.src)
}

// stepRepaired steps as strings.ToValidUTF8 decodes: a character as it
// is, and a run of bytes that are not UTF-8 as one U+FFFD.
func stepRepaired(b []byte, i int) (in, out int) {
	if r, n := utf8.DecodeRune(b[i:]); r != utf8.RuneError || n > 1 {
		return n, n
	}
	j := i + 1
	for j < len(b) {
		if r, n := utf8.DecodeRune(b[j:]); r != utf8.RuneError || n > 1 {
			break
		}
		j++
	}
	return j - i, len("�")
}

// stepUnknown steps as a set this package does not know is decoded: ASCII
// as it is, any other byte as U+FFFD.
func stepUnknown(b []byte, i int) (in, out int) {
	if b[i] < 0x80 {
		return 1, 1
	}
	return 1, len("�")
}
