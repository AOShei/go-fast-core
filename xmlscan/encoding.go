package xmlscan

import (
	"bytes"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// sniff looks at the first bytes of the input, skips a byte order mark and
// arranges for input that is not UTF-8 to be converted on the way in, from
// UTF-16 (by its mark, or by a '<' with a zero byte beside it) or from the
// encoding an XML declaration names, decoded by go-fast-core/charset. An
// encoding it does not decode is ErrEncoding.
func (s *Scanner) sniff() {
	s.sniffing = true
	s.sniffEncoding()
	s.sniffing = false
	if s.late != nil && !s.converted {
		// The input, UTF-8, ended with a reader's error while sniff read
		// it: a character the error cuts short is left out, as more
		// leaves one out.
		s.end -= cutRune(s.buf[s.pos:s.end])
	}
}

func (s *Scanner) sniffEncoding() {
	s.sniffed = sniffedNone
	// Each loop asks for more only before the end of the input: where a
	// reader's error ended it, asking again gives the error before what
	// came with it is read.
	for s.end-s.pos < 5 && !s.eof && s.more() { // enough to recognize "<?xml"
	}
	if s.err != nil {
		return
	}
	b := s.buf[s.pos:s.end]
	if s.late != nil && encodingOpen(b) {
		// A reader's error ended the input before its encoding could be
		// told: a character it cut short is left out, as the decoder
		// leaves one out (charset.Reader), and the error says why.
		s.pos = s.end
		return
	}
	if s.eof && s.late == nil && encodingOpen(b) && (len(b) == 1 || b[0] == 0xEF) {
		// So too at a clean end, which cuts short a byte order mark or
		// the first code unit of UTF-16 (the rest is read as UTF-16):
		// the bytes are part of the end, as the odd byte of UTF-16 is
		// (unitReader), left out and counted in Repairs.
		s.pos = s.end
		s.Stats.Repairs++
		return
	}
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		s.pos += 3
		s.sniffed = sniffedUTF8
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		s.pos += 2
		s.convert(charset.UTF16LE)
		s.sniffed = sniffedUTF16
		return
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		s.pos += 2
		s.convert(charset.UTF16BE)
		s.sniffed = sniffedUTF16
		return
	// UTF-16 without a mark, by its first two characters: as much of them
	// as an input this short holds.
	case len(b) >= 2 && b[0] == '<' && b[1] == 0 && (len(b) < 4 || b[3] == 0):
		s.convert(charset.UTF16LE)
		s.sniffed = sniffedUTF16
		return
	case len(b) >= 2 && b[0] == 0 && b[1] == '<' && (len(b) < 3 || b[2] == 0):
		s.convert(charset.UTF16BE)
		s.sniffed = sniffedUTF16
		return
	}

	// An XML declaration may name another encoding. It is "<?xml"
	// followed by white space; "<?xml-stylesheet" and the like are not it.
	for s.end-s.pos < 6 && !s.eof && s.more() {
	}
	if b = s.buf[s.pos:s.end]; len(b) < 6 || !bytes.HasPrefix(b, []byte("<?xml")) || !isSpace(b[5]) {
		return
	}
	// The declaration is read to its end, however long, as the token it
	// is will be, so that the encoding is the same however the input
	// comes in: in view whole, or a piece at a time.
	var decl []byte
	for from := 0; ; {
		b := s.buf[s.pos:s.end]
		if i := bytes.Index(b[from:], []byte("?>")); i >= 0 {
			decl = b[:from+i]
			break
		}
		from = max(0, len(b)-1)
		if s.eof || !s.more() {
			return
		}
	}
	name := declaredEncoding(decl)
	if len(name) == 0 {
		return
	}
	enc, ok := charset.Lookup(string(name))
	switch {
	case !ok:
		s.fail(fmt.Errorf("%w: %q", ErrEncoding, name))
	case enc == charset.UTF8, enc == charset.UTF16LE, enc == charset.UTF16BE:
		// UTF-16 named in the declaration of input that reads as ASCII
		// is a mislabel: the bytes are what count.
	case enc != charset.ISO2022JP && s.eof && !nonASCII(s.buf[s.pos:s.end]):
		// All of it is in the window and is ASCII, which every other
		// encoding a declaration can name (one that reads as ASCII)
		// leaves as it is.
	default:
		s.convert(enc)
	}
}

