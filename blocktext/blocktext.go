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
// A span with display reasons (hidden, no ink) is settled so that taking
// its range out of the text gives the text built without its content:
// the text the file shows. Collapsing can join the white space either
// side of a passage taken out, which the passage alone does not say; the
// builder builds that text alongside, for a block with such a span, and
// gives the spans what it does not have (see Close).
//
// What a reader decides is the format's, not the builder's: which white
// space mode a piece of text is in (Collapse for HTML, OpenDocument and
// XML; Keep for Word, RTF and the binary formats, and where a format asks
// to keep it), where its line breaks are, and what its spans say.
package blocktext

import (
	"bytes"
	"slices"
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
// white space only at the ends of a block and of a span with no display
// reason, which are trimmed of them.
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
	// lastDisplay is the number of spans up to the last span with display
	// reasons recorded: release, which keeps such spans true when they
	// end in the white space held back (see record), looks no further.
	lastDisplay int

	// shown builds the text as it would be without the content of the
	// spans with display reasons: it is given what this builder is given
	// while none is open (hide counts those open). It starts as a copy
	// of this builder at the first write after one opens in a block
	// (shadowing; see following). A block without one pays one test of
	// watch per write, and its hot functions stay small enough to inline
	// (CI checks it). Finish and Cut compare the two texts (align): the
	// white space that is in this text but not in the shown one, as
	// collapsing joins the white space either side of a passage taken
	// out, is the passage's.
	shown     *Builder
	shadowing bool
	hide      int
	watch     bool     // hide > 0 or shadowing: the one test follow makes
	scratch   []byte   // Append's in Keep mode: the text cleaned
	mark      []bool   // align's scratch: the bytes the display spans cover, and shown
	ranges    [][2]int // align's scratch: the ranges of the display spans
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
	b.buf, b.pend, b.open, b.spans, b.lastDisplay = b.buf[:0], b.pend[:0], b.open[:0], b.spans[:0], 0
	b.shadowing, b.hide, b.watch = false, 0, false
}

// follow is what an operation that writes does first: it returns the
// builder of the text shown, to be given the operation, or nil when there
// is none or a span with display reasons is open. A block with no such
// span pays for one test (follow is inlined); the rest is following.
func (b *Builder) follow() *Builder {
	if !b.watch {
		return nil
	}
	return b.following()
}

// following starts the builder of the text shown when a span with display
// reasons is open and it has not started: Open does not start it, as the
// text is the same until something is written. It returns that builder
// when no such span is open.
func (b *Builder) following() *Builder {
	if !b.shadowing {
		b.shadow()
	}
	if b.hide > 0 {
		return nil
	}
	sh := b.shown
	sh.Flags, sh.KeepIndent, sh.KeepTrailing = b.Flags, b.KeepIndent, b.KeepTrailing
	return sh
}

// shadow starts the builder of the text shown as a copy of this one.
func (b *Builder) shadow() {
	if b.shown == nil {
		b.shown = &Builder{}
	}
	sh := b.shown
	sh.buf = append(sh.buf[:0], b.buf...)
	sh.pend = append(sh.pend[:0], b.pend...)
	sh.open, sh.spans, sh.lastDisplay = sh.open[:0], sh.spans[:0], 0
	b.shadowing = true
}

// Len returns the bytes of text held, white space held back included:
// what a budget is charged for. It is not a test for text: white space
// held back counts, and collapsed white space at the start of a block is
// not held at all. Empty tells whether text has been written.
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
// where the next text will go (Pos): after white space held back now,
// which is not the span's, or at 0 at the start of a block, where that
// white space is dropped. Spans may be open in any number and closed in
// any order.
func (b *Builder) Open(s gofastcore.Span) Span {
	if s.Display != 0 {
		b.hide++ // see following
		b.watch = true
	}
	o := openSpan{start: b.Pos(), span: s, live: true}
	for i := range b.open {
		if !b.open[i].live {
			b.open[i] = o
			return Span(i)
		}
	}
	b.open = append(b.open, o)
	return Span(len(b.open) - 1)
}

