package blocktext

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

var bold = gofastcore.Span{Style: gofastcore.StyleBold}

func span(start, end int, s gofastcore.Span) gofastcore.Span {
	s.Start, s.End = start, end
	return s
}

func TestCollapse(t *testing.T) {
	var b Builder
	b.AppendString("  a \t\n b  ", Collapse)
	h := b.Open(bold)
	b.AppendString("  c  d ", Collapse)
	b.Close(h)
	b.AppendString(" e  ", Collapse)
	text, spans, display := b.Finish()
	if text != "a b c d e" || display != 0 || !reflect.DeepEqual(spans, []gofastcore.Span{span(4, 7, bold)}) {
		t.Errorf("%q %+v %v", text, spans, display)
	}
}

func TestKeep(t *testing.T) {
	var b Builder
	b.AppendString("  a  b\r\nc\rd\f", Keep)
	h := b.Open(bold)
	b.AppendString("  e\t", Keep)
	b.Close(h)
	b.AppendString("f  ", Keep)
	text, spans, _ := b.Finish()
	// The span starts at e: the spaces before it are white space at its
	// start; the tab after it is held back when it closes.
	if text != "a  b\nc\nd\n  e\tf" || !reflect.DeepEqual(spans, []gofastcore.Span{span(11, 12, bold)}) {
		t.Errorf("%q %+v", text, spans)
	}
}

func TestKeepIndent(t *testing.T) {
	b := Builder{KeepIndent: true}
	b.AppendString("\n  x := 1\n  y\n\n", Keep)
	if text, _, _ := b.Finish(); text != "\n  x := 1\n  y" {
		t.Errorf("%q", text)
	}
}

func TestKeepBothEnds(t *testing.T) {
	b := Builder{KeepIndent: true, KeepTrailing: true}
	b.AppendString(" x\t\n", Keep)
	if text, _, _ := b.Finish(); text != " x\t\n" {
		t.Errorf("%q", text)
	}
}

func TestLineEnd(t *testing.T) {
	var b Builder
	b.LineEnd() // empty: nothing
	b.AppendString("a", Collapse)
	b.LineEnd()
	b.LineEnd() // already ends in a line feed held
	b.AppendString("b", Collapse)
	b.LineBreak()
	b.AppendString("c\n", Keep)
	b.LineEnd() // a line feed held by Keep
	b.AppendString("d", Collapse)
	if text, _, _ := b.Finish(); text != "a\nb\nc\nd" {
		t.Errorf("%q", text)
	}
}

func TestKeepLineEnds(t *testing.T) {
	var b Builder
	b.AppendString(" a   b \n  c\n\nd ", KeepLineEnds)
	if text, _, _ := b.Finish(); text != "a b\nc\n\nd" {
		t.Errorf("%q", text)
	}
}

// The bug go-fast-xml and go-fast-html had: white space held when a span
// opens, then taken by a line break, moved the span's start past the
// text. Here the start follows.
func TestLineBreakTakesSpacesBeforeSpan(t *testing.T) {
	e := string(rune(0xE9))
	for _, m := range []Mode{Collapse, Keep} {
		var b Builder
		b.AppendString("a  ", m)
		h := b.Open(bold)
		b.LineBreak()
		b.AppendString(e+"x", m)
		b.Close(h)
		b.AppendString(" y", m)
		text, spans, _ := b.Finish()
		if text != "a\n"+e+"x y" || !reflect.DeepEqual(spans, []gofastcore.Span{span(2, 5, bold)}) {
			t.Errorf("mode %d: %q %+v", m, text, spans)
		}
	}
}

func TestBreaksAndSpace(t *testing.T) {
	var b Builder
	b.LineBreak() // at the start: dropped
	b.AppendString("a", Collapse)
	b.Space()
	b.Space()
	b.AppendString("b", Collapse)
	b.LineBreak()
	b.LineBreak()
	b.Space() // after a break: nothing
	b.AppendString("c", Collapse)
	b.AppendString("  \t ", Keep)
	b.Break() // the spaces become one line feed
	b.AppendString("d", Collapse)
	b.LineBreak() // at the end: dropped
	if text, _, _ := b.Finish(); text != "a b\n\nc\nd" {
		t.Errorf("%q", text)
	}
}

