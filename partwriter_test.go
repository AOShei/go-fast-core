package gofastcore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeByParts writes d through a PartWriter, as a caller with a per-part
// reader does: the parts one at a time, each a copy of its own that is
// overwritten once written, so that the writer can keep no reference to
// it; the children in two calls; the warnings; Close. It returns the
// first error.
func writeByParts(pw PartWriter, d *Document) error {
	var first error
	note := func(err error) {
		if first == nil {
			first = err
		}
	}
	for i := range d.Parts {
		p := d.Parts[i]
		p.Blocks = slices.Clone(p.Blocks)
		note(pw.WritePart(&p))
		for j := range p.Blocks {
			p.Blocks[j] = Block{Kind: KindParagraph, Text: "overwritten", Continued: true}
		}
		p = Part{Kind: PartPage, Number: -1, Name: "overwritten"}
	}
	half := len(d.Children) / 2
	note(pw.WriteChildren(d.Children[:half]))
	note(pw.WriteChildren(d.Children[half:]))
	note(pw.WriteWarnings(d.Warnings))
	note(pw.Close())
	return first
}

// head is what a caller with a per-part reader has of d before its parts.
func head(d *Document) *Document {
	h := *d
	h.Parts, h.Children, h.Warnings = nil, nil, nil
	return &h
}

// renderByParts renders d a part at a time to w.
func renderByParts(w io.Writer, d *Document, opts *RenderOptions, md bool) error {
	if md {
		return writeByParts(NewMarkdownRenderer(w, head(d), opts), d)
	}
	return writeByParts(NewTextRenderer(w, head(d), opts), d)
}

// checkByParts fails if d rendered a part at a time, through every kind
// of writer the Renderer treats differently, differs from WriteMarkdown or
// WriteText.
func checkByParts(t *testing.T, d *Document, opts *RenderOptions) {
	t.Helper()
	for _, md := range []bool{false, true} {
		var whole strings.Builder
		if md {
			d.WriteMarkdown(&whole, opts)
		} else {
			d.WriteText(&whole, opts)
		}
		var through, bb bytes.Buffer
		var sb strings.Builder
		for _, w := range []io.Writer{opaque{&through}, &sb, &bb} {
			if err := renderByParts(w, d, opts, md); err != nil {
				t.Fatalf("md=%v opts=%+v: %v", md, opts, err)
			}
		}
		for _, got := range []string{through.String(), sb.String(), bb.String()} {
			if got != whole.String() {
				t.Fatalf("md=%v opts=%+v: by parts\n%q\nwhole\n%q", md, opts, got, whole.String())
			}
		}
	}
}

// checkJSONByParts fails if d written by a JSONWriter differs from
// AppendJSON and a newline, or fails where it does not.
func checkJSONByParts(t *testing.T, d *Document, o JSONOptions) {
	t.Helper()
	ref := *d
	if ref.Parts == nil {
		ref.Parts = []Part{} // the JSONWriter writes no part as []
	}
	want, wantErr := ref.AppendJSON(nil, &o)
	var got bytes.Buffer
	err := writeByParts(NewJSONWriter(opaque{&got}, head(d), &o), d)
	if (err != nil) != (wantErr != nil) {
		t.Fatalf("%+v: JSONWriter error %v, AppendJSON %v", o, err, wantErr)
	}
	if wantErr == nil && !bytes.Equal(got.Bytes(), append(want, '\n')) {
		b := got.Bytes()
		i := 0
		for i < len(b) && i < len(want) && b[i] == want[i] {
			i++
		}
		t.Fatalf("%+v: JSONWriter differs at byte %d:\n got  %q\n want %q", o, i, clip(b, i), clip(want, i))
	}
}

