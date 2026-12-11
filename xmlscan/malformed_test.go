package xmlscan

import (
	"bytes"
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
		`<a@0 x@0="\uffff\ufffe"> "\ufffe\uffff" </a>`, map[Rule]int{RuleChar: 6}},
	{"noncharacters as markup", "<a><!-- \uFFFF\uFFFF --><?p \uFFFE?></a>", Options{Markup: true},
		`<a@0> </a>`, map[Rule]int{RuleChar: 3}},
	{"no space between attributes", `<a x="1"y="2" z='3'w='4' v="5"/>`, Options{},
		`<a@0 x@0="1" y@0="2" z@0="3" w@0="4" v@0="5"> </a>`, map[Rule]int{RuleAttrSpace: 2}},
	{"names", `<a$b x$$y="1" -z="2" é="3"><c×d/><·e/></a$b>`, Options{},
		`<a$b@0 x$$y@0="1" -z@0="2" é@0="3"> <c×d@0> </c×d> <·e@0> </·e> </a$b>`, map[Rule]int{RuleName: 6}}, // the end tag </a$b> too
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
	{"attribute given twice", `<a x="1" y="2" x="3"><b z="1" z="1" z="2"/></a>`, Options{},
		`<a@0 x@0="1" y@0="2" x@0="3"> <b@0 z@0="1" z@0="1" z@0="2"> </b> </a>`, map[Rule]int{RuleDuplicateAttr: 3}},
	{"attribute given twice among many", `<a a="" b="" c="" d="" e="" f="" g="" h="" i="" j="" c=""/>`, Options{},
		`<a@0 a@0="" b@0="" c@0="" d@0="" e@0="" f@0="" g@0="" h@0="" i@0="" j@0="" c@0=""> </a>`, map[Rule]int{RuleDuplicateAttr: 1}},
	{"attribute given twice after expansion", `<a xmlns:p="urn:a" xmlns:q="urn:a" p:x="1" q:x="2" p:y="" q:z=""/>`, Options{},
		`<a@0 p@2="urn:a" q@2="urn:a" x@3="1" x@3="2" y@3="" z@3=""> </a>`, map[Rule]int{RuleDuplicateAttr: 1}},
	{"attribute given twice after expansion among many", `<a xmlns:p="urn:x" xmlns:q="urn:x" a="" b="" c="" d="" e="" f="" g="" p:h="" q:h=""/>`, Options{},
		`<a@0 p@2="urn:x" q@2="urn:x" a@0="" b@0="" c@0="" d@0="" e@0="" f@0="" g@0="" h@2="" h@2=""> </a>`, map[Rule]int{RuleDuplicateAttr: 1}},
	{"same local name, other namespaces", `<a xmlns:p="urn:a" xmlns:q="urn:b" p:x="1" q:x="2" x="3"/>`, Options{},
		`<a@0 p@2="urn:a" q@2="urn:b" x@3="1" x@4="2" x@0="3"> </a>`, nil},
	{"names with a colon out of place", `<a:b:c xmlns:a="urn:a" xmlns:z="urn:b" :x="1" z::w="3"><:d/><?p:i?></a:b:c>`, Options{},
		`<a:b:c@3 a@2="urn:a" z@2="urn:b" x@0="1" :w@4="3"> <:d@0> </:d> </a:b:c>`, map[Rule]int{RuleQName: 6}}, // the end tag </a:b:c> too
	{"names whose part after the colon cannot start a name", "<a:1b xmlns:a=\"urn:a\" a:-c=\"\" a:\u00b7d=\"\" a:\u00e9=\"\"/>", Options{},
		"<a:1b@3 a@2=\"urn:a\" -c@3=\"\" \u00b7d@3=\"\" \u00e9@3=\"\"> </a:1b>", map[Rule]int{RuleQName: 3}},
	{"names with a colon in a document type declaration", `<!DOCTYPE a [<!ENTITY a:b "x"><!ENTITY % c:d "y"><!NOTATION n:m SYSTEM "u"><?p:i x?><!ELEMENT e:f ANY>]><a/>`, Options{Markup: true},
		`<a@0> </a>`, map[Rule]int{RuleQName: 4}},
	{"recover: names with a colon out of place", `<a y:="2"><e:/></a>`, Options{Recover: true},
		`<a@0 @2="2"> <e:@2> </e:> </a>`, map[Rule]int{RuleQName: 2, RuleNamespace: 2}},
	{"recover: prefix not declared", `<a p:x="1" xmlns:q="urn:a" q:y="2"/>`, Options{Recover: true},
		`<a@0 x@2="1" q@2="urn:a" y@3="2"> </a>`, map[Rule]int{RuleNamespace: 1}},
	{"recover: element prefix not declared", `<p:a><p:b/></p:a>`, Options{Recover: true},
		`<p:a@2> <p:b@2> </p:b> </p:a>`, map[Rule]int{RuleNamespace: 2}},
	{"namespace declarations not allowed", `<a xmlns:p="" xmlns:xmlns="urn:a" xmlns:xml="urn:a" xmlns:x="http://www.w3.org/XML/1998/namespace" xmlns:y="http://www.w3.org/2000/xmlns/" xmlns="http://www.w3.org/2000/xmlns/" xmlns:z="a b" xmlns:w="%zz"/>`, Options{},
		`<a@2 p@3="" xmlns@3="urn:a" xml@3="urn:a" x@3="http://www.w3.org/XML/1998/namespace" y@3="http://www.w3.org/2000/xmlns/" xmlns@0="http://www.w3.org/2000/xmlns/" z@3="a b" w@3="%zz"> </a>`, map[Rule]int{RuleNamespace: 8}},
	{"namespace declarations allowed", `<a xmlns="" xmlns:xml="http://www.w3.org/XML/1998/namespace" xmlns:p="urn:a?b#c%20" xml:lang="en"/>`, Options{},
		`<a@0 xmlns@0="" xml@2="http://www.w3.org/XML/1998/namespace" p@2="urn:a?b#c%20" lang@2="en"> </a>`, nil},
	{"CDATA section end in text", "<a>x]]>y]] >]]&gt;<b>]]></b>&amp;]]>\u00e9]]></a>", Options{},
		"<a@0> \"x]]>y]] >]]>\" <b@0> \"]]>\" </b> \"&]]>\u00e9]]>\" </a>", map[Rule]int{RuleCDATAEnd: 4}},
	{"control characters", "<a x=\"\x01\" y=\"&#2;\">\x03&#4;\u00e9\x05<!-- \x06 --><?p \x07?></a>", Options{},
		"<a@0 x@0=\"\\x01\" y@0=\"\\x02\"> \"\\x03\\x04\u00e9\\x05\" </a>", map[Rule]int{RuleChar: 7}},
	{"control characters in short text", "<a>\x01</a>", Options{},
		"<a@0> \"\\x01\" </a>", map[Rule]int{RuleChar: 1}},
	{"declaration syntax", `<?xml version="1.0" standalone="yes" encoding="UTF-8"?><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclarationSyntax: 1}},
	{"declaration syntax: version", `<?xml version="2.0"?><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclarationSyntax: 1}},
	{"declaration syntax: no version", `<?xml encoding="UTF-8"?><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclarationSyntax: 1}},
	{"declaration syntax: well written", "<?xml version = '1.0'\tencoding='ISO-8859-1' standalone=\"no\" ?><a/>", Options{},
		`<a@0> </a>`, nil},
	{"encoding after a byte order mark of UTF-8", "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a/>", Options{},
		`<a@0> </a>`, map[Rule]int{RuleEncoding: 1}},
	{"encoding in UTF-16", "\xFF\xFE" + utf16le(`<?xml version="1.0" encoding="UTF-8"?><a/>`), Options{},
		`<a@0> </a>`, map[Rule]int{RuleEncoding: 1}},
	// The tag ends with the name: what follows the colon is looked for
	// within it.
	{"element name ending with its colon", `<a:></a:>`, Options{Recover: true},
		`<a:@2> </a:>`, map[Rule]int{RuleQName: 2, RuleNamespace: 1}}, // the end tag </a:> too
	{"element name ending with its colon, declared", `<a: xmlns:a="u"></a:>`, Options{},
		`<a:@2 a@2="u"> </a:>`, map[Rule]int{RuleQName: 2}}, // the end tag </a:> too
	{"tag ending with the name, at a \"<\"", `<a:<b/>`, Options{Recover: true},
		`<a:@2> <b@0> </b> </a:>`, map[Rule]int{RuleQName: 1, RuleNamespace: 1}},
	{"tag ending with an attribute's name, at a \"<\"", `<a b:<c/>`, Options{Recover: true},
		`<a@0> <c@0> </c> </a>`, nil},
	{"attribute name ending with its colon, no value", `<a b:></a>`, Options{Recover: true},
		`<a@0> </a>`, nil},
	{"declaration longer than a window", "<?xml version=\"1.0\"" + strings.Repeat(" ", 3000) + "encoding=\"ISO-8859-1\"?><a>\xE9</a>", Options{},
		"<a@0> \"\xC3\xA9\" </a>", nil},
	{"usual declaration late", `<a/><?xml version='1.0' encoding='utf-8' ?>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclaration: 1}},
	{"usual declaration in UTF-16", "\xFF\xFE" + utf16le(`<?xml version='1.0' encoding='UTF-8' standalone='yes'?><a/>`), Options{},
		`<a@0> </a>`, map[Rule]int{RuleEncoding: 1}},
	{"usual declaration with a non-character after it", "<?xml version=\"1.0\" \xEF\xBF\xBE?><a/>", Options{},
		`<a@0> </a>`, map[Rule]int{RuleDeclarationSyntax: 1, RuleChar: 1}},
	{"UTF-16 in ASCII", `<?xml version="1.0" encoding="UTF-16"?><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleEncoding: 1}},
	{"UTF-16 in input decoded on the way in", `<?xml version="1.0" encoding="UTF-16"?><a/>`, Options{Decoded: true},
		`<a@0> </a>`, nil},
	{"UTF-16 in UTF-16", "\xFE\xFF" + utf16be(`<?xml version="1.0" encoding="utf-16"?><a/>`), Options{},
		`<a@0> </a>`, nil},
	{"doctype characters", "<!DOCTYPE a SYSTEM \"\x01\uFFFE\"><a/>", Options{},
		`<a@0> </a>`, map[Rule]int{RuleChar: 2}},
	{"doctype syntax", `<!DOCTYPE a SYSTEM><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDoctypeSyntax: 1}},
	{"doctype syntax: public identifier", `<!DOCTYPE a PUBLIC "{x}" "a.dtd"><a/>`, Options{},
		`<a@0> </a>`, map[Rule]int{RuleDoctypeSyntax: 1}},
	{"doctype syntax: internal subset", `<!DOCTYPE a [<!ELEMENT a (b|c,d)><!ENTITY e "%p;">]><a/>`, Options{Markup: true},
		`<a@0> </a>`, map[Rule]int{RuleDoctypeSyntax: 1}},
	{"doctype syntax: well written", `<!DOCTYPE a PUBLIC "-//A//DTD a//EN" 'a.dtd' [ <!ELEMENT a (#PCDATA|b)*> <!ELEMENT b ((c|d)+,e?)> <!ELEMENT c EMPTY>
<!ATTLIST a x CDATA #IMPLIED y (p|q) "p" z NOTATION (n) #REQUIRED w ID #FIXED "v&amp;">
<!ENTITY e "x&#65;&e2;"> <!ENTITY % pe SYSTEM "p.ent"> <!ENTITY u PUBLIC "-//u" "u.bin" NDATA n>
<!NOTATION n PUBLIC "-//n"> <!-- c --> <?pi x?> %pe; ]><a/>`, Options{Markup: true},
		`<a@0> </a>`, nil},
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

