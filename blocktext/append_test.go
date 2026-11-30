package blocktext

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core/clean"
)

// Append reads a run of words with single spaces between them at once;
// fed a word or a space at a time, it reads each on its own. The two give
// the same text and remove the same characters, in every mode, with
// control characters, invalid bytes, accents and other scripts between
// the spaces.
func TestAppendRunAtOnce(t *testing.T) {
	pieces := []string{"a", "word", string(rune(0xE9)) + "t" + string(rune(0xE9)), string(rune(0x436)) + string(rune(0x438)) + string(rune(0x437)) + string(rune(0x43D)) + string(rune(0x44C)), "\x01", "x\x02", "\x03y", "\xff", string(rune(0xFB01)) + "n", string(rune(0xA0)), "1.5", " ", " ", " ", "  ", "\t", "\n", string(rune(0x2028)), "\u0085"}
	r := rand.New(rand.NewPCG(21, 22))
	for i := range 50000 {
		var sb strings.Builder
		for range 1 + r.IntN(12) {
			sb.WriteString(pieces[r.IntN(len(pieces))])
		}
		s := sb.String()
		m := Mode(r.IntN(3))
		flags := clean.Flags(0)
		if r.IntN(2) == 0 {
			flags = clean.Ligatures
		}
		var whole, split Builder
		whole.Flags, split.Flags = flags, flags
		whole.AppendString(s, m)
		// The same text a word or a white space character at a time.
		for _, w := range splitWords(s) {
			split.AppendString(w, m)
		}
		a, _, _ := whole.Finish()
		b, _, _ := split.Finish()
		if a != b || whole.Removed != split.Removed {
			t.Fatalf("%d: %q mode %d flags %d: %q removed %d, word by word %q removed %d", i, s, m, flags, a, whole.Removed, b, split.Removed)
		}
	}
}

// splitWords cuts s before and after each space.
func splitWords(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			if i > start {
				out = append(out, s[start:i])
			}
			out = append(out, " ")
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// Append in Keep mode cleans t in one pass and writes it as AppendClean
// does; read a run at a time, as the other modes are, it gives the same
// text and removes the same characters: every line end, control
// characters, invalid bytes and ligatures included.
func TestAppendKeep(t *testing.T) {
	pieces := []string{"a", string(rune(0xE9)), string(rune(0x436)), "\x01", "\xff", string(rune(0xFB01)), string(rune(0xA0)), " ", "  ", "\t", "\n", "\r", "\r\n", "\f", "\v", string(rune(0x2028)), string(rune(0x2029)), "\u0085", "\x00", "\u0096"}
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 100000 {
		var sb strings.Builder
		for range 1 + r.IntN(10) {
			sb.WriteString(pieces[r.IntN(len(pieces))])
		}
		s := sb.String()
		flags := clean.Flags(0)
		if r.IntN(2) == 0 {
			flags = clean.Ligatures
		}
		var a, b Builder
		a.Flags, b.Flags = flags, flags
		a.KeepIndent, b.KeepIndent = i%3 == 0, i%3 == 0
		a.AppendString(s, Keep)
		b.appendModes([]byte(s), Keep)
		ta, _, _ := a.Finish()
		tb, _, _ := b.Finish()
		if ta != tb || a.Removed != b.Removed {
			t.Fatalf("%d: %q flags %d: Append %q %d, a run at a time %q %d", i, s, flags, ta, a.Removed, tb, b.Removed)
		}
	}
}

// Append cleans each byte of a run twice at most, also when cleaning
// removes a character from a long run of words: v0.1.28 cleaned the run
// again from each word to its end, which took the square of its length
// (go-fast-xml's XML_TO_CORE_V0_1_28.md).
func TestAppendLinear(t *testing.T) {
	var cleaned int
	cleanCounted = &cleaned
	defer func() { cleanCounted = nil }()
	word := "arr" + string(rune(0xEA)) + "t "
	for _, end := range []string{string(rune(0x80)), "\x01", "fin"} {
		for _, m := range []Mode{Collapse, KeepLineEnds, Keep} {
			text := strings.Repeat(word, 4000) + end
			cleaned = 0
			var b Builder
			b.AppendString(text, m)
			b.Finish()
			if cleaned > 2*len(text) {
				t.Errorf("end %q mode %d: %d bytes cleaned for %d", end, m, cleaned, len(text))
			}
		}
	}
}

// appendLocal hands Append text built in a buffer of its own, as a reader
// does with a run's text. The buffer stays on the stack unless Append's
// text escapes.
//
//go:noinline
func appendLocal(b *Builder, s string, m Mode) {
	var buf [64]byte
	b.Append(append(buf[:0], s...), m)
}

// appendStringLocal is appendLocal for AppendString: a short string made
// from a buffer that does not escape stays on the stack too.
//
//go:noinline
func appendStringLocal(b *Builder, s string, m Mode) {
	var buf [64]byte
	b.AppendString(string(append(buf[:0], s...)), m)
}

// TestAppendNoEscape checks that the text given to Append and
// AppendString does not escape, so that a caller's buffer for it costs
// no allocation (v0.1.29 and v0.1.30 made it escape: go-fast-msbin).
// Each case takes another way through Append: plain text, text to clean,
// a run in which cleaning removes a character, and Keep mode.
func TestAppendNoEscape(t *testing.T) {
	if testing.CoverMode() != "" {
		t.Skip("coverage counters change allocations")
	}
	cases := []string{
		"plain words here",
		"arr" + string(rune(0xEA)) + "t and more",
		"one " + string(rune(0x80)) + " two\x01 three",
		"a\tb\n\nc  d",
	}
	for _, s := range cases {
		for _, m := range []Mode{Collapse, KeepLineEnds, Keep} {
			var b Builder
			for _, f := range []func(*Builder, string, Mode){appendLocal, appendStringLocal} {
				f(&b, s, m) // the builder's own buffers grow once
				b.Reset()
				if n := testing.AllocsPerRun(20, func() { f(&b, s, m); b.Reset() }); n != 0 {
					t.Errorf("mode %d, %q: %v allocations a call", m, s, n)
				}
			}
		}
	}
}
