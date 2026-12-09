package xmlscan

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// malformedCases are inputs that break a rule of XML the scanner reads
// past. Each holds the tokens the scanner gave for it before the rules
// were counted (v0.6.0), which counting must not change, and what is
// counted.
var malformedCases = []struct {
	name   string
	in     string
	opts   Options
	tokens string
	want   map[Rule]int
}{
	{"less-than in values", `<a x="1<2" y="<<" z="ok"/>`, Options{},
		`<a@0 x@0="1<2" y@0="<<" z@0="ok"> </a>`, map[Rule]int{RuleLessThanInValue: 2}},
	{"less-than in a long value", `<a x="0123456789012345678901234567890123456789<"/>`, Options{},
		`<a@0 x@0="0123456789012345678901234567890123456789<"> </a>`, map[Rule]int{RuleLessThanInValue: 1}},
	{"ampersand", `<a x="b & c">d & e</a>`, Options{},
		`<a@0 x@0="b & c"> "d & e" </a>`, map[Rule]int{RuleAmpersand: 2}},
	{"character references cut short", `<a>&#; &#65 &#x;</a>`, Options{},
		`<a@0> "&#; &#65 &#x;" </a>`, map[Rule]int{RuleCharRef: 3}},
	{"entity not declared", `<a x="&nb;">&foo;</a>`, Options{},
		`<a@0 x@0="&nb;"> "&foo;" </a>`, map[Rule]int{RuleEntity: 2}},
	{"noncharacters", "<a x=\"&#xFFFF;\uFFFE\">\uFFFE&#xFFFF;<!-- \uFFFF --><?p \uFFFE?></a>", Options{},
		`<a@0 x@0="\uffff\ufffe"> "\ufffe\uffff" </a>`, map[Rule]int{RuleNonCharacter: 6}},
	{"noncharacters as markup", "<a><!-- \uFFFF\uFFFF --><?p \uFFFE?></a>", Options{Markup: true},
		`<a@0> </a>`, map[Rule]int{RuleNonCharacter: 3}},
	{"no space between attributes", `<a x="1"y="2" z='3'w='4' v="5"/>`, Options{},
		`<a@0 x@0="1" y@0="2" z@0="3" w@0="4" v@0="5"> </a>`, map[Rule]int{RuleAttrSpace: 2}},
	{"names", `<a$b x$$y="1" -z="2" é="3"><c×d/><·e/></a$b>`, Options{},
		`<a$b@0 x$$y@0="1" -z@0="2" é@0="3"> <c×d@0> </c×d> <·e@0> </·e> </a$b>`, map[Rule]int{RuleName: 5}},
	{"processing instruction targets", `<a><?1p x?><? x?><?é ?></a>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleName: 2}},
	{"comments", `<a><!-- x -- y -- z --><!-- x ---><!-- fine - here --></a>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleComment: 2}},
	{"end tag", `<a><b></b junk></a  >`, Options{},
		`<a@0> <b@0> </b> </a>`, map[Rule]int{RuleEndTag: 1}},
	{"text outside the root", "x<a/> \n y&amp;z<![CDATA[w]]>&amp;", Options{},
		`"x" <a@0> </a> " \n y&zw&"`, map[Rule]int{RuleTextOutside: 4}},
	{"sections outside the root", `<a/>x<![CDATA[w]]>y<![CDATA[]]>`, Options{},
		`<a@0> </a> "xwy"`, map[Rule]int{RuleTextOutside: 4}},
	{"white space outside the root", " \n<a/>\t ", Options{},
		`" \n" <a@0> </a> "\t "`, nil},
	{"second roots", `<a/><b>x</b><c/>`, Options{},
		`<a@0> </a> <b@0> "x" </b> <c@0> </c>`, map[Rule]int{RuleSecondRoot: 2}},
	{"no element", ` <!-- c --> `, Options{},
		`"  "`, map[Rule]int{RuleNoRoot: 1}},
	{"empty", ``, Options{}, ``, map[Rule]int{RuleNoRoot: 1}},
	{"declaration late", `<a/><?xml version="1.0"?>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclaration: 1}},
	{"declaration in capitals", `<?XML version="1.0"?><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclaration: 1}},
	{"declaration after white space", ` <?xml version="1.0"?><a/>`, Options{},
		`" " <a@0> </a>`, map[Rule]int{RuleDeclaration: 1}},
	{"declaration after a byte order mark", "\xEF\xBB\xBF<?xml version=\"1.0\"?><a/>", Options{},
		`<a@0> </a>`, nil},
	{"doctype in lower case", `<!doctype a><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDoctype: 1}},
	{"doctypes out of place", `<!DOCTYPE a><!DOCTYPE a><a/><!DOCTYPE a>`, Options{Markup: true},
		`<a@0> </a>`, map[Rule]int{RuleDoctype: 2}},
	{"several", `<a x="<"y="&"><b$/>&#65 z</a><c/>`, Options{},
		`<a@0 x@0="<" y@0="&"> <b$@0> </b$> "&#65 z" </a> <c@0> </c>`,
		map[Rule]int{RuleLessThanInValue: 1, RuleAmpersand: 1, RuleAttrSpace: 1, RuleName: 1, RuleCharRef: 1, RuleSecondRoot: 1}},
	{"recover: no space, names, outside", `<a x="1"y="2" 1z="3"><b/></a>t`, Options{Recover: true},
		`<a@0 x@0="1" y@0="2" 1z@0="3"> <b@0> </b> </a> "t"`,
		map[Rule]int{RuleAttrSpace: 1, RuleName: 1, RuleTextOutside: 1}},
	{"well-formed", `<?xml version="1.0"?><!DOCTYPE a><a x="1" y='2'><!-- c --><?p d?>t&amp;&#65;<![CDATA[]]]]></a>`, Options{},
		`<a@0 x@0="1" y@0="2"> "t&A]]" </a>`, nil},
}