// Close closes a span: it covers the text written since it was opened.
//
// A span with no display reason covers it less white space at its ends,
// and nothing if that is none. White space here is unicode.IsSpace: a
// no-break space at a span's end is not the span's, as it is not the
// block's at the block's end. Such a span that says what the last span
// recorded says, with only white space between them, extends it.
//
// A span with display reasons covers what was written while it was
// open, white space included, as the file declares it: the white space
// held back when it closes is the span's, and the span covers it once
// text follows (at the start of a block, where it is dropped, the span
// ends at 0); white space held back when it opens is not (see Open).
// Where collapsing joins white space inside the span with white space
// outside it, or joins the white space either side of it, what the
// span covers is settled by Finish and Cut (see align), so that taking
// the span out of the text gives the text built without its content:
// the text the file shows. Such a span joins the one before it only if
// they touch: white space between them is shown.
//
// The style and link of a span with display reasons follow the first
// rule: hidden.Settle (from Finish and Cut) gives them a span of their
// own when the two ranges differ.
//
// A span closed, or forgotten by Reset, is not closed again: Close does
// nothing, unless a later Open has been given its handle.
func (b *Builder) Close(h Span) {
	if int(h) >= len(b.open) || !b.open[h].live {
		return
	}
	o := &b.open[h]
	o.live = false
	// A span with display reasons ends past the white space held back
	// (see record), where Pos is.
	if o.span.Display != 0 {
		b.hide--
		b.spans = b.record(b.spans, o.start, b.Pos(), &o.span)
		b.lastDisplay = len(b.spans)
	} else {
		b.spans = b.record(b.spans, o.start, len(b.buf), &o.span)
	}
	for n := len(b.open); n > 0 && !b.open[n-1].live; n-- {
		b.open = b.open[:n-1]
	}
}

// record records the span s from start to end in spans, as Close and
// Finish give it: the end of the text written, and for a span with
// display reasons, the end of the white space held back (see Close). A
// span with no display reason is recorded less white space at its ends,
// and one that says what the last span recorded says extends it over
// white space between them: a run read in pieces, or two runs a space
// apart, is one span. Spans with display reasons are joined where they
// touch once what they cover is settled (join), as their edges count
// until then (align).
func (b *Builder) record(spans []gofastcore.Span, start, end int, s *gofastcore.Span) []gofastcore.Span {
	if start >= end {
		return spans
	}
	if s.Display == 0 && (edgeSpace(b.buf[start]) || edgeSpace(b.buf[end-1])) {
		if start, end = b.edges(start, end); start >= end {
			return spans
		}
	}
	if n := len(spans); n > 0 {
		last := &spans[n-1]
		if s.Display == 0 && last.Style == s.Style && last.Href == s.Href && last.Display == 0 && last.End <= start && blank(b.buf[last.End:start]) {
			last.End = max(last.End, end)
			return spans
		}
	}
	spans = append(spans, *s)
	spans[len(spans)-1].Start, spans[len(spans)-1].End = start, end
	return spans
}

// release ends the spans with display reasons recorded past the text
// written, in the white space held back, at limit at the most, as that
// white space is cut to limit. A span left empty stays until Finish or
// Cut, for white space its content made the text take (see align). The
// spans ending past the text are the last with display reasons recorded
// (release starts at lastDisplay), and their ends are in the order
// recorded, as each ends at the white space held back when it closed.
func (b *Builder) release(limit int) {
	for i := b.lastDisplay - 1; i >= 0; i-- {
		sp := &b.spans[i]
		if sp.Display == 0 {
			continue
		}
		if sp.End <= limit {
			break
		}
		sp.Start, sp.End = min(sp.Start, limit), limit
	}
}

// blank reports whether t is white space only (unicode.IsSpace), or
// nothing.
func blank(t []byte) bool {
	for i, c := range t {
		if c >= utf8.RuneSelf {
			return len(bytes.TrimLeftFunc(t[i:], unicode.IsSpace)) == 0
		}
		if !asciiSpace[c] {
			return false
		}
	}
	return true
}

// edgeSpace reports whether a range that starts or ends with byte c may
// have white space there (unicode.IsSpace): an ASCII space, or the byte
// of a character beyond ASCII, which edges reads.
func edgeSpace(c byte) bool { return c >= utf8.RuneSelf || asciiSpace[c] }

