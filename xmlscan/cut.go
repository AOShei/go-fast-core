package xmlscan

import (
	"bytes"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// Constructs longer than Options.MaxTokenBytes. The window holds no more
// than MaxTokenBytes bytes; where it is full and holds from its start a
// construct that does not end in it, and the input goes on, overLimit
// cuts the construct there, counts the cut in Stats, and the scan reads
// on after it, passing over the rest of the construct in its own mode
// (modeTag, modeEndTag, modePI, modeDoctype). What the window holds when
// it is full is the same however the input comes in, and the rest is read
// a byte at a time by its grammar, so the cut is the same every way.
// Memory stays bounded by MaxTokenBytes: the window, and the kept part of
// a start tag (tagBuf).

// overLimit reads on where the window, full at the token limit, holds from
// its start a construct that does not end in it. It returns needMore where
// nothing can be cut: not met, as text, comments and CDATA sections are
// read in pieces.
//
//go:noinline
func (s *Scanner) overLimit() scanStatus {
	b := s.buf[s.pos:s.end]
	if s.mode == modeDoctype && (s.tokens || s.dt.grammar) {
		// The rest of a declaration cut waits on a literal that what is
		// in view does not decide: it is decided on what is.
		return s.doctypeRest(true)
	}
	if s.mode != modeNormal || len(b) < len(doctypeOpen) {
		return needMore
	}
	if b[0] != '<' {
		if i := bytes.IndexByte(b[:utf8.UTFMax+1], '&'); i > 0 {
			return s.textBefore(i)
		}
		return s.refCut(b)
	}
	switch c := b[1]; {
	case nameStarts[c]:
		return s.tagCut()
	case c == '/':
		return s.endCut(b)
	case c == '?':
		return s.piCut(b)
	case c == '!' && !s.tokens && bytes.EqualFold(b[:len(doctypeOpen)], doctypeOpen):
		return s.doctypePlainCut(b)
	}
	return needMore
}

// refCut reads the '&' that starts the text b, the window, which text
// cannot be cut short of: a reference that runs past the window (a
// character reference with that many digits, or, in a window shorter than
// an entity name may be, an entity reference) is kept as written, counted
// in Stats.RefsCut: its '&' is a Text token, and the rest is read as the
// text it is. A '&' that starts no reference, with no ';' near enough for
// safeCut to tell, is read as reference reads it.
func (s *Scanner) refCut(b []byte) scanStatus {
	if b[0] != '&' {
		return needMore
	}
	if refRuns(b) {
		s.Stats.RefsCut++
	} else {
		s.scratch, _, _ = s.reference(s.scratch[:0], b)
	}
	from := s.pos
	s.text = b[:1]
	s.pos++
	if s.spans {
		s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
	}
	s.kind = Text
	return emitted
}

// textBefore reads the first n bytes of the window, text before a '&'
// that safeCut keeps back with it: a CR, which the '&' shows is no CR LF,
// or the start of a character the '&' shows is cut short. The '&' is read
// next, by refCut if it still starts the window full.
func (s *Scanner) textBefore(n int) scanStatus {
	raw := s.buf[s.pos : s.pos+n]
	from := s.pos
	text, used := s.decodeText(raw) // raw holds no '&': used is n
	s.pos += used
	s.cutBrackets, s.cutEnd = brackets(raw), s.cutAt()
	if s.spans {
		s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
	}
	if len(text) == 0 {
		return skipped
	}
	s.text = text
	s.kind = Text
	return emitted
}

// refRuns reports whether b, from a '&' to the end of the window, is the
// start of a reference that more bytes may complete: "&#" and digits (or
// "&#x" and hexadecimal digits), or a name no longer than MaxEntityName.
func refRuns(b []byte) bool {
	if len(b) >= 2 && b[1] == '#' {
		i := 2
		hex := i < len(b) && b[i]|0x20 == 'x'
		if hex {
			i++
		}
		for ; i < len(b); i++ {
			c := b[i]
			if !(c >= '0' && c <= '9' || hex && c|0x20 >= 'a' && c|0x20 <= 'f') {
				return false
			}
		}
		return true
	}
	return len(b) <= MaxEntityName+1 && refOpen(b)
}

// piCut emits the PI token of a processing instruction that does not end
// in b, the window, as doctypeCut does a document type declaration's: it
// holds what is in b, to a character's start, and the rest is passed over
// to its "?>" (piRest), counted in Stats.PIsCut. Without Markup it is
// passed over.
func (s *Scanner) piCut(b []byte) scanStatus {
	n := len(b)
	if b[n-1] == '?' {
		n-- // it may start the "?>"
	}
	n -= cutRune(b[:n])
	body := b[2:n]
	start := s.here()
	s.ct = cutState{start: start, head: s.ct.head[:0]}
	s.piCutFlaws(body, start)
	s.Stats.PIsCut++
	s.mode = modePI
	if !s.tokens {
		s.pos += n
		return skipped
	}
	t := 0
	for t < len(body) && !isSpace(body[t]) {
		t++
	}
	s.target = body[:t]
	if !charset.ValidUTF8(s.target) {
		s.target, _ = mendName(s.target, &s.Stats.InvalidUTF8)
	}
	data := body[t:]
	for len(data) > 0 && isSpace(data[0]) {
		data = data[1:]
	}
	s.tokStart = start
	s.text = s.normalizeLines(data)
	s.pos += n
	s.tokEnd = s.hereEnd()
	s.kind = PI
	return emitted
}

// piCutFlaws counts what the part body of a processing instruction cut
// at the token limit breaks: the characters XML does not allow in it, and
// the rules of names of its target, where body holds the whole target. Of
// the XML declaration, its syntax and the encoding it names are not read.
func (s *Scanner) piCutFlaws(body []byte, start int64) {
	m := &s.Stats.Malformed
	m[RuleChar] += nonchars(body, len(body)) + controls(body)
	t := 0
	for t < len(body) && !isSpace(body[t]) {
		t++
	}
	if t == len(body) {
		return // the target runs past the bound: not looked at
	}
	target := body[:t]
	if !validName(target) {
		m[RuleName]++
	}
	if bytes.IndexByte(target, ':') >= 0 {
		m[RuleQName]++
	}
	if len(target) == 3 && target[0]|0x20 == 'x' && target[1]|0x20 == 'm' && target[2]|0x20 == 'l' &&
		(string(target) != "xml" || start != s.startAt) {
		m[RuleDeclaration]++
	}
}

// piRest passes over the rest of a processing instruction cut (piCut), to
// its "?>".
func (s *Scanner) piRest() scanStatus {
	b := s.buf[s.pos:s.end]
	if i := bytes.Index(b, []byte("?>")); i >= 0 {
		s.pos += i + 2
		s.mode = modeNormal
		return skipped
	}
	n := len(b)
	if n > 0 && b[n-1] == '?' && !s.cleanEnd() {
		n-- // it may start the "?>"
	}
	s.pos += n
	if s.pos < s.end {
		return needMore
	}
	return skipped
}

// doctypePlainCut reads on a document type declaration, without Markup,
// that does not end in b, the window: doctype found in b no '>', '[' or
// '<' outside a literal. The rest is read by the same grammar
// (doctypePlainRest), and what it breaks is not looked at: counted in
// Stats.DoctypesCut.
func (s *Scanner) doctypePlainCut(b []byte) scanStatus {
	var quote byte
	for _, c := range b[len(doctypeOpen):] {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		}
	}
	if !bytes.HasPrefix(b, doctypeOpen) {
		s.Stats.Malformed[RuleDoctype]++
	}
	s.Stats.DoctypesCut++
	s.ct = cutState{start: s.here(), head: s.ct.head[:0]}
	s.dt = doctypeScan{in: quote}
	s.pos = s.end
	s.mode = modeDoctype
	return skipped
}

