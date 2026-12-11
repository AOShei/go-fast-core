package gofastcore

import (
	"flag"
	"io"
	"strings"
	"testing"
)

// Separate gives the document and each child, at any depth, in the order
// the renderers write them, each without children and with its place:
// its path among the children, its parent's name, and what its extractor
// said of where it stands. The tree given is not changed.
func TestSeparate(t *testing.T) {
	grand := New("png")
	grand.Source.Name = "pic.png"
	inner := New("docx")
	inner.Source = Source{Format: "docx", Name: "a.docx", Origin: &ChildPlace{Part: 1, Loc: Location{Path: "word/embeddings/x.bin"}}}
	inner.Children = []*Document{grand}
	other := New("pdf")
	other.Source.Name = "b.pdf"
	top := New("eml")
	top.Source.Name = "m.eml"
	top.Children = []*Document{inner, nil, other}

	got := top.Separate()
	var names, paths, parents []string
	for _, d := range got {
		names = append(names, d.Source.Name)
		if d.Children != nil {
			t.Errorf("%s still has children", d.Source.Name)
		}
		if o := d.Source.Origin; o != nil {
			paths, parents = append(paths, o.Path), append(parents, o.Parent)
		}
	}
	if strings.Join(names, " ") != "m.eml a.docx pic.png b.pdf" || strings.Join(paths, " ") != "1 1.1 3" ||
		strings.Join(parents, " ") != "m.eml a.docx m.eml" {
		t.Errorf("names %v, paths %v, parents %v", names, paths, parents)
	}
	if o := got[1].Source.Origin; o.Part != 1 || o.Loc.Path != "word/embeddings/x.bin" {
		t.Errorf("the extractor's place is lost: %+v", o)
	}
	if inner.Source.Origin.Path != "" || len(top.Children) != 3 || inner.Children[0] != grand || grand.Source.Origin != nil {
		t.Error("the tree given was changed")
	}
	for _, d := range got {
		d.Parts = []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "x"}}}}
		if err := d.Validate(); err != nil {
			t.Error(err)
		}
	}
}

// -children takes true (alone too), false and separate.
func TestChildrenFlag(t *testing.T) {
	for _, c := range []struct {
		args      []string
		children  bool
		separate  bool
		wantError bool
	}{
		{nil, true, false, false},
		{[]string{"-children"}, true, false, false},
		{[]string{"-children=false"}, false, false, false},
		{[]string{"-children=separate"}, false, true, false},
		{[]string{"-children=maybe"}, false, false, true},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		f := AddRenderFlags(fs)
		err := fs.Parse(c.args)
		if (err != nil) != c.wantError {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		if err != nil {
			continue
		}
		var o RenderOptions
		f.Apply(&o)
		if o.Children != c.children || f.Separate() != c.separate {
			t.Errorf("%v: children %v separate %v", c.args, o.Children, f.Separate())
		}
	}
}

// The new places are checked as the others: not negative, text clean.
// (Chars and CharsLength are unsigned: a negative one cannot be made.)
func TestValidateNewPlaces(t *testing.T) {
	for _, l := range []Location{{Page: -1}, {Path: "a\x00b"}, {Element: "a\x00b"}} {
		d := New("docx")
		d.Parts = []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "x", Loc: l}}}}
		if d.Validate() == nil {
			t.Errorf("%+v is accepted", l)
		}
	}
	d := New("png")
	d.Source.Origin = &ChildPlace{Part: -1}
	if d.Validate() == nil {
		t.Error("a negative origin part is accepted")
	}
}

// A child written as a document of its own begins with the line that
// names it and its parent, as it would stand after its parent's parts.
func TestSeparateRender(t *testing.T) {
	child := New("pdf")
	child.Source.Name = "r.pdf"
	child.Parts = []Part{{Kind: PartPage, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "Inside."}}}}
	top := New("eml")
	top.Source.Name = "m.eml"
	top.Parts = []Part{{Kind: PartMessage, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "Hello."}}}}
	top.Children = []*Document{child}
	docs := top.Separate()
	if got := docs[1].Markdown(); !strings.HasPrefix(got, "<!-- child 1: r.pdf in m.eml -->") || !strings.Contains(got, "Inside.") {
		t.Errorf("markdown %q", got)
	}
	if got := docs[1].Text(); !strings.HasPrefix(got, "[child 1: r.pdf in m.eml]") {
		t.Errorf("text %q", got)
	}
	if got := docs[0].Markdown(); strings.Contains(got, "child") {
		t.Errorf("the parent names a child: %q", got)
	}
}

// A child listed without content, separated, is valid as it was nested:
// it says why it has no parts.
func TestSeparateListedChild(t *testing.T) {
	stub := New("")
	stub.Source.Name = "a.bin"
	stub.Warn(SeverityWarning, WarnChildNotExtracted, "no child extractor supplied")
	top := New("pdf")
	top.Parts = []Part{{Kind: PartPage, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "x"}}}}
	top.Children = []*Document{stub}
	if err := top.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, d := range top.Separate() {
		if err := d.Validate(); err != nil {
			t.Errorf("%q: %v", d.Source.Name, err)
		}
	}
}
