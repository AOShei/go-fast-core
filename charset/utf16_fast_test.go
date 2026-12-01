package charset

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
)

// Decoder.Decode's UTF-16 fast path gives what Decode gives, a character
// at a time, in pieces of any size: ASCII, two- and three-byte UTF-8, the
// edges of the surrogates, pairs, lone and reversed surrogates, U+FFFD in
// the input (counted), and an odd byte at the end.
func TestUTF16FastPath(t *testing.T) {
	units := []uint16{'a', 0x7F, 0x80, 0x7FF, 0x800, 0xD7FF, 0xD800, 0xDBFF, 0xDC00, 0xDFFF, 0xE000, 0xFFFD, 0xFFFF, 0xE9, 0x6587}
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 3000 {
		var src []byte
		for range r.IntN(40) {
			u := units[r.IntN(len(units))]
			if r.IntN(4) == 0 { // a valid pair
				src = binary.LittleEndian.AppendUint16(src, 0xD83D)
				u = 0xDE00
			}
			src = binary.LittleEndian.AppendUint16(src, u)
		}
		if i%3 == 0 {
			src = append(src, 0x41) // an odd byte at the end
		}
		for _, enc := range []Encoding{UTF16LE, UTF16BE} {
			want, wantBad := decodeAll(t, src, enc)
			var d Decoder
			d.Reset(enc)
			var got []byte
			bad, rest := 0, src
			for len(rest) > 0 {
				k := min(len(rest), 1+r.IntN(7))
				var used, b int
				got, used, b = d.Decode(got, rest[:k], k == len(rest))
				bad += b
				// What a piece leaves is decoded with the next.
				rest = append(append([]byte(nil), rest[used:k]...), rest[k:]...)
				if used == 0 && k == len(rest) {
					break
				}
			}
			if string(got) != want || bad != wantBad {
				t.Fatalf("%v % x: %q (%d bad), want %q (%d bad)", enc, src, got, bad, want, wantBad)
			}
		}
	}
}
