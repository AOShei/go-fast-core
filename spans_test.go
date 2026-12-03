package gofastcore

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAppendSpan(t *testing.T) {
	var spans []Span
	spans = AppendSpan(spans, Span{Start: 0, End: 3, Style: StyleBold})
	spans = AppendSpan(spans, Span{Start: 3, End: 5, Style: StyleBold})   // extends
	spans = AppendSpan(spans, Span{Start: 5, End: 5, Style: StyleItalic}) // empty: dropped
	spans = AppendSpan(spans, Span{Start: 5, End: 7, Style: StyleItalic}) // other style
	spans = AppendSpan(spans, Span{Start: 8, End: 9, Style: StyleItalic}) // a gap
	spans = AppendSpan(spans, Span{Start: 9, End: 10, Style: StyleItalic, Href: "u"})
	spans = AppendSpan(spans, Span{Start: 10, End: 11, Style: StyleItalic, Href: "u", Display: DisplayHidden})
	want := []Span{
		{Start: 0, End: 5, Style: StyleBold},
		{Start: 5, End: 7, Style: StyleItalic},
		{Start: 8, End: 9, Style: StyleItalic},
		{Start: 9, End: 10, Style: StyleItalic, Href: "u"},
		{Start: 10, End: 11, Style: StyleItalic, Href: "u", Display: DisplayHidden},
	}
	if !reflect.DeepEqual(spans, want) {
		t.Errorf("got %+v\nwant %+v", spans, want)
	}
	// extendLastSpan on the spans of one paragraph, a part of a longer
	// slice: the span before it is not touched.
	all := []Span{{Start: 0, End: 4, Style: StyleBold}, {Start: 0, End: 2, Style: StyleBold}}
	if !extendLastSpan(all[1:], Span{Start: 2, End: 3, Style: StyleBold}) || all[1].End != 3 || all[0].End != 4 {
		t.Errorf("extend: %+v", all)
	}
	if anchors := []Span{{Start: 0, End: 2, Anchor: "a"}}; extendLastSpan(anchors, Span{Start: 2, End: 4, Anchor: "b"}) || !extendLastSpan(anchors, Span{Start: 2, End: 4, Anchor: "a"}) || anchors[0].End != 4 {
		t.Errorf("spans with other anchors joined, or with the same not: %+v", anchors)
	}
	if extendLastSpan(all[2:], Span{Start: 3, End: 4, Style: StyleBold}) || extendLastSpan(all, Span{Start: 3, End: 4, Href: "u"}) {
		t.Errorf("extended where it should not")
	}
}

