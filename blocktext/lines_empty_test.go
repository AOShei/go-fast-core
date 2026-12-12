package blocktext

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// With KeepEnds a cell's text is what the cell holds: its empty
// paragraphs are empty lines, at the ends and between two (CORE-R4).
// Without it, a line with neither label nor text is left out, as before.
func TestLinesKeepEndsEmptyLines(t *testing.T) {
	for _, c := range []struct {
		lines      []string
		kept, trim string
	}{
		{[]string{"", "x"}, "\nx", "x"},
		{[]string{"a", "", "b"}, "a\n\nb", "a\nb"},
		{[]string{"a", ""}, "a\n", "a"},
		{[]string{"Total", "", "", "HT"}, "Total\n\n\nHT", "Total\nHT"},
		{[]string{"", ""}, "\n", ""},
		{[]string{""}, "", ""},
	} {
		for _, keep := range []bool{true, false} {
			l := Lines{KeepEnds: keep}
			for _, s := range c.lines {
				l.Add("", s, nil, 0)
			}
			want := c.trim
			if keep {
				want = c.kept
			}
			if got, _, _ := l.Finish(); got != want {
				t.Errorf("%q KeepEnds %v: %q, want %q", c.lines, keep, got, want)
			}
		}
	}
	// An empty line hidden whole takes its line break, so that taking
	// the spans out leaves the text shown.
	l := Lines{KeepEnds: true}
	l.Add("", "a", nil, 0)
	l.Add("", "", nil, gofastcore.DisplayHidden)
	l.Add("", "b", nil, 0)
	text, spans, display := l.Finish()
	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
	if text != "a\n\nb" || b.DisplayedText(gofastcore.DisplayHidden) != "a\nb" {
		t.Errorf("%q %+v: shown %q", text, spans, b.DisplayedText(gofastcore.DisplayHidden))
	}
	// Ready for the next block.
	l.Add("", "c", nil, 0)
	if text, _, _ := l.Finish(); text != "c" {
		t.Errorf("next: %q", text)
	}
}