// encodingOpen reports whether b, all there is of the input, is too short
// for sniff to tell its encoding by: the start of a byte order mark, or of
// the first character of UTF-16 without one ('<' and a zero byte, or a
// zero byte and '<'); but '<' alone, read as UTF-8.
func encodingOpen(b []byte) bool {
	switch len(b) {
	case 1:
		return b[0] == 0xEF || b[0] == 0xFF || b[0] == 0xFE || b[0] == 0
	case 2:
		return b[0] == 0xEF && b[1] == 0xBB || b[0] == '<' && b[1] == 0 || b[0] == 0 && b[1] == '<'
	case 3:
		return b[0] == '<' && b[1] == 0 || b[0] == 0 && b[1] == '<' && b[2] == 0
	}
	return false
}

// What sniff found the input to be in before any XML declaration
// (Scanner.sniffed), which declFlaws holds what the declaration names to.
const (
	sniffedNone  uint8 = iota // no byte order mark, not UTF-16
	sniffedUTF8               // the byte order mark of UTF-8
	sniffedUTF16              // UTF-16, by its byte order mark or its bytes
)

// encodingFlaw reports whether the encoding the XML declaration names
// (name) is one the input is not in, by what sniff found: another than
// UTF-8 after the byte order mark of UTF-8, another than UTF-16 in input
// that is UTF-16, or UTF-16 in input that is not (which reads as ASCII).
// A name charset does not know is ErrEncoding, at sniff. Input decoded on
// the way in (Options.Decoded) is not looked at: the scanner does not see
// its bytes.
func (s *Scanner) encodingFlaw(name []byte) bool {
	if len(name) == 0 || s.decoded {
		return false
	}
	enc := charset.UTF8
	if len(name) != 5 || !bytes.EqualFold(name, []byte("UTF-8")) { // the usual name: no lookup
		var ok bool
		if enc, ok = charset.Lookup(string(name)); !ok {
			return false
		}
	}
	utf16 := enc == charset.UTF16LE || enc == charset.UTF16BE
	switch s.sniffed {
	case sniffedUTF8:
		return enc != charset.UTF8
	case sniffedUTF16:
		return !utf16
	}
	return utf16
}

// cutRune returns how many bytes at the end of b are the start of a UTF-8
// character, valid so far, that they do not complete: the bytes that would
// complete it may follow where the input was cut.
func cutRune(b []byte) int {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax+1; i-- {
		if utf8.RuneStart(b[i]) {
			if utf8.FullRune(b[i:]) {
				return 0
			}
			return len(b) - i
		}
	}
	return 0
}

func nonASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return true
		}
	}
	return false
}

// declaredEncoding returns the value of the encoding pseudo-attribute of an
// XML declaration, or nil. It does not allocate: every part has one.
func declaredEncoding(decl []byte) []byte {
	i := bytes.Index(decl, []byte("encoding"))
	if i < 1 || !isSpace(decl[i-1]) {
		return nil
	}
	rest := bytes.TrimLeft(decl[i+len("encoding"):], " \t\r\n")
	if len(rest) == 0 || rest[0] != '=' {
		return nil
	}
	rest = bytes.TrimLeft(rest[1:], " \t\r\n")
	if len(rest) == 0 || (rest[0] != '"' && rest[0] != '\'') {
		return nil
	}
	end := bytes.IndexByte(rest[1:], rest[0])
	if end < 0 {
		return nil
	}
	return rest[1 : 1+end]
}

