package rfc822

import (
	"bytes"
	"encoding/base64"
)

// Base64 decodes base64 leniently: characters outside the alphabet (line
// breaks, spaces, stray punctuation) are skipped, decoding stops at the
// first "=", and a last group that is short is decoded as far as it goes.
// The result is never longer than three quarters of the input.
//
// The characters of the alphabet are gathered a few kilobytes at a time
// and decoded from there, so that decoding holds the input and the output
// and no copy of the input beside them.
func Base64(in []byte) []byte {
	out, _ := base64Decode(in, false)
	return out
}

// Base64Checked is Base64 and Base64Bad in one pass over in: the bytes
// Base64 returns (with the same capacity), and whether in holds anything
// other than the base64 alphabet, padding and whitespace, as Base64Bad
// reports it. After the first "=", where decoding stops, the rest of in
// is still checked.
func Base64Checked(in []byte) (out []byte, bad bool) {
	return base64Decode(in, true)
}

// Base64Bad reports whether in holds anything other than the base64
// alphabet, padding and whitespace: a sign that it was damaged.
func Base64Bad(in []byte) bool {
	for _, c := range in {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/', c == '=',
			c == '\r', c == '\n', c == ' ', c == '\t':
		default:
			return true
		}
	}
	return false
}

// base64Decode is Base64, and with check Base64Bad's answer too: bad
// says whether there was anything but the alphabet, padding and
// whitespace before the first "=", and with check after it too.
func base64Decode(in []byte, check bool) (out []byte, bad bool) {
	out = make([]byte, 0, len(in)/4*3+3)
	var buf [4096]byte // a multiple of 4
	n := 0
	flush := func(final bool) {
		k := n
		if !final {
			k -= k % 4
		} else if k%4 == 1 { // one character is no byte
			k--
		}
		dst := out[len(out) : len(out)+base64.RawStdEncoding.DecodedLen(k)]
		m, _ := base64.RawStdEncoding.Decode(dst, buf[:k])
		out = out[:len(out)+m]
		n = copy(buf[:], buf[k:n])
	}
	i := 0
loop:
	for ; i < len(in); i++ {
		switch c := in[i]; {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/':
			buf[n] = c
			n++
			if n == len(buf) {
				flush(false)
			}
		case c == '=':
			break loop
		case c == '\r', c == '\n', c == ' ', c == '\t':
		default:
			bad = true
		}
	}
	// After the padding nothing is decoded, but all of in is checked.
	if check && !bad {
		bad = Base64Bad(in[i:])
	}
	flush(true)
	return out, bad
}

// QuotedPrintable decodes the quoted-printable encoding (RFC 2045, 6.7)
// leniently: "=XX" is a byte, "=" at the end of a line joins it to the
// next, whitespace at the end of a line is removed, and an "=" followed by
// anything else is kept as it is. Line breaks become "\n" (canonical CRLF
// becomes the line break of the text).
func QuotedPrintable(in []byte) []byte {
	out := make([]byte, 0, len(in))
	for pos := 0; pos < len(in); {
		l := qpLineAt(in, pos)
		line, eol, soft := in[pos:l.end], l.eol, l.soft
		pos = l.next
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

// qpLine is one line of quoted-printable text: its content runs from the
// line's start to end, without the line break, the whitespace before it
// and a soft break's "="; next is where the next line starts.
type qpLine struct {
	end, next int
	eol, soft bool
}

// qpLineAt reads the line of in that starts at pos, as QuotedPrintable
// reads it.
func qpLineAt(in []byte, pos int) qpLine {
	l := qpLine{next: len(in)}
	line := in[pos:]
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line, l.next, l.eol = line[:i], pos+i+1, true
	}
	line = bytes.TrimSuffix(line, []byte("\r"))
	line = bytes.TrimRight(line, " \t")
	if bytes.HasSuffix(line, []byte("=")) {
		l.soft, line = true, line[:len(line)-1]
	}
	l.end = pos + len(line)
	return l
}
