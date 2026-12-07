package blocktext

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

func TestLines(t *testing.T) {
	h, n := gofastcore.DisplayHidden, gofastcore.DisplayNoInk
	type line struct {
		label, text string
		spans       []gofastcore.Span
		whole       gofastcore.Display
	}
	bold := func(s, e int) gofastcore.Span { return gofastcore.Span{Start: s, End: e, Style: gofastcore.StyleBold} }
	for _, c := range []struct {
		name    string
		lines   []line
		text    string
		spans   []gofastcore.Span
		display gofastcore.Display
		shown   string // without hidden and no-ink content
	}{
		// go-fast-ooxml's cases: a Word comment, a footnote, a title.
		{"hidden line between", []line{{text: "One."}, {text: "Two.", whole: h}, {text: "Three."}},
			"One.\nTwo.\nThree.", []gofastcore.Span{{Start: 4, End: 9, Display: h}}, h, "One.\nThree."},
		{"no ink line between", []line{{text: "First"}, {text: "Unseen", whole: n}, {text: "Last"}},
			"First\nUnseen\nLast", []gofastcore.Span{{Start: 5, End: 12, Display: n}}, n, "First\nLast"},
		{"hidden first line", []line{{text: "all unseen", whole: h}, {text: "seen"}},
			"all unseen\nseen", []gofastcore.Span{{Start: 0, End: 11, Display: h}}, h, "seen"},
		{"hidden last line", []line{{text: "seen"}, {text: "unseen", whole: h}},
			"seen\nunseen", []gofastcore.Span{{Start: 4, End: 11, Display: h}}, h, "seen"},
		{"two hidden lines", []line{{text: "a"}, {text: "b", whole: h}, {text: "c", whole: h}, {text: "d"}},
			"a\nb\nc\nd", []gofastcore.Span{{Start: 1, End: 3, Display: h}, {Start: 3, End: 5, Display: h}}, h, "a\nd"},
		{"all hidden", []line{{text: "a", whole: h}, {text: "b", whole: h}},
			"a\nb", nil, h, ""},
		// A label belongs to its line; the line's spans move after it.
		{"label", []line{{label: "1.", text: "item", spans: []gofastcore.Span{bold(0, 4)}}, {label: "2.", text: "gone", whole: h}},
			"1. item\n2. gone", []gofastcore.Span{bold(3, 7), {Start: 7, End: 15, Display: h}}, h, "1. item"},
		// Spans that overlap are kept: a run over a ruby's base and guide,
		// the guide's own span inside it.
		{"overlapping spans", []line{{text: "base guide", spans: []gofastcore.Span{bold(0, 10), {Start: 5, End: 10, Style: gofastcore.StyleItalic}}}},
			"base guide", []gofastcore.Span{bold(0, 10), {Start: 5, End: 10, Style: gofastcore.StyleItalic}}, 0, "base guide"},
		// A line's own hidden passage, and empty lines left out.
		{"passage and empty lines", []line{{text: "Seen unseen", spans: []gofastcore.Span{{Start: 4, End: 11, Display: h}}}, {}, {text: "again"}},
			"Seen unseen\nagain", []gofastcore.Span{{Start: 4, End: 11, Display: h}}, h, "Seen\nagain"},
	} {
		var l Lines
		for _, ln := range c.lines {
			l.Add(ln.label, ln.text, ln.spans, ln.whole)
		}
		text, spans, display := l.Finish()
		blk := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: display}
		if text != c.text || !reflect.DeepEqual(spans, c.spans) || display != c.display {
			t.Errorf("%s: %q %+v %v, want %q %+v %v", c.name, text, spans, display, c.text, c.spans, c.display)
		}
		if got := blk.DisplayedText(gofastcore.DisplayAny); got != c.shown {
			t.Errorf("%s: shows %q, want %q", c.name, got, c.shown)
		}
		// And the Lines is empty for the next block.
		l.Add("", "next", nil, 0)
		if text, spans, display := l.Finish(); text != "next" || spans != nil || display != 0 {
			t.Errorf("%s: reused: %q %+v %v", c.name, text, spans, display)
		}
	}
}

