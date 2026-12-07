package clean

import (
	"bytes"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
)

// Map takes offsets in a string that String made back to offsets in the
// bytes it was made from, so that text taken from a file can be cited by
// the bytes it came from. It steps through the input as Append does, a
// character at a time (a carriage return and the line feed after it are
// one), and remembers where the last call stopped: offsets asked for in
// increasing order cost one pass over the input in all. It holds the
// input and nothing in proportion to it. A Map is not safe for use by more
// than one goroutine at once.
type Map struct {
	src   []byte
	flags Flags
	lead  int // output bytes trimmed at the start (Trim)
	n     int // the length of the string made
	// The last place reached: a character boundary in the input and the
	// output written before it, the trimmed start included.
	in, out int
}

// StringMap is String, and a Map from offsets in s back to offsets in b.
func StringMap(b []byte, flags Flags) (s string, removed int, m *Map) {
	s, removed = String(b, flags)
	m = &Map{src: b, flags: flags, n: len(s)}
	if flags&Trim != 0 {
		// What Trim took off the start, as the untrimmed text has it.
		out, _ := Append(nil, b, flags)
		m.lead = len(out) - len(bytes.TrimLeftFunc(out, unicode.IsSpace))
	}
	return s, removed, m
}

// Source returns the offset in the input of the character that gave the
// byte at offset k of the output: where the text from k on came from. An
// offset at or past the end of the output gives the end of the input.
// Characters that give nothing (removed control characters) before that
// character are passed over.
func (m *Map) Source(k int) int {
	if m == nil {
		return k
	}
	if k >= m.n {
		return len(m.src)
	}
	k += m.lead
	if k < m.out {
		m.in, m.out = 0, 0
	}
	for m.in < len(m.src) {
		in, out := step(m.src, m.in, m.flags)
		if out > 0 && m.out+out > k {
			return m.in
		}
		m.in += in
		m.out += out
	}
	return len(m.src)
}

// step returns how many bytes of b, from i, the next character takes, and
// how many bytes Append writes for it: what Append does, a character at a
// time.
func step(b []byte, i int, flags Flags) (in, out int) {
	c := b[i]
	if c < 0x80 {
		switch {
		case c == '\r':
			if i+1 < len(b) && b[i+1] == '\n' {
				return 2, 1
			}
			return 1, 1
		case c == '\v' || c == '\f':
			return 1, 1
		case (c < 0x20 && c != '\n' && c != '\t') || c == 0x7F:
			return 1, 0
		}
		return 1, 1
	}
	n := charset.UTF8Len(b[i:])
	switch {
	case n == 0:
		return 1, len("�")
	case n == 2 && c == 0xC2 && b[i+1] == 0x85,
		n == 3 && c == 0xE2 && b[i+1] == 0x80 && (b[i+2] == 0xA8 || b[i+2] == 0xA9):
		return n, 1
	case n == 2 && c == 0xC2 && b[i+1] < 0xA0:
		return n, 0
	case n == 3 && flags&Ligatures != 0 && c == 0xEF && b[i+1] == 0xAC && b[i+2] <= 0x86:
		return n, len(ligature(b[i+2]))
	}
	return n, n
}

// ligature returns the letters of the ligature U+FB00 to U+FB06 whose last
// UTF-8 byte is c (0x80 to 0x86).
func ligature(c byte) string { return gofastcore.Ligature(0xFB00 + rune(c-0x80)) }
