package xmlscan

import (
	"fmt"
	"strings"
	"testing"
)

// doctypeLiterals are document type declarations whose literals hold what
// ends or opens markup elsewhere: '<', '>', '[', ']' and the other quote,
// in a system identifier, a public one and the internal subset, and
// comments and processing instructions in the subset that hold them. Each
// is followed by the document `<r>t</r>`. syntax is what RuleDoctypeSyntax
// counts of it: a public identifier may not hold '<', '>', '[', ']' or
// '"' (PubidChar), nor an attribute's default value '<' (AttValue), but
// each ends where its quote does all the same.
var doctypeLiterals = []struct {
	name, decl string
	subset     bool
	syntax     int
}{
	{"system <", `<!DOCTYPE r SYSTEM "a<b">`, false, 0},
	{"system < and >", `<!DOCTYPE r SYSTEM "a<b>c">`, false, 0},
	{"system a tag", `<!DOCTYPE r SYSTEM "<r>">`, false, 0},
	{"system all", `<!DOCTYPE r SYSTEM "a<b>c[d]e'f">`, false, 0},
	{"system in apostrophes", `<!DOCTYPE r SYSTEM 'a<b>"c[]'>`, false, 0},
	{"system, space before >", "<!DOCTYPE r SYSTEM \"a<b\" \n>", false, 0},
	{"public <", `<!DOCTYPE r PUBLIC "a<" "b">`, false, 1},
	{"public and system <", `<!DOCTYPE r PUBLIC "-//A//B" "x<y>z">`, false, 0},
	{"public both", `<!DOCTYPE r PUBLIC "p<]" 's<t>[u"'>`, false, 1},
	{"public in apostrophes", `<!DOCTYPE r PUBLIC 'p"q' "s<t">`, false, 1},
	{"system < then subset", `<!DOCTYPE r SYSTEM "a<b>" [<!ENTITY e "x">]>`, true, 0},
	{"system < then subset, no space", `<!DOCTYPE r SYSTEM "a<b>"[<!ENTITY e "x">]>`, true, 0},
	{"entity value", `<!DOCTYPE r [<!ENTITY e "<a>]>[x]'y'">]>`, true, 0},
	{"entity value in apostrophes", `<!DOCTYPE r [<!ENTITY e '<a>]>"y"'>]>`, true, 0},
	{"attribute default", `<!DOCTYPE r [<!ATTLIST r a CDATA '"&gt;>[]]>'>]>`, true, 0},
	{"attribute default with <", `<!DOCTYPE r [<!ATTLIST r a CDATA '"<>[]]>'>]>`, true, 1}, // AttValue holds no '<'

	{"external entity", `<!DOCTYPE r [<!ENTITY e SYSTEM "u<v>]>">]>`, true, 0},
	{"notation", `<!DOCTYPE r [<!NOTATION n PUBLIC "p" "s<]>">]>`, true, 0},
	{"comment", `<!DOCTYPE r [<!-- <a> "]> ' [ -->]>`, true, 0},
	{"processing instruction", `<!DOCTYPE r [<?p <a> "]> ' [ ?>]>`, true, 0},
}

// readDoctype reads src and says what was read: the Doctype token's text
// (or that it was passed over), the rest of the tokens, the error, the
// repairs, the cuts and what breaks the rules.
func readDoctype(s *Scanner) string {
	var b strings.Builder
	for {
		k := s.Next()
		switch k {
		case Doctype:
			fmt.Fprintf(&b, "<!%q>", s.Text())
		case Start:
			fmt.Fprintf(&b, "<%s>", s.Name())
		case End:
			fmt.Fprintf(&b, "</%s>", s.Name())
		case Text:
			fmt.Fprintf(&b, "%q", s.Text())
		case EOF:
			fmt.Fprintf(&b, " err %v, repairs %d, doctypes cut %d, %v", s.Err(), s.Stats.Repairs, s.Stats.DoctypesCut, s.Stats.Malformed)
			return b.String()
		}
	}
}

