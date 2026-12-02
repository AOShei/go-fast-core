package rfc822

import (
	"bytes"
	"encoding/base64"
	"math/rand/v2"
	"strings"
	"testing"
)

// base64Before is Base64 as it was before it shared its loop with
// Base64Checked: the tests hold both to it.
func base64Before(in []byte) []byte {
	out := make([]byte, 0, len(in)/4*3+3)
	var buf [4096]byte
	n := 0
	flush := func(final bool) {
		k := n
		if !final {
			k -= k % 4
		} else if k%4 == 1 {
			k--
		}
		dst := out[len(out) : len(out)+base64.RawStdEncoding.DecodedLen(k)]
		m, _ := base64.RawStdEncoding.Decode(dst, buf[:k])
		out = out[:len(out)+m]
		n = copy(buf[:], buf[k:n])
	}
loop:
	for _, c := range in {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/':
			buf[n] = c
			n++
			if n == len(buf) {
				flush(false)
			}
		case c == '=':
			break loop
		}
	}
	flush(true)
	return out
}

// checkBase64 holds Base64 and Base64Checked to base64Before and
// Base64Bad: the same bytes, the same capacity, the same answer.
func checkBase64(t *testing.T, in []byte) {
	t.Helper()
	want := base64Before(in)
	for _, got := range [][]byte{Base64(in), first(Base64Checked(in))} {
		if !bytes.Equal(got, want) || cap(got) != cap(want) || (got == nil) != (want == nil) {
			t.Fatalf("%q: decoded %q (cap %d), want %q (cap %d)", in, got, cap(got), want, cap(want))
		}
	}
	if _, bad := Base64Checked(in); bad != Base64Bad(in) {
		t.Fatalf("%q: bad %v, Base64Bad %v", in, bad, !bad)
	}
}

func first(out []byte, _ bool) []byte { return out }

// TestBase64Checked: on chosen inputs, on long ones that fill the buffer
// more than once, and on random ones drawn mostly from the alphabet.
func TestBase64Checked(t *testing.T) {
	const long = "QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo\r\n" // a line of base64
	inputs := []string{
		"", "=", "Q", "QQ", "QQ=", "QQ==", "QUI", "QUJD", "QUJD\r\nREVG", "QU JD\tRE\nVG",
		"QUJD!REVG", "QUJD=!", "QUJD==\r\n", "QUJD=\r\nREVG", "QUJD\x00", "QUJD\xff==", "-_", "QUJD.",
		"=QUJD", "QUJ=D", "!=", "=!", "a\x0bb", strings.Repeat(long, 300), strings.Repeat(long, 300) + "*",
		strings.Repeat("A", 4096), strings.Repeat("A", 4097), strings.Repeat("AB", 2049) + "=",
		strings.Repeat("A", 8191) + "\n", strings.Repeat("A", 8192) + "=" + strings.Repeat("B", 5000) + "~",
	}
	for _, in := range inputs {
		checkBase64(t, []byte(in))
	}
	checkBase64(t, nil)
	for c := range 256 {
		checkBase64(t, []byte{byte(c)})
		checkBase64(t, []byte{'Q', 'U', byte(c), 'J', 'D'})
		checkBase64(t, []byte{'Q', 'U', 'J', 'D', '=', byte(c)})
	}
	if out, bad := Base64Checked([]byte("aGVs\r\nbG8g!d29y\nbGQ=\ntrailing")); string(out) != "hello world" || !bad {
		t.Errorf("Base64Checked = %q, %v", out, bad)
	}
	if out, bad := Base64Checked([]byte("aGVs\r\nbG8g d29y\tbGQ=\r\n")); string(out) != "hello world" || bad {
		t.Errorf("Base64Checked = %q, %v", out, bad)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	rng := rand.New(rand.NewPCG(1, 2))
	n := 3000
	if testing.Short() {
		n = 300
	}
	for range n {
		in := make([]byte, rng.IntN(10000))
		for i := range in {
			switch r := rng.IntN(1000); {
			case r < 970:
				in[i] = alphabet[rng.IntN(len(alphabet))]
			case r < 990:
				in[i] = "\r\n \t"[rng.IntN(4)]
			case r < 995:
				in[i] = '='
			default:
				in[i] = byte(rng.IntN(256))
			}
		}
		checkBase64(t, in)
	}
}
