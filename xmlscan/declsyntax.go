package xmlscan

import "bytes"

// The syntax of the XML declaration and of the document type declaration
// (XML 1.0, "XMLDecl", "doctypedecl"), which the scanner reads past: a
// declaration that breaks it is counted (RuleDeclarationSyntax,
// RuleDoctypeSyntax), not judged by what it says. Both are looked at once
// for each declaration, out of the loops.

// syntax is a reader of a declaration's bytes, at i.
type syntax struct {
	b      []byte
	i      int
	colons int // entity and notation names and processing instruction targets holding a colon
}

func (p *syntax) at(c byte) bool { return p.i < len(p.b) && p.b[p.i] == c }

// s passes over white space and reports whether there was any.
func (p *syntax) s() bool {
	from := p.i
	for p.i < len(p.b) && isSpace(p.b[p.i]) {
		p.i++
	}
	return p.i > from
}

// word passes over w, if it is next, and reports whether it was.
func (p *syntax) word(w string) bool {
	if !bytes.HasPrefix(p.b[p.i:], []byte(w)) {
		return false
	}
	p.i += len(w)
	return true
}

// keyword is word for a keyword, which a name character may not follow.
func (p *syntax) keyword(w string) bool {
	if !bytes.HasPrefix(p.b[p.i:], []byte(w)) {
		return false
	}
	if j := p.i + len(w); j < len(p.b) && isNameChar(rune(p.b[j]), false) && p.b[j] < 0x80 {
		return false
	}
	p.i += len(w)
	return true
}

// name passes over a Name (start), or an Nmtoken, and reports whether
// there was one.
func (p *syntax) name(start bool) bool {
	from := p.i
	for p.i < len(p.b) {
		c := p.b[p.i]
		if c < 0x80 && nameBad[c] {
			break
		}
		p.i++
	}
	n := p.b[from:p.i]
	if len(n) == 0 {
		return false
	}
	if start {
		return validName(n)
	}
	return validName(append([]byte{'a'}, n...))
}

// ncname is name(true) for a name Namespaces in XML says holds no colon
// (an entity's, a notation's, a processing instruction's target), which
// it counts in colons.
func (p *syntax) ncname() bool {
	from := p.i
	if !p.name(true) {
		return false
	}
	if bytes.IndexByte(p.b[from:p.i], ':') >= 0 {
		p.colons++
	}
	return true
}

// quoted passes over a literal in quotes, and returns what is in them.
func (p *syntax) quoted() ([]byte, bool) {
	if p.i >= len(p.b) || p.b[p.i] != '"' && p.b[p.i] != '\'' {
		return nil, false
	}
	q := p.b[p.i]
	j := bytes.IndexByte(p.b[p.i+1:], q)
	if j < 0 {
		return nil, false
	}
	v := p.b[p.i+1 : p.i+1+j]
	p.i += j + 2
	return v, true
}

// eq passes over Eq: S? '=' S?.
func (p *syntax) eq() bool {
	p.s()
	if !p.at('=') {
		return false
	}
	p.i++
	p.s()
	return true
}

// xmlDecl reports whether rest, what follows "<?xml" up to "?>", is
// written as an XML declaration must be: a version, then perhaps an
// encoding and a standalone declaration, in that order; and returns the
// encoding it names, if it is.
func xmlDecl(rest []byte) (ok bool, enc []byte) {
	p := syntax{b: rest}
	if !p.s() || !p.word("version") || !p.eq() {
		return false, nil
	}
	v, ok := p.quoted()
	if !ok || len(v) < 3 || v[0] != '1' || v[1] != '.' {
		return false, nil
	}
	for _, c := range v[2:] {
		if c < '0' || c > '9' {
			return false, nil
		}
	}
	sp := p.s()
	if sp && p.word("encoding") {
		if !p.eq() {
			return false, nil
		}
		e, ok := p.quoted()
		if !ok || len(e) == 0 || !isLetter(e[0]) {
			return false, nil
		}
		for _, c := range e[1:] {
			if !isLetter(c) && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
				return false, nil
			}
		}
		enc = e
		sp = p.s()
	}
	if sp && p.word("standalone") {
		if !p.eq() {
			return false, nil
		}
		v, ok := p.quoted()
		if !ok || string(v) != "yes" && string(v) != "no" {
			return false, nil
		}
		p.s()
	}
	return p.i == len(p.b), enc
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func allBytes(b []byte, f func(byte) bool) bool {
	for _, c := range b {
		if !f(c) {
			return false
		}
	}
	return true
}

