package xmlscan

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// A namespace declaration past MaxAttrs is bound: the names inside the
// element mean what the file says, and no false repair is counted. The
// declaration is not given as an attribute, and is counted in AttrsCut
// (CORE-R5).
func TestDeclarationPastMaxAttrsIsBound(t *testing.T) {
	for _, in := range []string{
		`<r a1="" a2="" xmlns:p="urn:a"><p:x p:k="v">kept</p:x></r>`,
		`<r a1="" a2="" xmlns="urn:a"><x>kept</x></r>`,
		`<r a1="" a2="" a3='' xmlns:p='urn:a' a4=""><p:x>kept</p:x></r>`,
	} {
		for _, recover := range []bool{false, true} {
			s := NewBytes([]byte(in), &Options{MaxAttrs: 2, Recover: recover, Spaces: testSpaces})
			var x Space
			attrs := -1
			for k := s.Next(); k != EOF; k = s.Next() {
				if k == Start && string(s.Local()) == "x" {
					x = s.Space()
				}
				if k == Start && string(s.Local()) == "r" {
					attrs = s.NumAttr()
				}
			}
			if s.Err() != nil || x != nsA || attrs != 2 {
				t.Errorf("%s recover=%v: err %v, x in %v, r has %d attributes", in, recover, s.Err(), x, attrs)
			}
			if s.Stats.Malformed.Total() != 0 || s.Stats.Repairs != 0 {
				t.Errorf("%s recover=%v: %s, %d repairs", in, recover, s.Stats.Malformed.Message(), s.Stats.Repairs)
			}
			if want := strings.Count(in[:strings.Index(in, ">")], "=") - 2; s.Stats.AttrsCut != want {
				t.Errorf("%s recover=%v: AttrsCut %d, want %d", in, recover, s.Stats.AttrsCut, want)
			}
		}
	}
}

// The duplicate-attribute check looks at about one pair per attribute,
// however its names fall: 1,024 attributes whose names share their length
// and last byte made it look at every pair (CORE-R6).
func TestDuplicateAttrsLinear(t *testing.T) {
	for _, c := range []struct {
		name string
		attr func(i int) string
		dups int
	}{
		{"same length and last byte", func(i int) string { return fmt.Sprintf(` a%04dx=""`, i) }, 0},
		{"long common prefix", func(i int) string { return fmt.Sprintf(` %s%04dx=""`, strings.Repeat("a", 64), i) }, 0},
		{"every name twice", func(i int) string { return fmt.Sprintf(` a%04dx=""`, i/2) }, 512},
		{"one name", func(int) string { return ` a=""` }, 1023},
		{"prefixes of one namespace", func(i int) string { return fmt.Sprintf(` p%d:a%04dx=""`, i%2, i/2) }, 512},
	} {
		var tag strings.Builder
		tag.WriteString(`<e xmlns:p0="urn:a" xmlns:p1="urn:a"`)
		for i := range 1024 {
			tag.WriteString(c.attr(i))
		}
		tag.WriteString("/>")
		s := NewBytes([]byte("<r>"+tag.String()+"</r>"), &Options{MaxAttrs: 2048})
		for k := s.Next(); k != EOF; k = s.Next() {
		}
		if got := s.Stats.Malformed[RuleDuplicateAttr]; got != c.dups {
			t.Errorf("%s: %d duplicates, want %d", c.name, got, c.dups)
		}
		if s.dupLooks > 4*1026 {
			t.Errorf("%s: %d pairs looked at for 1,026 attributes", c.name, s.dupLooks)
		}
	}
}

// Skip counts nothing of what it passes over, cuts included: an element
// nested past MaxDepth, a processing instruction past MaxTokenBytes
// (CORE-R11).
func TestSkipCountsNoCut(t *testing.T) {
	for _, c := range []struct {
		in string
		o  Options
	}{
		{`<r><skipme><a><b><c><d>x</d></c></b></a></skipme><p>t</p></r>`, Options{MaxDepth: 3, FlattenDeep: true}},
		{`<r><skipme><a><b><c><d>x</d></c></b></a></skipme><p>t</p></r>`, Options{MaxDepth: 3, DeepNames: true}},
		{`<r><skipme><?pi 01234567890123456789012345678901234567890?></skipme><p>t</p></r>`, Options{MaxTokenBytes: 16}},
		{`<r><skipme><a v="x&bogus;y"/>&#1;</skipme><p>t</p></r>`, Options{}},
	} {
		s := NewBytes([]byte(c.in), &c.o)
		var got []string
		for k := s.Next(); k != EOF; k = s.Next() {
			if k == Start && string(s.Local()) == "skipme" {
				s.Skip()
				continue
			}
			if k == Text {
				got = append(got, string(s.Text()))
			}
		}
		if s.Err() != nil || strings.Join(got, "") != "t" || s.Stats != (Stats{}) {
			t.Errorf("%s %+v: err %v, text %q, stats %+v", c.in, c.o, s.Err(), got, s.Stats)
		}
	}
}

