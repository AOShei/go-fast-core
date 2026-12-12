package gofastcore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

// A hidden part (a sheet, a slide) whose blocks also carry the reason on a
// region or a span (a hidden column of the hidden sheet, a hidden passage
// of the hidden slide): the whole block is hidden, and the region and the
// span the file declares are kept (CORE-R1).
func TestFinishPartDisplayIsWhole(t *testing.T) {
	region := DisplayCells{Row: 0, Col: 1, RowSpan: 2, ColSpan: 1, Display: DisplayHidden}
	passage := Span{Start: 10, End: 27, Display: DisplayHidden}
	inked := Span{Start: 0, End: 5, Display: DisplayNoInk}
	p := Part{Kind: PartSheet, Number: 1, Display: DisplayHidden}
	p.Blocks = []Block{
		{Kind: KindTable, Display: DisplayHidden, Table: &Table{
			Rows:    [][]string{{"Nom", "Salaire"}, {"Dupont", "52 000"}},
			Display: []DisplayCells{region},
		}},
		{Kind: KindParagraph, Display: DisplayHidden | DisplayNoInk, Text: "Shown one. Hidden sentence.",
			Spans: []Span{inked, passage}},
		{Kind: KindParagraph, Text: "Plain."},
		{Kind: KindParagraph, Display: DisplayNoInk, Text: "No ink here.", Spans: []Span{{Start: 0, End: 2, Display: DisplayNoInk}}},
	}
	p.Finish()
	p.Finish() // idempotent
	want := []Display{DisplayHidden, DisplayHidden, DisplayHidden, DisplayHidden}
	for i := range p.Blocks {
		b := &p.Blocks[i]
		if got := b.DisplayWhole(); got != want[i] {
			t.Errorf("block %d: DisplayWhole() = %v, want %v", i, got, want[i])
		}
		if got := b.DisplayedText(DisplayHidden); got != "" {
			t.Errorf("block %d: DisplayedText(hidden) = %q, want \"\"", i, got)
		}
	}
	// The declarations are kept.
	if !slices.Contains(p.Blocks[0].Table.Display, region) || len(p.Blocks[0].Table.Display) != 2 {
		t.Errorf("table regions: %+v", p.Blocks[0].Table.Display)
	}
	if b := p.Blocks[1]; !slices.Contains(b.Spans, passage) || !slices.Contains(b.Spans, inked) || len(b.Spans) != 3 {
		t.Errorf("spans: %+v", b.Spans)
	}
	// The reason a span alone carries still applies to it alone.
	if got := p.Blocks[1].DisplayedText(DisplayNoInk); got != "one. Hidden sentence." {
		t.Errorf("DisplayedText(no_ink) = %q", got)
	}
	if got := p.Blocks[3].DisplayedText(DisplayNoInk); got != "ink here." {
		t.Errorf("DisplayedText(no_ink) of a no_ink span = %q", got)
	}
	d := New("xlsx")
	d.Parts = append(d.Parts, p)
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	// Rendered with hidden content left out: nothing of the part, block
	// by block too.
	var sb strings.Builder
	r := NewMarkdownRenderer(&sb, d, &RenderOptions{ExcludeDisplay: DisplayHidden})
	q := p
	q.Display = 0 // as a consumer that renders the blocks alone
	r.WritePart(&q)
	r.Close()
	if sb.String() != "" {
		t.Errorf("blocks of a hidden part rendered: %q", sb.String())
	}
}