// partWriterDocs are documents whose rendering carries something from one
// part to the next: footnotes held across a page break, a paragraph, list
// item and table continued on the next page, the stored part after held
// footnotes, places, children, a child written as a document of its own,
// parts and passages excluded by display.
func partWriterDocs(t *testing.T) []*Document {
	para := Block{Kind: KindParagraph, Text: "A sentence that goes on to the", Loc: Location{Offset: 1, Length: 30}}
	cont := Block{Kind: KindParagraph, Text: "next page.", Continued: true, Loc: Location{Offset: 40, Length: 10}}
	docs := []*Document{
		sample(), {}, New("pdf"),
		footnotePages(t, para, cont),
		footnotePages(t, para, cont, Block{Kind: KindNote, Text: "A comment."}),
		footnotePages(t, Block{Kind: KindListItem, Level: 1, Text: "An item"},
			Block{Kind: KindListItem, Level: 1, Text: "goes on.", Continued: true}),
	}
	seeds := []string{
		// Footnotes over three pages, a footnote continued.
		`{"parts":[{"kind":"page","number":1,"blocks":[{"kind":"paragraph","text":"One","loc":{"page":1}},{"kind":"footnote","marker":"1","text":"First note","loc":{"bbox":{"x0":1,"y0":2,"x1":3,"y1":4}}}]},{"kind":"page","number":2,"blocks":[{"kind":"paragraph","text":"two","continued":true},{"kind":"footnote","text":"goes on.","continued":true},{"kind":"footnote","marker":"2","text":"Second note.","loc":{"anchor":"n2"}}]},{"kind":"page","number":3,"blocks":[{"kind":"paragraph","text":"three.","continued":true},{"kind":"paragraph","text":"Next."}]}]}`,
		// Held footnotes, then the stored part; a stored block in a page.
		`{"parts":[{"kind":"page","number":1,"blocks":[{"kind":"paragraph","text":"Body"},{"kind":"footnote","marker":"1","text":"A note.","loc":{"page":1}},{"kind":"paragraph","text":"s","attrs":{"stored":"field_code"}}]},{"kind":"stored","number":2,"blocks":[{"kind":"code","text":"x=1","attrs":{"stored":"macro"}},{"kind":"paragraph","text":"no kind"},{"kind":"paragraph","text":"f","attrs":{"stored":"field_code"}}]}]}`,
		// A table continued over pages, with the same columns and not.
		`{"parts":[{"kind":"sheet","number":1,"blocks":[{"kind":"table","table":{"header_rows":1,"rows":[["a|b","c\nd"],["e\tf","g"]]}}]},{"kind":"sheet","number":2,"blocks":[{"kind":"table","continued":true,"table":{"rows":[["h","i"]]}},{"kind":"table","continued":true,"table":{"rows":[["j"]]}}]},{"kind":"sheet","number":3,"blocks":[{"kind":"table","continued":true,"table":{"rows":[["k"]]}}]}]}`,
		// List items over pages; a quote continued; furniture between.
		`{"parts":[{"kind":"page","number":1,"blocks":[{"kind":"list_item","level":2,"text":"a\nb"},{"kind":"footer","text":"1"}]},{"kind":"page","number":2,"blocks":[{"kind":"header","text":"head"},{"kind":"list_item","level":2,"text":"c","continued":true},{"kind":"quote","level":1,"text":"q"}]},{"kind":"page","number":3,"blocks":[{"kind":"quote","level":1,"text":"r","continued":true},{"kind":"heading","level":9,"marker":"2.3","text":"h"}]}]}`,
		// Parts and passages excluded by display, around a continued block.
		`{"parts":[{"kind":"page","number":1,"blocks":[{"kind":"paragraph","text":"Shown. Hidden.","display":"hidden","spans":[{"start":7,"end":14,"display":"hidden"}]},{"kind":"footnote","marker":"1","text":"n"}]},{"kind":"page","number":2,"display":"hidden","blocks":[{"kind":"paragraph","text":"off"}]},{"kind":"page","number":3,"blocks":[{"kind":"paragraph","text":"on","continued":true,"display":"no_ink"},{"kind":"paragraph","text":"after","loc":{"path":"p q","offset":0,"length":5}}]}]}`,
		// Links; an image; children nested, nil and listed.
		`{"parts":[{"kind":"sheet","blocks":[{"kind":"paragraph","text":"see here","spans":[{"start":4,"end":8,"href":"https://x/(y)"}]},{"kind":"image","text":"alt [1]","image":{"id":"i 1"}}]}],"children":[{"source":{"name":"c.pdf"},"parts":[{"kind":"page","blocks":[{"kind":"paragraph","text":"child"},{"kind":"footnote","marker":"1","text":"held"}]}],"children":[null,{"source":{"format":"png"}}]},null,{"source":{"name":"tool.exe"}},{"source":{"format":"txt"},"parts":[{"kind":"page","blocks":[{"kind":"paragraph","text":"next","continued":true}]}]}],"warnings":[{"code":"input.repaired","severity":"info","message":"m"}]}`,
		// FuzzDocumentJSON's seeds, one level changed to one a Level holds.
		`{"schema_version":"0.2","parts":[{"kind":"page","blocks":[{"kind":"table","table":{"header_rows":4,"rows":[["a","b"],["c"]],"merges":[{"row":5,"col":9,"row_span":3,"col_span":-2}],"cells":[{"row":7,"col":1,"href":"x"}],"display":[{"row":3,"col":3}]}}]}]}`,
		`{"parts":[{"kind":"body","blocks":[{"kind":"list_item","level":7,"text":"a","spans":[{"start":5,"end":2}]},{"kind":"heading","level":99,"text":"h"}]}]}`,
		`{"parts":[{"kind":"page","number":1,"blocks":[{"kind":"paragraph","text":"a","loc":{"bbox":{"x0":1,"y0":2,"x1":3,"y1":4},"anchor":"x -- ]\u0000","offset":0,"length":1}},{"kind":"footnote","text":"n","loc":{"path":"p q"}}]},{"kind":"page","number":2,"blocks":[{"kind":"paragraph","text":"b","continued":true,"loc":{"chars":3}}]}]}`,
		`{"outline":[{"title":"t","level":-1,"part":99}],"children":[null,{"parts":[{"kind":"sheet","blocks":[{"kind":"paragraph","text":"c","spans":[{"start":-1,"end":99,"href":"h"}]}]}]}]}`,
	}
	var nested *Document
	for _, seed := range seeds {
		var d Document
		if err := json.Unmarshal([]byte(seed), &d); err != nil {
			t.Fatal(err)
		}
		docs = append(docs, &d)
		if strings.Contains(seed, "tool.exe") {
			nested = &d
		}
	}
	// Each child of sample() and of the document of children, separated:
	// each begins with the line that names it.
	for _, d := range []*Document{sample(), nested} {
		docs = append(docs, d.Separate()...)
	}
	return docs
}

