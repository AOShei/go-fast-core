package rfc822

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// qpOld is QuotedPrintable before its lines were read by qpLineAt.
func qpOld(in []byte) []byte {
	out := make([]byte, 0, len(in))
	for len(in) > 0 {
		var line []byte
		eol := false
		if i := bytes.IndexByte(in, '\n'); i >= 0 {
			line, in, eol = in[:i], in[i+1:], true
		} else {
			line, in = in, nil
		}
		line = bytes.TrimSuffix(line, []byte("\r"))
		line = bytes.TrimRight(line, " \t")
		soft := false
		if bytes.HasSuffix(line, []byte("=")) {
			soft, line = true, line[:len(line)-1]
		}
		for i := 0; i < len(line); i++ {
			c := line[i]
			if c == '=' && i+2 < len(line) && isHex(line[i+1]) && isHex(line[i+2]) {
				out = append(out, unhex(line[i+1])<<4|unhex(line[i+2]))
				i += 2
				continue
			}
			out = append(out, c)
		}
		if eol && !soft {
			out = append(out, '\n')
		}
	}
	return out
}

var qpPieces = []string{"abc", "Caf=C3=A9", "=\r\n", "=\n", " \r\n", "\t\n", "\n", "\r\n", "=ZZ", "=", "=4", "  ", "\r", "x y", "=0A", "=3D", "= \n"}

func TestQuotedPrintableMap(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 5000 {
		var in []byte
		for range r.IntN(30) {
			in = append(in, qpPieces[r.IntN(len(qpPieces))]...)
		}
		out := QuotedPrintable(in)
		if old := qpOld(in); !bytes.Equal(out, old) {
			t.Fatalf("%q: %q, before %q", in, out, old)
		}
		m := NewTransferMap("Quoted-Printable", in)
		prev := 0
		starts := []int{0}
		for k := 0; k <= len(out); k++ {
			i := m.Source(k)
			if i < prev || m.End(k) != i {
				t.Fatalf("%q: Source(%d) = %d after %d, End %d", in, k, i, prev, m.End(k))
			}
			prev = i
			if k == len(out) {
				if i != len(in) {
					t.Fatalf("%q: the end maps to %d", in, i)
				}
				continue
			}
			// The byte at i gives out[k]: an escape, the character, or the
			// line break (at the whitespace before it, or the break).
			switch {
			case in[i] == '=' && i+2 < len(in) && isHex(in[i+1]) && isHex(in[i+2]) && out[k] == unhex(in[i+1])<<4|unhex(in[i+2]):
			case in[i] == out[k]:
			case out[k] == '\n' && bytes.IndexByte(in[i:], '\n') >= 0 && len(bytes.Trim(in[i:i+bytes.IndexByte(in[i:], '\n')], " \t\r")) == 0:
			default:
				t.Fatalf("%q: Source(%d) = %d (%q) does not give %q", in, k, i, in[i:], out[k])
			}
			if out[k] == '\n' {
				starts = append(starts, k+1)
			}
		}
		// Between two line starts, the body as written decodes to the
		// text between them.
		m2 := NewTransferMap("quoted-printable", in)
		for x := 0; x < len(starts); x++ {
			for y := x + 1; y < len(starts); y++ {
				a, b := starts[x], starts[y]
				if got := QuotedPrintable(in[m2.Source(a):m2.Source(b)]); !bytes.Equal(got, out[a:b]) {
					t.Fatalf("%q: lines %d to %d decode to %q, not %q", in, a, b, got, out[a:b])
				}
			}
		}
	}
}

func TestBase64Map(t *testing.T) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	r := rand.New(rand.NewPCG(5, 6))
	for range 3000 {
		var in []byte
		for range r.IntN(60) {
			switch r.IntN(12) {
			case 0:
				in = append(in, "\r\n"...)
			case 1:
				in = append(in, ' ')
			default:
				in = append(in, alphabet[r.IntN(64)])
			}
		}
		if r.IntN(4) == 0 {
			in = append(in, "=="...)
		}
		out := Base64(in)
		m := NewTransferMap("BASE64", in)
		ps, pe := 0, 0
		for k := 0; k <= len(out); k++ {
			s, e := m.Source(k), m.End(k)
			if s < ps || e < pe {
				t.Fatalf("%q: offset %d: Source %d after %d, End %d after %d", in, k, s, ps, e, pe)
			}
			ps, pe = s, e
		}
		for a := 0; a <= len(out); a += 3 {
			for b := a + 1; b <= len(out); b++ {
				src := in[m.Source(a):m.End(b)]
				if got := Base64(src); !bytes.Equal(got, out[a:b]) {
					t.Fatalf("%q: bytes %d to %d from %q decode to %q, not %q", in, a, b, src, got, out[a:b])
				}
			}
		}
	}
	if NewTransferMap("7bit", nil) != nil || NewTransferMap("", nil).Source(5) != 5 {
		t.Error("an encoding with nothing to map is not the identity")
	}
}