// doctypePlainRest passes over the rest of a document type declaration
// cut without Markup (doctypePlainCut), as doctype reads one: to its '>',
// with ErrDTD at an internal subset, and ErrSyntax at a '<', outside a
// literal.
func (s *Scanner) doctypePlainRest() scanStatus {
	b := s.buf[s.pos:s.end]
	quote := s.dt.in
	for i, c := range b {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			s.fail(fmt.Errorf("%w (at byte %d)", ErrDTD, s.ct.start))
			return failed
		case c == '<':
			s.syntaxAt(s.ct.start, "unterminated document type declaration")
			return failed
		case c == '>':
			s.doctyped = true
			s.pos += i + 1
			s.mode = modeNormal
			return skipped
		}
	}
	s.dt.in = quote
	s.pos = s.end
	return skipped
}

// endCut starts reading an end tag that does not end in b, the window: its
// name, as far as b holds it, is kept for matching (its first MaxNameKept
// bytes, and its length), and the rest is passed over to its '>'
// (endRest). A name that runs past b is counted in Stats.TagsCut, and what
// it breaks is not looked at.
func (s *Scanner) endCut(b []byte) scanStatus {
	s.ct = cutState{start: s.here(), head: s.ct.head[:0]}
	ct := &s.ct
	name := b[2:]
	k := 0
	for k < len(name) && !isSpace(name[k]) {
		k++
	}
	ct.full = int64(k)
	ct.head = append(ct.head, name[:min(k, MaxNameKept)]...)
	if k < len(name) {
		s.endName(name[:k]) // the whole name is in view: counted as endTag counts it
		ct.junk = !allSpace(name[k:])
	} else {
		ct.inName, ct.cut = true, true
	}
	s.pos = s.end
	s.mode = modeEndTag
	return skipped
}

