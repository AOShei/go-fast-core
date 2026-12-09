package xmlscan

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// What the scanner reads past where the input breaks a rule of XML,
// counted in Stats.Malformed (stats.go has the rules). Each count is made
// where the scanner looks at the bytes already, so that input that breaks
// no rule costs as little more as can be: the loops over names look a
// byte up in a table of classes as they did in a table of ends, what a
// start tag breaks is counted as it is read (and taken back if the tag is
// read again), a root element is found by the test for depth, and an
// attribute value is looked at when it is read.

// nameBad marks the ASCII bytes a name may not hold (XML 1.0, NameChar):
// all but letters, digits, '-', '.', '_' and ':'. Those that end a name
// are among them; the loops test for those first.
var nameBad = func() (t [256]bool) {
	for c := range 0x80 {
		b := byte(c)
		ok := b|0x20 >= 'a' && b|0x20 <= 'z' || b >= '0' && b <= '9' || b == '-' || b == '.' || b == '_' || b == ':'
		t[c] = !ok
	}
	return
}()

// The classes of the bytes of a name, for the loops over names: a byte
// a name may hold, one that ends the name, ':', one beyond ASCII (to be
// checked with the rest of the name for UTF-8 and for the characters
// names may hold), and an ASCII byte a name may not hold.
const (
	nameChar uint8 = iota
	nameEnd
	nameColon
	nameHigh
	nameBadByte
)

// tagNameClass classes the bytes of an element's name, attrNameClass an
// attribute's, which '=' also ends: nameEnds and attrNameEnds, told apart.
var tagNameClass, attrNameClass = func() (n, a [256]uint8) {
	for c := range 256 {
		for _, t := range []struct {
			class *[256]uint8
			ends  *[256]bool
		}{{&n, &nameEnds}, {&a, &attrNameEnds}} {
			switch {
			case c == ':':
				t.class[c] = nameColon
			case c >= 0x80:
				t.class[c] = nameHigh
			case t.ends[c]:
				t.class[c] = nameEnd
			case nameBad[c]:
				t.class[c] = nameBadByte
			}
		}
	}
	return
}()

// notAfterValue marks the bytes that, right after an attribute's value,
// start another attribute without white space before it: all but white
// space and the ends of a tag.
var notAfterValue = func() (t [256]bool) {
	for c := range 256 {
		t[c] = !isSpace(byte(c)) && c != '>' && c != '/' && c != '<'
	}
	return
}()

var nonchar = []byte{0xEF, 0xBF} // U+FFFE and U+FFFF begin so

// nonchars counts the U+FFFE and U+FFFF (EF BF BE, EF BF BF) that start in
// b[:n], looking past n for the rest of one.
func nonchars(b []byte, n int) int {
	count := 0
	for i := 0; i < n; {
		j := bytes.Index(b[i:min(n+2, len(b))], nonchar)
		if j < 0 || i+j >= n {
			break
		}
		i += j
		if i+2 < len(b) && b[i+2]&^1 == 0xBE {
			count++
		}
		i += 2
	}
	return count
}

// tagCounts are what the start tag being read has counted in Stats, as it
// is read: a tag that does not fit in the window is read again from its
// start, and what it counted is taken back first (untag). It is noted only
// where a tag breaks a rule, so that one that breaks none costs no more.
type tagCounts struct {
	live   bool // the counts are of the tag being read (startTag clears it)
	elem   bool // the element's name is counted
	space  int  // attributes with no white space before them
	names  int  // names counted in RuleName
	nameAt int  // where in the tag the last attribute name counted starts
}

// tagNote returns the counts of the start tag being read.
func (s *Scanner) tagNote() *tagCounts {
	t := &s.tagc
	if !t.live {
		*t = tagCounts{live: true, nameAt: -1}
	}
	return t
}

// untag takes back what the start tag being read counted: it is read again
// from its start. (Where the scan fails in it, what it counted stays.)
func (s *Scanner) untag() {
	if t := &s.tagc; t.live {
		s.Stats.Malformed[RuleAttrSpace] -= t.space
		s.Stats.Malformed[RuleName] -= t.names
		t.live = false
	}
}