func TestCleaning(t *testing.T) {
	b := Builder{Flags: clean.Ligatures}
	lig := string(rune(0xFB01))                           // fi
	b.Append([]byte("x\x01y"+lig+"\xffz\x0bw"), Collapse) // a control, a ligature, a byte that is no character, a line tabulation
	text, _, _ := b.Finish()
	if text != "xyfi"+string(rune(0xFFFD))+"z w" || b.Removed != 1 {
		t.Errorf("%q, removed %d", text, b.Removed)
	}
	b.Flags = clean.Verbatim
	b.AppendString(lig, Keep)
	if text, _, _ := b.Finish(); text != lig {
		t.Errorf("verbatim %q", text)
	}
}

// A block that ends inside a span gives the span's text so far to the
// block, and the span goes on from the start of the next.
func TestSpanAcrossBlocks(t *testing.T) {
	var b Builder
	b.AppendString("a ", Collapse)
	h := b.Open(gofastcore.Span{Href: "u"})
	b.AppendString("b c", Collapse)
	t1, s1, _ := b.Finish()
	b.AppendString(" d", Collapse)
	b.Close(h)
	b.AppendString(" e", Collapse)
	t2, s2, _ := b.Finish()
	if t1 != "a b c" || !reflect.DeepEqual(s1, []gofastcore.Span{{Start: 2, End: 5, Href: "u"}}) ||
		t2 != "d e" || !reflect.DeepEqual(s2, []gofastcore.Span{{Start: 0, End: 1, Href: "u"}}) {
		t.Errorf("%q %+v / %q %+v", t1, s1, t2, s2)
	}
}

// Display reasons are placed as settle places them: one that
// covers the text is the block's.
func TestDisplay(t *testing.T) {
	var b Builder
	h := b.Open(gofastcore.Span{Display: gofastcore.DisplayHidden})
	b.AppendString(" all of it ", Collapse)
	b.Close(h)
	if text, spans, d := b.Finish(); text != "all of it" || spans != nil || d != gofastcore.DisplayHidden {
		t.Errorf("%q %+v %v", text, spans, d)
	}
	// Without the hidden word the block ends at "shown": the space before
	// it is trimmed with the word gone, so it is the word's.
	b.AppendString("shown ", Collapse)
	h = b.Open(gofastcore.Span{Display: gofastcore.DisplayHidden})
	b.AppendString("hidden", Collapse)
	b.Close(h)
	if text, spans, d := b.Finish(); text != "shown hidden" || d != gofastcore.DisplayHidden ||
		!reflect.DeepEqual(spans, []gofastcore.Span{{Start: 5, End: 12, Display: gofastcore.DisplayHidden}}) {
		t.Errorf("%q %+v %v", text, spans, d)
	}
}

// Next line, line and paragraph separators and line tabulation are line
// ends: collapsed with other white space, kept as line feeds by Keep.
func TestUnicodeLineEnds(t *testing.T) {
	ends := "\v" + string(rune(0x85)) + string(rune(0x2028)) + string(rune(0x2029))
	var b Builder
	b.AppendString("a"+ends+"b", Collapse)
	if text, _, _ := b.Finish(); text != "a b" || b.Removed != 0 {
		t.Errorf("collapse %q, removed %d", text, b.Removed)
	}
	b.AppendString("a"+ends+"b", Keep)
	if text, _, _ := b.Finish(); text != "a\n\n\n\nb" {
		t.Errorf("keep %q", text)
	}
	// A lead byte that starts no such character is text.
	b.AppendString("x"+string(rune(0xE9))+string(rune(0x2030))+"y", Collapse)
	if text, _, _ := b.Finish(); text != "x"+string(rune(0xE9))+string(rune(0x2030))+"y" {
		t.Errorf("%q", text)
	}
}

// A run that cleaning leaves empty (control characters) does not keep
// the white space before it: it is still collapsed with what follows,
// and taken by a line break.
func TestEmptiedRun(t *testing.T) {
	c1 := string(rune(0x96))
	var b Builder
	b.AppendString("a "+c1+" b", Collapse)
	b.AppendString(" \x01", Collapse)
	b.LineBreak()
	b.AppendString("c", Collapse)
	if text, _, _ := b.Finish(); text != "a b\nc" || b.Removed != 2 {
		t.Errorf("%q, removed %d", text, b.Removed)
	}
}