func TestMalformedCounted(t *testing.T) {
	for _, c := range malformedCases {
		t.Run(c.name, func(t *testing.T) {
			var want Malformed
			for r, n := range c.want {
				want[r] = n
			}
			opts := c.opts
			opts.Spaces = testSpaces
			eachWay(t, []byte(c.in), &opts, func(way string, s *Scanner) {
				got, err := dump(s)
				if err != nil {
					t.Fatalf("%s: %v", way, err)
				}
				if got != c.tokens {
					t.Errorf("%s: tokens\n%s\nwant\n%s", way, got, c.tokens)
				}
				if s.Stats.Malformed != want {
					t.Errorf("%s: Malformed %v, want %v (%s)", way, s.Stats.Malformed, want, s.Stats.Malformed.Message())
				}
			})
		})
	}
}

// TestMalformedOnce: each place is counted once, however many bytes in it
// break the rule, and however the input comes in: a start tag that does
// not fit in the window is read again from its start, and what it counted
// is not counted twice.
func TestMalformedOnce(t *testing.T) {
	in := `<r><a$$$ x$$="1"y="2" -z="3"/>` + strings.Repeat(`<b x="1"y="2"/>`, 50) + `<!-- -- -- -- --></r>`
	eachWay(t, []byte(in), &Options{}, func(way string, s *Scanner) {
		if _, err := dump(s); err != nil {
			t.Fatal(err)
		}
		want := Malformed{RuleName: 3, RuleAttrSpace: 51, RuleComment: 1}
		if s.Stats.Malformed != want {
			t.Errorf("%s: %v, want %v", way, s.Stats.Malformed, want)
		}
	})
	// Attributes past MaxAttrs are counted once however the input comes
	// in, and their names are not looked at.
	eachWay(t, []byte(`<a x="1" y="2" $z="3"/>`), &Options{MaxAttrs: 1}, func(way string, s *Scanner) {
		if _, err := dump(s); err != nil {
			t.Fatal(err)
		}
		if s.Stats.AttrsCut != 2 || s.Stats.Malformed.Total() != 0 {
			t.Errorf("%s: AttrsCut %d, Malformed %v", way, s.Stats.AttrsCut, s.Stats.Malformed)
		}
	})
}

// TestMalformedReadOnly: an attribute value is looked at when it is read,
// and nothing inside an element Skip passes over is counted.
func TestMalformedReadOnly(t *testing.T) {
	in := []byte(`<r><a x="1<2" y="&#1">&foo;<b$/><!-- -- --></a><c x="<"/></r>`)
	s := NewBytes(in, nil)
	for k := s.Next(); k != EOF; k = s.Next() {
		if k == Start && string(s.Name()) == "a" {
			s.Skip()
		}
	}
	if s.Err() != nil || s.Stats.Malformed.Total() != 0 {
		t.Errorf("values not read, element skipped: %v %v", s.Err(), s.Stats.Malformed)
	}
	s = NewBytes(in, nil)
	for k := s.Next(); k != EOF; k = s.Next() {
		if k == Start && string(s.Name()) == "a" {
			s.AttrAny("x")
			s.AttrAny("x") // read twice, counted once
		}
	}
	want := Malformed{RuleLessThanInValue: 1, RuleEntity: 1, RuleName: 1, RuleComment: 1}
	if s.Err() != nil || s.Stats.Malformed != want {
		t.Errorf("one value read: %v %v, want %v", s.Err(), s.Stats.Malformed, want)
	}
}