// Random lines, each shown, hidden whole, drawn with no ink, or with a
// hidden passage of its own: taking the spans out of the joined text gives
// the lines shown, a line feed between two.
func TestLinesRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(31, 32))
	words := []string{"alpha", "b", string(rune(0xE9)) + "t" + string(rune(0xE9)), string(rune(0x436)) + string(rune(0x438)) + string(rune(0x437)) + string(rune(0x43D)) + string(rune(0x44C)), "x1"}
	for i := range 20000 {
		var l Lines
		var shown []string
		for range 1 + r.IntN(6) {
			var text string
			var spans []gofastcore.Span
			nw := r.IntN(4)
			hideWord := -1
			if nw > 1 && r.IntN(3) == 0 {
				hideWord = r.IntN(nw)
			}
			var vis []string
			for w := range nw {
				word := words[r.IntN(len(words))]
				if w > 0 {
					text += " "
				}
				if w == hideWord {
					// The passage takes the space before it, or for the
					// first word the one after it, as the builder gives it.
					start, end := len(text), len(text)+len(word)
					if w > 0 {
						start--
					} else {
						end++
					}
					spans = append(spans, gofastcore.Span{Start: start, End: end, Display: gofastcore.DisplayHidden})
				} else {
					vis = append(vis, word)
				}
				text += word
			}
			label := ""
			if r.IntN(4) == 0 {
				label = "-"
			}
			var whole gofastcore.Display
			switch r.IntN(4) {
			case 0:
				whole = gofastcore.DisplayHidden
			case 1:
				whole = gofastcore.DisplayNoInk
			}
			l.Add(label, text, spans, whole)
			if label == "" && text == "" {
				continue
			}
			if whole == 0 {
				line := strings.Join(vis, " ")
				if label != "" {
					line = label + " " + line
				}
				shown = append(shown, line)
			}
		}
		text, spans, display := l.Finish()
		want := strings.TrimSpace(strings.Join(shown, "\n"))
		blk := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: display}
		if got := blk.DisplayedText(gofastcore.DisplayAny); got != want {
			t.Fatalf("%d: %q %+v shows %q, want %q", i, text, spans, got, want)
		}
	}
}

// A table among lines: rows on lines, cells by tabs, a line feed or tab in
// a cell a space; its display regions taken out give the table shown.
func TestLinesAddTable(t *testing.T) {
	h := gofastcore.DisplayHidden
	region := func(r, c, rs, cs int) gofastcore.DisplayCells {
		return gofastcore.DisplayCells{Row: r, Col: c, RowSpan: rs, ColSpan: cs, Display: h}
	}
	rows := [][]string{{"a", "x", "b"}, {"c", "y", "d"}, {"e", "z", "f"}}
	for _, c := range []struct {
		name    string
		before  string
		rows    [][]string
		regions []gofastcore.DisplayCells
		whole   gofastcore.Display
		text    string
		shown   string
	}{
		{"hidden middle row", "", rows, []gofastcore.DisplayCells{region(1, 0, 1, 3)},
			0, "a\tx\tb\nc\ty\td\ne\tz\tf", "a\tx\tb\ne\tz\tf"},
		{"hidden first row", "", rows, []gofastcore.DisplayCells{region(0, 0, 1, 3)},
			0, "a\tx\tb\nc\ty\td\ne\tz\tf", "c\ty\td\ne\tz\tf"},
		{"hidden middle column", "", rows, []gofastcore.DisplayCells{region(0, 1, 3, 1)},
			0, "a\tx\tb\nc\ty\td\ne\tz\tf", "a\tb\nc\td\ne\tf"},
		{"hidden first column", "", rows, []gofastcore.DisplayCells{region(0, 0, 3, 1)},
			0, "a\tx\tb\nc\ty\td\ne\tz\tf", "x\tb\ny\td\nz\tf"},
		{"one hidden cell stands", "", rows, []gofastcore.DisplayCells{region(1, 1, 1, 1)},
			0, "a\tx\tb\nc\ty\td\ne\tz\tf", "a\tx\tb\nc\t\td\ne\tz\tf"},
		{"line feed and tab in a cell", "", [][]string{{"one\ntwo", "p\tq"}}, nil,
			0, "one two\tp q", "one two\tp q"},
		{"table hidden whole, after a line", "Note.", rows, nil,
			h, "Note.\na\tx\tb\nc\ty\td\ne\tz\tf", "Note."},
		{"white only", "Note.", [][]string{{" ", ""}}, nil, 0, "Note.", "Note."},
	} {
		var l Lines
		if c.before != "" {
			l.Add("", c.before, nil, 0)
		}
		l.AddTable(&gofastcore.Table{Rows: c.rows, Display: c.regions}, c.whole)
		text, spans, display := l.Finish()
		blk := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: display}
		if text != c.text {
			t.Errorf("%s: %q, want %q", c.name, text, c.text)
		}
		if got := blk.DisplayedText(gofastcore.DisplayHidden); got != c.shown {
			t.Errorf("%s: %q %+v shows %q, want %q", c.name, text, spans, got, c.shown)
		}
	}
}