// TestPartWriterEveryOption: every document above, rendered a part at a
// time with every combination of the options, is what WriteMarkdown and
// WriteText write, through every kind of writer; and written by a
// JSONWriter, what AppendJSON writes.
func TestPartWriterEveryOption(t *testing.T) {
	docs := partWriterDocs(t)
	for _, d := range docs {
		checkByParts(t, d, nil)
		for flags := range 1 << 5 {
			for _, kinds := range [][]string{nil, {StoredMacro, StoredFieldCode}} {
				for _, exclude := range []Display{0, DisplayHidden, DisplayAny} {
					checkByParts(t, d, &RenderOptions{
						Furniture:      flags&1 != 0,
						Stored:         flags&2 != 0,
						PartMarkers:    flags&4 != 0,
						LocMarkers:     flags&8 != 0,
						Children:       flags&16 != 0,
						StoredKinds:    kinds,
						ExcludeDisplay: exclude,
					})
				}
			}
		}
		for _, o := range jsonCases {
			checkJSONByParts(t, d, o)
		}
	}
}

// TestPartWriterOrder: nothing is written before the first call; a call
// out of order, or after Close, is an error and writes nothing.
func TestPartWriterOrder(t *testing.T) {
	d := sample()
	child := d.Separate()[1]
	for _, open := range []func(io.Writer) PartWriter{
		func(w io.Writer) PartWriter { return NewMarkdownRenderer(w, child, nil) },
		func(w io.Writer) PartWriter { return NewTextRenderer(w, child, nil) },
		func(w io.Writer) PartWriter { return NewJSONWriter(w, d, nil) },
	} {
		var out bytes.Buffer
		pw := open(&out)
		if out.Len() != 0 {
			t.Fatalf("%T: written when opened: %q", pw, out.String())
		}
		if err := pw.WritePart(&d.Parts[0]); err != nil || out.Len() == 0 {
			t.Fatalf("%T: first part: %v, %d bytes", pw, err, out.Len())
		}
		if err := pw.WriteWarnings(d.Warnings); err != nil {
			t.Fatal(err)
		}
		n := out.Len()
		if err := pw.WritePart(&d.Parts[1]); !errors.Is(err, errWriterOrder) {
			t.Errorf("%T: a part after the warnings: %v", pw, err)
		}
		if err := pw.WriteChildren(d.Children); !errors.Is(err, errWriterOrder) {
			t.Errorf("%T: children after the warnings: %v", pw, err)
		}
		if out.Len() != n {
			t.Errorf("%T: written out of order: %q", pw, out.String()[n:])
		}
		if err := pw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := pw.Close(); !errors.Is(err, errWriterClosed) {
			t.Errorf("%T: Close twice: %v", pw, err)
		}
		if err := pw.WriteWarnings(nil); !errors.Is(err, errWriterClosed) {
			t.Errorf("%T: after Close: %v", pw, err)
		}
	}
	// A child written as a document of its own, with no part: the line
	// that names it, at Close.
	var sb strings.Builder
	empty := *child
	empty.Parts = nil
	r := NewTextRenderer(&sb, &empty, nil)
	if sb.Len() != 0 {
		t.Fatal("written when opened")
	}
	r.Close()
	if want := empty.Text(); sb.String() != want || want == "" {
		t.Errorf("no part: %q, want %q", sb.String(), want)
	}
}

// writes records the size of each write.
type writes struct {
	bytes.Buffer
	sizes []int
}

