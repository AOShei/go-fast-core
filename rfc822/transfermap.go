package rfc822

import "strings"

// TransferMap takes offsets in a part's body as decoded from its transfer
// encoding back to offsets in the body as written, so that text taken from
// a message can be cited by the bytes it came from. Quoted-printable is
// stepped through a line at a time as QuotedPrintable reads it; base64 is
// counted, six bits a character. It remembers where the last call stopped:
// offsets asked for in increasing order cost one pass over the body in
// all, and it holds the body and nothing in proportion to it. A nil
// TransferMap is the identity, as for 7bit, 8bit and binary. A
// TransferMap is not safe for use by more than one goroutine at once.
type TransferMap struct {
	src    []byte
	base64 bool
	// Quoted-printable: the start of the line reached, and the decoded
	// bytes before it.
	line, out int
	// Base64: the alphabet character reached (its index among them), its
	// offset, and how many there are before the first "=" (-1 until
	// counted).
	char, at, chars int
}

// NewTransferMap returns the map of a body written in the transfer
// encoding named (as a Content-Transfer-Encoding gives it, in any case):
// for "quoted-printable" and "base64", a map; for any other, nil, the
// identity.
func NewTransferMap(encoding string, body []byte) *TransferMap {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		return &TransferMap{src: body}
	case "base64":
		return &TransferMap{src: body, base64: true, chars: -1}
	}
	return nil
}

// Source returns the offset in the body as written of the byte that gave
// the decoded byte at offset k: where the decoded text from k on came
// from. For quoted-printable, a byte written as "=XX" maps to its "=", and
// a line break to the whitespace before it; for base64, the character
// that holds the byte's first bit. An offset at or past the end of the
// decoded body gives the end of the body.
func (m *TransferMap) Source(k int) int {
	if m == nil {
		return k
	}
	if m.base64 {
		if k >= m.decodedLen() {
			return len(m.src)
		}
		return m.charAt(k * 8 / 6)
	}
	return m.qpSource(k)
}

// End returns the offset in the body as written where the decoded text
// before offset k ends: Source(k), but for base64 past the character that
// holds the last bit of byte k-1, which may be the character that holds
// the first of byte k as well.
func (m *TransferMap) End(k int) int {
	if m == nil || !m.base64 || k <= 0 {
		return m.Source(k)
	}
	if k >= m.decodedLen() {
		if m.chars == 0 {
			return m.Source(0)
		}
		return m.charAt(m.chars-1) + 1
	}
	return m.charAt((8*k-1)/6) + 1
}

// qpSource is Source for quoted-printable.
func (m *TransferMap) qpSource(k int) int {
	if k < m.out {
		m.line, m.out = 0, 0
	}
	for m.line < len(m.src) {
		l := qpLineAt(m.src, m.line)
		// The bytes of the line's content, then its line break.
		out := m.out
		for i := m.line; i < l.end; {
			if out == k {
				return i
			}
			if m.src[i] == '=' && i+2 < l.end && isHex(m.src[i+1]) && isHex(m.src[i+2]) {
				i += 3
			} else {
				i++
			}
			out++
		}
		if l.eol && !l.soft {
			if out == k {
				return l.end
			}
			out++
		}
		if out > k {
			return l.end // not reached: every decoded byte is met above
		}
		m.line, m.out = l.next, out
	}
	return len(m.src)
}

// decodedLen is the length of the decoded base64 body: six bits a
// character of the alphabet before the first "=", whole bytes.
func (m *TransferMap) decodedLen() int {
	if m.chars < 0 {
		n := 0
		for _, c := range m.src {
			if c == '=' {
				break
			}
			if base64Char(c) {
				n++
			}
		}
		m.chars = n
	}
	return m.chars * 6 / 8
}

// charAt returns the offset of the alphabet character with index q.
func (m *TransferMap) charAt(q int) int {
	if q < m.char {
		m.char, m.at = 0, 0
	}
	for i := m.at; i < len(m.src); i++ {
		if !base64Char(m.src[i]) {
			continue
		}
		if m.char == q {
			m.at = i
			return i
		}
		m.char++
		m.at = i + 1
	}
	return len(m.src)
}

func base64Char(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/'
}