func allSpace(b []byte) bool {
	for _, c := range b {
		if !isSpace(c) {
			return false
		}
	}
	return true
}

// endRest passes over the rest of an end tag cut (endCut), to its '>',
// where endDone reads it.
func (s *Scanner) endRest() scanStatus {
	ct := &s.ct
	b := s.buf[s.pos:s.end]
	i := 0
	if ct.inName {
		for i < len(b) && !isSpace(b[i]) && b[i] != '>' {
			i++
		}
		ct.full += int64(i)
		ct.inName = i == len(b)
	}
	if !ct.inName {
		rest := b[i:]
		j := bytes.IndexByte(rest, '>')
		if j >= 0 {
			rest = rest[:j]
		}
		ct.junk = ct.junk || !allSpace(rest)
		if j >= 0 {
			s.pos += i + j + 1
			return s.endDone()
		}
	}
	s.pos = s.end
	return skipped
}

// endDone reads an end tag cut, as endTag reads one in view, by its name
// as kept (endHeadMatches).
func (s *Scanner) endDone() scanStatus {
	ct := &s.ct
	s.mode = modeNormal
	if ct.junk {
		s.Stats.Malformed[RuleEndTag]++
	}
	if ct.cut {
		s.Stats.TagsCut++
	}
	if s.over > 0 {
		if s.deepNames {
			// The innermost element open past the bound ends, its End
			// with the name as kept.
			s.deepEnd(ct.head)
			if s.spans {
				s.tokStart, s.tokEnd = ct.start, s.hereEnd()
			}
			return emitted
		}
		// Inside elements read as part of their ancestor.
		s.over--
		return skipped
	}
	matched := len(s.stack) - 1
	if !s.recover && matched >= 0 && !s.endHeadMatches(matched) {
		top := &s.stack[matched]
		shown := ct.head
		if !charset.ValidUTF8(shown) {
			shown, _ = mendName(shown, nil) // for the message only
		}
		s.syntaxAt(ct.start, fmt.Sprintf("end tag </%s> does not match <%s>", clip(shown), clip(s.names[top.nameStart:top.nameStart+top.nameLen])))
		return failed
	}
	for ; matched >= 0 && !s.endHeadMatches(matched); matched-- {
	}
	if matched < 0 {
		// An end tag that closes nothing is dropped.
		if !s.repairAt(ct.start, "end tag without a start tag") {
			return failed
		}
		return skipped
	}
	s.closing = len(s.stack) - 1 - matched
	if s.closing > 0 {
		s.Stats.Repairs++
	}
	s.pop()
	s.kind = End
	if s.spans {
		s.tokStart, s.tokEnd = ct.start, s.hereEnd()
	}
	return emitted
}

// endHeadMatches is endMatches for the end tag cut being read: its name
// as written is ct.full bytes long and starts with ct.head, which holds
// as many of its bytes as are kept of an open element's name.
func (s *Scanner) endHeadMatches(i int) bool {
	head, full := s.ct.head, s.ct.full
	if e := &s.stack[i]; e.fullLen >= 0 {
		k := int(e.nameLen)
		return full == int64(e.fullLen) && len(head) >= k && string(s.names[e.nameStart:e.nameStart+e.nameLen]) == string(head[:k])
	}
	r := s.rawOf(i)
	k := min(int(r.kept), len(head))
	return full == int64(r.full) && string(s.names[int(r.start):int(r.start)+k]) == string(head[:k])
}