// Spans that say the same, a space apart, are one: a run read in pieces
// (go-fast-odf), two bold runs with a space between (go-fast-html).
// Spans that say something else are not joined over the space, and
// spans with display reasons join only where they touch, as the space
// between them is shown (see shown_test.go).
func TestSpansJoinedOverWhiteSpace(t *testing.T) {
	var b Builder
	for _, piece := range []string{"0 - ", "Aut", " - ", "H"} {
		h := b.Open(bold)
		b.AppendString(piece, Collapse)
		b.Close(h)
	}
	b.AppendString(" x ", Collapse)
	h := b.Open(bold)
	b.AppendString("y", Collapse)
	b.Close(h)
	h = b.Open(gofastcore.Span{Style: gofastcore.StyleItalic})
	b.AppendString(" z", Collapse)
	b.Close(h)
	text, spans, _ := b.Finish()
	want := []gofastcore.Span{span(0, 11, bold), span(14, 15, bold), span(16, 17, gofastcore.Span{Style: gofastcore.StyleItalic})}
	if text != "0 - Aut - H x y z" || !reflect.DeepEqual(spans, want) {
		t.Errorf("%q %+v", text, spans)
	}
}

// AppendRune gives what Append gives, a character at a time (but for a
// carriage return and line feed pair, which it reads as two).
func TestAppendRune(t *testing.T) {
	src := "a  b" + string(rune(0xFB01)) + "\x01\nc \r" + string(rune(0x2028)) + " d" + string(rune(0x1F600))
	for _, m := range []Mode{Collapse, Keep, KeepLineEnds} {
		var one, each Builder
		one.Flags, each.Flags = clean.Ligatures, clean.Ligatures
		one.AppendString(src, m)
		for _, c := range src {
			each.AppendRune(c, m)
		}
		t1, _, _ := one.Finish()
		t2, _, _ := each.Finish()
		if t1 != t2 || one.Removed != each.Removed {
			t.Errorf("mode %d: %q (%d) and %q (%d)", m, t1, one.Removed, t2, each.Removed)
		}
	}
}

func TestOpenText(t *testing.T) {
	var b Builder
	b.AppendString("a ", Collapse)
	h := b.Open(gofastcore.Span{Href: "u"})
	b.AppendString(" link  text", Collapse)
	if got := string(b.OpenText(h)); got != "link text" {
		t.Errorf("%q", got)
	}
}

// A tab kept as written is white space at a span's start, as a space is
// (reported by go-fast-ooxml): bold "\tbold" after "a" covers "bold".
func TestSpanStartTab(t *testing.T) {
	for _, in := range []string{"\tbold", " \tbold", "\t\tbold", "\t \nbold"} {
		var b Builder
		b.AppendString("a", Keep)
		h := b.Open(gofastcore.Span{Style: gofastcore.StyleBold})
		b.AppendString(in, Keep)
		if got := string(b.OpenText(h)); got != "bold" {
			t.Errorf("%q: open text %q", in, got)
		}
		b.Close(h)
		text, spans, _ := b.Finish()
		if len(spans) != 1 || text[spans[0].Start:spans[0].End] != "bold" {
			t.Errorf("%q: %q %+v", in, text, spans)
		}
	}
}

// Random operations: text in every mode with characters of one to four
// bytes, white space, breaks, and spans opened and closed around it. The
// block is valid, its text is trimmed, no span (each a link) has white
// space at its ends, and each span covers exactly the letters written
// while it was open, give or take white space between them.
func TestRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for i := range 20000 {
		if err := randomBlock(r, i); err != "" {
			t.Fatal(err)
		}
	}
}

var letters = []string{"a", "b", string(rune(0xE9)), string(rune(0x20AC)), string(rune(0x1F600))}

// controls are removed by cleaning: they are no letters of a span.
var controls = []string{"\x01", string(rune(0x96)), "a\x02b"}