// A span over the whole text, or a region over the whole table, makes its
// reason the whole block's.
func TestDisplayWholeByCover(t *testing.T) {
	b := Block{Kind: KindParagraph, Display: DisplayHidden, Text: "abc", Spans: []Span{{Start: 0, End: 3, Display: DisplayHidden}, {Start: 1, End: 2, Display: DisplayHidden}}}
	if b.DisplayWhole() != DisplayHidden {
		t.Errorf("span over all: %v", b.DisplayWhole())
	}
	b.Spans[0].End = 2
	if b.DisplayWhole() != 0 {
		t.Errorf("span over part: %v", b.DisplayWhole())
	}
	tb := Block{Kind: KindTable, Display: DisplayHidden, Table: &Table{Rows: [][]string{{"a", "b"}, {"c", "d"}},
		Display: []DisplayCells{{Row: 0, Col: 0, RowSpan: 2, ColSpan: 2, Display: DisplayHidden}}}}
	if tb.DisplayWhole() != DisplayHidden {
		t.Errorf("region over all: %v", tb.DisplayWhole())
	}
	tb.Table.Display[0].ColSpan = 1
	if tb.DisplayWhole() != 0 {
		t.Errorf("region over a column: %v", tb.DisplayWhole())
	}
}

// Remarks counts the warnings of the children too: a child that failed
// carries its warning itself (CORE-R15).
func TestRemarksCountsChildren(t *testing.T) {
	opts := &Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *Options) (*Document, error) {
		return nil, errors.New("damaged")
	}}
	d := New("eml")
	d.Parts = append(d.Parts, Part{Kind: PartMessage, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "Bonjour."}}})
	d.Children = append(d.Children, opts.ExtractChild(context.Background(), "facture.pdf", "application/pdf", bytes.NewReader([]byte("x")), 1))
	inner := New("zip")
	inner.Children = []*Document{opts.ExtractChild(context.Background(), "b.pdf", "application/pdf", bytes.NewReader([]byte("x")), 1)}
	inner.Parts = []Part{{Kind: PartBody, Number: 1, Warnings: []Warning{{Severity: SeverityError, Code: WarnLimitExceeded}}}}
	d.Children = append(d.Children, inner, nil)
	if got, want := d.Remarks(), "warnings: child.failed (2), limit.exceeded"; got != want {
		t.Errorf("Remarks() = %q, want %q", got, want)
	}
	// A cycle built by hand ends.
	loop := New("x")
	loop.Warnings = []Warning{{Severity: SeverityError, Code: "x.y"}}
	loop.Children = []*Document{loop}
	if got := loop.Remarks(); got != "warnings: x.y (65)" {
		t.Errorf("cycle: %q", got)
	}
}

// Content left out is never info: an embedded document not read because
// no child extractor was supplied is a warning (CORE-R16).
func TestChildNotExtractedIsAWarning(t *testing.T) {
	for _, o := range []*Options{nil, {}} {
		d := o.ExtractChild(context.Background(), "photo.heic", "image/heic", bytes.NewReader([]byte("x")), 1)
		if len(d.Warnings) != 1 || d.Warnings[0].Code != WarnChildNotExtracted || d.Warnings[0].Severity != SeverityWarning {
			t.Errorf("%+v", d.Warnings)
		}
	}
}

// Validate checks a span's anchor as it checks its link (CORE-R17).
func TestValidateSpanAnchor(t *testing.T) {
	for _, bad := range []string{"a\x00b", "a\xffb"} {
		d := New("html")
		p := Part{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "Voir ici.",
			Spans: []Span{{Start: 0, End: 4, Anchor: bad}}}}}
		p.Finish()
		d.Parts = append(d.Parts, p)
		if err := d.Validate(); err == nil || !strings.Contains(err.Error(), ".anchor") {
			t.Errorf("anchor %q: Validate() = %v", bad, err)
		}
	}
}

// A covered cell of a merge that holds content of its own keeps it in its
// own grid cell, and Validate takes it.
func TestValidateCoveredCellWithContent(t *testing.T) {
	d := New("ods")
	p := Part{Kind: PartSheet, Number: 1, Blocks: []Block{{Kind: KindTable, Table: &Table{
		Rows:   [][]string{{"Fusion", "caché"}, {"a", "b"}},
		Merges: []Merge{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2}},
	}}}}
	p.Finish()
	d.Parts = append(d.Parts, p)
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}
