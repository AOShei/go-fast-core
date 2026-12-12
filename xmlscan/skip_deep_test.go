package xmlscan

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

// An element Skip passes over that has elements nested past MaxDepth
// inside does not end the scan, without FlattenDeep too: nothing inside is
// given, so nothing is cut and nothing is counted. Read token by token
// (with a Resolver) as passed over in one go. Outside Skip, such an
// element is still ErrDepth.
func TestSkipPastMaxDepth(t *testing.T) {
	in := "<r><skipme>" + strings.Repeat("<a>", 10) + "x" + strings.Repeat("</a>", 10) + "<b/></skipme><p>t</p></r>"
	keep := func([]byte) ([]byte, Resolution) { return nil, Keep }
	for _, o := range []Options{{MaxDepth: 4}, {MaxDepth: 4, Resolve: keep}, {MaxDepth: 4, Spans: true}} {
		for step := range 3 {
			var s *Scanner
			switch step {
			case 0:
				s = NewBytes([]byte(in), &o)
			case 1:
				s = New(iotest.OneByteReader(strings.NewReader(in)), &o)
			default:
				s = New(iotest.HalfReader(strings.NewReader(in)), &o)
			}
			var got []string
			for k := s.Next(); k != EOF; k = s.Next() {
				switch {
				case k == Start && string(s.Local()) == "skipme":
					s.Skip()
				case k == Start:
					got = append(got, "<"+string(s.Local())+">")
				case k == Text:
					got = append(got, string(s.Text()))
				}
			}
			if s.Err() != nil || strings.Join(got, "") != "<r><p>t" || s.Stats != (Stats{}) {
				t.Errorf("%+v step %d: err %v, read %q, stats %+v", o, step, s.Err(), got, s.Stats)
			}
		}
	}
	// Not skipped: the bound is an error, as before.
	s := NewBytes([]byte(in), &Options{MaxDepth: 4})
	for s.Next() != EOF {
	}
	if !errors.Is(s.Err(), ErrDepth) {
		t.Errorf("read through: %v", s.Err())
	}
}