// spaces are white space: what the builder collapses or keeps (space,
// tab, line ends), and what it writes as text but is white space at the
// ends of a block or a span (no-break spaces, the ideographic space).
var spaces = []string{" ", "  ", "\t", "\n", "\r\n", " \n ", nbsp, nnbsp, " " + nbsp + " ", string(rune(0x3000))}

var nbsp, nnbsp = string(rune(0xA0)), string(rune(0x202F))

func randomBlock(r *rand.Rand, seed int) string {
	var b Builder
	type open struct {
		h       Span
		href    string
		letters strings.Builder
	}
	var opens []*open
	want := map[string]string{} // href: letters
	var log strings.Builder
	n := 0
	collapsed := r.IntN(2) == 0 // only Collapse and LineBreak: the text is collapsed
	for range 1 + r.IntN(30) {
		m := Mode(r.IntN(3))
		if collapsed {
			m = Collapse
		}
		switch op := r.IntN(11); {
		case op == 10:
			c := controls[r.IntN(len(controls))]
			b.AppendString(c, m)
			kept := strings.Map(func(c rune) rune {
				if c < 0x20 || c >= 0x80 && c < 0xA0 {
					return -1
				}
				return c
			}, c)
			for _, o := range opens {
				o.letters.WriteString(kept)
			}
			fmt.Fprintf(&log, "control(%q,%d) ", c, m)
		case op < 4:
			l := letters[r.IntN(len(letters))]
			b.AppendString(l, m)
			for _, o := range opens {
				o.letters.WriteString(l)
			}
			fmt.Fprintf(&log, "text(%q,%d) ", l, m)
		case op < 6:
			s := spaces[r.IntN(len(spaces))]
			b.AppendString(s, m)
			fmt.Fprintf(&log, "space(%q,%d) ", s, m)
		case op == 6:
			b.LineBreak()
			log.WriteString("br ")
		case op == 7:
			b.Space()
			log.WriteString("sp ")
		case op == 8:
			n++
			o := &open{href: fmt.Sprint(n)}
			o.h = b.Open(gofastcore.Span{Href: o.href})
			opens = append(opens, o)
			fmt.Fprintf(&log, "open%d ", n)
		default:
			if len(opens) == 0 {
				continue
			}
			k := r.IntN(len(opens))
			o := opens[k]
			b.Close(o.h)
			want[o.href] = o.letters.String()
			opens = append(opens[:k], opens[k+1:]...)
			fmt.Fprintf(&log, "close%s ", o.href)
		}
	}
	for _, o := range opens {
		want[o.href] = o.letters.String()
	}
	text, spans, display := b.Finish()
	if collapsed && (strings.Contains(text, "  ") || strings.Contains(text, " \n") || strings.Contains(text, "\n ")) {
		return fmt.Sprintf("%d: %s\n%q is not collapsed", seed, log.String(), text)
	}
	blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
	doc := gofastcore.New("test")
	p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Blocks: []gofastcore.Block{blk}}
	p.Finish()
	doc.Parts = append(doc.Parts, p)
	if text != "" {
		if err := doc.Validate(); err != nil {
			return fmt.Sprintf("%d: %s\n%q %+v: %v", seed, log.String(), text, spans, err)
		}
	}
	for _, s := range spans {
		if t := text[s.Start:s.End]; strings.TrimFunc(t, unicode.IsSpace) != t {
			return fmt.Sprintf("%d: %s\n%q %+v: span %q has white space at an end", seed, log.String(), text, spans, t)
		}
	}
	got := map[string]string{}
	for _, s := range spans {
		got[s.Href] += strings.Map(func(c rune) rune {
			if unicode.IsSpace(c) {
				return -1
			}
			return c
		}, text[s.Start:s.End])
	}
	for href, l := range want {
		if got[href] != l {
			return fmt.Sprintf("%d: %s\n%q %+v: span %s has %q, want %q", seed, log.String(), text, spans, href, got[href], l)
		}
	}
	return ""
}

// FuzzBuilder runs operations decoded from the input and checks what
// TestRandom checks.
func FuzzBuilder(f *testing.F) {
	f.Add(uint64(1), uint64(2))
	f.Add(uint64(7), uint64(8))
	f.Fuzz(func(t *testing.T, a, c uint64) {
		if err := randomBlock(rand.New(rand.NewPCG(a, c)), 0); err != "" {
			t.Fatal(err)
		}
	})
}