// isPubid reports whether c may be in a public identifier (PubidChar).
func isPubid(c byte) bool {
	return c == ' ' || c == '\r' || c == '\n' || isLetter(c) || isDigit(c) || bytes.IndexByte([]byte("-'()+,./:=?;!*#@$_%"), c) >= 0
}

// doctypeOK reports whether d, a document type declaration from "<!" to
// its ">", is written as one must be: a name, perhaps an external
// identifier, perhaps an internal subset of markup declarations,
// processing instructions, comments and parameter-entity references, each
// as XML writes it. The keyword's case is not looked at (RuleDoctype).
// colons counts the names in it that Namespaces in XML says hold no colon
// and hold one, as far as it was read.
func doctypeOK(d []byte) (ok bool, colons int) {
	p := &syntax{b: d, i: len(doctypeOpen)}
	ok = p.doctype()
	return ok, p.colons
}

func (p *syntax) doctype() bool {
	if !p.s() || !p.name(true) {
		return false
	}
	sp := p.s()
	if sp && (p.keyword("SYSTEM") || p.keyword("PUBLIC")) {
		p.i -= 6
		if !p.externalID(false) {
			return false
		}
		p.s()
	}
	if p.at('[') {
		p.i++
		if !p.intSubset() || !p.at(']') {
			return false
		}
		p.i++
		p.s()
	}
	return p.at('>') && p.i == len(p.b)-1
}

// externalID passes over an ExternalID, or with public, a PublicID too
// (a notation's).
func (p *syntax) externalID(public bool) bool {
	switch {
	case p.keyword("SYSTEM"):
		if !p.s() {
			return false
		}
		_, ok := p.quoted()
		return ok
	case p.keyword("PUBLIC"):
		if !p.s() {
			return false
		}
		id, ok := p.quoted()
		if !ok || !allBytes(id, isPubid) {
			return false
		}
		from := p.i
		if !p.s() || p.i >= len(p.b) || p.b[p.i] != '"' && p.b[p.i] != '\'' {
			p.i = from
			return public
		}
		_, ok = p.quoted()
		return ok
	}
	return false
}

// intSubset passes over an internal subset up to its "]".
func (p *syntax) intSubset() bool {
	for {
		p.s()
		switch {
		case p.i >= len(p.b):
			return false
		case p.at(']'):
			return true
		case p.at('%'):
			p.i++
			if !p.name(true) || !p.at(';') {
				return false
			}
			p.i++
		case p.word("<!--"):
			j := bytes.Index(p.b[p.i:], []byte("--"))
			if j < 0 || p.i+j+2 >= len(p.b) || p.b[p.i+j+2] != '>' {
				return false
			}
			p.i += j + 3
		case p.word("<?"):
			from := p.i
			if !p.ncname() {
				return false
			}
			if t := p.b[from:p.i]; len(t) == 3 && t[0]|0x20 == 'x' && t[1]|0x20 == 'm' && t[2]|0x20 == 'l' {
				return false
			}
			j := bytes.Index(p.b[p.i:], []byte("?>"))
			if j < 0 || j > 0 && !isSpace(p.b[p.i]) {
				return false
			}
			p.i += j + 2
		case p.word("<!ELEMENT"):
			if !p.elementDecl() {
				return false
			}
		case p.word("<!ATTLIST"):
			if !p.attlistDecl() {
				return false
			}
		case p.word("<!ENTITY"):
			if !p.entityDecl() {
				return false
			}
		case p.word("<!NOTATION"):
			if !p.s() || !p.ncname() || !p.s() || !p.externalID(true) {
				return false
			}
			if !p.end() {
				return false
			}
		default:
			return false
		}
	}
}

// end passes over S? '>', the end of a markup declaration.
func (p *syntax) end() bool {
	p.s()
	if !p.at('>') {
		return false
	}
	p.i++
	return true
}