// TestMalformedUnreadPrefix: an attribute whose prefix is not declared is
// counted when its value is not read; reading it is an error, as before,
// but with Recover.
func TestMalformedUnreadPrefix(t *testing.T) {
	s := NewBytes([]byte(`<a p:x="1"><b q:y="2"/></a>`), nil)
	for k := s.Next(); k != EOF; k = s.Next() {
	}
	if s.Err() != nil || s.Stats.Malformed != (Malformed{RuleNamespace: 2}) {
		t.Errorf("unread: %v %v", s.Err(), s.Stats.Malformed)
	}
}

// TestMalformedCDATAEndCut: "]]>" in text with no white space is counted
// once wherever the text is cut into pieces (MaxChunk).
func TestMalformedCDATAEndCut(t *testing.T) {
	for k := MaxChunk - 3; k <= MaxChunk+1; k++ {
		in := "<a>" + strings.Repeat("x", k) + "]]>" + strings.Repeat("y", MaxChunk) + "]]&gt;\x01</a>"
		eachWay(t, []byte(in), nil, func(way string, s *Scanner) {
			for k := s.Next(); k != EOF; k = s.Next() {
			}
			if s.Err() != nil || s.Stats.Malformed != (Malformed{RuleCDATAEnd: 1, RuleChar: 1}) {
				t.Errorf("%d %s: %v %v", k, way, s.Err(), s.Stats.Malformed)
			}
		})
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

// FuzzMalformed holds that what is read does not depend on how the input
// comes in: the tokens, the error and every count of Stats are the same
// read all at once (NewBytes), through a reader into the default window,
// and a few bytes at a time into windows of as many bytes (newWindow),
// where start tags, comments and text are read in pieces or again from
// their start; read to a clean end or to an error of the XML. With
// Recover, with Markup, with neither, with all three of Recover, Markup
// and Spans, and with small bounds (MaxTokenBytes, MaxAttrs,
// MaxValueBytes, MaxDepth with FlattenDeep or DeepNames, the latter also
// with Recover), which cut the same however
// the input comes in; among them the least MaxTokenBytes and others
// near it, so that tags, processing instructions, document type
// declarations and references longer than the limit, cut there, are met
// in most inputs.
func FuzzMalformed(f *testing.F) {
	for _, c := range malformedCases {
		f.Add([]byte(c.in))
	}
	for _, src := range doctypeLiteralSeeds() {
		f.Add([]byte(src))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, opts := range []Options{{}, {Recover: true}, {Markup: true}, {Recover: true, Markup: true, Spans: true},
			{Markup: true, MaxTokenBytes: 48, MaxAttrs: 2, MaxValueBytes: 5, MaxDepth: 3, FlattenDeep: true},
			{Markup: true, MaxTokenBytes: 48, MaxAttrs: 2, MaxValueBytes: 5, MaxDepth: 3, DeepNames: true, Spans: true},
			{Recover: true, MaxDepth: 2, DeepNames: true},
			{Recover: true, Markup: true, Spans: true, MaxTokenBytes: MinTokenBytes},
			{MaxTokenBytes: 20, MaxValueBytes: 6, Spans: true},
			{Recover: true, MaxTokenBytes: 27}} {
			opts.Spaces = testSpaces
			whole := NewBytes(data, &opts)
			want, wantErr := dump(whole)
			for _, size := range []int{0, 1, 3, 7, 64} {
				var s *Scanner
				if size == 0 {
					s = New(bytes.NewReader(data), &opts)
				} else {
					s = newWindow(&slowReader{data: data, step: size}, &opts, size)
				}
				got, err := dump(s)
				if fmt.Sprint(err) != fmt.Sprint(wantErr) {
					t.Fatalf("%+v in pieces of %d: %v, whole: %v", opts, size, err, wantErr)
				}
				if got != want {
					t.Fatalf("%+v in pieces of %d:\n%s\nwhole:\n%s", opts, size, got, want)
				}
				if s.Stats != whole.Stats {
					t.Fatalf("%+v in pieces of %d: %+v, whole: %+v", opts, size, s.Stats, whole.Stats)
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
		if want := nonchars(b, len(b)) + controls(b); valid && bad != want {
			t.Fatalf("% x: %d characters XML does not allow, want %d", b, bad, want)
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

// TestURIRef: a namespace name is looked at by the grammar of a URI
// reference (RFC 3986).
func TestURIRef(t *testing.T) {
	for in, want := range map[string]bool{
		"http://schemas.openxmlformats.org/wordprocessingml/2006/main": true,
		"urn:schemas-microsoft-com:office:office":                      true,
		"urn:oasis:names:tc:opendocument:xmlns:office:1.0":             true,
		"http://purl.org/dc/elements/1.1/":                             true,
		"http://u:p@[::1]:8080/a;b=c/%20?q=1/?#f/?":                    true,
		"http://[v1.a:b]/":         true,
		"http://1.2.3.4/":          true,
		"//host/path":              true,
		"a/b:c":                    true,
		"#frag":                    true,
		"mailto:a@b":               true,
		"a b":                      false,
		"http://a/b c":             false,
		"a:b c":                    false,
		"1a:b":                     false,
		":b":                       false,
		"%zz":                      false,
		"a%2":                      false,
		"http://a/#b#c":            false,
		"http://a/[b]":             false,
		"http://[::1/":             false,
		"http://[fe80::1%25eth0]/": false,
		"http://[1.2.3.4]/":        false,
		"http://a:b/":              false,
		"http://a@b@c/":            false,
		"http://\xc3\xa9/":         false,
		"a\\b":                     false,
		"a\"b":                     false,
		"{a}":                      false,
	} {
		if got := uriRef([]byte(in)); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func utf16le(s string) string {
	var b []byte
	for _, c := range []byte(s) { // ASCII
		b = append(b, c, 0)
	}
	return string(b)
}

func utf16be(s string) string {
	var b []byte
	for _, c := range []byte(s) { // ASCII
		b = append(b, 0, c)
	}
	return string(b)
}