// convert puts a decoding reader between the input and the window. What
// is already in the window is fed through it first. Offsets are then in
// the decoded text, from the offset in the input where it starts (after a
// byte order mark): ASCII input has the same offsets converted or not, so
// that they do not depend on whether sniff, which converts input that is
// all ASCII and all in view only if it must, saw all of it.
func (s *Scanner) convert(enc charset.Encoding) {
	rest := s.buf[s.pos:s.end]
	if s.r == nil && s.data != nil {
		rest = s.data[int(s.base-s.baseOffset)+s.pos:] // all of the input in memory
	}
	pending := append([]byte(nil), rest...)
	var src io.Reader = bytes.NewReader(pending)
	switch {
	case s.r != nil && !s.eof:
		src = io.MultiReader(src, s.r)
	case s.late != nil:
		// The reader's error came with the bytes in the window: it ends
		// what is decoded, as it ended the input, and comes back from
		// the decoder.
		src, s.late = io.MultiReader(src, errorReader{s.late}), nil
	}
	if enc == charset.UTF16LE || enc == charset.UTF16BE {
		src = &unitReader{r: src, s: s}
	}
	if !s.own {
		s.buf, s.own = getWindow(DefaultBufferSize), true
		if len(s.buf) > s.maxToken {
			s.buf = s.buf[:s.maxToken:s.maxToken] // as Reset bounds a reader's
		}
	}
	s.r, s.pos, s.end, s.base, s.eof, s.data = charset.NewReader(src, enc), 0, 0, s.here(), false, nil
	s.converted = true
}

// unitReader hands on UTF-16 a code unit at a time: an odd byte at the
// end of the input is part of the end, which cuts its code unit short. At
// a clean end it is left out, counted in Stats.Repairs, so that the input
// ends before it, and what it cuts short is read as what the end cuts
// short (README.md, "At the end of the input"): its completion may be any
// character, markup's among them. Read as U+FFFD, it would be a character
// that ends what comes before it. With a reader's error it is handed on,
// and the decoder leaves out the character the error cuts short.
type unitReader struct {
	r    io.Reader
	s    *Scanner
	held [1]byte // the odd byte of the last read, handed on with the next
	odd  bool
}

func (u *unitReader) Read(p []byte) (int, error) {
	if len(p) < 2 {
		return 0, io.ErrShortBuffer // charset.Reader asks for more
	}
	k := 0
	if u.odd {
		p[0], k = u.held[0], 1
	}
	n, err := u.r.Read(p[k:])
	n += k
	u.odd = false
	switch {
	case err == io.EOF && n%2 == 1:
		n--
		u.s.oddEnd = true // the odd byte at a clean end, left out (Next counts it)
	case err == nil && n%2 == 1:
		n--
		u.held[0], u.odd = p[n], true
	}
	return n, err
}

// UTF8 returns the input as the scanner reads it: converted to UTF-8 from
// the encoding its byte order mark or declaration names, without the
// mark. converted reports that it was not UTF-8. The error is
// ErrEncoding, for an encoding the scanner does not read, or the
// reader's.
func UTF8(r io.Reader) (utf8 io.Reader, converted bool, err error) {
	s := &Scanner{}
	s.reset(nil)
	s.r, s.own, s.buf = r, true, make([]byte, 4096)
	s.sniff()
	if s.err != nil {
		return nil, false, s.err
	}
	pending := append([]byte(nil), s.buf[s.pos:s.end]...)
	utf8 = bytes.NewReader(pending)
	switch {
	case s.r != nil && !s.eof:
		utf8 = io.MultiReader(utf8, s.r)
	case s.late != nil:
		utf8 = io.MultiReader(utf8, errorReader{s.late}) // the reader's error, after its bytes
	}
	return utf8, s.converted, nil
}

// errorReader gives its error: that of a reader, after the bytes that came
// before it.
type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }
