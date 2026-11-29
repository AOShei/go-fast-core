// Package blocktext builds the text of a block from the pieces a reader
// finds, with its spans, in one place for every library.
//
// A span is a byte range of the text, and the text changes as it is
// built: white space is collapsed, held back until text follows it, taken
// off before a line break, trimmed at the ends. A reader that records a
// span's start as a number while that goes on can record the wrong one:
// go-fast-xml and go-fast-html each did, where a line break took white
// space that a span's start had counted. Here a reader never holds a
// position. It opens a span when its element starts and closes it when it
// ends, and the builder keeps the start true through whatever the text
// does in between.
//
// What a reader decides is the format's, not the builder's: which white
// space mode a piece of text is in (Collapse for HTML, OpenDocument and
// XML; Keep for Word, RTF and the binary formats, and where a format asks
// to keep it), where its line breaks are, and what its spans say.
package blocktext

import (
	"bytes"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/charset"
	"github.com/AOShei/go-fast-core/clean"
	"github.com/AOShei/go-fast-core/hidden"
)

// Mode says how the white space of a piece of text is read: space, tab,
// and the line ends (line feed, carriage return, form feed, line
// tabulation, next line, line and paragraph separators). A no-break
// space, and the other spaces unicode.IsSpace knows beyond these, are
// text in every mode: never collapsed, held back or cut at. They are
// white space only at the ends of a block and of a span, which are
// trimmed of them.
type Mode uint8

const (
	// Collapse reads a run of white space as one space, and none at the
	// start of the block or after a line break: HTML, OpenDocument, XML.
	Collapse Mode = iota
	// Keep keeps white space as written, and each line end (a carriage
	// return and a line feed together are one) as a line feed:
	// Word, RTF, the binary formats, CSS white-space pre, xml:space
	// "preserve".
	Keep
	// KeepLineEnds keeps line ends and collapses the rest (CSS
	// white-space pre-line): a line end is a LineBreak. A form feed is
	// not one here: CSS collapses it with spaces and tabs.
	KeepLineEnds
)

// Builder builds the text of one block at a time. Its zero value is
// ready to use. After Finish it is ready for the next block, with the
// spans that were open still open, from the start of that block.
type Builder struct {
	// Flags are what is applied to text besides validity and control
	// characters, which always are: clean.Ligatures for prose, nothing
	// (clean.Verbatim) for code.
	Flags clean.Flags
	// Removed counts the control characters removed, over the builder's
	// life: Reset keeps it.
	Removed int
	// KeepIndent keeps white space at the start of the block, as code
	// keeps its indentation; KeepTrailing keeps it at the end. Without
	// them, both ends are trimmed.
	KeepIndent, KeepTrailing bool

	buf  []byte // the text, white space held back not included
	pend []byte // white space held until text follows it
	// open holds the spans open: where each starts in the text as it
	// will be once what is held is written, kept true as what is held
	// changes.
	open  []openSpan
	spans []gofastcore.Span
	cut   []gofastcore.Span // the spans of a block Cut gives, before Settle
}

type openSpan struct {
	start int
	span  gofastcore.Span // Style, Href and Display; the range is ignored
	live  bool
}

// Span is a span opened with Open, to be closed with Close.
type Span int

// Reset empties the builder for a new block and forgets the spans open.
func (b *Builder) Reset() {
	b.buf, b.pend, b.open, b.spans = b.buf[:0], b.pend[:0], b.open[:0], b.spans[:0]
}

// Len returns the bytes of text held, white space held back included:
// what a budget is charged for.
func (b *Builder) Len() int { return len(b.buf) + len(b.pend) }

// Pos returns where the next letter written will start in Text(): after
// the white space held back, which is written before it, or at 0 at the
// start of the block, where that white space is dropped (unless
// KeepIndent). It is for a reader that must know, before it writes a
// word, where the word will be (go-fast-xml cuts a long text where a word
// starts, with Cut); white space appended first would come before the
// letter and move it. Like any position in Text(), it stays true as text
// is added, until Cut moves it back or Finish ends the block.
func (b *Builder) Pos() int {
	if len(b.buf) == 0 && !b.KeepIndent {
		return 0
	}
	return len(b.buf) + len(b.pend)
}

// Empty reports whether no text has been written since the block began
// (white space held back is not text).
func (b *Builder) Empty() bool { return len(b.buf) == 0 }

// Text returns the text written so far, without the white space held
// back. It is the builder's: it is good until the next call. A position
// in it stays true as text is added, until Cut moves it back or Finish
// ends the block.
func (b *Builder) Text() []byte { return b.buf }

// Open opens a span with s's style, link and display reasons, starting
// where the next text will go: after white space held back now, which
// is not the span's. Spans may be open in any number and closed in any
// order.
func (b *Builder) Open(s gofastcore.Span) Span {
	o := openSpan{start: len(b.buf) + len(b.pend), span: s, live: true}
	for i := range b.open {
		if !b.open[i].live {
			b.open[i] = o
			return Span(i)
		}
	}
	b.open = append(b.open, o)
	return Span(len(b.open) - 1)
}

// Close closes a span: it covers the text written since it was opened,
// less white space at its ends, and nothing if that is none. White space
// here is unicode.IsSpace: a no-break space at a span's end is not the
// span's, as it is not the block's at the block's end. A span that
// says what the last span recorded says, with only white space between
// them, extends it.
//
// A span closed, or forgotten by Reset, is not closed again: Close does
// nothing, unless a later Open has been given its handle.
func (b *Builder) Close(h Span) {
	if int(h) >= len(b.open) || !b.open[h].live {
		return
	}
	o := &b.open[h]
	o.live = false
	b.add(o.start, o.span)
	for n := len(b.open); n > 0 && !b.open[n-1].live; n-- {
		b.open = b.open[:n-1]
	}
}

// add records the span from start to the end of the text written. A span
// that says what the last span recorded says, with nothing but white
// space between them, extends it over that white space: a run read in
// pieces, or two runs a space apart, is one span.
func (b *Builder) add(start int, s gofastcore.Span) {
	b.spans = b.record(b.spans, start, len(b.buf), s)
}

// record is add for the span from start to end, recorded in spans, less
// white space at its ends.
func (b *Builder) record(spans []gofastcore.Span, start, end int, s gofastcore.Span) []gofastcore.Span {
	start, end = b.edges(min(start, end), end)
	if start >= end {
		return spans
	}
	if n := len(spans); n > 0 {
		last := &spans[n-1]
		if last.Style == s.Style && last.Href == s.Href && last.Display == s.Display && last.End <= start && blank(b.buf[last.End:start]) {
			last.End = max(last.End, end)
			return spans
		}
	}
	s.Start, s.End = start, end
	return append(spans, s)
}

// blank reports whether t is white space only (unicode.IsSpace), or
// nothing.
func blank(t []byte) bool {
	return len(bytes.TrimLeftFunc(t, unicode.IsSpace)) == 0
}

// white reports whether c is white space as the builder writes it: a
// space, a tab (kept by Keep) or a line feed. It decides what is held
// back, collapsed and cut at; a no-break space is not white here, as it
// is text that must not be collapsed or broken. A span's ends and a
// block's ends are trimmed of all white space (edges, unicode.IsSpace).
func white(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

// edges returns start and end of a range of the text moved in past white
// space (unicode.IsSpace) at its ends: the range a span covers.
func (b *Builder) edges(start, end int) (int, int) {
	for start < end {
		r, n := rune(b.buf[start]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeRune(b.buf[start:end])
		}
		if !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		r, n := rune(b.buf[end-1]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeLastRune(b.buf[start:end])
		}
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return start, end
}

// OpenText returns the text of an open span written so far, less white
// space at its ends (unicode.IsSpace), as Close would give the span:
// what a reader stores of a link before it closes. It is the builder's:
// it is good until the next call.
func (b *Builder) OpenText(h Span) []byte {
	start, end := b.edges(min(b.open[h].start, len(b.buf)), len(b.buf))
	return b.buf[start:end]
}

// hold sets the white space held back to its first n bytes, and keeps the
// spans open after it true.
func (b *Builder) hold(n int) {
	b.pend = b.pend[:n]
	limit := len(b.buf) + n
	for i := range b.open {
		b.open[i].start = min(b.open[i].start, limit)
	}
}

// write writes the white space held back, before text: at the start of
// the block there is none, but with KeepIndent.
func (b *Builder) write() {
	if len(b.pend) == 0 {
		return
	}
	// Pos follows the same rule.
	if len(b.buf) == 0 && !b.KeepIndent {
		b.hold(0)
		return
	}
	b.buf = append(b.buf, b.pend...)
	b.pend = b.pend[:0]
}

// lastSpace reports whether the last thing in the text, held back or
// written, is white space, or there is nothing.
func (b *Builder) lastSpace() bool {
	if n := len(b.pend); n > 0 {
		return white(b.pend[n-1])
	}
	if n := len(b.buf); n > 0 {
		return white(b.buf[n-1])
	}
	return true
}

// Space adds a boundary of white space, as collapsed white space is:
// one space, if the text has some and does not already end in white
// space.
func (b *Builder) Space() {
	if !b.lastSpace() {
		b.pend = append(b.pend, ' ')
	}
}

// LineBreak adds a line break the markup writes (HTML's <br>, Word's
// w:br): spaces held back before it are dropped, and a line feed is
// held, so that two breaks give two. Like other white space, breaks are
// dropped at the ends of the block.
func (b *Builder) LineBreak() {
	n := len(b.pend)
	for n > 0 && b.pend[n-1] == ' ' {
		n--
	}
	b.hold(n)
	b.pend = append(b.pend, '\n')
}

// LineEnd ends the line, as a block boundary inside a table cell or a
// list item does: a LineBreak, unless the text is empty or already ends
// in a line feed, written or held.
func (b *Builder) LineEnd() {
	if n := len(b.pend); n > 0 && b.pend[n-1] == '\n' || len(b.buf) == 0 || len(b.pend) == 0 && b.buf[len(b.buf)-1] == '\n' {
		return
	}
	b.LineBreak()
}

// Break adds a hard break: all the white space held back becomes one
// line feed.
func (b *Builder) Break() {
	b.hold(0)
	b.pend = append(b.pend, '\n')
}

// AppendRune is Append for one character, for a reader that reads a
// character at a time (RTF): a printable ASCII character is written as it
// is, without the work of a run. A carriage return and a line feed added
// one at a time are two line ends, not a pair.
func (b *Builder) AppendRune(c rune, m Mode) {
	if c > ' ' && c < 0x7F {
		b.write()
		b.buf = append(b.buf, byte(c))
		return
	}
	var e [utf8.UTFMax]byte
	b.Append(e[:utf8.EncodeRune(e[:], c)], m)
}

// AppendClean is Append in Keep mode for text the reader has already
// cleaned: it is written as Append would write it, without being read
// again; only its ends are looked at, for the white space held back.
//
// The caller guarantees that t is text clean.Append with b.Flags gives
// back unchanged: valid UTF-8; no control character but line feed and
// tab (no carriage return, form feed, line tabulation or next line,
// U+0085); no line or paragraph separator (U+2028, U+2029); and, with
// clean.Ligatures in b.Flags, no ligature (U+FB00 to U+FB06). Text that
// breaks this is written as it is, and the block breaks the conventions;
// built with the tag blocktextcheck, AppendClean checks t and panics. No
// control character is removed, so Removed is not changed.
func (b *Builder) AppendClean(t []byte) {
	if checkClean {
		if out, _ := clean.Append(nil, t, b.Flags); !bytes.Equal(out, t) {
			panic("blocktext: AppendClean: text that is not clean: " + string(t))
		}
	}
	i := 0
	for i < len(t) && white(t[i]) {
		i++
	}
	b.pend = append(b.pend, t[:i]...)
	if i == len(t) {
		return
	}
	j := len(t)
	for white(t[j-1]) {
		j--
	}
	b.write()
	b.buf = append(b.buf, t[i:j]...)
	b.pend = append(b.pend, t[j:]...)
}

// AppendString is Append for a string. The string is read in place, not
// copied.
func (b *Builder) AppendString(t string, m Mode) {
	b.Append(unsafe.Slice(unsafe.StringData(t), len(t)), m)
}

// Append adds text in mode m. It is cleaned as it is added, by
// clean.Append with b.Flags: valid UTF-8 (a byte that is no character is
// U+FFFD), no control characters but line feed and tab, and with
// clean.Ligatures the ligatures as letters. White space, the line ends
// among it, is read as m says (see Mode), and held back until text
// follows it. t is only read.
func (b *Builder) Append(t []byte, m Mode) {
	for i := 0; i < len(t); {
		c := t[i]
		n := 0
		if isSpace[c] {
			n = spaceLen(t, i)
		}
		if n == 0 {
			// A run of text up to white space. A run of printable ASCII,
			// most text, is copied as it is, with each single space
			// between two of its bytes: in every mode that space is what
			// collapsing would leave, and nothing after it can take it.
			// Another run is cleaned.
			j, plain := i, true
			for j < len(t) {
				d := t[j]
				if isPlain[d] {
					j++
					continue
				}
				if d == ' ' && plain && j > i && j+1 < len(t) && isPlain[t[j+1]] {
					j++
					continue
				}
				if isSpace[d] && spaceLen(t, j) > 0 {
					break
				}
				plain = false
				j++
			}
			if plain {
				b.write()
				b.buf = append(b.buf, t[i:j]...)
			} else {
				before := len(b.buf)
				b.write()
				written := len(b.buf)
				var removed int
				b.buf, removed = clean.Append(b.buf, t[i:j], b.Flags)
				b.Removed += removed
				if len(b.buf) == written && written > before {
					// Nothing was left of the run (control characters):
					// the white space before it is held again.
					b.pend = append(b.pend[:0], b.buf[before:written]...)
					b.buf = b.buf[:before]
				}
			}
			i = j
			continue
		}
		if n > 1 || c == '\v' {
			// Next line, line and paragraph separators, line tabulation:
			// line ends, as clean reads them.
			i += n
			c = '\n'
		} else {
			i++
		}
		if c == '\r' && i < len(t) && t[i] == '\n' {
			i++
			c = '\n'
		}
		switch m {
		case Keep:
			if c == '\r' || c == '\f' {
				c = '\n'
			}
			b.pend = append(b.pend, c)
		case KeepLineEnds:
			if c == '\n' || c == '\r' {
				b.LineBreak()
			} else {
				b.Space()
			}
		default:
			b.Space()
		}
	}
}

// isPlain marks printable ASCII but the space: text that clean keeps as
// it is.
var isPlain = func() (t [256]bool) {
	for c := 0x21; c < 0x7F; c++ {
		t[c] = true
	}
	return t
}()

// isSpace marks the bytes that start white space: space, tab, line feed,
// carriage return, form feed and line tabulation, and the first bytes of
// next line (U+0085) and of the line and paragraph separators (U+2028,
// U+2029), which spaceLen checks further.
var isSpace = [256]bool{' ': true, '\t': true, '\n': true, '\r': true, '\f': true, '\v': true, 0xC2: true, 0xE2: true}

// spaceLen returns the length of the white space at t[i], whose byte
// isSpace marks: 0 if it starts none.
func spaceLen(t []byte, i int) int {
	switch c := t[i]; {
	case c == 0xC2:
		if i+1 < len(t) && t[i+1] == 0x85 {
			return 2
		}
		return 0
	case c == 0xE2:
		if i+2 < len(t) && t[i+1] == 0x80 && (t[i+2] == 0xA8 || t[i+2] == 0xA9) {
			return 3
		}
		return 0
	}
	return 1
}

// CutPoint returns where to cut the text written (Text) so that the block
// before the cut holds no more than limit bytes: at the last space, tab
// or line feed past the first half of limit (never at a no-break space),
// else, for a word longer than that, at
// the last character boundary at or before limit (at least one
// character). When the text is no longer than limit, it is its length.
func (b *Builder) CutPoint(limit int) int {
	if len(b.buf) <= limit {
		return len(b.buf)
	}
	for i := max(limit, 0); i > limit/2; i-- {
		if white(b.buf[i]) {
			return i
		}
	}
	if n := len(charset.CutUTF8(b.buf, limit)); n > 0 {
		return n
	}
	_, n := utf8.DecodeRune(b.buf)
	return n
}

// Cut ends a block at byte at of the text written (Text), for a block too
// long to be one block: the text before at is a block, given as Finish
// gives one, and the text from at on stays, the start of the next block.
// White space at the cut is trimmed from both, but as KeepTrailing and
// KeepIndent say. A span across the cut is in both blocks, and the spans
// still open stay open. at must be on a character boundary.
//
// took is how many bytes of the text the block took: at, and the white
// space after it that the next block does not start with. A position in
// the text that the reader holds moves back by took.
//
// To cut where a word starts, at a position pos the reader holds (the
// source offset of the word is known there): when the text's last white
// space is at pos-1, Cut(pos-1) keeps the word whole for the next block,
// and took is pos.
func (b *Builder) Cut(at int) (text string, spans []gofastcore.Span, display gofastcore.Display, took int) {
	at = min(max(at, 0), len(b.buf))
	// The spans of the block end at its last text before the cut: with
	// KeepTrailing the white space there is the block's, not theirs.
	end := at
	for end > 0 && white(b.buf[end-1]) {
		end--
	}
	b.cut = b.cut[:0]
	for _, sp := range b.spans {
		if sp.Start < end {
			if sp.Start, sp.End = b.edges(sp.Start, min(sp.End, end)); sp.Start < sp.End {
				b.cut = append(b.cut, sp)
			}
		}
	}
	for _, o := range b.open {
		if o.live {
			b.cut = b.record(b.cut, o.start, end, o.span)
		}
	}
	to := at
	for !b.KeepTrailing && to > 0 {
		r, n := utf8.DecodeLastRune(b.buf[:to])
		if !unicode.IsSpace(r) {
			break
		}
		to -= n
	}
	from := 0
	for !b.KeepIndent && from < to {
		r, n := utf8.DecodeRune(b.buf[from:to])
		if !unicode.IsSpace(r) {
			break
		}
		from += n
	}
	text = string(b.buf[from:to])
	spans, display = hidden.Settle(b.cut, from, to, b.buf)
	took = at
	for !b.KeepIndent && took < len(b.buf) {
		r, n := utf8.DecodeRune(b.buf[took:])
		if !unicode.IsSpace(r) {
			break
		}
		took += n
	}
	b.buf = b.buf[:copy(b.buf, b.buf[took:])]
	rest := b.spans[:0]
	for _, sp := range b.spans {
		if sp.End > took {
			// A span across the cut starts at the next block's first
			// text: with KeepIndent the white space before it is the
			// block's, not the span's.
			sp.Start, sp.End = b.edges(max(sp.Start-took, 0), sp.End-took)
			if sp.Start < sp.End {
				rest = append(rest, sp)
			}
		}
	}
	b.spans = rest
	for i := range b.open {
		b.open[i].start = max(b.open[i].start-took, 0)
	}
	return text, spans, display, took
}

// Finish ends the block. It returns the text, trimmed of white space at
// both ends (but as KeepIndent and KeepTrailing say), its spans and its display
// reasons. Spans still open give the block the part of their text read
// so far and stay open, from the start of the next block (an element
// that a block boundary falls inside). The reasons are placed by
// hidden.Settle: one that covers all the text is the block's, the others
// stay on their spans, and display is every reason the block has.
// The spans are a new slice each time, the caller's to keep.
func (b *Builder) Finish() (text string, spans []gofastcore.Span, display gofastcore.Display) {
	// The spans still open end at the text, before the white space kept
	// after it.
	for i := range b.open {
		if b.open[i].live {
			b.add(b.open[i].start, b.open[i].span)
		}
	}
	if b.KeepTrailing && len(b.pend) > 0 && (len(b.buf) > 0 || b.KeepIndent) {
		b.buf = append(b.buf, b.pend...)
		b.pend = b.pend[:0]
	}
	from, to := 0, len(b.buf)
	for !b.KeepTrailing && to > from {
		r, n := utf8.DecodeLastRune(b.buf[from:to])
		if !unicode.IsSpace(r) {
			break
		}
		to -= n
	}
	for !b.KeepIndent && from < to {
		r, n := utf8.DecodeRune(b.buf[from:to])
		if !unicode.IsSpace(r) {
			break
		}
		from += n
	}
	text = string(b.buf[from:to])
	spans, display = hidden.Settle(b.spans, from, to, b.buf)
	b.buf, b.pend, b.spans = b.buf[:0], b.pend[:0], b.spans[:0]
	for i := range b.open {
		b.open[i].start = 0
	}
	return text, spans, display
}
