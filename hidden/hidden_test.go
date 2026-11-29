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
		// White space at the ends of a style or link is not its, no-break
		// spaces included; display reasons keep what they cover, white
		// space included, and a style or link with them over white
		// space at its ends becomes a span of its own.
		{"white at the ends", "a b" + nbsp + "c", []gofastcore.Span{sp(1, 3, 0, gofastcore.StyleBold), sp(3, 6, 0, gofastcore.StyleItalic)},
			[]gofastcore.Span{sp(2, 3, 0, gofastcore.StyleBold), sp(5, 6, 0, gofastcore.StyleItalic)}, 0},
		{"style white only", "a" + nbsp + "b", []gofastcore.Span{sp(1, 3, 0, gofastcore.StyleBold)}, nil, 0},
		{"hidden white only", "a" + nbsp + "b", []gofastcore.Span{sp(1, 3, h, 0)}, []gofastcore.Span{sp(1, 3, h, 0)}, h},
		{"hidden with the space after", "ab c", []gofastcore.Span{sp(0, 3, h, 0)}, []gofastcore.Span{sp(0, 3, h, 0)}, h},
		{"hidden and bold with the space before", "a bc", []gofastcore.Span{sp(1, 3, h, gofastcore.StyleBold)},
			[]gofastcore.Span{sp(1, 3, h, 0), sp(2, 3, 0, gofastcore.StyleBold)}, h},
		{"hidden and bold, no white space", "abc", []gofastcore.Span{sp(1, 2, h, gofastcore.StyleBold)},
			[]gofastcore.Span{sp(1, 2, h, gofastcore.StyleBold)}, h},
	} {
		got, display := Settle(c.in, 0, len(c.text), []byte(c.text))
		if !reflect.DeepEqual(got, c.want) || display != c.display {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, display, c.want, c.display)
		}
	}
}