func (p *syntax) elementDecl() bool {
	if !p.s() || !p.name(true) || !p.s() {
		return false
	}
	switch {
	case p.keyword("EMPTY"), p.keyword("ANY"):
	case p.at('('):
		p.i++
		p.s()
		if p.word("#PCDATA") {
			p.s()
			names := false
			for p.at('|') {
				p.i++
				p.s()
				if !p.name(true) {
					return false
				}
				names = true
				p.s()
			}
			if !p.at(')') {
				return false
			}
			p.i++
			if p.at('*') {
				p.i++
			} else if names {
				return false
			}
		} else if !p.group() {
			return false
		}
	default:
		return false
	}
	return p.end()
}

// group passes over a choice or a sequence of content particles after its
// "(" and white space, its ")" and what follows it, '?', '*' or '+'.
func (p *syntax) group() bool {
	var sep byte
	for {
		if p.at('(') {
			p.i++
			p.s()
			if !p.group() {
				return false
			}
		} else {
			if !p.name(true) {
				return false
			}
			p.suffix()
		}
		p.s()
		switch {
		case p.at(')'):
			p.i++
			p.suffix()
			return true
		case p.at('|') || p.at(','):
			if sep != 0 && p.b[p.i] != sep {
				return false
			}
			sep = p.b[p.i]
			p.i++
			p.s()
		default:
			return false
		}
	}
}

func (p *syntax) suffix() {
	if p.at('?') || p.at('*') || p.at('+') {
		p.i++
	}
}

func (p *syntax) attlistDecl() bool {
	if !p.s() || !p.name(true) {
		return false
	}
	for {
		sp := p.s()
		if p.at('>') {
			p.i++
			return true
		}
		if !sp || !p.name(true) || !p.s() || !p.attType() || !p.s() || !p.defaultDecl() {
			return false
		}
	}
}

func (p *syntax) attType() bool {
	for _, w := range []string{"CDATA", "IDREFS", "IDREF", "ID", "ENTITIES", "ENTITY", "NMTOKENS", "NMTOKEN"} {
		if p.keyword(w) {
			return true
		}
	}
	notation := p.keyword("NOTATION")
	if notation && !p.s() {
		return false
	}
	if !p.at('(') {
		return false
	}
	p.i++
	for {
		p.s()
		if !p.name(notation) {
			return false
		}
		p.s()
		if p.at(')') {
			p.i++
			return true
		}
		if !p.at('|') {
			return false
		}
		p.i++
	}
}

func (p *syntax) defaultDecl() bool {
	if p.word("#REQUIRED") || p.word("#IMPLIED") {
		return true
	}
	if p.word("#FIXED") && !p.s() {
		return false
	}
	v, ok := p.quoted()
	return ok && bytes.IndexByte(v, '<') < 0 && refsOK(v, false)
}

func (p *syntax) entityDecl() bool {
	if !p.s() {
		return false
	}
	pe := p.at('%')
	if pe {
		p.i++
		if !p.s() {
			return false
		}
	}
	if !p.ncname() || !p.s() {
		return false
	}
	if p.at('"') || p.at('\'') {
		v, _ := p.quoted()
		if !refsOK(v, true) {
			return false
		}
		return p.end()
	}
	if !p.externalID(false) {
		return false
	}
	from := p.i
	if p.s() && p.keyword("NDATA") {
		if pe || !p.s() || !p.name(true) {
			return false
		}
	} else {
		p.i = from
	}
	return p.end()
}

// refsOK reports whether each '&' in v starts a reference (&name;, &#n;,
// &#xh;), and, in an entity's value (pe), that it holds no '%': a
// parameter-entity reference, which the internal subset does not allow
// inside a declaration ("PEs in Internal Subset").
func refsOK(v []byte, pe bool) bool {
	if pe && bytes.IndexByte(v, '%') >= 0 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] != '&' {
			continue
		}
		j := bytes.IndexByte(v[i:], ';')
		if j < 0 {
			return false
		}
		r := v[i+1 : i+j]
		switch {
		case len(r) > 2 && r[0] == '#' && r[1] == 'x':
			if !allBytes(r[2:], isHex) {
				return false
			}
		case len(r) > 1 && r[0] == '#':
			if !allBytes(r[1:], isDigit) {
				return false
			}
		case !validName(r):
			return false
		}
		i += j
	}
	return true
}
