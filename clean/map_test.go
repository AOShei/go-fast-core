package clean

import (
	"math/rand/v2"
	"testing"
)

// mapPieces are the kinds of input a Map steps over: printable ASCII, line
// breaks of each kind, control characters, C1 controls, a ligature, an
// invalid byte, characters of two, three and four bytes.
var mapPieces = []string{"a", "Zé ", "\n", "\r\n", "\r", "\t", "\v", "\x00", "\x7f", "\u0085", "\u0081", " ",
	"ﬁ", "ﬃ", "\xff", "\xc3", "日本", "😀", " ", "  "}

// For every offset of the output, the input before Source(k) and the
// input from it give, cleaned apart, the output before and after a place
// at or before k, at the start of the character k is in: the Map steps as
// Append does.
func TestStringMap(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		var b []byte
		for range r.IntN(40) {
			b = append(b, mapPieces[r.IntN(len(mapPieces))]...)
		}
		for _, flags := range []Flags{Verbatim, Ligatures, Prose} {
			s, _, m := StringMap(b, flags)
			plain := flags &^ Trim
			full, _ := Append(nil, b, plain)
			_, _, m2 := StringMap(b, flags) // asked out of order below
			prev := 0
			for k := 0; k <= len(s); k++ {
				i := m.Source(k)
				if i < prev {
					t.Fatalf("%q %v: Source(%d) = %d, before %d", b, flags, k, i, prev)
				}
				prev = i
				if j := m2.Source(len(s) - k); j != func() int { _, _, m3 := StringMap(b, flags); return m3.Source(len(s) - k) }() {
					t.Fatalf("%q %v: Source(%d) depends on the order asked", b, flags, len(s)-k)
				}
				if k == len(s) {
					if i != len(b) {
						t.Fatalf("%q %v: the end maps to %d, not %d", b, flags, i, len(b))
					}
					continue
				}
				before, _ := Append(nil, b[:i], plain)
				after, _ := Append(nil, b[i:], plain)
				if string(before)+string(after) != string(full) {
					t.Fatalf("%q %v: Source(%d) = %d is not between characters", b, flags, k, i)
				}
				lead := 0
				if flags&Trim != 0 {
					lead = m.lead
				}
				if len(before) > k+lead || len(before)+len(after) <= k+lead {
					t.Fatalf("%q %v: Source(%d) = %d gives %d bytes before it", b, flags, k, i, len(before))
				}
				if first := firstOut(b[i:], plain); len(before)+first <= k+lead {
					t.Fatalf("%q %v: Source(%d) = %d: the character there ends before %d", b, flags, k, i, k)
				}
			}
		}
	}
}

// firstOut is how many bytes the first character of b that gives any
// writes.
func firstOut(b []byte, flags Flags) int {
	for i := 0; i < len(b); {
		in, out := step(b, i, flags)
		if out > 0 {
			return out
		}
		i += in
	}
	return 0
}
