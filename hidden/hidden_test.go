package hidden

import (
	"reflect"
	"testing"

	"github.com/AOShei/go-fast-core"
)

var nbsp = string(rune(0xA0))

func TestSettle(t *testing.T) {
	h := gofastcore.DisplayHidden
	sp := func(start, end int, d gofastcore.Display, st gofastcore.Style) gofastcore.Span {
		return gofastcore.Span{Start: start, End: end, Display: d, Style: st}
	}
	for _, c := range []struct {
		name    string
		text    string
		in      []gofastcore.Span
		want    []gofastcore.Span
		display gofastcore.Display
	}{
		{"one span over all", "ab", []gofastcore.Span{sp(0, 2, h, 0)}, nil, h},
		{"two spans, a space between", "a b", []gofastcore.Span{sp(0, 1, h, 0), sp(2, 3, h, 0)}, nil, h},
		{"a letter outside", "abc", []gofastcore.Span{sp(0, 2, h, 0)}, []gofastcore.Span{sp(0, 2, h, 0)}, h},
		// A builder records spans as they close: the inner one first.
		{"nested, the inner first, at the same start", "ab", []gofastcore.Span{sp(0, 1, h, gofastcore.StyleBold), sp(0, 2, h, 0)},
			[]gofastcore.Span{sp(0, 1, 0, gofastcore.StyleBold)}, h},
		{"crossing", "abc", []gofastcore.Span{sp(0, 2, h, 0), sp(1, 3, h, gofastcore.StyleBold)},
			[]gofastcore.Span{sp(1, 3, 0, gofastcore.StyleBold)}, h},
		{"out of order, a gap", "abcd", []gofastcore.Span{sp(2, 4, h, 0), sp(0, 1, h, 0)},
			[]gofastcore.Span{sp(2, 4, h, 0), sp(0, 1, h, 0)}, h},
		{"out of order, no gap", "abcd", []gofastcore.Span{sp(2, 4, h, 0), sp(0, 2, h, 0)}, nil, h},
		// White space at a span's ends is not the span's, no-break spaces
		// included; a span of white space only is dropped, its reasons
		// with it.
		{"white at the ends", "a b" + nbsp + "c", []gofastcore.Span{sp(1, 3, 0, gofastcore.StyleBold), sp(3, 6, 0, gofastcore.StyleItalic)},
			[]gofastcore.Span{sp(2, 3, 0, gofastcore.StyleBold), sp(5, 6, 0, gofastcore.StyleItalic)}, 0},
		{"white only", "a" + nbsp + "b", []gofastcore.Span{sp(1, 3, h, 0)}, nil, 0},
		{"hidden but the space after", "ab c", []gofastcore.Span{sp(0, 3, h, 0)}, []gofastcore.Span{sp(0, 2, h, 0)}, h},
	} {
		got, display := Settle(c.in, 0, len(c.text), []byte(c.text))
		if !reflect.DeepEqual(got, c.want) || display != c.display {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, display, c.want, c.display)
		}
	}
}