func (w *writes) Write(p []byte) (int, error) {
	w.sizes = append(w.sizes, len(p))
	return w.Buffer.Write(p)
}

// TestJSONWriterHoldsLittle: a table of a part is passed on a few rows at
// a time, and nothing is held back once a call returns.
func TestJSONWriterHoldsLittle(t *testing.T) {
	rows := make([][]string, 20000)
	for i := range rows {
		rows[i] = []string{"cell", strings.Repeat("x", i%50)}
	}
	p := Part{Kind: PartSheet, Number: 1, Blocks: []Block{{Kind: KindTable, Table: &Table{Rows: rows}}}}
	d := New("xlsx")
	d.Parts = []Part{p}
	var w writes
	jw := NewJSONWriter(&w, d, &JSONOptions{Indent: "  "})
	if err := jw.WritePart(&p); err != nil {
		t.Fatal(err)
	}
	if len(w.sizes) < 10 {
		t.Errorf("a part of %d bytes passed on in %d writes", w.Len(), len(w.sizes))
	}
	for _, n := range w.sizes {
		if n > 2*jsonFlushAt {
			t.Errorf("a write of %d bytes", n)
		}
	}
	want, _ := d.AppendJSON(nil, &JSONOptions{Indent: "  "})
	if !bytes.HasPrefix(want, w.Bytes()) || w.Len() < len(want)-10 {
		t.Errorf("after WritePart, %d of %d bytes passed on", w.Len(), len(want))
	}
	jw.Close()
	if !bytes.Equal(w.Bytes(), append(want, '\n')) {
		t.Error("the document differs")
	}
}

// TestPartWriterWriteError: an error in writing is returned, by the call
// that meets it or a later one.
func TestPartWriterWriteError(t *testing.T) {
	d := sample()
	for _, pw := range []PartWriter{
		NewMarkdownRenderer(failing{}, d, nil),
		NewTextRenderer(failing{}, d, nil),
		NewJSONWriter(failing{}, d, nil),
	} {
		if err := writeByParts(pw, d); err == nil {
			t.Errorf("%T: no error", pw)
		}
	}
	// An error in encoding the head is returned by the first call, and
	// nothing is written.
	bad := sample()
	bad.Metadata.Created = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	jw := NewJSONWriter(&out, bad, nil)
	if err := jw.WritePart(&bad.Parts[0]); err == nil || out.Len() != 0 {
		t.Errorf("a time past 9999: %v, %q written", err, out.String())
	}
	if err := jw.Close(); err == nil || out.Len() != 0 {
		t.Errorf("Close after an error: %v, %q written", err, out.String())
	}
}

// TestJSONWriterParts: parts written by a JSONWriter, one at a time, are
// what encoding/json writes for them in a document, whatever the cells
// hold (escapes, text that is not UTF-8, the names of the fields), with
// rows and tables that are empty or absent, and with a cell longer than
// what the writer holds before passing it on. (The parts of the test the
// ooxml and msbin commands had for the writer they each carried.)
func TestJSONWriterParts(t *testing.T) {
	rows := [][]string{
		{"plain", "with \"quotes\"", `a\b`, "two\nlines", "a\ttab"},
		{"café", "日本語", "line\u2028separator", "paragraph\u2029separator", "<b>&amp;</b>"},
		{"not \xff UTF-8", "\x01control", "", "\"rows\": []", `"blocks":[]`},
		{strings.Repeat("long \"cell\" \xff ", 6000), "after"},
		nil,
		{},
		{"one"},
	}
	d := New("xlsx")
	d.Parts = []Part{
		{Kind: PartSheet, Number: 1, Name: `"blocks": []`, Blocks: []Block{
			{Kind: KindParagraph, Text: "before\n      \"rows\": []\n    \"blocks\": []", Attrs: map[string]string{"rows": "[]"}},
			{Kind: KindTable, Table: &Table{Rows: rows, HeaderRows: 1, Merges: []Merge{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2}},
				Cells: []CellDetail{{Row: 0, Col: 1, Formula: "=A1"}}}, Loc: Location{Range: "A1:E6"}},
			{Kind: KindTable, Table: &Table{Rows: [][]string{}}},
			{Kind: KindTable, Table: &Table{}},
			{Kind: KindTable, Table: &Table{Rows: [][]string{{"x"}}}, Display: DisplayHidden},
		}, Warnings: []Warning{{Code: "part.no_text", Severity: SeverityInfo, Message: `"blocks": []`}}},
		{Kind: PartBody, Number: 2, Blocks: []Block{}},
		{Kind: PartBody, Number: 3},
		{Kind: PartSlide, Number: 4, Width: 720, Height: 540, Blocks: []Block{{Kind: KindHeading, Level: 1, Text: "A title"}}},
	}
	checkJSON(t, d)
}
