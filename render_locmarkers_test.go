package gofastcore

import (
	"strings"
	"testing"
)

// LocMarkers puts each placed block's place on a line before it: the
// part, then its Loc's fields under their JSON names; offset 0 written
// when there is a length; a continued block, run on to the one before,
// gets none; a held footnote gets its line where it is written; a block
// with no place, none.
func TestLocMarkers(t *testing.T) {
	d := New("test")
	p := Part{Kind: PartPage, Number: 3}
	p.Blocks = []Block{
		{Kind: KindHeading, Level: 1, Text: "Title", Loc: Location{BBox: Rect{72, 90.5, 540, 130}}},
		{Kind: KindParagraph, Text: "First", Loc: Location{Offset: 0, Length: 5}},
	}
	p.Finish()
	q := Part{Kind: PartPage, Number: 4}
	q.Blocks = []Block{
		{Kind: KindParagraph, Text: "half", Continued: true, Loc: Location{Offset: 9, Length: 4}},
		{Kind: KindParagraph, Text: "No place."},
		{Kind: KindParagraph, Text: "Anchored", Loc: Location{Path: "word/footnotes.xml", Offset: 20, Length: 8, Anchor: "a b--c"}},
		{Kind: KindParagraph, Text: "Chars", Loc: Location{Chars: 0, CharsLength: 5, Page: 2}},
		{Kind: KindParagraph, Text: "Element", Loc: Location{Offset: 30, Length: 7, Element: "doc/body/x:p"}},
		{Kind: KindParagraph, Text: "Labelled", Loc: Location{Page: 5, PageLabel: "xii", Offset: 40, Length: 8}},
		{Kind: KindParagraph, Text: "Label with a space", Loc: Location{PageLabel: "A 3"}},
	}
	q.Finish()
	d.Parts = append(d.Parts, p, q)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	render := func(md bool) string {
		var sb strings.Builder
		opts := &RenderOptions{LocMarkers: true}
		if md {
			d.WriteMarkdown(&sb, opts)
		} else {
			d.WriteText(&sb, opts)
		}
		return sb.String()
	}
	wantText := "[loc page 3 bbox=72,90.5,540,130]\n\nTitle\n\n" +
		"[loc page 3 offset=0 length=5]\n\nFirst half\n\n" +
		"No place.\n\n" +
		`[loc page 4 path=word/footnotes.xml offset=20 length=8 anchor="a b--c"]` + "\n\nAnchored\n\n" +
		"[loc page 4 page=2 chars=0 chars_length=5]\n\nChars\n\n" +
		"[loc page 4 offset=30 length=7 element=doc/body/x:p]\n\nElement\n\n" +
		"[loc page 4 page=5 page_label=xii offset=40 length=8]\n\nLabelled\n\n" +
		`[loc page 4 page_label="A 3"]` + "\n\nLabel with a space\n"
	if got := render(false); got != wantText {
		t.Errorf("text:\n got %q\nwant %q", got, wantText)
	}
	md := render(true)
	for _, want := range []string{
		"<!-- loc page 3 bbox=72,90.5,540,130 -->\n\n# Title\n\n",
		"<!-- loc page 3 offset=0 length=5 -->\n\nFirst\nhalf\n\nNo place.",
		// "--" would end the comment: inside the quotes it is written
		// "-\x2d", which strconv.Unquote reads back as "--".
		`<!-- loc page 4 path=word/footnotes.xml offset=20 length=8 anchor="a b-\x2dc" -->`,
		"<!-- loc page 4 page=5 page_label=xii offset=40 length=8 -->\n\nLabelled\n\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
	// Off by default.
	if strings.Contains(d.Text(), "[loc") || strings.Contains(d.Markdown(), "<!-- loc") {
		t.Error("markers without LocMarkers")
	}
}

// A footnote held to be written after its paragraph's continuation gets
// its line where it is written.
func TestLocMarkersFootnote(t *testing.T) {
	d := New("test")
	p := Part{Kind: PartPage, Number: 1}
	p.Blocks = []Block{
		{Kind: KindParagraph, Text: "Body", Loc: Location{Offset: 0, Length: 4}},
		{Kind: KindFootnote, Text: "Note", Loc: Location{Offset: 100, Length: 4}},
	}
	p.Finish()
	q := Part{Kind: PartPage, Number: 2}
	q.Blocks = []Block{{Kind: KindParagraph, Text: "more", Continued: true, Loc: Location{Offset: 5, Length: 4}}}
	q.Finish()
	d.Parts = append(d.Parts, p, q)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	d.WriteText(&sb, &RenderOptions{LocMarkers: true})
	want := "[loc page 1 offset=0 length=4]\n\nBody more\n\n[loc page 1 offset=100 length=4]\n\nNote\n"
	if got := sb.String(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
