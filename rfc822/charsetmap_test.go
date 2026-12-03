package rfc822

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

// For a stateless character set named outright, the bytes before
// Source(k) and those from it decode, apart, to the text before k and
// after it, for every k that starts a character.
func TestCharsetMap(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	pieces := map[string][]string{
		"windows-1252":  {"a", "Caf\xe9", " ", "\r\n", "\x80", "\x81", "\x9c"},
		"shift_jis":     {"a", "\x82\xa0", "\x93\xfa\x96\x7b", " ", "\x81", "\xff", "\xa1"},
		"utf-16le":      {"a\x00", "\xe9\x00", "\x3d\xd8\x00\xde", "\x00\xd8", "\n\x00", "x"},
		"utf-8":         {"a", "é", "日", "\xff", "\xc3", "😀", "\n"},
		"x-unknown-set": {"a", "\xe9", "\x80", " ", "\n"},
	}
	for label, ps := range pieces {
		for range 2000 {
			var b []byte
			for range r.IntN(25) {
				b = append(b, ps[r.IntN(len(ps))]...)
			}
			s, _, m := DecodeCharsetMap(label, "", b)
			prev := 0
			for k := 0; k <= len(s); k++ {
				i := m.Source(k)
				if i < prev {
					t.Fatalf("%s %q: Source(%d) = %d after %d", label, b, k, i, prev)
				}
				prev = i
				if k < len(s) && !utf8.RuneStart(s[k]) {
					continue
				}
				before, _ := DecodeCharset(label, b[:i])
				after, _ := DecodeCharset(label, b[i:])
				if before+after != s || len(before) != k {
					t.Fatalf("%s %q: Source(%d) = %d splits it into %q and %q, of %q", label, b, k, i, before, after, s)
				}
			}
		}
	}
}

// The repaired decoding of UTF-8 steps as strings.ToValidUTF8 decodes.
func TestCharsetMapRepaired(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	ps := []string{"a", "é", "\xff", "\xc3", "\x80\x80", "日", "\xe6\x97", " "}
	for range 5000 {
		var b []byte
		for range r.IntN(20) {
			b = append(b, ps[r.IntN(len(ps))]...)
		}
		var got strings.Builder
		for i := 0; i < len(b); {
			in, out := stepRepaired(b, i)
			piece := strings.ToValidUTF8(string(b[i:i+in]), "�")
			if len(piece) != out {
				t.Fatalf("%q at %d: %d bytes give %q, stepped as %d", b, i, in, piece, out)
			}
			got.WriteString(piece)
			i += in
		}
		if want := strings.ToValidUTF8(string(b), "�"); got.String() != want {
			t.Fatalf("%q: stepped to %q, not %q", b, got.String(), want)
		}
	}
}