// Skip and AppendText ask Interrupt now and then whatever they read,
// tokens included (CORE-R12).
func TestInterruptWhileSkipping(t *testing.T) {
	in := "<r><skipme>" + strings.Repeat("<a/>", 1<<16) + "</skipme><p>t</p></r>"
	cancelled := errors.New("cancelled")
	for _, appendText := range []bool{false, true} {
		for _, o := range []Options{{}, {Recover: true}} {
			calls := 0
			o.Interrupt = func() error { calls++; return cancelled }
			s := NewBytes([]byte(in), &o)
			for k := s.Next(); k != EOF; k = s.Next() {
				if k == Start && string(s.Local()) == "skipme" {
					if appendText {
						s.AppendText(nil)
					} else {
						s.Skip()
					}
				}
			}
			if calls != 1 || !errors.Is(s.Err(), cancelled) {
				t.Errorf("AppendText %v recover %v: %d calls, err %v", appendText, o.Recover, calls, s.Err())
			}
		}
	}
	// Not cancelled: read as before, Interrupt called now and then.
	calls := 0
	s := NewBytes([]byte(in), &Options{Interrupt: func() error { calls++; return nil }})
	var text []byte
	for k := s.Next(); k != EOF; k = s.Next() {
		if k == Start && string(s.Local()) == "skipme" {
			s.Skip()
		} else if k == Text {
			text = append(text, s.Text()...)
		}
	}
	if s.Err() != nil || string(text) != "t" || calls < 60 {
		t.Errorf("err %v, text %q, %d calls", s.Err(), text, calls)
	}
}

type errAtEnd struct {
	data     []byte
	step     int
	withData bool
	err      error
}

func (r *errAtEnd) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := min(r.step, len(p), len(r.data))
	copy(p, r.data[:n])
	r.data = r.data[n:]
	if len(r.data) == 0 && r.withData {
		return n, r.err
	}
	return n, nil
}

// A reference a reader's error cuts short is text as written, to the
// error, and not counted in Repairs: nothing the error cuts short is
// repaired as at a clean end (README, "At the end of the input";
// CORE-R23). At a clean end it is kept as written and counted in
// Repairs, as before.
func TestReferenceCutByReaderError(t *testing.T) {
	budget := errors.New("budget")
	for _, in := range []string{"<r>ab&am", "<r>ab&#2", "<r>ab&#x", "<r>ab&"} {
		for _, o := range []Options{{}, {Recover: true}, {Markup: true}, {Spans: true}} {
			for _, step := range []int{1, 2, 64} {
				for _, withData := range []bool{false, true} {
					s := newWindow(&errAtEnd{data: []byte(in), step: step, withData: withData, err: budget}, &o, 32)
					var text []byte
					for k := s.Next(); k != EOF; k = s.Next() {
						if k == Text {
							text = append(text, s.Text()...)
						}
					}
					if string(text) != in[3:] || !errors.Is(s.Err(), budget) || s.Stats.Repairs != 0 || s.Stats.Malformed.Total() != 0 {
						t.Errorf("%q %+v step %d withData %v: text %q, err %v, repairs %d, %s",
							in, o, step, withData, text, s.Err(), s.Stats.Repairs, s.Stats.Malformed.Message())
					}
				}
			}
		}
		// A clean end: kept as written, counted in Repairs.
		s := NewBytes([]byte(in), &Options{Recover: true})
		var text []byte
		for k := s.Next(); k != EOF; k = s.Next() {
			if k == Text {
				text = append(text, s.Text()...)
			}
		}
		if string(text) != in[3:] || s.Stats.Repairs == 0 {
			t.Errorf("%q at a clean end: %q, %d repairs", in, text, s.Stats.Repairs)
		}
	}
}
