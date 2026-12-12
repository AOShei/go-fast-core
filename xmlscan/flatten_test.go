package xmlscan

import (
	"errors"
	"strings"
	"testing"
)

// FlattenDeep changes nothing for input nested no deeper than MaxDepth:
// the same tokens, the same error, nothing counted.
func TestFlattenDeepUnderLimit(t *testing.T) {
	inputs := []string{
		`<a><b x="1">t</b><c/></a>`,
		strings.Repeat("<a>", 100) + "x" + strings.Repeat("</a>", 100),
		`<a:r xmlns:a="urn:a"><a:p>x</a:p></a:r>`,
		`<a><b></c></a>`, // mismatched end tag
		`<a>&bogus;</a>`, // unknown entity
		`<b:x/>`,         // prefix not declared
		`<a><b>`,         // cut off
		`<a x=1/>`,       // attribute without quotes
		`<a>x < y</a>`,   // stray <
	}
	for _, in := range inputs {
		plain := NewBytes([]byte(in), &Options{Spaces: testSpaces, MaxDepth: 100})
		want, wantErr := dump(plain)
		eachWay(t, []byte(in), &Options{Spaces: testSpaces, MaxDepth: 100, FlattenDeep: true}, func(way string, s *Scanner) {
			got, gotErr := dump(s)
			if got != want || errorText(gotErr) != errorText(wantErr) {
				t.Errorf("%q (%s): with FlattenDeep\n%s %v\nwithout\n%s %v", in, way, got, gotErr, want, wantErr)
			}
			if s.Stats != plain.Stats {
				t.Errorf("%q (%s): counted %+v, without %+v", in, way, s.Stats, plain.Stats)
			}
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// A paragraph nested 600 deep in a document: the elements past the limit
// are read as part of their ancestor, their text kept, each counted; what
// comes after is read.
func TestFlattenDeepReadsOn(t *testing.T) {
	const depth = 600
	in := `<doc><p>before</p><p>` + strings.Repeat(`<span s="1">`, depth) + `deep` + strings.Repeat(`</span>`, depth) + `</p><p>after</p></doc>`
	eachWay(t, []byte(in), &Options{FlattenDeep: true}, func(way string, s *Scanner) {
		var text []string
		maxDepth := 0
		for k := s.Next(); k != EOF; k = s.Next() {
			if k == Text {
				text = append(text, string(s.Text()))
			}
			maxDepth = max(maxDepth, s.Depth())
		}
		if err := s.Err(); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
		if got := strings.Join(text, "|"); got != "before|deep|after" {
			t.Errorf("%s: text %q", way, got)
		}
		if maxDepth != DefaultMaxDepth {
			t.Errorf("%s: deepest %d", way, maxDepth)
		}
		// doc and p take two levels; the spans past the limit are flattened.
		if want := depth - (DefaultMaxDepth - 2); s.Stats.Flattened != want {
			t.Errorf("%s: flattened %d, want %d", way, s.Stats.Flattened, want)
		}
		if s.Stats.Repairs != 0 || s.Stats.Cuts() != s.Stats.Flattened {
			t.Errorf("%s: stats %+v", way, s.Stats)
		}
		if msg := s.Stats.CutMessage(); !strings.Contains(msg, "elements nested too deep read as part of their ancestor") {
			t.Errorf("%s: message %q", way, msg)
		}
	})
	// Without it the scan ends at the limit, as before.
	s := NewBytes([]byte(in), nil)
	if _, err := dump(s); !errors.Is(err, ErrDepth) {
		t.Errorf("without FlattenDeep: %v", err)
	}
}

// Elements past the limit read as Recover reads them: the same tokens and
// the same count, on well-formed input.
func TestFlattenDeepAsRecover(t *testing.T) {
	in := `<r xmlns:a="urn:a"><a:x>` + strings.Repeat(`<a:y k="v" xmlns:b="urn:b">`, 5) + `t<b:z/>u<e/>` + strings.Repeat(`</a:y>`, 5) + `</a:x><a:after>w</a:after></r>`
	for _, max := range []int{2, 3, 4, 6, 8} {
		rec := NewBytes([]byte(in), &Options{Spaces: testSpaces, MaxDepth: max, Recover: true})
		want, wantErr := dump(rec)
		eachWay(t, []byte(in), &Options{Spaces: testSpaces, MaxDepth: max, FlattenDeep: true}, func(way string, s *Scanner) {
			got, err := dump(s)
			if err != nil || wantErr != nil || got != want {
				t.Errorf("max %d (%s): got\n%s %v\nwant\n%s %v", max, way, got, err, want, wantErr)
			}
			if s.Stats.Flattened != rec.Stats.Flattened || s.Stats.Repairs != 0 {
				t.Errorf("max %d (%s): stats %+v, Recover's %+v", max, way, s.Stats, rec.Stats)
			}
		})
	}
}

// Damaged markup outside the flattened elements still ends the scan.
func TestFlattenDeepStillStrict(t *testing.T) {
	deep := strings.Repeat("<a>", 5) + "x" + strings.Repeat("</a>", 5)
	cases := map[string]string{
		"mismatched end tag after": `<r>` + deep + `<b></c></r>`,
		"cut off inside":           `<r>` + strings.Repeat("<a>", 5),
		"stray < after":            `<r>` + deep + `a < b</r>`,
		"undeclared prefix after":  `<r>` + deep + `<q:x/></r>`,
		"bad attribute inside":     `<r>` + strings.Repeat("<a>", 5) + `<a x=1/>` + strings.Repeat("</a>", 5) + `</r>`,
	}
	for name, in := range cases {
		eachWay(t, []byte(in), &Options{Spaces: testSpaces, MaxDepth: 3, FlattenDeep: true}, func(way string, s *Scanner) {
			if _, err := dump(s); !errors.Is(err, ErrSyntax) {
				t.Errorf("%s (%s): %v", name, way, err)
			}
			if s.Stats.Repairs != 0 {
				t.Errorf("%s (%s): repairs %d", name, way, s.Stats.Repairs)
			}
		})
	}
}

// Skip passes over an element with elements too deep inside, and AppendText
// gathers their text.
func TestFlattenDeepSkip(t *testing.T) {
	in := `<r><a>` + strings.Repeat("<b>", 10) + "x" + strings.Repeat("</b>", 10) + `</a><c>y</c></r>`
	s := NewBytes([]byte(in), &Options{MaxDepth: 4, FlattenDeep: true})
	s.Next() // r
	s.Next() // a
	if !s.Skip() {
		t.Fatalf("skip: %v", s.Err())
	}
	if s.Next() != Start || string(s.Name()) != "c" {
		t.Fatalf("after skip: %v %s %v", s.Kind(), s.Name(), s.Err())
	}
	// What Skip passes over is not counted, cuts included: nothing of it
	// is given (CORE-R11; until then the 8 elements were counted).
	if s.Stats.Flattened != 0 {
		t.Errorf("flattened %d", s.Stats.Flattened)
	}

	s.ResetBytes([]byte(in), &Options{MaxDepth: 4, FlattenDeep: true})
	s.Next()
	s.Next()
	if got := string(s.AppendText(nil)); got != "x" {
		t.Errorf("text %q, %v", got, s.Err())
	}

	// Reset without the option: depth is an error again.
	s.ResetBytes([]byte(in), &Options{MaxDepth: 4})
	if _, err := dump(s); !errors.Is(err, ErrDepth) {
		t.Errorf("after reset: %v", err)
	}
}

// A document nested a million deep is read in bounded memory: its
// elements past the limit are counted, not kept.
func TestFlattenDeepBomb(t *testing.T) {
	const n = 1_000_000
	in := strings.Repeat("<a>", n) + "x" + strings.Repeat("</a>", n)
	s := NewBytes([]byte(in), &Options{FlattenDeep: true})
	got, err := dump(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"x"`) || s.Stats.Flattened != n-DefaultMaxDepth {
		t.Errorf("flattened %d", s.Stats.Flattened)
	}
	if cap(s.stack) > 2*DefaultMaxDepth {
		t.Errorf("stack grew to %d", cap(s.stack))
	}
}

// FuzzFlattenDeep holds FlattenDeep to what it promises: where the scan
// without it ends with no ErrDepth, the scan with it is the same, token
// for token, with the same error and the same counts; where the scan with
// it ends with no error and Recover repairs nothing, Recover reads the
// input the same. (Where Recover repairs, the two differ by design: a
// "<" in an attribute value, which the well-formed reading keeps in the
// value, ends the value for Recover.)
func FuzzFlattenDeep(f *testing.F) {
	for _, s := range []string{
		`<a><b><c><d><e>x</e></d></c></b></a>`,
		`<a xmlns:p="urn:a"><b><c><p:d k="v"><e/>y</p:d></c></b><f>z</f></a>`,
		`<a><b><c><d><e></f></d></c></b></a>`,
		`<a><b><c><d><e>&x;</e></d></c></b></a>`,
		`<a><b><c>`,
		`<a x="u<g/>y</c>"><f>z</f></a>`, // CI found it: Recover repairs it, the well-formed reading does not
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		const depth = 3
		plain := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: depth})
		want, wantErr := dump(plain)
		flat := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: depth, FlattenDeep: true})
		got, err := dump(flat)
		if !errors.Is(wantErr, ErrDepth) && (got != want || errorText(err) != errorText(wantErr) || flat.Stats != plain.Stats) {
			t.Fatalf("under the limit, with FlattenDeep:\n%s %v %+v\nwithout:\n%s %v %+v", got, err, flat.Stats, want, wantErr, plain.Stats)
		}
		if err != nil {
			return
		}
		rec := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: depth, Recover: true})
		recovered, recErr := dump(rec)
		if rec.Stats.Repairs > 0 {
			return
		}
		if recovered != got || recErr != nil || rec.Stats != flat.Stats {
			t.Fatalf("with FlattenDeep:\n%s %+v\nwith Recover:\n%s %v %+v", got, flat.Stats, recovered, recErr, rec.Stats)
		}
	})
}