// Pos is where the next letter lands: past held white space, but at 0 at
// the start of a block, where that white space is dropped.
func TestPos(t *testing.T) {
	var b Builder
	b.AppendString("  ", Keep)
	if p := b.Pos(); p != 0 {
		t.Fatalf("Pos at the start = %d, want 0", p)
	}
	b.AppendString("ab  ", Keep)
	if p := b.Pos(); p != 4 {
		t.Fatalf("Pos after %q = %d, want 4", b.Text(), p)
	}
	b.LineBreak() // takes the spaces held: "ab\n"
	if p := b.Pos(); p != 3 {
		t.Fatalf("Pos after a line break = %d, want 3", p)
	}
	b.AppendString("c", Keep)
	if string(b.Text()) != "ab\nc" {
		t.Fatalf("text %q", b.Text())
	}
	k := Builder{KeepIndent: true}
	k.AppendString("\t", Keep)
	if p := k.Pos(); p != 1 {
		t.Fatalf("Pos with KeepIndent = %d, want 1", p)
	}
}

// A no-break space is text where white space is collapsed, held back or
// cut, but white space at a span's ends, as at a block's: the cases
// go-fast-xml found, French text putting one before ":" ";" "?" "!".
func TestSpanUnicodeSpace(t *testing.T) {
	type step struct {
		text string
		bold bool
	}
	cases := []struct {
		name  string
		steps []step
		text  string
		spans []gofastcore.Span
	}{
		{"ends with one", []step{{"No:" + nbsp, true}, {"The", false}}, "No:" + nbsp + "The", []gofastcore.Span{span(0, 3, bold)}},
		{"starts with one", []step{{"a", false}, {nbsp + "x", true}}, "a" + nbsp + "x", []gofastcore.Span{span(3, 4, bold)}},
		{"one alone", []step{{"a", false}, {nbsp, true}, {"b", false}}, "a" + nbsp + "b", nil},
		{"two one apart", []step{{"Prix", true}, {nbsp, false}, {"TTC", true}}, "Prix" + nbsp + "TTC", []gofastcore.Span{span(0, 9, bold)}},
		{"narrow, before !", []step{{"Oui" + nnbsp, true}, {"!", false}}, "Oui" + nnbsp + "!", []gofastcore.Span{span(0, 3, bold)}},
		{"ends the block", []step{{"fin" + nbsp, true}}, "fin", []gofastcore.Span{span(0, 3, bold)}},
	}
	for _, c := range cases {
		var b Builder
		for _, s := range c.steps {
			if s.bold {
				h := b.Open(bold)
				b.AppendString(s.text, Collapse)
				if got, want := string(b.OpenText(h)), strings.TrimFunc(s.text, unicode.IsSpace); got != want {
					t.Errorf("%s: OpenText %q, want %q", c.name, got, want)
				}
				b.Close(h)
			} else {
				b.AppendString(s.text, Collapse)
			}
		}
		text, spans, _ := b.Finish()
		if text != c.text || !reflect.DeepEqual(spans, c.spans) {
			t.Errorf("%s: %q %+v, want %q %+v", c.name, text, spans, c.text, c.spans)
		}
	}
}

// An anchor span is kept as a link span is: trimmed to the text it
// covers, and not joined to the next span with another anchor.
func TestAnchorSpan(t *testing.T) {
	var b Builder
	b.AppendString("a", Collapse)
	h := b.Open(gofastcore.Span{Anchor: "x"})
	b.AppendString(" one ", Collapse)
	b.Close(h)
	h = b.Open(gofastcore.Span{Anchor: "y"})
	b.AppendString("two", Collapse)
	b.Close(h)
	text, spans, _ := b.Finish()
	want := []gofastcore.Span{{Start: 2, End: 5, Anchor: "x"}, {Start: 6, End: 9, Anchor: "y"}}
	if text != "a one two" || !reflect.DeepEqual(spans, want) {
		t.Errorf("%q %+v, want %+v", text, spans, want)
	}
}