func TestMalformedMessage(t *testing.T) {
	var m Malformed
	if m.Total() != 0 || m.Message() != "" {
		t.Errorf("none: %d %q", m.Total(), m.Message())
	}
	m[RuleAmpersand] = 1
	if got, want := m.Message(), `1 place breaks the rules of XML, read as written: 1 "&" that starts no reference`; got != want {
		t.Errorf("one:\n%s\nwant\n%s", got, want)
	}
	m = Malformed{RuleLessThanInValue: 2, RuleAmpersand: 1, RuleSecondRoot: 1, RuleName: 3}
	want := `7 places break the rules of XML, read as written: 3 names holding characters names may not hold, ` +
		`2 attribute values holding "<", 1 "&" that starts no reference, 1 element after the root element`
	if got := m.Message(); got != want {
		t.Errorf("several:\n%s\nwant\n%s", got, want)
	}
	for r := range NumRules {
		if ruleNames[r][0] == "" || ruleNames[r][1] == "" {
			t.Errorf("rule %d has no name", r)
		}
	}

	a := Malformed{RuleName: 1, RuleComment: 4}
	b := Malformed{RuleName: 2, RuleEndTag: 1}
	sum := a
	sum.Add(&b)
	if sum != (Malformed{RuleName: 3, RuleComment: 4, RuleEndTag: 1}) || sum.Total() != 8 {
		t.Errorf("Add: %v", sum)
	}
	most := a
	most.Most(&b)
	if most != (Malformed{RuleName: 2, RuleComment: 4, RuleEndTag: 1}) {
		t.Errorf("Most: %v", most)
	}
}

// FuzzMalformed holds that what is counted, and the tokens, do not depend
// on how the input comes in: all at once, or in pieces into small windows,
// where start tags, comments and text are read in pieces or again from
// their start. With Recover, with Markup and without either; for input
// read to its end without an error.
func FuzzMalformed(f *testing.F) {
	for _, c := range malformedCases {
		f.Add([]byte(c.in))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, opts := range []Options{{}, {Recover: true}, {Markup: true}} {
			opts.Spaces = testSpaces
			whole := NewBytes(data, &opts)
			want, wantErr := dump(whole)
			for _, size := range []int{1, 3, 7, 64} {
				o := opts
				o.BufferSize = max(size, 4)
				s := New(&slowReader{data: data, step: size}, &o)
				got, err := dump(s)
				if err != nil || wantErr != nil {
					// What is read before an error depends on where
					// the windows end, as it did before anything was counted.
					continue
				}
				if got != want {
					t.Fatalf("%+v in pieces of %d:\n%s\nwhole:\n%s", opts, size, got, want)
				}
				if s.Stats.Malformed != whole.Stats.Malformed {
					t.Fatalf("%+v in pieces of %d: %v, whole: %v", opts, size, s.Stats.Malformed, whole.Stats.Malformed)
				}
			}
		}
	})
}

func (m Malformed) String() string {
	var b strings.Builder
	for r, n := range m {
		if n != 0 {
			fmt.Fprintf(&b, "%s:%d ", ruleNames[r][1], n)
		}
	}
	return strings.TrimSpace(b.String())
}

// validChars says what charset.ValidUTF8 says of every sequence of up to
// three bytes beyond ASCII, alone and between ASCII, and counts U+FFFE and
// U+FFFF as nonchars does.
func TestValidChars(t *testing.T) {
	check := func(b []byte) {
		valid, bad := validChars(b)
		if valid != charset.ValidUTF8(b) {
			t.Fatalf("% x: valid %v", b, valid)
		}
		if valid && bad != nonchars(b, len(b)) {
			t.Fatalf("% x: %d noncharacters, want %d", b, bad, nonchars(b, len(b)))
		}
	}
	for c := 0x80; c < 0x100; c++ {
		for d := 0x00; d < 0x100; d += 0x0F {
			for e := 0x00; e < 0x100; e++ {
				for _, b := range [][]byte{{byte(c), byte(d), byte(e)}, {'a', byte(c), byte(d), byte(e), 'b'}, {byte(c), 0xBF, byte(e)}, {byte(c), byte(d)}} {
					check(b)
				}
			}
		}
	}
	check([]byte("x\xef\xbf\xbfy\xef\xbf\xbe\xef\xbf\xbdz"))
}
