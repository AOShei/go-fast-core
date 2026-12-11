package blocktext

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// KeepStated keeps the white space a file states at a block's ends (Keep
// mode, AppendClean, line breaks) and trims what collapsing made: the
// text of a spreadsheet cell, as OpenDocument writes "  au bord  " with
// text:s for its spaces.
func TestKeepStated(t *testing.T) {
	type op struct {
		s string
		m Mode
	}
	for _, c := range []struct {
		name string
		ops  []op
		br   int // a LineBreak after this many ops, if > 0
		want string
	}{
		{"stated spaces at both ends", []op{{"  ", Keep}, {"au bord", Collapse}, {"  ", Keep}}, 0, "  au bord  "},
		{"collapsed spaces at the ends", []op{{"  au bord  ", Collapse}}, 0, "au bord"},
		{"a space before a stated one", []op{{"a ", Collapse}, {" ", Keep}}, 0, "a  "},
		{"collapsed after stated at the end", []op{{"a", Collapse}, {" ", Keep}, {" ", Collapse}}, 0, "a "},
		{"stated only", []op{{"   ", Keep}}, 0, "   "},
		{"collapsed only", []op{{"   ", Collapse}}, 0, ""},
		{"a tab stated", []op{{"\t", Keep}, {"x", Collapse}}, 0, "\tx"},
		{"line ends kept in pre-line", []op{{"x\n", KeepLineEnds}}, 0, "x\n"},
		{"a line break at the end", []op{{"x", Collapse}}, 1, "x\n"},
		{"a no-break space is text", []op{{"x\u00a0", Collapse}}, 0, "x\u00a0"},
	} {
		b := Builder{KeepIndent: true, KeepStated: true}
		for i, o := range c.ops {
			b.AppendString(o.s, o.m)
			if c.br == i+1 {
				b.LineBreak()
			}
		}
		if text, _, _ := b.Finish(); text != c.want {
			t.Errorf("%s: %q, want %q", c.name, text, c.want)
		}
	}
	// Without KeepIndent, the start is trimmed as ever.
	b := Builder{KeepStated: true}
	b.AppendString("  ", Keep)
	b.AppendString("x", Collapse)
	b.AppendString("  ", Keep)
	if text, _, _ := b.Finish(); text != "x  " {
		t.Errorf("KeepStated alone: %q", text)
	}
}

// A link over a cell's text and its stated spaces covers the text alone,
// as every span with a style or a link does; the next block starts clean.
func TestKeepStatedSpans(t *testing.T) {
	b := Builder{KeepIndent: true, KeepStated: true}
	h := b.Open(gofastcore.Span{Href: "x"})
	b.AppendString(" ", Keep)
	b.AppendString("au bord", Collapse)
	b.AppendString(" ", Keep)
	b.Close(h)
	b.AppendString(" ", Collapse)
	text, spans, _ := b.Finish()
	if text != " au bord " || !reflect.DeepEqual(spans, []gofastcore.Span{{Start: 1, End: 8, Href: "x"}}) {
		t.Errorf("%q %+v", text, spans)
	}
	b.AppendString(" next ", Collapse)
	if text, _, _ := b.Finish(); text != "next" {
		t.Errorf("next block %q", text)
	}
}

func TestLinesKeepEnds(t *testing.T) {
	l := Lines{KeepEnds: true}
	l.Add("", "  one", nil, 0)
	l.Add("", "two ", nil, 0)
	if text, _, _ := l.Finish(); text != "  one\ntwo " {
		t.Errorf("%q", text)
	}
	var m Lines
	m.Add("", "  one", nil, 0)
	if text, _, _ := m.Finish(); text != "one" {
		t.Errorf("without KeepEnds: %q", text)
	}
}
