// From go-fast-odf internal/clean (itself go-fast-ooxml's), with its tests of
// the two fixes.

package clean

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
)

func TestString(t *testing.T) {
	cases := []struct {
		name, in string
		flags    Flags
		want     string
		removed  int
	}{
		{"plain", "hello world", Prose, "hello world", 0},
		{"plain kept verbatim", "  hello  ", Verbatim, "  hello  ", 0},
		{"plain trimmed", " \n\thello \n", Prose, "hello", 0},
		{"tab and line feed are content", "a\tb\nc", Prose, "a\tb\nc", 0},
		{"non-ASCII", " naïve café 日本語 😀 ", Prose, "naïve café 日本語 😀", 0},
		{"no-break space is trimmed", "\u00A0x\u00A0", Prose, "x", 0},
		{"carriage return", "a\r\nb\rc", Prose, "a\nb\nc", 0},
		{"vertical tab and form feed", "a\vb\fc", Prose, "a\nb\nc", 0},
		{"unicode line separators", "a\u0085b\u2028c\u2029d", Prose, "a\nb\nc\nd", 0},
		{"control characters removed", "a\x00b\x01c\x1fd\x7fe", Prose, "abcde", 4},
		{"C1 control characters removed", "a\u0080b\u009fc", Prose, "abc", 2},
		{"invalid UTF-8", "a\xffb\xc3", Prose, "a\uFFFDb\uFFFD", 0},
		{"ligatures expanded in prose", "o\uFB03ce \uFB01le \uFB02at \uFB00 \uFB04 \uFB05 \uFB06", Prose, "office file flat ff ffl st st", 0},
		{"ligatures kept verbatim", "\uFB01le", Verbatim, "\uFB01le", 0},
		{"verbatim still loses control characters", "\tif x {\x00\n", Verbatim, "\tif x {\n", 1},
		{"empty", "", Prose, "", 0},
		{"only white space", " \n\t ", Prose, "", 0},
		{"only control characters", "\x00\x01", Prose, "", 2},
	}
	for _, c := range cases {
		got, removed := String([]byte(c.in), c.flags)
		if got != c.want || removed != c.removed {
			t.Errorf("%s: got %q (%d removed), want %q (%d removed)", c.name, got, removed, c.want, c.removed)
		}
	}
}

func TestPlainTextDoesNotAllocateTwice(t *testing.T) {
	in := []byte("an ordinary cell value")
	if n := testing.AllocsPerRun(100, func() { String(in, Prose) }); n > 1 {
		t.Errorf("%v allocations for plain text, want 1 (the string itself)", n)
	}
}

func TestLabel(t *testing.T) {
	for in, want := range map[string]string{
		"word/media/image1.png":        "word/media/image1.png",
		"  padded  ":                   "padded",
		"we\x01ird\tname\nwith breaks": "weird name with breaks",
		"bad \xff byte":                "bad \uFFFD byte",
		"caf\u00e9":                    "caf\u00e9",
		"":                             "",
	} {
		if got := Label(in); got != want {
			t.Errorf("Label(%q) = %q, want %q", in, got, want)
		}
	}
	long := Label(strings.Repeat("\u00e9", 5000))
	if len(long) > MaxLabel+3 || !utf8.ValidString(long) || len(long) < MaxLabel/2 {
		t.Errorf("a long label came out %d bytes, valid=%v", len(long), utf8.ValidString(long))
	}
}

