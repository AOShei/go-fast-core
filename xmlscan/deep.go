package xmlscan

import (
	"bytes"
	"fmt"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// Elements nested deeper than MaxDepth with Options.DeepNames: each is
// given as a Start and an End token with its name, and none is pushed on
// the stack. over counts those open, and deep with it, which Depth adds
// (deep stays 0 without DeepNames, where over counts elements Depth does
// not); deepDecl is over at the outermost of them that declares
// namespaces, which are not read, so that the names inside it are in
// SpaceUnknown until it ends.

// deepStart reads the start tag of an element past the bound, b[:i], whose
// name, written with a colon at colon (or -1), and attributes are read.
func (s *Scanner) deepStart(b, name []byte, colon, i int, selfClose, declares bool) scanStatus {
	s.tag = b[:i]
	q, qcolon := name, colon
	if s.namesHigh {
		s.highNames(b, name)
		q, qcolon = s.fixNames(name, colon)
	}
	if colon >= 0 {
		s.elemQName(name, colon)
	}
	decls := 0
	for k := 0; declares && k < len(s.attrs); k++ {
		if an := s.attrName(&s.attrs[k]); bytes.HasPrefix(an, xmlnsPrefix) && (len(an) == 5 || an[5] == ':') {
			decls++
		}
	}
	// The prefix as written: declarations bind prefixes as written.
	var prefix []byte
	if colon >= 0 {
		prefix = name[:colon]
	}
	inside := s.deepDecl > 0 || decls > 0 // declarations not read are in scope
	bind := int32(bindUndeclared)
	if !inside || string(prefix) == "xml" {
		bind = s.resolveBind(prefix, true)
		if bind == bindUndeclared && !s.skipping {
			if !s.recover {
				// Namespaces in XML, Prefix Declared, as for any element.
				if !charset.ValidUTF8(prefix) {
					prefix, _ = mendName(prefix, nil) // for the message only
				}
				s.syntax(fmt.Sprintf("prefix %q is not declared", clip(prefix)))
				return failed
			}
			s.Stats.Malformed[RuleNamespace]++ // read as a namespace not known
		}
	}
	s.over++
	s.deep++
	s.Stats.DeepNamed++
	if decls > 0 {
		s.Stats.DeepBindings += decls
		if s.deepDecl == 0 {
			s.deepDecl = s.over
		}
	}
	switch {
	case !s.prefixed:
		if len(s.attrs) > 1 {
			s.dupAttrs(false) // no prefixes: by their names alone
		}
	case inside:
		// Their prefixes are not known: by their names as written.
		s.attrQNames()
		if len(s.attrs) > 1 {
			s.dupAttrs(false)
		}
	default:
		s.attrFlaws(colon)
	}
	s.qname, s.local = q, localOf(q, int32(qcolon))
	s.bind, s.space = bind, s.spaceOf(bind)
	s.pos += i
	if selfClose {
		// Its End is given by Next as a closing one, the same token
		// pendingEnd would give, off the path every other tag takes.
		s.closing++
		s.deepEnded = true
	}
	s.kind = Start
	return emitted // markup sets the span
}

// deepEnd reads the end tag of the innermost element open past the
// bound, whatever name it writes: the End token has that name, its prefix
// resolved as the Start's is.
func (s *Scanner) deepEnd(name []byte) {
	q, colon := name, bytes.IndexByte(name, ':')
	var prefix []byte
	if colon >= 0 {
		prefix = name[:colon]
	}
	if !charset.ValidUTF8(q) {
		q, _ = mendName(q, nil) // counted, if at all, at its start tag
		colon = bytes.IndexByte(q, ':')
	}
	bind := int32(bindUndeclared)
	if s.deepDecl == 0 || string(prefix) == "xml" {
		bind = s.resolveBind(prefix, true)
	}
	s.qname, s.local = q, localOf(q, int32(colon))
	s.bind, s.space = bind, s.spaceOf(bind)
	s.deepClosed()
	s.kind = End
}

// deepClose closes the innermost element open past the bound for a
// closing End: an empty-element tag's, with the name and namespace of its
// Start, or one left open where the input ends, with no name.
func (s *Scanner) deepClose() {
	if s.deepEnded {
		s.deepEnded = false
		s.deepClosed()
		return
	}
	s.deepUnnamed()
}

// deepUnnamed closes the innermost element open past the bound where the
// input ends (Recover): its End token has no name.
func (s *Scanner) deepUnnamed() {
	s.qname, s.local, s.bind, s.space = nil, nil, bindUndeclared, SpaceUnknown
	s.deepClosed()
}

// deepClosed counts the innermost element open past the bound closed.
func (s *Scanner) deepClosed() {
	s.over--
	s.deep--
	if s.over < s.deepDecl {
		s.deepDecl = 0
	}
}