// badElem counts the element's name of the start tag being read, which
// holds an ASCII byte a name may not hold: once.
func (s *Scanner) badElem() {
	if t := s.tagNote(); !t.elem {
		t.elem = true
		t.names++
		s.Stats.Malformed[RuleName]++
	}
}

// badAttrName counts the name of the attribute that starts at start in
// the tag being read, if it is kept (MaxAttrs): once.
func (s *Scanner) badAttrName(start int) {
	if len(s.attrs) >= s.maxAttrs {
		return
	}
	if t := s.tagNote(); t.nameAt != start {
		t.nameAt = start
		t.names++
		s.Stats.Malformed[RuleName]++
	}
}

// attrSpace counts an attribute with no white space before it.
func (s *Scanner) attrSpace() {
	s.tagNote().space++
	s.Stats.Malformed[RuleAttrSpace]++
}

// The first byte of an attribute's name, for the loop over attributes:
// 'x', which may start a namespace declaration (xmlns), and one a name may
// not start with.
const (
	firstX uint8 = 1 + iota
	firstBad
)

var attrFirst = func() (t [256]uint8) {
	for c := range 0x80 {
		if !nameStarts[c] {
			t[c] = firstBad
		}
	}
	t['x'] = firstX
	return
}()

// highNames counts the names of the start tag b with a byte beyond ASCII
// that hold a character a name may not hold, or start with one it may not
// start with, other than those an ASCII byte already makes count
// (asciiBad): the element's, name, and those of the attributes kept.
// Names beyond ASCII are few, and are looked at here, out of the loops.
func (s *Scanner) highNames(b, name []byte) {
	m := &s.Stats.Malformed
	if !asciiBad(name) && !validName(name) {
		m[RuleName]++
	}
	for i := range s.attrs {
		if a := &s.attrs[i]; !asciiBad(b[a.name:a.nameEnd]) && !validName(b[a.name:a.nameEnd]) {
			m[RuleName]++
		}
	}
}

// asciiBad reports whether a name holds an ASCII byte a name may not
// hold, or starts with one a name may not start with: what the loops
// over names count.
func asciiBad(name []byte) bool {
	if len(name) == 0 || !nameStarts[name[0]] {
		return true
	}
	for _, c := range name {
		if nameBad[c] {
			return true
		}
	}
	return false
}

// validName reports whether name is a Name of XML 1.0: a NameStartChar
// followed by NameChars. A byte that is not UTF-8 is counted in
// Stats.InvalidUTF8, and passes here.
func validName(name []byte) bool {
	if len(name) == 0 {
		return false
	}
	for i := 0; i < len(name); {
		r, n := utf8.DecodeRune(name[i:])
		if !(r == utf8.RuneError && n == 1) && !isNameChar(r, i == 0) {
			return false
		}
		i += n
	}
	return true
}

// isNameChar reports whether r is a NameStartChar (start) or a NameChar of
// XML 1.0, fifth edition.
func isNameChar(r rune, start bool) bool {
	switch {
	case r < 0x80:
		if start {
			return nameStarts[r]
		}
		return !nameBad[r]
	case r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6, r >= 0xF8 && r <= 0x2FF,
		r >= 0x370 && r <= 0x37D, r >= 0x37F && r <= 0x1FFF, r >= 0x200C && r <= 0x200D,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF, r >= 0x3001 && r <= 0xD7FF,
		r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		return true
	case start:
		return false
	}
	return r == 0xB7 || r >= 0x300 && r <= 0x36F || r >= 0x203F && r <= 0x2040
}

// textOutside counts the text t of a token read outside the root element,
// if it is not white space and its run of text is not counted already: a
// CDATA section's is counted at its start, an entity reference kept as
// written when it is read (entityRef).
func (s *Scanner) textOutside(t []byte) {
	if s.cdataOut {
		s.cdataOut = false
		return
	}
	if s.outside {
		return
	}
	for _, c := range t {
		if !isSpace(c) {
			s.outside = true
			s.Stats.Malformed[RuleTextOutside]++
			return
		}
	}
}

var dashes = []byte("--")