// TestDoctypeLiterals: a declaration is read to its end as the grammar
// reads it, its literals to their closing quotes whatever they hold,
// with Markup and without (where it declares nothing), whole and in
// pieces of every size, and with the token limit anywhere in it, where
// it is cut and the document after it read the same. With Markup, a
// '<' in a literal outside the internal subset ended the declaration up
// to v0.6.3, taken for the sign of a quote left open.
func TestDoctypeLiterals(t *testing.T) {
	for _, c := range doctypeLiterals {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(c.decl + `<r>t</r>`)
			malformed := Malformed{}
			malformed[RuleDoctypeSyntax] = c.syntax
			for _, markup := range []bool{true, false} {
				if !markup && c.subset {
					continue
				}
				want := fmt.Sprintf(`<r>"t"</r> err <nil>, repairs 0, doctypes cut 0, %v`, malformed)
				if markup {
					want = fmt.Sprintf("<!%q>", strings.TrimSuffix(strings.TrimPrefix(c.decl, "<!DOCTYPE"), ">")) + want
				}
				eachWay(t, src, &Options{Markup: markup}, func(way string, s *Scanner) {
					if got := readDoctype(s); got != want {
						t.Errorf("Markup %v, %s:\n got %s\nwant %s", markup, way, got, want)
					}
				})
				// The token limit anywhere in the declaration: it is
				// cut, and what follows it is read the same.
				for limit := MinTokenBytes; limit < len(c.decl); limit++ {
					opts := &Options{Markup: markup, MaxTokenBytes: limit}
					first := ""
					eachWay(t, src, opts, func(way string, s *Scanner) {
						got := readDoctype(s)
						if first == "" {
							first = got
						} else if got != first {
							t.Errorf("Markup %v, limit %d, %s:\n got %s\nwhole %s", markup, limit, way, got, first)
						}
					})
					if !strings.Contains(first, `<r>"t"</r> err <nil>, repairs 0, doctypes cut 1`) {
						t.Errorf("Markup %v, limit %d: %s", markup, limit, first)
					}
				}
			}
		})
	}
}

// TestDoctypeQuoteLeftOpen: a literal outside the internal subset that
// holds a '<' and does not end as the grammar allows a literal to end is
// taken to have its quote left open, and the declaration ends at the
// first '>' in it before the '<', or else before the '<', as before; the
// document after it is read.
func TestDoctypeQuoteLeftOpen(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"no closing quote, a '>'", `<!DOCTYPE r SYSTEM "a.dtd><r>t</r>`, `<!" r SYSTEM \"a.dtd"><r>"t"</r>`},
		{"no closing quote", `<!DOCTYPE r SYSTEM "a.dtd<r>t</r>`, `<!" r SYSTEM \"a.dtd"><r>"t"</r>`},
		{"closed by an attribute's quote", `<!DOCTYPE r SYSTEM "a.dtd<r a="1">t</r>`, `<!" r SYSTEM \"a.dtd"><r>"t"</r>`},
		{"closed by an attribute's quote, a '>'", `<!DOCTYPE r PUBLIC "p" "a.dtd><r a="1" b="2">t</r>`, `<!" r PUBLIC \"p\" \"a.dtd"><r>"t"</r>`},
		{"two quotes with no space", `<!DOCTYPE r SYSTEM "a<r a=""/>`, `<!" r SYSTEM \"a"><r></r>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachWay(t, []byte(c.src), &Options{Markup: true}, func(way string, s *Scanner) {
				got := readDoctype(s)
				if !strings.HasPrefix(got, c.want+" err <nil>, repairs 1,") {
					t.Errorf("%s: %s, want %s", way, got, c.want)
				}
			})
		})
	}
}

// TestDoctypeLiteralLongerThanTheLimit: a literal holding a '<' that the
// window at the token limit does not hold to its end, nor what follows
// it, is read to its closing quote, as the grammar reads it, and the
// document after the declaration is read. The same every way.
func TestDoctypeLiteralLongerThanTheLimit(t *testing.T) {
	long := strings.Repeat("x", 100)
	for _, src := range []string{
		`<!DOCTYPE r SYSTEM "a<` + long + `"><r>t</r>`,
		`<!DOCTYPE r SYSTEM "` + long + `a<` + long + `"><r>t</r>`,
		`<!DOCTYPE r PUBLIC "p" "a>` + long + `<b"><r>t</r>`,
		`<!DOCTYPE r SYSTEM "a<` + long + `" [<!ENTITY e "<]>">]><r>t</r>`,
	} {
		for _, limit := range []int{MinTokenBytes, 40, 64} {
			first := ""
			eachWay(t, []byte(src), &Options{Markup: true, MaxTokenBytes: limit}, func(way string, s *Scanner) {
				got := readDoctype(s)
				if first == "" {
					first = got
				} else if got != first {
					t.Errorf("limit %d, %s:\n got %s\nwhole %s", limit, way, got, first)
				}
			})
			if !strings.Contains(first, `<r>"t"</r> err <nil>, repairs 0, doctypes cut 1`) {
				t.Errorf("limit %d: %s", limit, first)
			}
		}
	}
}

// doctypeLiteralSeeds are inputs for the fuzz targets that compare ways
// of reading (FuzzMalformed, FuzzTokenCut): the declarations of
// doctypeLiterals, those of doctypesOutOfPlace, and quotes left open.
func doctypeLiteralSeeds() []string {
	var out []string
	for _, c := range doctypeLiterals {
		out = append(out, c.decl+`<r>t</r>`)
	}
	for _, c := range doctypesOutOfPlace {
		out = append(out, c.src)
	}
	return append(out,
		`<!DOCTYPE r SYSTEM "a.dtd><r>t</r>`,
		`<!DOCTYPE r SYSTEM "a.dtd<r a="1">t</r>`,
		`<!DOCTYPE r PUBLIC "p" "a.dtd><r a="1" b="2">t</r>`,
		`<!DOCTYPE r SYSTEM "a<`+strings.Repeat("x", 40)+`" [<!ENTITY e "<]>">]><r>&e;</r>`,
		`<!DOCTYPE r SYSTEM 'a<b'`)
}