func TestAppendSpansShifted(t *testing.T) {
	src := []Span{{Start: 0, End: 2, Style: StyleBold}, {Start: 3, End: 4, Href: "u"}}
	got := AppendSpansShifted([]Span{{Start: 0, End: 1}}, src, 5)
	want := []Span{{Start: 0, End: 1}, {Start: 5, End: 7, Style: StyleBold}, {Start: 8, End: 9, Href: "u"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	// In place, and back.
	got = AppendSpansShifted(src[:0], src, 4)
	got = AppendSpansShifted(got[:0], got, -4)
	if !reflect.DeepEqual(got, []Span{{Start: 0, End: 2, Style: StyleBold}, {Start: 3, End: 4, Href: "u"}}) {
		t.Errorf("in place: %+v", got)
	}
}

func TestAppendSpansIn(t *testing.T) {
	e := string(rune(0xE9))
	text := "ab " + e + e + " cd" // a, b, space, two 2-byte characters, space, c, d
	spans := []Span{
		{Start: 0, End: 2, Style: StyleBold},
		{Start: 3, End: 7, Href: "u"},
		{Start: 4, End: 9, Style: StyleItalic}, // starts inside the first character
		{Start: 8, End: 10, Style: StyleCode},
	}
	// The piece [3, 9): the two characters, a space and c.
	got := AppendSpansIn(nil, spans, 3, 9, text[3:9])
	want := []Span{
		{Start: 0, End: 4, Href: "u"},
		{Start: 1 + 1, End: 6, Style: StyleItalic}, // moved forward past the cut character
		{Start: 5, End: 6, Style: StyleCode},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	// An end inside a character moves back; a span left empty is dropped.
	got = AppendSpansIn(nil, []Span{{Start: 0, End: 4, Style: StyleBold}, {Start: 3, End: 4, Style: StyleItalic}}, 0, len(text), text)
	if !reflect.DeepEqual(got, []Span{{Start: 0, End: 3, Style: StyleBold}}) {
		t.Errorf("ends: %+v", got)
	}
	// In place, cutting a marker of 3 bytes from the front (go-fast-pdf):
	// the bold span lies wholly in what is cut.
	in := append([]Span(nil), spans...)
	got = AppendSpansIn(in[:0], in, 3, len(text), text[3:])
	if len(got) != 3 || got[0] != (Span{Start: 0, End: 4, Href: "u"}) || got[2] != (Span{Start: 5, End: 7, Style: StyleCode}) {
		t.Errorf("in place: %+v", got)
	}
}

// AppendSpansIn agrees with moving each byte of each span on its own, on
// random text, spans and pieces cut where characters start.
func TestAppendSpansInRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	chars := []string{"a", " ", string(rune(0xE9)), string(rune(0x20AC)), string(rune(0x1F600))}
	for range 20000 {
		var b strings.Builder
		for range r.IntN(12) {
			b.WriteString(chars[r.IntN(len(chars))])
		}
		text := b.String()
		starts := []int{}
		for i := range len(text) + 1 {
			if i == len(text) || utf8.RuneStart(text[i]) {
				starts = append(starts, i)
			}
		}
		var spans []Span
		for range r.IntN(4) {
			a, z := starts[r.IntN(len(starts))], starts[r.IntN(len(starts))]
			if a < z {
				spans = append(spans, Span{Start: a, End: z, Style: Style(1 + r.IntN(3))})
			}
		}
		from, to := starts[r.IntN(len(starts))], starts[r.IntN(len(starts))]
		if from > to {
			from, to = to, from
		}
		piece := text[from:to]
		got := AppendSpansIn(nil, spans, from, to, piece)
		var want []Span
		for _, s := range spans {
			a, z := max(s.Start, from), min(s.End, to)
			if a < z {
				want = append(want, Span{Start: a - from, End: z - from, Style: s.Style})
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q %+v [%d,%d): got %+v want %+v", text, spans, from, to, got, want)
		}
		blk := Block{Kind: KindParagraph, Text: piece, Spans: got}
		for _, s := range blk.Spans {
			if !utf8.RuneStart(piece[s.Start]) || s.End < len(piece) && !utf8.RuneStart(piece[s.End]) {
				t.Fatalf("%q: %+v splits a character", piece, s)
			}
		}
	}
}

// The copies SetDisplayWhole replaces: go-fast-odf internal/odt whole
// (without its early return for a block with no text and no table),
// go-fast-ooxml internal/wml hideWhole, go-fast-rtf internal/reader
// displayWhole and go-fast-html hideBlock (for DisplayHidden) give what
// it gives.
func TestSetDisplayWholeAsTheCopies(t *testing.T) {
	hideWhole := func(b *Block, reasons Display) {
		b.Display |= reasons
		if b.Table != nil {
			kept := b.Table.Display[:0]
			for _, h := range b.Table.Display {
				if h.Display &^= reasons; h.Display != 0 {
					kept = append(kept, h)
				}
			}
			if b.Table.Display = kept; len(kept) == 0 {
				b.Table.Display = nil
			}
		}
		kept := b.Spans[:0]
		for _, sp := range b.Spans {
			if sp.Display &^= reasons; sp.Display != 0 || sp.Style != 0 || sp.Href != "" {
				kept = append(kept, sp)
			}
		}
		if b.Spans = kept; len(kept) == 0 {
			b.Spans = nil
		}
	}
	r := rand.New(rand.NewPCG(3, 4))
	for range 20000 {
		mk := func() Block {
			b := Block{Kind: KindParagraph, Text: "abcdefgh", Display: Display(r.IntN(4))}
			for range r.IntN(4) {
				b.Spans = append(b.Spans, Span{Start: r.IntN(4), End: 4 + r.IntN(4), Style: Style(r.IntN(2)), Display: Display(r.IntN(4))})
			}
			if r.IntN(2) == 0 {
				b.Table = &Table{Rows: [][]string{{"a", "b"}}}
				for range r.IntN(3) {
					b.Table.Display = append(b.Table.Display, DisplayCells{Row: 0, Col: r.IntN(2), RowSpan: 1, ColSpan: 1, Display: Display(r.IntN(4))})
				}
			}
			return b
		}
		seed := mk()
		reasons := Display(1 + r.IntN(3))
		clone := func(b Block) Block {
			c := b
			c.Spans = append([]Span(nil), b.Spans...)
			if b.Table != nil {
				tc := *b.Table
				tc.Display = append([]DisplayCells(nil), b.Table.Display...)
				c.Table = &tc
			}
			return c
		}
		got, want := clone(seed), clone(seed)
		got.SetDisplayWhole(reasons)
		hideWhole(&want, reasons)
		norm := func(b *Block) {
			if len(b.Spans) == 0 {
				b.Spans = nil
			}
			if b.Table != nil && len(b.Table.Display) == 0 {
				b.Table.Display = nil
			}
		}
		norm(&got)
		norm(&want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v with %v: got %+v want %+v", seed, reasons, got, want)
		}
		if got.DisplayWhole()&reasons != reasons {
			t.Fatalf("%+v: DisplayWhole %v lacks %v", got, got.DisplayWhole(), reasons)
		}
	}
}

func TestMarkerInText(t *testing.T) {
	b := Block{Kind: KindListItem, Marker: "1.", Text: "ab", Spans: []Span{{Start: 0, End: 2, Style: StyleBold}}}
	b.MarkerInText()
	if b.Text != "1. ab" || b.Marker != "" || b.Spans[0] != (Span{Start: 3, End: 5, Style: StyleBold}) {
		t.Errorf("%+v", b)
	}
	// No text: the marker alone, with no space after it.
	b = Block{Kind: KindListItem, Marker: "-"}
	b.MarkerInText()
	if b.Text != "-" || b.Marker != "" {
		t.Errorf("%+v", b)
	}
	// No marker: nothing changes.
	b = Block{Kind: KindParagraph, Text: "x"}
	b.MarkerInText()
	if b.Text != "x" {
		t.Errorf("%+v", b)
	}
}
