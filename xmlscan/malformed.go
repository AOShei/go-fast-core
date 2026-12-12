package xmlscan

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"hash/maphash"
	"math/bits"
	"net/netip"
	"slices"
	"strings"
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
	elem   bool // the element's name is counted in RuleName
	elemQ  bool // the element's name is counted in RuleQName
	space  int  // attributes with no white space before them
	names  int  // names counted in RuleName
	qnames int  // names counted in RuleQName
	nameAt int  // where in the tag the last attribute name counted in RuleName starts
	qAt    int  // where in the tag the last attribute name counted in RuleQName starts
	cut    int  // attributes past MaxAttrs, counted in Stats.AttrsCut
}

// tagNote returns the counts of the start tag being read.
func (s *Scanner) tagNote() *tagCounts {
	t := &s.tagc
	if !t.live {
		*t = tagCounts{live: true, nameAt: -1, qAt: -1}
	}
	return t
}

// untag takes back what the start tag being read counted: it is read again
// from its start, or, cut short by the end of the input, kept as text.
// (Where the scan fails in it, what it counted stays.)
func (s *Scanner) untag() {
	if t := &s.tagc; t.live {
		s.Stats.Malformed[RuleAttrSpace] -= t.space
		s.Stats.Malformed[RuleName] -= t.names
		s.Stats.Malformed[RuleQName] -= t.qnames
		s.Stats.AttrsCut -= t.cut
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
		// For push: its end tag is looked at in endTag.
		s.namesHigh = true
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

// badElemQName counts the element's name of the start tag being read,
// which has a second colon or one at an end: once.
func (s *Scanner) badElemQName() {
	if t := s.tagNote(); !t.elemQ {
		t.elemQ = true
		t.qnames++
		s.Stats.Malformed[RuleQName]++
		// For push: its end tag is looked at in endTag.
		s.namesHigh = true
	}
}

// badAttrQName counts the name of the attribute that starts at start in
// the tag being read, which has a second colon or one at an end, if it is
// kept (MaxAttrs): once.
func (s *Scanner) badAttrQName(start int) {
	if len(s.attrs) >= s.maxAttrs {
		return
	}
	if t := s.tagNote(); t.qAt != start {
		t.qAt = start
		t.qnames++
		s.Stats.Malformed[RuleQName]++
	}
}

// attrCut counts an attribute past MaxAttrs, not kept. Not inlined: the
// loop over the attributes stays as short as it was.
//
//go:noinline
func (s *Scanner) attrCut() {
	s.tagNote().cut++
	s.Stats.AttrsCut++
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
// It reports whether the element's name is counted here.
func (s *Scanner) highNames(b, name []byte) (elem bool) {
	m := &s.Stats.Malformed
	if !asciiBad(name) && !validName(name) {
		m[RuleName]++
		elem = true
	}
	for i := range s.attrs {
		if a := &s.attrs[i]; !asciiBad(b[a.name:a.nameEnd]) && !validName(b[a.name:a.nameEnd]) {
			m[RuleName]++
		}
	}
	return elem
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

// qnameBad reports whether name, which holds a colon at colon (its
// first), is no qualified name of Namespaces in XML: nothing before the
// colon, or nothing after it, or what follows it does not start with a
// character a name may start with (a second colon is counted as it is
// found). What the name holds otherwise is looked at by validName.
func qnameBad(name []byte, colon int) bool {
	if colon == 0 || colon == len(name)-1 {
		return true
	}
	if c := name[colon+1]; c < 0x80 {
		return !nameStarts[c]
	}
	return localStartBad(name[colon+1:])
}

// localStartBad reports whether b starts with a character beyond ASCII
// that a name may not start with (a byte that is not UTF-8 is counted in
// Stats.InvalidUTF8, and passes here).
func localStartBad(b []byte) bool {
	r, n := utf8.DecodeRune(b)
	return !(r == utf8.RuneError && n == 1) && !isNameChar(r, true)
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

// A place is counted only where the bytes read show a rule broken,
// whatever bytes would follow them. What the end of the input cuts short,
// which the bytes that would follow could complete, is not: a reference
// without its ';', markup kept as text (its "]]>", and as text outside the
// root element), the dashes that end a comment. The end is reported by
// what ended the input (a reader's error, which Err gives, where a limit
// cut it) and, at a clean end, as it was: markup cut off is kept as text
// and a reference cut off as written, each counted in Repairs, and
// without Recover an element left open is ErrSyntax. The end of the
// replacement text of an entity is not the end of the input: that text
// is whole, and what its end cuts short is counted.

// endsInput reports whether b, a slice of the window, runs to the end of
// the input (not of the replacement text of an entity): what b ends with,
// the end may cut short.
func (s *Scanner) endsInput(b []byte) bool {
	return s.eof && len(s.frames) == 0 && len(b) > 0 && s.end > 0 && &b[len(b)-1] == &s.buf[s.end-1]
}

// cutByError reports whether b, a slice of the window, runs to the end of
// the input and that end is a reader's error: what b ends with is cut
// short by the error, and is not repaired as at a clean end (README, XML
// scanner, "At the end of the input"): a reference it cuts short is text
// as written, to the error, and not counted in Repairs.
func (s *Scanner) cutByError(b []byte) bool {
	return s.late != nil && s.endsInput(b)
}

// refOpen reports whether raw, a '&' and what follows it, which is no
// reference, could be the start of a named reference that more bytes
// complete: a name so far, no longer than MaxEntityName, without its ';'.
func refOpen(raw []byte) bool {
	if len(raw) > MaxEntityName+1 {
		return false
	}
	for _, c := range raw[1:] {
		switch c {
		case '&', '<', '>', '"', '\'', ' ', '\t', '\n', '\r', '#', ';':
			return false
		}
	}
	return true
}

// opensMarkup reports whether b, a '<' and what follows it, could be the
// start of a comment, a CDATA section or a document type declaration,
// which more bytes complete.
func opensMarkup(b []byte) bool {
	return bytes.HasPrefix(commentOpen, b) || bytes.HasPrefix(cdataOpen, b) ||
		len(b) <= len(doctypeOpen) && bytes.EqualFold(b, doctypeOpen[:len(b)])
}

var dashes = []byte("--")

// commentFlaws counts what a piece of a comment breaks: b is the window
// from the piece, n the bytes the piece takes, final whether it is the
// last piece, before "-->". A "--" in a piece before the last is looked
// for one byte past it: the cut never falls before "-->", so a "--" there
// is not its start. atEnd says the end of the input cuts the last piece
// short, with no "-->": up to two '-' it ends with may start the "-->"
// that would follow, and are not looked at.
func (s *Scanner) commentFlaws(b []byte, n int, final, atEnd bool) {
	s.Stats.Malformed[RuleChar] += nonchars(b, n) + controls(b[:n])
	for k := 0; atEnd && k < 2 && n > 0 && b[n-1] == '-'; k++ {
		n--
	}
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
// a target that is no name or holds a colon, "xml" in any case but at the
// very start of the input, an XML declaration there not written as one
// must be or naming an encoding the input is not in, and characters XML
// does not allow.
func (s *Scanner) piFlaws(body []byte) {
	m := &s.Stats.Malformed
	if enc, ok := usualDecl(body); ok {
		// Nothing in it breaks a rule but where it is, and what it names.
		if s.here() != s.startAt {
			m[RuleDeclaration]++
		} else if s.encodingFlaw(enc) {
			m[RuleEncoding]++
		}
		return
	}
	t := 0
	for t < len(body) && !isSpace(body[t]) {
		t++
	}
	target := body[:t]
	if !validName(target) {
		m[RuleName]++
	}
	if bytes.IndexByte(target, ':') >= 0 {
		m[RuleQName]++
	}
	if len(target) == 3 && target[0]|0x20 == 'x' && target[1]|0x20 == 'm' && target[2]|0x20 == 'l' {
		if string(target) != "xml" || s.here() != s.startAt {
			m[RuleDeclaration]++
		} else {
			ok, enc := xmlDecl(body[t:])
			if !ok {
				m[RuleDeclarationSyntax]++
				enc = declaredEncoding(body) // as sniff reads it
			}
			if s.encodingFlaw(enc) {
				m[RuleEncoding]++
			}
		}
	}
	m[RuleChar] += nonchars(body, len(body)) + controls(body)
}

// usualDecl reports whether body, a processing instruction's from its
// target, is an XML declaration as most parts write theirs, which is
// written as one must be; and the encoding it names. The rest are read
// by xmlDecl.
func usualDecl(body []byte) (enc []byte, ok bool) {
	for len(body) > 0 && body[len(body)-1] == ' ' {
		body = body[:len(body)-1] // white space may end it
	}
	switch string(body) {
	case `xml version="1.0" encoding="UTF-8" standalone="yes"`, `xml version="1.0" encoding="UTF-8"`,
		`xml version="1.0" encoding="UTF-8" standalone="no"`,
		`xml version='1.0' encoding='UTF-8' standalone='yes'`, `xml version='1.0' encoding='UTF-8'`:
		return utf8Name, true
	case `xml version="1.0" encoding="utf-8"`, `xml version="1.0" encoding="utf-8" standalone="yes"`,
		`xml version="1.0" encoding="utf-8" standalone="no"`,
		`xml version='1.0' encoding='utf-8' standalone='yes'`, `xml version='1.0' encoding='utf-8'`:
		return utf8Lower, true
	case `xml version="1.0"`, `xml version="1.0" standalone="yes"`, `xml version='1.0'`:
		return nil, true
	}
	return nil, false
}

var utf8Name, utf8Lower = []byte("UTF-8"), []byte("utf-8")

// doctypeFlaws counts what the document type declaration d breaks: its
// syntax, names in it with a colon that may hold none, and characters XML
// does not allow.
func (s *Scanner) doctypeFlaws(d []byte) {
	m := &s.Stats.Malformed
	ok, colons := doctypeOK(d)
	if !ok {
		m[RuleDoctypeSyntax]++
	}
	m[RuleQName] += colons
	m[RuleChar] += nonchars(d, len(d)) + controls(d)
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
		s.Stats.Malformed[RuleChar] += nonchars(b, len(b))
	}
}

// valueChars counts the characters XML does not allow in the value v
// that is read: U+FFFE and U+FFFF (nonchars) and control characters.
func (s *Scanner) valueChars(v []byte) {
	s.nonchars(v)
	s.Stats.Malformed[RuleChar] += controls(v)
}

// validChars reports whether b is valid UTF-8, as charset.ValidUTF8 does,
// and, when it is, counts the characters it holds that XML does not
// allow: control characters, U+FFFE and U+FFFF. Characters of three bytes
// other than those that begin with E0 or ED (most scripts beyond the
// Latin, Greek and Cyrillic, and these two) are checked here, without the
// call ValidUTF8 makes for them. ASCII is passed over eight bytes at a
// time, as ValidUTF8 does, to a byte beyond it or below 0x20.
func validChars(b []byte) (valid bool, bad int) {
	const ones, highs = 0x0101010101010101, 0x8080808080808080
	n := len(b)
	for i := 0; i < n; {
		c := b[i]
		if c < 0x80 {
			for i+8 <= n {
				x := binary.LittleEndian.Uint64(b[i:])
				if m := (x | (x-0x20*ones)&^x) & highs; m != 0 {
					i += bits.TrailingZeros64(m) >> 3
					break
				}
				i += 8
			}
			for i < n {
				c := b[i]
				if c >= 0x80 {
					break
				}
				i++
				if c < 0x20 {
					if c != '\t' && c != '\n' && c != '\r' {
						bad++
					}
					break // to look at eight bytes at a time again
				}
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

// dupAttrs counts the attributes of the start tag just read (s.tag) that
// repeat the name of one before them, or, with expand (the tag's
// declarations are in scope), its namespace and local name under another
// prefix. Two attributes are compared by the lengths of their local names
// and their last bytes first, which their places in the tag give, and by
// their names only where those are the same; a tag of more than eight
// attributes, which few have, sorts them by those first.
func (s *Scanner) dupAttrs(expand bool) {
	attrs, tag := s.attrs, s.tag
	switch n := len(attrs); {
	case n == 2: // the usual case: one pair
		a, b := &attrs[0], &attrs[1]
		if a.nameEnd-a.name-a.colon == b.nameEnd-b.name-b.colon && tag[a.nameEnd-1] == tag[b.nameEnd-1] && s.sameAttr(0, 1, expand) {
			s.Stats.Malformed[RuleDuplicateAttr]++
		}
		return
	case n > 8:
		s.dupSorted(expand)
		return
	}
	var keys [8]uint32
	for i := range attrs {
		a := &attrs[i]
		keys[i] = uint32(a.nameEnd-a.name-a.colon)<<8 | uint32(tag[a.nameEnd-1])
	}
	for j := 1; j < len(attrs); j++ {
		for i := range j {
			if keys[i] == keys[j] && s.sameAttr(i, j, expand) {
				s.Stats.Malformed[RuleDuplicateAttr]++
				break
			}
		}
	}
}

// dupSorted is dupAttrs for a tag of many attributes. Each attribute is
// given a print that two attributes sameAttr finds the same share: a hash
// of its namespace and local name where expand finds its prefix bound
// (but xmlns), else of its name. Sorted by print, an attribute is looked
// at against those before it with its print: almost always only the same
// attribute repeated, which the first look finds, so the time grows with
// the attributes, not with their square, whatever their names (a print of
// length and last byte put 1,024 attributes in one group: CORE-R6).
func (s *Scanner) dupSorted(expand bool) {
	keys := s.dupKeys[:0]
	for i := range s.attrs {
		keys = append(keys, dupKey{s.attrPrint(&s.attrs[i], expand), int32(i)})
	}
	slices.SortFunc(keys, func(a, b dupKey) int {
		if a.print != b.print {
			return cmp.Compare(a.print, b.print)
		}
		return cmp.Compare(a.i, b.i)
	})
	for k := 1; k < len(keys); k++ {
		for m := k - 1; m >= 0 && keys[m].print == keys[k].print; m-- {
			s.dupLooks++
			if s.sameAttr(int(keys[m].i), int(keys[k].i), expand) {
				s.Stats.Malformed[RuleDuplicateAttr]++
				break
			}
		}
	}
	s.dupKeys = keys
}

// dupKey is an attribute's print and its place in the tag (dupSorted).
type dupKey struct {
	print uint64
	i     int32
}

// dupSeed seeds the prints of dupSorted. The prints decide only the order
// attributes are looked at in, not what is counted.
var dupSeed = maphash.MakeSeed()

// attrPrint is a's print for dupSorted.
func (s *Scanner) attrPrint(a *attr, expand bool) uint64 {
	if expand && a.colon > 0 {
		if p := s.attrPrefix(a); string(p) != "xmlns" {
			if b := s.resolveBind(p, false); b != bindUndeclared {
				var h maphash.Hash
				h.SetSeed(dupSeed)
				h.Write(s.uriOf(b))
				h.WriteByte(0)
				h.Write(s.attrLocal(a))
				return h.Sum64()
			}
		}
	}
	return maphash.Bytes(dupSeed, s.tag[a.name:a.nameEnd])
}

// sameAttr reports whether attributes i and j have the same name, or,
// with expand, the same local name under two prefixes bound to the same
// namespace. A declaration (xmlns) is compared by its name only.
func (s *Scanner) sameAttr(i, j int, expand bool) bool {
	a, b := &s.attrs[i], &s.attrs[j]
	if string(s.tag[a.name:a.nameEnd]) == string(s.tag[b.name:b.nameEnd]) {
		return true
	}
	if !expand || a.colon <= 0 || b.colon <= 0 || string(s.attrLocal(a)) != string(s.attrLocal(b)) {
		return false
	}
	pa, pb := s.attrPrefix(a), s.attrPrefix(b)
	if string(pa) == "xmlns" || string(pb) == "xmlns" {
		return false
	}
	ba, bb := s.resolveBind(pa, false), s.resolveBind(pb, false)
	if ba == bindUndeclared || bb == bindUndeclared {
		return false
	}
	return string(s.uriOf(ba)) == string(s.uriOf(bb))
}

// attrFlaws counts what the attributes of the start tag just read (s.tag)
// break, where one has a prefix, once the tag's declarations are in
// scope: a name that is no qualified name (attrQName), a prefix that is
// not declared (one the element's own, at colon in its name, is
// declared), and two attributes of one name or one namespace and local
// name (dupAttrs).
func (s *Scanner) attrFlaws(colon int) {
	tag := s.tag
	var own []byte
	if colon >= 0 {
		own = tag[1 : 1+colon]
	}
	for i := range s.attrs {
		a := &s.attrs[i]
		if a.colon < 0 {
			continue
		}
		s.attrQName(a)
		if a.colon == 0 {
			continue // an empty prefix (RuleQName)
		}
		p := tag[a.name : a.name+a.colon]
		if len(p) == len(own) && (len(p) == 1 && p[0] == own[0] || string(p) == string(own)) ||
			len(p) == 5 && string(p) == "xmlns" {
			continue
		}
		if s.resolveBind(p, false) == bindUndeclared {
			s.Stats.Malformed[RuleNamespace]++
		}
	}
	if len(s.attrs) > 1 {
		s.dupAttrs(true)
	}
}

// elemQName counts the name of an element, which holds a colon at colon,
// if it is no qualified name, but for a second colon, which is counted as
// the name is read. It reports whether it counted the name.
func (s *Scanner) elemQName(name []byte, colon int) bool {
	if qnameBad(name, colon) && bytes.IndexByte(name[colon+1:], ':') < 0 {
		s.Stats.Malformed[RuleQName]++
		return true
	}
	return false
}

// endName counts name, an end tag's, as a start tag's name is counted: in
// RuleName where it holds a character a name may not hold, or starts with
// one it may not start with, and in RuleQName where it is no qualified
// name (a colon at an end, a second colon, or one that what follows may
// not start a name).
func (s *Scanner) endName(name []byte) {
	if asciiBad(name) || !validName(name) {
		s.Stats.Malformed[RuleName]++
	}
	if c := bytes.IndexByte(name, ':'); c >= 0 && (qnameBad(name, c) || bytes.IndexByte(name[c+1:], ':') >= 0) {
		s.Stats.Malformed[RuleQName]++
	}
}

// attrQNames counts the names of the attributes of the start tag just
// read (s.tag) that are no qualified names, but for a second colon, which
// is counted as the name is read.
func (s *Scanner) attrQNames() {
	for i := range s.attrs {
		if a := &s.attrs[i]; a.colon >= 0 {
			s.attrQName(a)
		}
	}
}

// attrQName is attrQNames for one attribute, a, whose name holds a colon.
// What follows the colon (what follows the name, if nothing) is to start a
// name; else qnameBad looks closer.
func (s *Scanner) attrQName(a *attr) {
	tag := s.tag
	if at := int(a.name) + int(a.colon) + 1; a.colon != 0 && at < len(tag) && asciiStarts[tag[at]] {
		return
	}
	name := tag[a.name:a.nameEnd]
	if qnameBad(name, int(a.colon)) && bytes.IndexByte(name[a.colon+1:], ':') < 0 {
		s.Stats.Malformed[RuleQName]++
	}
}

// declFlaws counts a namespace declaration of prefix ("" for the default
// namespace) to uri that Namespaces in XML 1.0 does not allow, but for a
// namespace name that is no URI reference, which push counts.
func (s *Scanner) declFlaws(prefix, uri []byte) {
	bad := false
	switch {
	case len(uri) == 0:
		bad = len(prefix) > 0 // xmlns:p="" (No Prefix Undeclaring)
	case string(prefix) == "xmlns":
		bad = true
	case string(prefix) == "xml":
		bad = string(uri) != XMLNamespace
	default:
		bad = string(uri) == XMLNamespace || string(uri) == string(xmlnsNamespace)
	}
	if bad {
		s.Stats.Malformed[RuleNamespace]++
	}
}

// uriRef reports whether u is a URI reference (RFC 3986, "URI-reference"):
// a URI, with its scheme, or a relative reference, each as the grammar of
// RFC 3986 writes it.
func uriRef(u []byte) bool {
	if i := bytes.IndexByte(u, '#'); i >= 0 {
		if !uriPart(u[i+1:], "/?") {
			return false
		}
		u = u[:i]
	}
	if i := bytes.IndexByte(u, '?'); i >= 0 {
		if !uriPart(u[i+1:], "/?") {
			return false
		}
		u = u[:i]
	}
	// A colon before any '/' ends a scheme, or makes a relative reference
	// whose first segment holds a colon, which RFC 3986 does not allow
	// ("path-noscheme").
	if i := bytes.IndexByte(u, ':'); i >= 0 && bytes.IndexByte(u[:i], '/') < 0 {
		if !scheme(u[:i]) {
			return false
		}
		u = u[i+1:]
	}
	if bytes.HasPrefix(u, []byte("//")) {
		u = u[2:]
		end := bytes.IndexByte(u, '/')
		if end < 0 {
			end = len(u)
		}
		if !authority(u[:end]) {
			return false
		}
		u = u[end:]
	}
	return uriPart(u, "/")
}

// scheme reports whether b is a scheme: a letter, then letters, digits,
// "+", "-" and ".".
func scheme(b []byte) bool {
	if len(b) == 0 || !isLetter(b[0]) {
		return false
	}
	for _, c := range b[1:] {
		if !isLetter(c) && !isDigit(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// authority reports whether b is an authority: perhaps user information
// and "@", a host (a registered name, an IPv4 address, or an IP literal
// in brackets), perhaps ":" and a port.
func authority(b []byte) bool {
	if i := bytes.IndexByte(b, '@'); i >= 0 {
		if !uriPart(b[:i], ":") {
			return false
		}
		b = b[i+1:]
	}
	if len(b) > 0 && b[0] == '[' {
		end := bytes.IndexByte(b, ']')
		if end < 0 || !ipLiteral(b[1:end]) {
			return false
		}
		b = b[end+1:]
	} else {
		end := bytes.IndexByte(b, ':')
		if end < 0 {
			end = len(b)
		}
		if !uriPart(b[:end], "") {
			return false
		}
		b = b[end:]
	}
	if len(b) == 0 {
		return true
	}
	return b[0] == ':' && allBytes(b[1:], isDigit)
}

// ipLiteral reports whether b, what is between the brackets of an IP
// literal, is an IPv6 address or an IPvFuture ("v", hexadecimal digits,
// ".", and unreserved characters, sub-delimiters and ":").
func ipLiteral(b []byte) bool {
	if len(b) > 0 && b[0]|0x20 == 'v' {
		dot := bytes.IndexByte(b, '.')
		if dot < 2 || !allBytes(b[1:dot], isHex) || dot == len(b)-1 {
			return false
		}
		for _, c := range b[dot+1:] {
			if !uriChars[c] || c == '/' || c == '?' || c == '#' || c == '[' || c == ']' || c == '@' {
				return false
			}
		}
		return true
	}
	a, err := netip.ParseAddr(string(b))
	return err == nil && a.Is6() && a.Zone() == ""
}

// uriPart reports whether b holds only unreserved characters, "%" and two
// hexadecimal digits, sub-delimiters, and ":" and "@" (where b is in a
// path, a query or a fragment: extra adds "/" and perhaps "?"; ":" alone
// for user information; none for a registered name, which holds neither
// ":" nor "@").
func uriPart(b []byte, extra string) bool {
	path := extra != "" && extra != ":"
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '%':
			if i+2 >= len(b) || !isHex(b[i+1]) || !isHex(b[i+2]) {
				return false
			}
			i += 2
		case uriPlain[c]:
		case c == ':':
			if extra == "" {
				return false
			}
		case c == '@':
			if !path {
				return false
			}
		case strings.IndexByte(extra, c) >= 0 && c != ':':
		default:
			return false
		}
	}
	return true
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'f'
}

// uriChars marks the bytes a URI reference may hold as they are.
var uriChars = func() (t [256]bool) {
	for c := range 0x80 {
		b := byte(c)
		t[c] = b|0x20 >= 'a' && b|0x20 <= 'z' || b >= '0' && b <= '9' || bytes.IndexByte([]byte("-._~:/?#[]@!$&'()*+,;="), b) >= 0
	}
	return
}()

// uriPlain marks the unreserved characters and sub-delimiters of RFC
// 3986, which every part of a URI reference but a scheme and a port may
// hold.
var uriPlain = func() (t [256]bool) {
	for c := range 0x80 {
		b := byte(c)
		t[c] = b|0x20 >= 'a' && b|0x20 <= 'z' || b >= '0' && b <= '9' || bytes.IndexByte([]byte("-._~!$&'()*+,;="), b) >= 0
	}
	return
}()

// Bytes of text that decodeText's loop over a short text looks for:
// those that end it (a reference, a carriage return) and those that
// break a rule of XML it then counts (textMarks).
const (
	textStop uint8 = 1 + iota
	textMark
)

var textStops = func() (t [256]uint8) {
	for c := range 0x20 {
		if c != '\t' && c != '\n' {
			t[c] = textMark // a control character
		}
	}
	t['&'], t['\r'] = textStop, textStop
	t['>'] = textMark
	return
}()

// textMarks counts each "]]>" and each control character in the text t
// as written, text decodeText found to be ASCII, which validText does not
// look at.
func (s *Scanner) textMarks(t []byte) {
	s.textEnds(t)
	s.Stats.Malformed[RuleChar] += controls(t)
}

// textEnds counts each "]]>" in the text t as written, where the scanner
// is (t starts there), with the ']' that end the text before it when that
// was cut short of a '<' there (cutBrackets): text cut where it has no
// white space may be cut in a "]]>".
func (s *Scanner) textEnds(t []byte) {
	for i := 0; i < len(t); i++ {
		j := bytes.IndexByte(t[i:], '>')
		if j < 0 {
			return
		}
		i += j
		switch {
		case i >= 2:
			if t[i-1] == ']' && t[i-2] == ']' {
				s.Stats.Malformed[RuleCDATAEnd]++
			}
		case s.cutBrackets == 0 || s.cutAt() != s.cutEnd:
		case i == 1 && t[0] == ']' || i == 0 && s.cutBrackets == 2:
			s.Stats.Malformed[RuleCDATAEnd]++
		}
	}
}

// brackets returns how many of the last two bytes of t are ']', as they
// end it.
func brackets(t []byte) uint8 {
	switch n := len(t); {
	case n >= 2 && t[n-1] == ']' && t[n-2] == ']':
		return 2
	case n >= 1 && t[n-1] == ']':
		return 1
	}
	return 0
}

// isControl reports whether c is a control character XML does not allow:
// below 0x20, but tab, line feed and carriage return.
func isControl(c byte) bool {
	return c < 0x20 && c != '\t' && c != '\n' && c != '\r'
}

// controls counts the control characters XML does not allow in b.
func controls(b []byte) int {
	n := 0
	for _, c := range b {
		if isControl(c) {
			n++
		}
	}
	return n
}
