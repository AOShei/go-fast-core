package gofastcore

import (
	"strings"
	"testing"
)

// A paragraph's marker, the label a reader sees in front of it, is
// written in front of its text in both renderers; a continued piece has
// none of its own; in Markdown the line is escaped whole, so "1." does
// not start a list; an image keeps none.
func TestParagraphMarker(t *testing.T) {
	d := New("test")
	p := Part{Kind: PartPage, Number: 1}
	p.Blocks = []Block{
		{Kind: KindParagraph, Marker: "À savoir", Text: "Le vote se fait\nen personne."},
		{Kind: KindParagraph, Marker: "1.", Text: "Un paragraphe numéroté."},
		{Kind: KindQuote, Level: 1, Marker: "Attention", Text: "Cité."},
		{Kind: KindImage, Marker: "x", Text: "alt", Image: &Image{ID: "a.png"}},
		{Kind: KindParagraph, Marker: "Article 3", Text: "Premier"},
	}
	p.Finish()
	q := Part{Kind: PartPage, Number: 2}
	q.Blocks = []Block{{Kind: KindParagraph, Marker: "Article 3", Text: "suite", Continued: true}}
	q.Finish()
	d.Parts = append(d.Parts, p, q)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	text := d.Text()
	for _, want := range []string{"À savoir Le vote se fait\nen personne.", "1. Un paragraphe numéroté.", "Attention Cité.", "Article 3 Premier suite"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "x alt") || strings.Count(text, "Article 3") != 1 {
		t.Errorf("text:\n%s", text)
	}
	md := d.Markdown()
	for _, want := range []string{"À savoir Le vote se fait\nen personne.", `1\. Un paragraphe numéroté.`, "> Attention Cité.", "![alt](a.png)"} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
}

// A formula's marker is its number: after it in text; in Markdown inside
// a LaTeX display as \tag*, else on the line after the display; a
// continued piece has none of its own.
func TestFormulaMarker(t *testing.T) {
	d := New("test")
	p := Part{Kind: PartPage, Number: 1}
	p.Blocks = []Block{
		{Kind: KindFormula, Marker: "(1)", Text: `x^2+y^2`, Attrs: map[string]string{AttrNotation: NotationLaTeX}},
		{Kind: KindFormula, Marker: "(2)", Text: "yij=xij+eij", Attrs: map[string]string{AttrNotation: NotationPlain}},
		{Kind: KindFormula, Marker: "{3}", Text: `a+b`, Attrs: map[string]string{AttrNotation: NotationLaTeX}},
		{Kind: KindFormula, Text: "no number", Attrs: map[string]string{AttrNotation: NotationPlain}},
	}
	p.Finish()
	d.Parts = append(d.Parts, p)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	text := d.Text()
	for _, want := range []string{"x^2+y^2 (1)", "yij=xij+eij (2)", "a+b {3}", "no number"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	md := d.Markdown()
	for _, want := range []string{"$$\nx^2+y^2 \\tag*{(1)}\n$$", "$$\nyij=xij+eij\n$$\n(2)", "$$\na+b\n$$\n{3}", "$$\nno number\n$$"} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
}