// tagCut starts reading a start tag that does not end in the window, a
// byte at a time by the grammar of tags (tagRest), keeping in tagBuf what
// MaxTokenBytes holds of it; tagDone reads what is kept as startTag reads
// a tag in view (Stats.TagsCut says what is kept).
func (s *Scanner) tagCut() scanStatus {
	s.ct = cutState{start: s.here(), state: tagName, gt: -1, lost: -1, head: s.ct.head[:0]}
	s.tagBuf = append(s.tagBuf[:0], '<')
	s.pos++
	s.mode = modeTag
	return s.tagRest()
}

// tagRoom is how many bytes tagBuf may hold of what a tag cut keeps: three
// fewer than MaxTokenBytes, for the quote that closes a value cut and the
// "/>" that ends the tag.
func (s *Scanner) tagRoom() int { return s.maxToken - 3 }

// tagRest reads on a start tag cut (tagCut), from the window, by the
// grammar of attrsStrict (also for Skip, as tagEnd does), or with Recover
// of attrsLenient. While there is room (cutState.over is false), what it
// reads is kept in tagBuf as written, white space between names and
// values taken as its first byte, and a value cut to MaxValueBytes or to
// the room left; an error in the syntax is kept too, for startTag to
// find. Once there is no room, the attribute being read is dropped and
// the rest of the tag is passed over, nothing in it counted; an error in
// its syntax still ends the scan, without Recover. In a value in quotes
// with Recover, a '<' ends the value, which has no closing quote, as
// attrsLenient reads it: at its first '>' if it has one, where the tag
// ends; what follows that '>', up to the '<', is passed over, and counted
// as a cut.
func (s *Scanner) tagRest() scanStatus {
	ct := &s.ct
	b := s.buf[s.pos:s.end]
	strict := !s.recover
	i := 0
	for i < len(b) {
		c := b[i]
		switch ct.state {
		case tagName:
			j := i
			for j < len(b) && tagNameClass[b[j]] != nameEnd {
				j++
			}
			s.keepName(b[i:j])
			i = j
			if i < len(b) {
				s.nameEnds()
				ct.state = tagTop
			}
		case tagTop:
			switch {
			case isSpace(c):
				s.keepSpace(c)
				i++
				continue
			case c == '>':
				s.pos += i + 1
				return s.tagDone(">")
			case c == '/':
				ct.state = tagSlash
				i++
			case c == '<':
				s.pos += i // the tag ends before it
				switch {
				case !ct.over:
					return s.tagDone("<") // with Recover a repair, else attrsStrict's error
				case strict:
					return s.tagFail("tag is not closed")
				}
				return s.tagDone(">")
			default:
				ct.mark, ct.vlen = len(s.tagBuf), 0
				ct.state = tagAttr
			}
			ct.space = false
		case tagSlash:
			if c == '>' {
				s.pos += i + 1
				return s.tagDone("/>")
			}
			if strict {
				if ct.over {
					return s.tagFail("stray / in a tag")
				}
				s.pos += i + 1
				return s.tagDone("/" + string(c))
			}
			// With Recover, the '/' is a repair, and c is read again.
			s.keepByte('/')
			ct.state = tagTop
		case tagAttr:
			j := i
			for j < len(b) && attrNameClass[b[j]] != nameEnd {
				j++
			}
			s.keepAttr(b[i:j])
			i = j
			if i < len(b) {
				ct.state = tagAfterName
			}
		case tagAfterName:
			switch {
			case isSpace(c):
				s.keepSpace(c)
				i++
				continue
			case c == '=' && (!strict || ct.vlen > 0):
				s.keepByte('=')
				ct.state = tagAfterEq
				i++
			case strict:
				if ct.over {
					return s.tagFail("attribute without a value")
				}
				s.pos += i + 1
				return s.tagDone(string(c))
			default:
				// With Recover, the name is dropped, a repair, and c is
				// read again.
				ct.state = tagTop
			}
			ct.space = false
		case tagAfterEq:
			switch {
			case isSpace(c):
				s.keepSpace(c)
				i++
				continue
			case c == '"' || c == '\'':
				s.keepByte(c)
				ct.quote, ct.value, ct.vlen, ct.gt, ct.vcut = c, len(s.tagBuf), 0, -1, false
				ct.state = tagValue
				i++
			case strict:
				if ct.over {
					return s.tagFail("attribute value is not quoted")
				}
				s.pos += i + 1
				return s.tagDone(string(c))
			default:
				// With Recover, a value without quotes, to white space
				// or '>'.
				ct.value, ct.vlen, ct.vcut = len(s.tagBuf), 0, false
				ct.state = tagBare
			}
			ct.space = false
		case tagValue:
			part := b[i:]
			end := bytes.IndexByte(part, ct.quote)
			if end >= 0 {
				part = part[:end]
			}
			lt := -1
			if !strict {
				if lt = bytes.IndexByte(part, '<'); lt >= 0 {
					part = part[:lt]
				}
				if ct.gt < 0 {
					if g := bytes.IndexByte(part, '>'); g >= 0 {
						ct.gt = ct.vlen + int64(g)
					}
				}
			}
			s.keepValue(part)
			ct.vlen += int64(len(part))
			i += len(part)
			switch {
			case lt >= 0:
				s.pos += i // the '<' is not the tag's
				return s.tagUnquoted()
			case end >= 0:
				s.valueEnds()
				s.keepByte(ct.quote)
				ct.state = tagTop
				i++
			}
		case tagBare:
			j := i
			for j < len(b) && !isSpace(b[j]) && b[j] != '>' {
				j++
			}
			s.keepValue(b[i:j])
			ct.vlen += int64(j - i)
			i = j
			if i < len(b) {
				s.valueEnds()
				if ct.vcut && len(s.tagBuf) == ct.value {
					// Cut to nothing: with nothing in it, what follows
					// would be read as the value. The attribute is left
					// out, as one with no room is.
					s.tagBuf = s.tagBuf[:ct.mark]
				}
				ct.state = tagTop
			}
		}
	}
	s.pos += i
	return skipped
}

// tagFail ends the scan with ErrSyntax at an error in the syntax of the
// rest of a start tag cut, passed over: the tag is counted as cut, as it
// is where it is read to its end (tagDone).
func (s *Scanner) tagFail(what string) scanStatus {
	if s.ct.cut && !s.skipping {
		s.Stats.TagsCut++
	}
	s.syntaxAt(s.ct.start, what)
	return failed
}

// keepName keeps part, more of the element's name, as far as there is
// room: a name that does not fit is cut, and the tag has no more room.
func (s *Scanner) keepName(part []byte) {
	ct := &s.ct
	ct.full += int64(len(part))
	if ct.nameCut {
		return
	}
	room := s.tagRoom() - len(s.tagBuf)
	if len(part) <= room {
		s.tagBuf = append(s.tagBuf, part...)
		return
	}
	s.tagBuf = append(s.tagBuf, part[:room]...)
	ct.nameCut, ct.cut, ct.over = true, true, true
}

// nameEnds is where the element's name ends: one cut ends where a
// character starts, and not after a ':' (a part of a name is a name,
// which a ':' at its end would not be), keeping at least one byte.
func (s *Scanner) nameEnds() {
	if !s.ct.nameCut {
		return
	}
	name := s.tagBuf[1:]
	k := len(name) - cutRune(name)
	for k > 1 && name[k-1] == ':' {
		k--
	}
	s.tagBuf = s.tagBuf[:1+max(k, 1)]
}

// keepSpace keeps the first byte of white space between names and values.
func (s *Scanner) keepSpace(c byte) {
	ct := &s.ct
	if ct.space {
		return
	}
	ct.space = true
	if !ct.over && len(s.tagBuf) < s.tagRoom() {
		s.tagBuf = append(s.tagBuf, c)
	} else {
		ct.lost = len(s.tagBuf)
	}
}

// keepAttr keeps part, more of an attribute's name, where there is room.
func (s *Scanner) keepAttr(part []byte) {
	ct := &s.ct
	ct.vlen += int64(len(part))
	if ct.over {
		return
	}
	if len(s.tagBuf)+len(part) > s.tagRoom() {
		s.tagOver()
		return
	}
	s.tagBuf = append(s.tagBuf, part...)
}

// keepByte keeps one byte of syntax, where there is room. The quote that
// ends a value has room kept for it.
func (s *Scanner) keepByte(c byte) {
	ct := &s.ct
	if ct.over {
		return
	}
	if len(s.tagBuf) >= s.tagRoom() && !(ct.state == tagValue && c == ct.quote) {
		s.tagOver()
		return
	}
	s.tagBuf = append(s.tagBuf, c)
}

// keepValue keeps part, more of a value, as far as MaxValueBytes and the
// room left allow: past them the value is cut.
func (s *Scanner) keepValue(part []byte) {
	ct := &s.ct
	if ct.over || ct.vcut || len(part) == 0 {
		return
	}
	room := min(s.tagRoom()-len(s.tagBuf), s.maxValue-(len(s.tagBuf)-ct.value))
	if len(part) <= room {
		s.tagBuf = append(s.tagBuf, part...)
		return
	}
	s.tagBuf = append(s.tagBuf, part[:max(room, 0)]...)
	ct.vcut, ct.cut = true, true
}

// valueEnds is where a value ends: one cut ends where safeCut can end
// text, not inside a character or a reference.
func (s *Scanner) valueEnds() {
	ct := &s.ct
	if ct.vcut && !ct.over {
		v := s.tagBuf[ct.value:]
		s.tagBuf = s.tagBuf[:ct.value+safeCut(v)]
	}
}

// tagOver drops the attribute being read, which has no room, and passes
// over the rest of the tag.
func (s *Scanner) tagOver() {
	ct := &s.ct
	switch ct.state {
	case tagAttr, tagAfterName, tagAfterEq:
		s.tagBuf = s.tagBuf[:ct.mark]
	}
	ct.over, ct.cut = true, true
}

// tagUnquoted ends a value in quotes that a '<' ends, with Recover: as
// attrsLenient reads it, at its first '>', which ends the tag, or else
// before the '<'. What is kept is written so that attrsLenient reads it
// so: the value, then "><" or "<".
func (s *Scanner) tagUnquoted() scanStatus {
	ct := &s.ct
	if ct.over {
		return s.tagDone(">") // passed over, not read
	}
	kept := int64(len(s.tagBuf) - ct.value)
	if ct.gt < 0 {
		s.valueEnds()
		return s.tagDone("<")
	}
	if ct.gt < kept {
		s.tagBuf = s.tagBuf[:ct.value+int(ct.gt)]
	} else {
		s.valueEnds()
	}
	if ct.gt+1 < ct.vlen {
		ct.cut = true // what follows the '>', text without the bound, is passed over
	}
	return s.tagDone("><")
}

// tagDone reads the start tag cut, whose kept part tagBuf holds, with
// term after it, as startTag reads a tag in view, at the offset where the
// tag starts. The Start token's span is the whole tag.
func (s *Scanner) tagDone(term string) scanStatus {
	ct := &s.ct
	s.mode = modeNormal
	if ct.lost == len(s.tagBuf) {
		// White space that found no room is the last that tagBuf
		// would hold: it is kept before term, which it may part from
		// what comes before (an error, or the '<' after a value without
		// quotes, which would run on past it). The room tagRoom leaves
		// holds it.
		term = " " + term
	}
	s.tagBuf = append(s.tagBuf, term...)
	cut := ct.cut
	if s.skipping {
		cut = ct.nameCut // its attributes are not read (Skip)
	}
	if cut {
		s.Stats.TagsCut++
	}
	// While startTag reads it, here is where the tag starts, as it is
	// for a tag in view; startTag moves pos past it, put back after.
	pos, base := s.pos, s.base
	s.base = ct.start - int64(s.pos)
	st := s.startTag(s.tagBuf)
	s.pos, s.base = pos, base
	switch st {
	case emitted:
		if ct.nameCut && s.over == 0 {
			// (An element past the bound, DeepNames, is not on the
			// stack: its end tag is not matched.)
			s.nameFull(ct.full)
		}
		if s.spans {
			s.tokStart, s.tokEnd = ct.start, s.hereEnd()
		}
	case needMore:
		s.tooLarge() // not met: what is kept ends in term
		return failed
	}
	return st
}

// nameFull makes the element just opened, whose name is cut, match the end
// tag whose name is as long as its own, full bytes, and starts with the
// bytes kept (endHeadMatches): its end tag is looked at in endTag, as for
// a name longer than MaxNameKept.
func (s *Scanner) nameFull(full int64) {
	e := &s.stack[len(s.stack)-1]
	f := int32(min(full, math.MaxInt32))
	if e.fullLen >= 0 {
		s.raws = append(s.raws, rawName{e.nameStart, e.nameLen, f})
		e.fullLen = -1
		return
	}
	s.raws[len(s.raws)-1].full = f
}
