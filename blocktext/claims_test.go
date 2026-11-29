package blocktext

import (
	"reflect"
	"testing"

	"github.com/AOShei/go-fast-core"
)

// Each line end in each mode, as Mode says: a line feed in Keep, a space
// in Collapse, a LineBreak in KeepLineEnds but for the form feed, which
// CSS collapses.
func TestLineEnds(t *testing.T) {
	for _, c := range []struct {
		end       string
		lineEnds  string // in KeepLineEnds
		collapsed string
	}{
		{"\n", "a\nbc", "a bc"},
		{"\r", "a\nbc", "a bc"},
		{"\r\n", "a\nbc", "a bc"},
		{"\v", "a\nbc", "a bc"},
		{"\f", "a bc", "a bc"},
		{string(rune(0x85)), "a\nbc", "a bc"},
		{string(rune(0x2028)), "a\nbc", "a bc"},
		{string(rune(0x2029)), "a\nbc", "a bc"},
	} {
		for m, want := range map[Mode]string{Keep: "a\nbc", KeepLineEnds: c.lineEnds, Collapse: c.collapsed} {
			var b Builder
			b.AppendString("a"+c.end+"b", m)
			b.AppendString("c", m)
			if text, _, _ := b.Finish(); text != want {
				t.Errorf("%q in mode %d: %q, want %q", c.end, m, text, want)
			}
		}
	}
}

// Reset forgets the text and the spans open, and keeps Removed; Empty is
// true until text is written, white space held back not counted.
func TestResetEmpty(t *testing.T) {
	var b Builder
	if !b.Empty() {
		t.Error("a new builder is not Empty")
	}
	b.AppendString("  ", Keep)
	if !b.Empty() {
		t.Error("white space held back counts as text")
	}
	b.Open(bold)
	b.AppendString("x\x01", Keep)
	if b.Empty() {
		t.Error("Empty after text")
	}
	b.Reset()
	if !b.Empty() || b.Removed != 1 {
		t.Errorf("after Reset: Empty %v, Removed %d, want true and 1", b.Empty(), b.Removed)
	}
	b.AppendString("y", Keep)
	if text, spans, _ := b.Finish(); text != "y" || spans != nil {
		t.Errorf("after Reset: %q %+v, want %q and no span", text, spans, "y")
	}
	if !b.Empty() {
		t.Error("not Empty after Finish")
	}
}

// Closing a span twice closes it once.
func TestCloseTwice(t *testing.T) {
	var b Builder
	h := b.Open(bold)
	b.AppendString("a", Collapse)
	b.Close(h)
	b.Close(h)
	b.AppendString(" b", Collapse)
	if _, spans, _ := b.Finish(); !reflect.DeepEqual(spans, []gofastcore.Span{span(0, 1, bold)}) {
		t.Errorf("spans %+v", spans)
	}
}

// CutPoint never cuts at a no-break space: "no-break" means that.
func TestCutPointNoBreak(t *testing.T) {
	var b Builder
	b.AppendString("aaaa"+nbsp+"bbbb", Collapse)
	if at := b.CutPoint(8); at != 8 {
		t.Errorf("CutPoint(8) = %d, want 8 (not 4, at the no-break space)", at)
	}
}

// Closing a span forgotten by Reset does nothing.
func TestCloseAfterReset(t *testing.T) {
	var b Builder
	h := b.Open(bold)
	b.Reset()
	b.Close(h)
	b.AppendString("a", Keep)
	if _, spans, _ := b.Finish(); spans != nil {
		t.Errorf("spans %+v", spans)
	}
}