// The run of printable ASCII is found eight bytes at a time. Every byte
// value at every place in the eight must stop it where a byte-by-byte
// reading does, and the cleaned text must be what it was without the
// fast path.
func TestPrintableRun(t *testing.T) {
	slow := func(b []byte) int {
		n := 0
		for n < len(b) && b[n] >= 0x20 && b[n] < 0x7F {
			n++
		}
		return n
	}
	base := []byte("The quick brown fox jumps over ~ ")
	for at := 0; at < len(base); at++ {
		for c := 0; c < 256; c++ {
			b := append([]byte(nil), base...)
			b[at] = byte(c)
			for start := 0; start < 9; start++ {
				if got, want := printable(b[start:]), slow(b[start:]); got != want {
					t.Fatalf("byte %#x at %d, from %d: %d, want %d", c, at, start, got, want)
				}
			}
		}
	}
	// Two bytes that stop the run, in every pair of places: a borrow from
	// the first must not hide or invent the second.
	for _, pair := range [][2]byte{{0x00, 0x7F}, {0x7F, 0x00}, {0x1F, 0x80}, {0xFF, 0x20}, {0x7F, 0x7E}, {0x1F, 0x20}, {0x00, 0x21}} {
		for i := 0; i < 16; i++ {
			for j := 0; j < 16; j++ {
				b := []byte("abcdefghijklmnopqrstuvwx")
				b[j] = pair[1]
				b[i] = pair[0]
				if got, want := printable(b), slow(b); got != want {
					t.Fatalf("%#x at %d and %#x at %d: %d, want %d", pair[0], i, pair[1], j, got, want)
				}
			}
		}
	}
}

// Bounded says whether its bound left out anything but white space, and
// cuts as Label does.
func TestBounded(t *testing.T) {
	for _, c := range []struct {
		in    string
		limit int
		out   string
		cut   bool
	}{
		{"abc", 3, "abc", false},
		{"abcd", 3, "abc", true},
		{"abc   ", 3, "abc", false},
		{"abc \n d", 3, "abc", true},
	} {
		in := c.in
		if out, cut := Bounded(in, c.limit); out != c.out || cut != c.cut {
			t.Errorf("Bounded(%q, %d) = %q, %v", in, c.limit, out, cut)
		}
	}
	if out, cut := LabelCut(strings.Repeat("x", MaxLabel+88)); len(out) != MaxLabel || !cut {
		t.Errorf("LabelCut: %d bytes, %v", len(out), cut)
	}
	if out, cut := AddressCut(strings.Repeat("x", MaxLabel+88)); len(out) != MaxLabel+88 || cut {
		t.Errorf("AddressCut: %d bytes, %v", len(out), cut)
	}
	// A title of three-byte characters well past 512 bytes is kept
	// whole; one past the bound is cut where a character starts.
	cjk := strings.Repeat(string(rune(0x6F22)), 1000)
	if out, cut := LabelCut(cjk); out != cjk || cut {
		t.Errorf("a 3000-byte title: %d bytes, %v", len(out), cut)
	}
	cjk = strings.Repeat(string(rune(0x6F22)), 2000)
	if out, cut := LabelCut(cjk); !cut || len(out) != MaxLabel-MaxLabel%3 || !utf8.ValidString(out) || strings.ContainsRune(out, utf8.RuneError) {
		t.Errorf("a 6000-byte title: %d bytes, %v", len(out), cut)
	}
}

func BenchmarkAppend(b *testing.B) {
	for name, text := range map[string]string{
		"plain":    strings.Repeat("The quarterly figures for the northern region, as reported. ", 20),
		"accented": strings.Repeat("Les chiffres trimestriels de la région du nord, tels que déclarés. ", 20),
		"cjk":      strings.Repeat("北部地域の四半期の数字", 60),
	} {
		src := []byte(text)
		dst := make([]byte, 0, 2*len(src))
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			for b.Loop() {
				dst, _ = Append(dst[:0], src, Ligatures)
			}
		})
	}
}