// doctypesOutOfPlace are documents with a document type declaration out
// of place, inside or after the root element or after another, and how
// many of them have an internal subset; the last two run to the end of
// the input.
var doctypesOutOfPlace = []struct {
	src     string
	subsets int
}{
	{`<!DOCTYPE a><!DOCTYPE a><a/>`, 0},
	{`<a><!DOCTYPE a></a>`, 0},
	{`<a/><!DOCTYPE a>`, 0},
	{`<a>t<!DOCTYPE a SYSTEM "x">u</a>`, 0},
	{`<a><!DOCTYPE a [<!ENTITY e "x">]>&e;</a>`, 1},
	{`<!DOCTYPE a><!DOCTYPE a [<!ENTITY e "x">]><a>&e;</a>`, 1},
	{`<a><!DOCTYPE a SYSTEM "x<y>" [<!ATTLIST a b CDATA "]>"><!-- ]> --><?p ]>?>]>t</a>`, 1},
	{`<a/><!DOCTYPE b [<!ENTITY e "<]>">]>`, 1},
	{`<a><b/><!doctype a [<!ENTITY e "x">]><!DOCTYPE a [<!ENTITY f "y">]><c/></a>`, 2},
	{`<a><!DOCTYPE a SYSTEM "x<b>t</b></a>`, 0},
	{`<a><!DOCTYPE a [<!ENTITY e "x">`, 0}, // markup cut off at the end, as with Markup
	{`<a><!DOCTYPE a SYSTEM "x`, 0},
}

// readSkipping reads s as readDoctype does, but for Doctype tokens, which
// it passes over, and returns the counts besides: what a reader that
// passes over the declaration reads.
func readSkipping(s *Scanner) (string, Stats) {
	var b strings.Builder
	for {
		switch k := s.Next(); k {
		case Doctype:
		case Start:
			fmt.Fprintf(&b, "<%s>", s.Name())
		case End:
			fmt.Fprintf(&b, "</%s>", s.Name())
		case Text:
			fmt.Fprintf(&b, "%q", s.Text())
		case EOF:
			fmt.Fprintf(&b, " err %v", s.Err())
			return b.String(), s.Stats
		}
	}
}

// TestDoctypeOutOfPlaceWithoutMarkup: without Markup, a declaration out
// of place is passed over and the document read on after it, as a reader
// with Markup that passes over the Doctype token reads it: the same
// tokens, error and counts (RuleDoctype among them), but for the
// declarations with an internal subset, counted in InternalSubsets. With
// and without Recover, whole and in pieces of every size, and with the
// token limit at every byte of the input. Up to v0.6.3 it was ErrDTD.
func TestDoctypeOutOfPlaceWithoutMarkup(t *testing.T) {
	for _, c := range doctypesOutOfPlace {
		for _, recover := range []bool{false, true} {
			for limit := MinTokenBytes - 1; limit <= len(c.src); limit++ {
				if limit == MinTokenBytes-1 {
					limit = 0 // the default
				}
				plain := &Options{Recover: recover, MaxTokenBytes: limit}
				markup := &Options{Recover: recover, MaxTokenBytes: limit, Markup: true}
				want, wantStats := readSkipping(NewBytes([]byte(c.src), markup))
				if limit == 0 {
					atEnd := !strings.HasSuffix(c.src, ">") || strings.HasSuffix(c.src, `"x">`)
					if strings.Contains(want, "err xmlscan") != (atEnd && !recover) {
						t.Errorf("%q, Recover %v, with Markup: %s", c.src, recover, want)
					}
					if !atEnd && wantStats.Malformed[RuleDoctype] == 0 {
						t.Errorf("%q, Recover %v: no RuleDoctype", c.src, recover)
					}
				}
				eachWay(t, []byte(c.src), plain, func(way string, s *Scanner) {
					got, stats := readSkipping(s)
					subsets := stats.InternalSubsets
					stats.InternalSubsets = 0
					if got != want || stats != wantStats {
						t.Errorf("%q, Recover %v, limit %d, %s:\n got %s %+v\nwant %s %+v", c.src, recover, limit, way, got, stats, want, wantStats)
					}
					if limit == 0 && subsets != c.subsets {
						t.Errorf("%q, Recover %v, %s: %d internal subsets, want %d", c.src, recover, way, subsets, c.subsets)
					}
				})
				if limit == 0 {
					limit = MinTokenBytes - 1
				}
			}
		}
	}
}