// commentFlaws counts what a piece of a comment breaks: b is the window
// from the piece, n the bytes the piece takes, final whether it is the
// last piece, before "-->". A "--" in a piece before the last is looked
// for one byte past it: the cut never falls before "-->", so a "--" there
// is not its start.
func (s *Scanner) commentFlaws(b []byte, n int, final bool) {
	s.Stats.Malformed[RuleNonCharacter] += nonchars(b, n)
	switch {
	case !final:
		s.dashes = s.dashes || bytes.Contains(b[:min(n+1, len(b))], dashes)
	case bytes.Contains(b[:n], dashes) || n > 0 && b[n-1] == '-':
		s.dashes = true
	}
	if final && s.dashes {
		s.Stats.Malformed[RuleComment]++
		s.dashes = false
	}
}

// piFlaws counts what the processing instruction "<?" body "?>" breaks:
// a target that is no name, or "xml" in any case but at the very start of
// the input, and U+FFFE and U+FFFF.
func (s *Scanner) piFlaws(body []byte) {
	m := &s.Stats.Malformed
	t := 0
	for t < len(body) && !isSpace(body[t]) {
		t++
	}
	target := body[:t]
	if !validName(target) {
		m[RuleName]++
	}
	if len(target) == 3 && target[0]|0x20 == 'x' && target[1]|0x20 == 'm' && target[2]|0x20 == 'l' &&
		(string(target) != "xml" || s.here() != s.startAt) {
		m[RuleDeclaration]++
	}
	m[RuleNonCharacter] += nonchars(body, len(body))
}

// endTagFlaws counts an end tag "</" name rest ">" whose rest is not
// white space.
func (s *Scanner) endTagFlaws(rest []byte) {
	for _, c := range rest {
		if !isSpace(c) {
			s.Stats.Malformed[RuleEndTag]++
			return
		}
	}
}

// nonchars counts the U+FFFE and U+FFFF in b, a value beyond ASCII or
// text that is not UTF-8, which XML does not allow: where b holds the byte
// they start with (EF, found as fast as a byte can be), which few do.
// Text that is UTF-8 is counted as it is checked (validChars).
func (s *Scanner) nonchars(b []byte) {
	if bytes.IndexByte(b, 0xEF) >= 0 {
		s.Stats.Malformed[RuleNonCharacter] += nonchars(b, len(b))
	}
}

// validChars reports whether b is valid UTF-8, as charset.ValidUTF8 does,
// and, when it is, counts the U+FFFE and U+FFFF it holds, which XML does
// not allow. Characters of three bytes other than those that begin with
// E0 or ED (most scripts beyond the Latin, Greek and Cyrillic, and these
// two) are checked here, without the call ValidUTF8 makes for them.
func validChars(b []byte) (valid bool, bad int) {
	const highs = 0x8080808080808080
	n := len(b)
	for i := 0; i < n; {
		c := b[i]
		if c < 0x80 {
			for i+8 <= n {
				w := binary.LittleEndian.Uint64(b[i:]) & highs
				if w != 0 {
					i += bits.TrailingZeros64(w) >> 3
					break
				}
				i += 8
			}
			for i < n && b[i] < 0x80 {
				i++
			}
			continue
		}
		// Two bytes, the usual case beyond ASCII: checked here.
		if c >= 0xC2 && c <= 0xDF && i+1 < n && b[i+1]&0xC0 == 0x80 {
			i += 2
			continue
		}
		if c >= 0xE1 && c <= 0xEF && c != 0xED && i+2 < n && b[i+1]&0xC0 == 0x80 && b[i+2]&0xC0 == 0x80 {
			if c == 0xEF && b[i+1] == 0xBF && b[i+2]&^1 == 0xBE {
				bad++
			}
			i += 3
			continue
		}
		m := charset.UTF8Len(b[i:])
		if m == 0 {
			return false, 0
		}
		i += m
	}
	return true, bad
}

// root notes a root element that starts: one after the first is counted.
func (s *Scanner) root() {
	if s.started {
		s.Stats.Malformed[RuleSecondRoot]++
	}
	s.started = true
}