// appendByRunes is Append as it was written before v0.1.17, decoding each
// character beyond ASCII: the reference the faster Append is held to.
func appendByRunes(dst, b []byte, flags Flags) ([]byte, int) {
	removed := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			i++
			switch {
			case c == '\r':
				if i < len(b) && b[i] == '\n' {
					i++
				}
				dst = append(dst, '\n')
			case c == '\v' || c == '\f':
				dst = append(dst, '\n')
			case (c < 0x20 && c != '\n' && c != '\t') || c == 0x7F:
				removed++
			default:
				dst = append(dst, c)
			}
			continue
		}
		r, size := utf8.DecodeRune(b[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			dst = utf8.AppendRune(dst, utf8.RuneError)
		case r == 0x85 || r == 0x2028 || r == 0x2029:
			dst = append(dst, '\n')
		case r < 0xA0:
			removed++
		case flags&Ligatures != 0 && r >= 0xFB00 && r <= 0xFB06:
			dst = append(dst, gofastcore.Ligature(r)...)
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return dst, removed
}

func TestAppendAsByRunes(t *testing.T) {
	check := func(b []byte) {
		t.Helper()
		for _, f := range []Flags{0, Ligatures} {
			got, gn := Append(nil, b, f)
			want, wn := appendByRunes(nil, b, f)
			if string(got) != string(want) || gn != wn {
				t.Fatalf("Append(%q, %d) = %q %d, want %q %d", b, f, got, gn, want, wn)
			}
		}
	}
	for _, s := range []string{"", "\u0085x\u2028y\u2029z\u0080\u009f\u00a0", "\ufb00\ufb06\ufb07\ufaff", "\xc2", "\xe2\x80", "\xef\xac",
		"\xed\xa0\x80", "\xf4\x90\x80\x80", "\xc0\x80", "\uFFFD\xff", "caf\u00e9 \u03bb\u03cc\u03b3\u03bf\u03c2\r\n\v\f\x01\x7f"} {
		for i := 0; i <= len(s); i++ {
			check([]byte(s[i:]))
		}
	}
	const pool = "ab \r\n\t\x01\x7f\x80\x85\x9f\xa0\xa8\xa9\xac\xbf\xc2\xc3\xdf\xe0\xe1\xe2\xec\xee\xef\xed\xf0\xf4\x90\xff"
	r := rand.New(rand.NewPCG(3, 4))
	for range 100000 {
		b := make([]byte, r.IntN(24))
		for i := range b {
			b[i] = pool[r.IntN(len(pool))]
		}
		check(b)
	}
}

// Plain, which finds printable ASCII eight bytes at a time, says what
// its definition says, a byte at a time: printable ASCII, line feeds and
// tabs.
func TestPlainByDefinition(t *testing.T) {
	plain := func(b []byte) bool {
		for _, c := range b {
			if c >= 0x80 || (c < 0x20 && c != '\n' && c != '\t') || c == 0x7F {
				return false
			}
		}
		return true
	}
	r := rand.New(rand.NewPCG(41, 42))
	for i := range 200000 {
		b := make([]byte, r.IntN(40))
		for k := range b {
			switch r.IntN(10) {
			case 0:
				b[k] = byte(r.IntN(256))
			case 1:
				b[k] = "\n\t"[r.IntN(2)]
			default:
				b[k] = byte(0x20 + r.IntN(0x5F))
			}
		}
		if got, want := Plain(b), plain(b); got != want {
			t.Fatalf("%d: Plain(%q) = %v, want %v", i, b, got, want)
		}
	}
}

// FuzzAppendAsByRunes holds Append to the reference on any input.
func FuzzAppendAsByRunes(f *testing.F) {
	f.Add([]byte("caf\u00e9 \u5317\u90e8\u2028x\ufb01\u0085\xed\xa0\x80\xe0\x80\x80"), true)
	f.Fuzz(func(t *testing.T, b []byte, lig bool) {
		var fl Flags
		if lig {
			fl = Ligatures
		}
		got, gn := Append(nil, b, fl)
		want, wn := appendByRunes(nil, b, fl)
		if string(got) != string(want) || gn != wn {
			t.Fatalf("Append(%q, %d) = %q %d, want %q %d", b, fl, got, gn, want, wn)
		}
	})
}