// white reports whether c is white space as the builder writes it: a
// space, a tab (kept by Keep) or a line feed. It decides what is held
// back, collapsed and cut at; a no-break space is not white here, as it
// is text that must not be collapsed or broken. A block's ends, and the
// ends of a span with no display reason, are trimmed of all white space
// (edges, unicode.IsSpace).
func white(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

// edges returns start and end of a range of the text moved in past white
// space (unicode.IsSpace) at its ends: the range a span with no display
// reason covers.
func (b *Builder) edges(start, end int) (int, int) { return edgesOf(b.buf, start, end) }

// edgesOf is edges for the range [start, end) of t.
func edgesOf(t []byte, start, end int) (int, int) {
	for start < end {
		c := t[start]
		if c < utf8.RuneSelf {
			if !asciiSpace[c] {
				break
			}
			start++
			continue
		}
		r, n := utf8.DecodeRune(t[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		c := t[end-1]
		if c < utf8.RuneSelf {
			if !asciiSpace[c] {
				break
			}
			end--
			continue
		}
		r, n := utf8.DecodeLastRune(t[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return start, end
}

// asciiSpace marks the ASCII characters unicode.IsSpace reports.
var asciiSpace = [utf8.RuneSelf]bool{'\t': true, '\n': true, '\v': true, '\f': true, '\r': true, ' ': true}

// OpenText returns the text of an open span written so far, less white
// space at its ends (unicode.IsSpace), as Close would give a span with no
// display reason: what a reader stores of a link before it closes. It is
// the builder's: it is good until the next call.
func (b *Builder) OpenText(h Span) []byte {
	start, end := b.edges(min(b.open[h].start, len(b.buf)), len(b.buf))
	return b.buf[start:end]
}

// hold sets the white space held back to its first n bytes, and keeps the
// spans open after it, and the spans recorded into it, true.
func (b *Builder) hold(n int) {
	b.pend = b.pend[:n]
	limit := len(b.buf) + n
	for i := range b.open {
		b.open[i].start = min(b.open[i].start, limit)
	}
	b.release(limit)
}

// write writes the white space held back, before text: at the start of
// the block there is none, but with KeepIndent. Pos follows the same
// rule, and so do the spans opened, and those with display reasons
// closed, at the start of a block: they start and end at 0, so nothing
// of them is in the white space dropped there.
func (b *Builder) write() {
	if len(b.pend) > 0 {
		if len(b.buf) > 0 || b.KeepIndent {
			b.buf = append(b.buf, b.pend...)
		}
		b.pend = b.pend[:0]
	}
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
	if sh := b.follow(); sh != nil {
		sh.space()
	}
	b.space()
}

func (b *Builder) space() {
	if !b.lastSpace() {
		b.pend = append(b.pend, ' ')
	}
}

// LineBreak adds a line break the markup writes (HTML's <br>, Word's
// w:br): spaces held back before it are dropped, and a line feed is
// held, so that two breaks give two. Like other white space, breaks are
// dropped at the ends of the block. Inside a span with display reasons
// the spaces stay: the break is the span's and is not shown, and they
// are, so taking the span out leaves them (Word's "four " and a hidden
// w:br give "four \n", with the line feed hidden). LineEnd and Break do
// the same.
func (b *Builder) LineBreak() {
	if sh := b.follow(); sh != nil {
		sh.lineBreak()
	}
	b.lineBreak()
}

func (b *Builder) lineBreak() {
	n := len(b.pend)
	for n > 0 && b.pend[n-1] == ' ' {
		n--
	}
	// Inside a span with display reasons the break is not shown and the
	// spaces before it are: they stay (see LineBreak).
	if n < len(b.pend) && b.hide == 0 {
		b.hold(n)
	}
	b.pend = append(b.pend, '\n')
}

// LineEnd ends the line, as a block boundary inside a table cell or a
// list item does: a LineBreak, unless the text is empty or already ends
// in a line feed, written or held.
func (b *Builder) LineEnd() {
	if sh := b.follow(); sh != nil {
		sh.lineEnd()
	}
	b.lineEnd()
}

func (b *Builder) lineEnd() {
	if n := len(b.pend); n > 0 && b.pend[n-1] == '\n' || len(b.buf) == 0 || len(b.pend) == 0 && b.buf[len(b.buf)-1] == '\n' {
		return
	}
	b.lineBreak()
}

// Break adds a hard break: all the white space held back becomes one
// line feed, but inside a span with display reasons (see LineBreak).
func (b *Builder) Break() {
	if sh := b.follow(); sh != nil {
		sh.Break()
	}
	if b.hide == 0 {
		b.hold(0)
	}
	b.pend = append(b.pend, '\n')
}

// AppendRune is Append for one character, for a reader that reads a
// character at a time (RTF): a printable ASCII character is written as it
// is, without the work of a run. A carriage return and a line feed added
// one at a time are two line ends, not a pair.
func (b *Builder) AppendRune(c rune, m Mode) {
	if c > ' ' && c < 0x7F {
		if sh := b.follow(); sh != nil {
			sh.AppendRune(c, m)
		}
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
	if sh := b.follow(); sh != nil {
		sh.AppendClean(t)
	}
	b.appendClean(t)
}

// appendClean is AppendClean once checked and given to the text shown.
func (b *Builder) appendClean(t []byte) {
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
//
// In Keep mode it is clean.Append and AppendClean, one pass over t: Keep
// writes white space as clean leaves it, line ends as line feeds, so the
// two give the same text (TestAppendKeep holds them to it). Text that is
// plain (clean.Plain) is written as it is, without the copy.
func (b *Builder) Append(t []byte, m Mode) {
	if sh := b.follow(); sh != nil {
		sh.Append(t, m)
	}
	if m == Keep {
		if clean.Plain(t) {
			// Text clean leaves as it is: written once, not copied first.
			b.appendClean(t)
			return
		}
		var removed int
		b.scratch, removed = cleanAppend(b.scratch[:0], t, b.Flags)
		b.Removed += removed
		b.appendClean(b.scratch)
		return
	}
	b.appendModes(t, m)
}

// appendModes is Append read a run at a time, for any mode; Keep takes a
// shorter way to the same text (see Append).
func (b *Builder) appendModes(t []byte, m Mode) {
	for i := 0; i < len(t); {
		c := t[i]
		n := 0
		if isSpace[c] {
			n = spaceLen(t, i)
		}
		if n == 0 {
			// A run of text up to white space, with each single space
			// between two letters: in every mode that space is what
			// collapsing would leave, and nothing after it can take it. A
			// run of printable ASCII, most text, is copied as it is.
			// Another run is cleaned, all of it at once.
			j, plain := i, true
			for j < len(t) {
				d := t[j]
				if isPlain[d] {
					j++
					continue
				}
				if d == ' ' && j > i && j+1 < len(t) && !(isSpace[t[j+1]] && spaceLen(t, j+1) > 0) {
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
				b.buf, removed = cleanAppend(b.buf, t[i:j], b.Flags)
				if removed > 0 && bytes.IndexByte(t[i:j], ' ') >= 0 {
					// A character removed (a control character) may
					// leave a space beside another, or at the start:
					// this run is read again a word at a time, as the
					// spaces around it depend on what is left of each
					// word. Each byte is cleaned twice at most.
					b.pend = append(b.pend[:0], b.buf[before:written]...)
					b.buf = b.buf[:before]
					// Not bytes.Split: it would keep slices of t on the
					// heap, so that t escapes (TestAppendNoEscape).
					for w, first := t[i:j], true; ; first = false {
						e := bytes.IndexByte(w, ' ')
						if e < 0 {
							e = len(w)
						}
						if !first && m == Keep {
							b.pend = append(b.pend, ' ')
						} else if !first {
							b.space()
						}
						b.appendWord(w[:e])
						if e == len(w) {
							break
						}
						w = w[e+1:]
					}
					i = j
					continue
				}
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
				b.lineBreak()
			} else {
				b.space()
			}
		default:
			b.space()
		}
	}
}

// cleanAppend is clean.Append, counting what it is given when a test
// asks (TestAppendLinear). It is a function, not a variable holding
// clean.Append: a call through a variable makes t escape to the heap,
// in Append and in every caller's buffer (TestAppendNoEscape).
func cleanAppend(dst, t []byte, f clean.Flags) ([]byte, int) {
	if cleanCounted != nil {
		*cleanCounted += len(t)
	}
	return clean.Append(dst, t, f)
}

// cleanCounted, when set by a test, counts the bytes given to
// clean.Append.
var cleanCounted *int

// appendWord writes a word that is not plain ASCII, cleaned: after the
// white space held back, which is held again if nothing is left of the
// word (control characters only).
func (b *Builder) appendWord(w []byte) {
	before := len(b.buf)
	b.write()
	written := len(b.buf)
	var removed int
	b.buf, removed = cleanAppend(b.buf, w, b.Flags)
	b.Removed += removed
	if len(b.buf) == written && written > before {
		b.pend = append(b.pend[:0], b.buf[before:written]...)
		b.buf = b.buf[:before]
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

// align compares the text with s, the text shown (see shown), and
// settles what the spans with display reasons cover of the white space,
// so that taking them out of the text gives s. The two are walked a
// stretch at a time: the text between two letters shown is white space
// and what the spans cover, which is never a letter shown, so each span
// lies in one stretch; in s the stretch is white space only.
//
// The white space of s in a stretch is matched to white space of the
// text (match), taking as little as it can from the spans: white space
// no span covers first, then white space at a span's start or end, which
// is taken off it, then white space inside a span, which cuts it in two.
// What is matched is shown. What is not is the spans': where it is
// outside them (white space either side of a passage that collapsing
// joins into one, or drops at the start of the block or before a line
// break), it goes to the span it touches, the one before it first, or
// else to a span of its own (see give). White space of s that matches
// none cannot be given by taking ranges out, and the text's white space
// in its place is shown instead: a space shown that joined white space
// of another kind in a span (a line feed or a tab the file hides) gives
// that line feed or tab. If the texts differ in a letter, which the
// builders do not do, nothing changes and align returns -1.
//
// The spans still open are settled too when opens is set (Cut); Finish
// has recorded them. It returns where s is at byte at of the text, for
// Cut.
func (b *Builder) align(s []byte, at int, opens bool) int {
	n := len(b.buf)
	if cap(b.mark) < 2*n {
		b.mark = make([]bool, 2*n)
	}
	mark, seen := b.mark[:n], b.mark[n:2*n] // covered; shown (matched)
	clear(b.mark[:2*n])
	// The ranges the spans with display reasons cover, by start.
	b.ranges = b.ranges[:0]
	for _, sp := range b.spans {
		if sp.Display != 0 && sp.Start < n {
			b.ranges = append(b.ranges, [2]int{sp.Start, min(sp.End, n)})
		}
	}
	for _, o := range b.open {
		if opens && o.live && o.span.Display != 0 && o.start < n {
			b.ranges = append(b.ranges, [2]int{o.start, n})
		}
	}
	slices.SortFunc(b.ranges, func(x, y [2]int) int { return x[0] - y[0] })
	for _, r := range b.ranges {
		for k := r[0]; k < r[1]; k++ {
			mark[k] = true
		}
	}
	sAt := -1
	var cand []int
	next := 0 // the first range not in a stretch before
	i, j := 0, 0
	for i <= n {
		// The stretch [i, g) of the text, [j, t) of s.
		g := i
		for g < n && (mark[g] || white(b.buf[g])) {
			g++
		}
		t := j
		for t < len(s) && white(s[t]) {
			t++
		}
		local := next
		for next < len(b.ranges) && b.ranges[next][0] < g {
			next++
		}
		ranges := b.ranges[local:next]
		// The white space that can be shown.
		cand = cand[:0]
		for k := i; k < g; k++ {
			if white(b.buf[k]) {
				cand = append(cand, k)
			}
		}
		b.match(s[j:t], cand, mark, seen, ranges)
		if at >= i && at <= g && sAt < 0 {
			sAt = j
			for k := i; k < at; k++ {
				if seen[k] {
					sAt++
				}
			}
			if at == g {
				sAt = t
			}
		}
		if g == n {
			break
		}
		if t == len(s) || b.buf[g] != s[t] {
			return -1
		}
		seen[g] = true
		i, j = g+1, t+1
	}
	if sAt < 0 {
		sAt = len(s)
	}
	// The spans end before what is shown, and start after it; a span
	// with white space shown inside is two.
	for k := 0; k < len(b.spans); k++ {
		sp := &b.spans[k]
		if sp.Display == 0 {
			continue
		}
		for sp.Start < min(sp.End, n) && seen[sp.Start] {
			sp.Start++
		}
		for sp.End > sp.Start && sp.End <= n && seen[sp.End-1] {
			sp.End--
		}
		for p := sp.Start; p < min(sp.End, n); p++ {
			if seen[p] {
				rest := *sp
				rest.Start, sp.End = p+1, p
				b.spans = append(b.spans, rest)
				break
			}
		}
	}
	for k := range b.open {
		o := &b.open[k]
		if !opens || !o.live || o.span.Display == 0 {
			continue
		}
		for p := o.start; p < n; p++ {
			if !seen[p] {
				continue
			}
			if p > o.start {
				part := o.span
				part.Start, part.End = o.start, p
				b.spans = append(b.spans, part)
			}
			o.start = p + 1
		}
	}
	// White space outside the spans that is not shown goes to them.
	for k := 0; k < n; k++ {
		if mark[k] || seen[k] {
			continue
		}
		q := k + 1
		for q < n && !mark[q] && !seen[q] {
			q++
		}
		b.give(k, q)
		k = q
	}
	return sAt
}

// match marks in seen the white space of the text, at the positions
// cand, that the white space w of the text shown is. Of the ways w can
// be found in the white space at cand, in order, it takes the one that
// takes least from the spans (ranges are those of the stretch), and of
// those the first: white space outside them costs nothing; white space
// at a span's start or end, which is taken off it, costs one; white
// space inside a span, which cuts it in two, costs three. What it
// leaves outside the spans goes to a span it touches, or else to a span
// of its own, which costs two (see give). When w cannot be found, white
// space of another kind stands for it (see align); when there is less
// white space at cand than w, all of it outside the spans or at their
// edges is shown.
func (b *Builder) match(w []byte, cand []int, mark, seen []bool, ranges [][2]int) {
	if len(w) == 0 || len(cand) == 0 {
		return
	}
	// edge reports whether p, covered, is at the start or the end of the
	// white space of each span that covers it.
	edge := func(p int) bool {
		for _, r := range ranges {
			if p >= r[0] && p < r[1] && !blank(b.buf[r[0]:p]) && !blank(b.buf[p+1:r[1]]) {
				return false
			}
		}
		return true
	}
	if len(w) > 4 || len(cand) > 24 {
		// Too many ways to look at each: the least cost by position
		// alone (dynamic programming), what is left untested.
		if !b.cheapest(w, cand, mark, seen, edge) {
			for _, p := range cand {
				if !mark[p] || edge(p) {
					seen[p] = true
				}
			}
		}
		return
	}
	var chosen, best [4]int
	bestCost := -1
	taken := func(m, q int) bool {
		for _, c := range chosen[:m] {
			if c == q {
				return true
			}
		}
		return false
	}
	// cost returns what the choice takes from the spans, or -1 if what
	// it leaves outside them touches none.
	cost := func(m int) int {
		total := 0
		for _, p := range chosen[:m] {
			if !mark[p] {
				continue
			}
			c := 1
			for _, r := range ranges {
				if p < r[0] || p >= r[1] {
					continue
				}
				from := true
				for q := r[0]; q < p && from; q++ {
					from = taken(m, q)
				}
				to := true
				for q := p + 1; q < r[1] && to; q++ {
					to = taken(m, q)
				}
				if !from && !to {
					c = 3
				}
			}
			total += c
		}
		for x := 0; x < len(cand); {
			p := cand[x]
			if mark[p] || taken(m, p) {
				x++
				continue
			}
			q := p + 1
			for x++; x < len(cand) && cand[x] == q && !mark[q] && !taken(m, q); x++ {
				q++
			}
			ok := p == 0 && !b.KeepIndent || q == len(mark) && !b.KeepTrailing
			for _, r := range ranges {
				empty := r[0] == r[1]
				ok = ok || r[1] == p && (empty || !taken(m, p-1)) || r[0] == q && (empty || !taken(m, q))
			}
			if !ok {
				if len(ranges) == 0 {
					return -1
				}
				total += 2 // a span of its own
			}
		}
		return total
	}
	var pick func(wi, from int, same bool)
	pick = func(wi, from int, same bool) {
		if wi == len(w) {
			if c := cost(wi); c >= 0 && (bestCost < 0 || c < bestCost) {
				best, bestCost = chosen, c
			}
			return
		}
		for k := from; k < len(cand); k++ {
			if same && b.buf[cand[k]] != w[wi] {
				continue
			}
			chosen[wi] = cand[k]
			pick(wi+1, k+1, same)
		}
	}
	pick(0, 0, true)
	if bestCost < 0 {
		pick(0, 0, false)
	}
	if bestCost >= 0 {
		for _, p := range best[:len(w)] {
			seen[p] = true
		}
		return
	}
	// Less white space than w: all of it outside the spans or at their
	// edges is shown.
	for _, p := range cand {
		if !mark[p] || edge(p) {
			seen[p] = true
		}
	}
}

// cheapest marks in seen the way w is found in the white space at cand,
// in order, that costs least, each position on its own: nothing outside
// the spans, one at an edge, three inside. It reports false if w is not
// there.
func (b *Builder) cheapest(w []byte, cand []int, mark, seen []bool, edge func(int) bool) bool {
	const none = 1 << 30
	m, c := len(w), len(cand)
	price := func(k int) int {
		switch p := cand[k]; {
		case !mark[p]:
			return 0
		case edge(p):
			return 1
		}
		return 3
	}
	// f[a*(c+1)+k]: the least cost of w[a:] in cand[k:].
	f := make([]int, (m+1)*(c+1))
	for a := m; a >= 0; a-- {
		for k := c; k >= 0; k-- {
			v := none
			switch {
			case a == m:
				v = 0
			case k < c:
				v = f[a*(c+1)+k+1]
				if b.buf[cand[k]] == w[a] {
					if t := f[(a+1)*(c+1)+k+1]; t < none {
						v = min(v, t+price(k))
					}
				}
			}
			f[a*(c+1)+k] = v
		}
	}
	if f[0] >= none {
		return false
	}
	// The first way of that cost.
	for a, k := 0, 0; a < m; k++ {
		if b.buf[cand[k]] == w[a] && f[(a+1)*(c+1)+k+1] < none && f[(a+1)*(c+1)+k+1]+price(k) == f[a*(c+1)+k] {
			seen[cand[k]] = true
			a++
		}
	}
	return true
}

// join joins each span with display reasons to the one recorded before
// it when they say the same and touch: a run read in pieces is one span.
func join(spans []gofastcore.Span) []gofastcore.Span {
	out := spans[:0]
	for _, sp := range spans {
		if m := len(out); m > 0 && sp.Display != 0 && out[m-1] == (gofastcore.Span{Start: out[m-1].Start, End: sp.Start, Style: sp.Style, Href: sp.Href, Display: sp.Display}) {
			out[m-1].End = max(out[m-1].End, sp.End)
			continue
		}
		out = append(out, sp)
	}
	return out
}

// ends gives the spans with display reasons the white space (unicode.IsSpace)
// that the text shown has at its ends and Finish trims from it, but as
// KeepIndent and KeepTrailing say: shown at an end of the text shown,
// it is not at an end of the text, which a span's content follows or
// comes before, and is trimmed from neither.
func (b *Builder) ends() {
	n := len(b.buf)
	covered := func(k int) bool {
		for _, sp := range b.spans {
			if sp.Display != 0 && k >= sp.Start && k < sp.End {
				return true
			}
		}
		return false
	}
	var runs [][2]int
	add := func(k, size int) {
		if m := len(runs); m > 0 && (runs[m-1][0] == k+size || runs[m-1][1] == k) {
			runs[m-1][0], runs[m-1][1] = min(runs[m-1][0], k), max(runs[m-1][1], k+size)
			return
		}
		runs = append(runs, [2]int{k, k + size})
	}
	if !b.KeepTrailing {
		for k := n; k > 0; {
			r, size := utf8.DecodeLastRune(b.buf[:k])
			k -= size
			if covered(k) {
				continue
			}
			if !unicode.IsSpace(r) {
				break
			}
			add(k, size)
		}
	}
	if !b.KeepIndent {
		for k := 0; k < n; {
			r, size := utf8.DecodeRune(b.buf[k:])
			if !covered(k) {
				if !unicode.IsSpace(r) {
					break
				}
				add(k, size)
			}
			k += size
		}
	}
	for _, r := range runs {
		b.give(r[0], r[1])
	}
}

// give gives the white space [p, q) of the text to the span with
// display reasons that ends at p, or else to the one that starts at q,
// recorded or open; or else, white space that a span's content made the
// text keep (a LineEnd that acted on text hidden), to a span of its own
// with the reasons of the nearest span before it, or after it.
func (b *Builder) give(p, q int) {
	for k := len(b.spans) - 1; k >= 0; k-- {
		if sp := &b.spans[k]; sp.Display != 0 && sp.End == p {
			sp.End = q
			return
		}
	}
	for k := range b.spans {
		if sp := &b.spans[k]; sp.Display != 0 && sp.Start == q {
			sp.Start = p
			return
		}
	}
	for k := range b.open {
		if o := &b.open[k]; o.live && o.span.Display != 0 && o.start == q {
			o.start = p
			return
		}
	}
	var d gofastcore.Display
	before, after := -1, len(b.buf)+1
	for _, sp := range b.spans {
		switch {
		case sp.Display == 0:
		case sp.End <= p && sp.End > before:
			before, d = sp.End, sp.Display
		case before < 0 && sp.Start >= q && sp.Start < after:
			after, d = sp.Start, sp.Display
		}
	}
	for _, o := range b.open {
		if before < 0 && o.live && o.span.Display != 0 && o.start >= q && o.start < after {
			after, d = o.start, o.span.Display
		}
	}
	if d != 0 {
		b.spans = append(b.spans, gofastcore.Span{Start: p, End: q, Display: d})
	}
}

// CutPoint returns where to cut the text written (Text) so that the block
// before the cut holds no more than limit bytes: at the last space, tab
// or line feed past the first half of limit (never at a no-break space),
// else, for a word longer than that, at
// the last character boundary at or before limit (at least one
// character). When the text is no longer than limit, it is its length.
//
// Deprecated: go-fast is not a text splitter (README, Series conventions):
// no block is cut by size. Kept until go-fast-xml no longer calls it, then
// removed; no other library may use it.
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
//
// Deprecated: see CutPoint. Kept until go-fast-xml no longer calls it.
func (b *Builder) Cut(at int) (text string, spans []gofastcore.Span, display gofastcore.Display, took int) {
	at = min(max(at, 0), len(b.buf))
	took = at
	for !b.KeepIndent && took < len(b.buf) {
		r, n := utf8.DecodeRune(b.buf[took:])
		if !unicode.IsSpace(r) {
			break
		}
		took += n
	}
	// The text shown is cut where this one is, at took.
	shownTook := -1
	if b.shadowing {
		if shownTook = b.align(b.shown.buf, took, true); shownTook < 0 {
			b.shadow() // the texts differ (see align): start again from here
		}
	}
	// The spans of the block end at its last text before the cut: with
	// KeepTrailing the white space there is the block's, not theirs.
	end := at
	for end > 0 && white(b.buf[end-1]) {
		end--
	}
	// A span with display reasons covers the white space it was given
	// (see Close), to the cut.
	b.cut = b.cut[:0]
	for _, sp := range b.spans {
		e := end
		if sp.Display != 0 {
			e = at
		}
		if sp.Start < e {
			sp.End = min(sp.End, e)
			if sp.Display == 0 {
				sp.Start, sp.End = b.edges(sp.Start, sp.End)
			}
			if sp.Start < sp.End {
				b.cut = append(b.cut, sp)
			}
		}
	}
	for i := range b.open {
		if o := &b.open[i]; o.live {
			e := end
			if o.span.Display != 0 {
				e = at
			}
			b.cut = b.record(b.cut, o.start, e, &o.span)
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
	if b.shadowing {
		b.cut = join(b.cut)
	}
	spans, display = hidden.Settle(b.cut, from, to, b.buf)
	b.buf = b.buf[:copy(b.buf, b.buf[took:])]
	if shownTook >= 0 {
		sh := b.shown
		k := shownTook
		for !b.KeepIndent && k < len(sh.buf) {
			r, n := utf8.DecodeRune(sh.buf[k:])
			if !unicode.IsSpace(r) {
				break
			}
			k += n
		}
		sh.buf = sh.buf[:copy(sh.buf, sh.buf[k:])]
	}
	rest := b.spans[:0]
	for _, sp := range b.spans {
		if sp.End > took {
			// A span across the cut starts at the next block's first
			// text: with KeepIndent the white space before it is the
			// block's, not the span's, unless it has display reasons.
			sp.Start, sp.End = max(sp.Start-took, 0), sp.End-took
			if sp.Display == 0 {
				sp.Start, sp.End = b.edges(sp.Start, sp.End)
			}
			if sp.Start < sp.End {
				rest = append(rest, sp)
			}
		}
	}
	b.spans = rest
	b.lastDisplay = 0
	for k := len(rest) - 1; k >= 0; k-- {
		if rest[k].Display != 0 {
			b.lastDisplay = k + 1
			break
		}
	}
	for i := range b.open {
		b.open[i].start = max(b.open[i].start-took, 0)
	}
	// What is left is the start of a block when no text is: the white
	// space held back is dropped there (see write), and what starts or
	// ends in it starts or ends at 0.
	if len(b.buf) == 0 && !b.KeepIndent {
		for i := range b.open {
			b.open[i].start = 0
		}
		b.release(0)
	}
	return text, spans, display, took
}

// Finish ends the block. It returns the text, trimmed of white space at
// both ends (but as KeepIndent and KeepTrailing say), its spans and its
// display reasons. Spans still open give the block the part of their text read
// so far and stay open, from the start of the next block (an element
// that a block boundary falls inside). The reasons are placed by
// hidden.Settle: one that covers all the text is the block's, the others
// stay on their spans, and display is every reason the block has.
// The spans are a new slice each time, the caller's to keep.
func (b *Builder) Finish() (text string, spans []gofastcore.Span, display gofastcore.Display) {
	// The spans still open end at the text, before the white space kept
	// after it, but for those with display reasons (see Close).
	for i := range b.open {
		if o := &b.open[i]; o.live {
			end := len(b.buf)
			if o.span.Display != 0 {
				end = b.Pos()
			}
			b.spans = b.record(b.spans, o.start, end, &o.span)
		}
	}
	if b.KeepTrailing && len(b.pend) > 0 && (len(b.buf) > 0 || b.KeepIndent) {
		b.buf = append(b.buf, b.pend...)
		b.pend = b.pend[:0]
	}
	if b.shadowing {
		sh := b.shown
		if b.KeepTrailing && len(sh.pend) > 0 && (len(sh.buf) > 0 || b.KeepIndent) {
			sh.buf = append(sh.buf, sh.pend...)
		}
		if b.align(sh.buf, len(b.buf), false) >= 0 {
			b.ends()
		}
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
	// Spans with display reasons are only recorded in a block shadowed.
	recorded := b.spans
	if b.shadowing {
		recorded = join(recorded)
	}
	spans, display = hidden.Settle(recorded, from, to, b.buf)
	b.buf, b.pend, b.spans, b.lastDisplay = b.buf[:0], b.pend[:0], b.spans[:0], 0
	// A span with display reasons still open hides the next block from
	// its start: the text shown starts again with the next write (see
	// following).
	b.shadowing, b.watch = false, b.hide > 0
	for i := range b.open {
		b.open[i].start = 0
	}
	return text, spans, display
}
