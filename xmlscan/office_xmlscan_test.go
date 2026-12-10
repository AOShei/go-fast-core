// From go-fast-odf internal/xmlscan, itself from go-fast-ooxml's, with
// the cases of a document type declaration that declares nothing.

package xmlscan

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	nsA = FirstSpace + iota
	nsB
	nsC
)

var testSpaces = map[string]Space{"urn:a": nsA, "urn:b": nsB, "urn:c": nsC}

// dump renders the token stream in a compact form: <name@space attr=value>,
// </name>, "text". Adjacent Text tokens are joined, since how text is cut
// into tokens is not part of the contract.
func dump(s *Scanner) (string, error) {
	var sb strings.Builder
	var text []byte
	flush := func() {
		if text != nil {
			fmt.Fprintf(&sb, "%q ", text)
			text = nil
		}
	}
	for {
		switch s.Next() {
		case Start:
			flush()
			fmt.Fprintf(&sb, "<%s@%d", s.Name(), s.Space())
			for i := 0; i < s.NumAttr(); i++ {
				space, local, value := s.AttrAt(i)
				fmt.Fprintf(&sb, " %s@%d=%q", local, space, value)
			}
			sb.WriteString("> ")
		case End:
			flush()
			fmt.Fprintf(&sb, "</%s> ", s.Name())
		case Text:
			text = append(text, s.Text()...)
		case EOF:
			flush()
			return strings.TrimSpace(sb.String()), s.Err()
		}
	}
}

// eachWay runs a scan of the same input through every way of feeding it:
// all at once, and through readers that deliver it in small pieces into
// windows of as many bytes (newWindow), which exercises refilling and
// chunking: constructs that do not fit are read again from their start in
// a window grown for them, and text and comments are read in pieces.
func eachWay(t *testing.T, input []byte, opts *Options, check func(name string, s *Scanner)) {
	t.Helper()
	check("bytes", NewBytes(input, opts))
	for _, size := range []int{1, 2, 3, 7, 16, 64, 4096} {
		check(fmt.Sprintf("reader/%d", size), newWindow(&slowReader{data: input, step: size}, opts, size))
	}
}

// newWindow returns a Scanner reading r into a window of size bytes. New
// takes its window from the pool, whose smallest holds 4 KiB, whatever
// Options.BufferSize asks for: a test of windows smaller than that gives
// the scanner its own, which Reset keeps, as it keeps any window that
// holds BufferSize bytes. (A window is never larger than MaxTokenBytes.)
func newWindow(r io.Reader, opts *Options, size int) *Scanner {
	o := Options{}
	if opts != nil {
		o = *opts
	}
	o.BufferSize = size
	s := &Scanner{buf: make([]byte, size), own: true}
	s.Reset(r, &o)
	return s
}

// TestNewWindow: the windows of newWindow are as small as asked, so that
// the tests that use it read the input in pieces as they say.
func TestNewWindow(t *testing.T) {
	for _, size := range []int{1, 2, 7, 64} {
		s := newWindow(&slowReader{data: []byte("<r>" + strings.Repeat("x", 100) + "</r>"), step: size}, nil, size)
		if len(s.buf) > max(size, 8) {
			// Grown to 8 bytes at most to tell the encoding (sniff).
			t.Fatalf("window of %d bytes, want %d", len(s.buf), size)
		}
		texts := 0
		for k := s.Next(); k != EOF; k = s.Next() {
			if k == Text {
				texts++
			}
		}
		if size < 64 && texts < 2 {
			t.Errorf("window of %d bytes: the text in %d piece", size, texts)
		}
	}
}

// slowReader hands out its data a few bytes at a time.
type slowReader struct {
	data []byte
	step int
}

func (r *slowReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := min(r.step, len(p), len(r.data))
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

func TestTokens(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"element", `<a></a>`, `<a@0> </a>`},
		{"empty element", `<a/>`, `<a@0> </a>`},
		{"empty element with space", `<a />`, `<a@0> </a>`},
		{"nested", `<a><b><c/></b></a>`, `<a@0> <b@0> <c@0> </c> </b> </a>`},
		{"text", `<a>hello world</a>`, `<a@0> "hello world" </a>`},
		{"text around children", `<a>x<b/>y</a>`, `<a@0> "x" <b@0> </b> "y" </a>`},
		{"whitespace is text", "<a> <b/>\n</a>", `<a@0> " " <b@0> </b> "\n" </a>`},
		{"end tag with space", `<a></a >`, `<a@0> </a>`},
		{"attributes", `<a x="1" y='2'/>`, `<a@0 x@0="1" y@0="2"> </a>`},
		{"attribute spacing", "<a  x = \"1\"\n\ty='2' />", `<a@0 x@0="1" y@0="2"> </a>`},
		{"empty attribute", `<a x=""/>`, `<a@0 x@0=""> </a>`},
		{"quote inside other quote", `<a x="it's" y='say "hi"'/>`, `<a@0 x@0="it's" y@0="say \"hi\""> </a>`},
		{"> inside attribute", `<a x="1>2"/>`, `<a@0 x@0="1>2"> </a>`},
		{"/ inside attribute", `<a x="a/b"/>`, `<a@0 x@0="a/b"> </a>`},
		{"predefined entities", `<a>&lt;&gt;&amp;&quot;&apos;</a>`, `<a@0> "<>&\"'" </a>`},
		{"entities in attribute", `<a x="&lt;&amp;&#65;&#x42;"/>`, `<a@0 x@0="<&AB"> </a>`},
		{"decimal reference", `<a>&#233;</a>`, `<a@0> "é" </a>`},
		{"hex reference", `<a>&#xE9;&#Xe9;</a>`, `<a@0> "éé" </a>`},
		{"astral reference", `<a>&#x1F600;</a>`, `<a@0> "😀" </a>`},
		{"reference to line feed", `<a>a&#10;b</a>`, `<a@0> "a\nb" </a>`},
		{"cdata", `<a><![CDATA[<b>&amp;]]></a>`, `<a@0> "<b>&amp;" </a>`},
		{"cdata between text", `<a>x<![CDATA[y]]>z</a>`, `<a@0> "xyz" </a>`},
		{"empty cdata", `<a><![CDATA[]]></a>`, `<a@0> </a>`},
		{"cdata with brackets", `<a><![CDATA[a]]b]]]></a>`, `<a@0> "a]]b]" </a>`},
		{"comment", `<a><!-- <b> -- > --></a>`, `<a@0> </a>`},
		{"comment between text", `<a>x<!--c-->y</a>`, `<a@0> "xy" </a>`},
		{"declaration and pi", `<?xml version="1.0"?><?pi stuff?><a/>`, `<a@0> </a>`},
		{"text after root", "<a/>\n", `<a@0> </a> "\n"`},
		{"crlf in text", "<a>x\r\ny\rz</a>", `<a@0> "x\ny\nz" </a>`},
		{"crlf in cdata", "<a><![CDATA[x\r\ny]]></a>", `<a@0> "x\ny" </a>`},
		{"whitespace in attribute becomes space", "<a x=\"1\t2\n3\r4\"/>", `<a@0 x@0="1 2 3 4"> </a>`},
		{"crlf in attribute is one space", "<a x=\"1\r\n2\r\r\n3\"/>", `<a@0 x@0="1 2  3"> </a>`},
		{"reference in attribute stays", `<a x="1&#10;2"/>`, `<a@0 x@0="1\n2"> </a>`},
		{"utf-8", `<a é="ü">日本語 😀</a>`, `<a@0 é@0="ü"> "日本語 😀" </a>`},
		{"byte order mark", "\xEF\xBB\xBF<a/>", `<a@0> </a>`},
		// A document type declaration that declares nothing is skipped.
		{"doctype", `<!DOCTYPE a><a/>`, `<a@0> </a>`},
		{"doctype lower case", `<!doctype a><a/>`, `<a@0> </a>`},
		{"doctype with external DTD", "<?xml version=\"1.0\"?>\n<!DOCTYPE manifest:manifest PUBLIC \"-//OpenOffice.org//DTD Manifest 1.0//EN\" \"Manifest.dtd\">\n<a/>", `"\n\n" <a@0> </a>`},
		{"doctype with > [ < in literals", `<!DOCTYPE a SYSTEM 'x>[<y'><a/>`, `<a@0> </a>`},
		// Leniency: references that cannot be decoded are kept as written.
		{"unknown entity", `<a>&nbsp;x</a>`, `<a@0> "&nbsp;x" </a>`},
		{"bare ampersand", `<a>R&D & more</a>`, `<a@0> "R&D & more" </a>`},
		{"bad character reference", `<a>&#xZZ;&#;</a>`, `<a@0> "&#xZZ;&#;" </a>`},
		{"reference to nothing valid", `<a>&#0;&#xD800;&#x110000;</a>`, "<a@0> \"\uFFFD\uFFFD\uFFFD\" </a>"},
	}
	for _, c := range cases {
		eachWay(t, []byte(c.in), nil, func(way string, s *Scanner) {
			got, err := dump(s)
			if err != nil || got != c.want {
				t.Errorf("%s (%s):\n got %s (err %v)\nwant %s", c.name, way, got, err, c.want)
			}
		})
	}
}

func TestNamespaces(t *testing.T) {
	opts := &Options{Spaces: testSpaces}
	cases := []struct{ name, in, want string }{
		{"default namespace", `<r xmlns="urn:a"><c/></r>`,
			fmt.Sprintf(`<r@%d xmlns@0="urn:a"> <c@%d> </c> </r>`, nsA, nsA)},
		{"prefixes", `<a:r xmlns:a="urn:a" xmlns:b="urn:b"><b:c/><a:d/></a:r>`,
			fmt.Sprintf(`<a:r@%d a@%d="urn:a" b@%d="urn:b"> <b:c@%d> </b:c> <a:d@%d> </a:d> </a:r>`, nsA, SpaceUnknown, SpaceUnknown, nsB, nsA)},
		{"the prefix is not the namespace", `<x:r xmlns:x="urn:b"><x:c/></x:r>`,
			fmt.Sprintf(`<x:r@%d x@%d="urn:b"> <x:c@%d> </x:c> </x:r>`, nsB, SpaceUnknown, nsB)},
		{"scope ends with the element", `<r><c xmlns="urn:a"><d/></c><e/></r>`,
			fmt.Sprintf(`<r@0> <c@%d xmlns@0="urn:a"> <d@%d> </d> </c> <e@0> </e> </r>`, nsA, nsA)},
		{"rebinding a prefix", `<p:r xmlns:p="urn:a"><p:c xmlns:p="urn:b"><p:d/></p:c><p:e/></p:r>`,
			fmt.Sprintf(`<p:r@%d p@%d="urn:a"> <p:c@%d p@%d="urn:b"> <p:d@%d> </p:d> </p:c> <p:e@%d> </p:e> </p:r>`, nsA, SpaceUnknown, nsB, SpaceUnknown, nsB, nsA)},
		{"undeclaring the default", `<r xmlns="urn:a"><c xmlns=""><d/></c></r>`,
			fmt.Sprintf(`<r@%d xmlns@0="urn:a"> <c@0 xmlns@0=""> <d@0> </d> </c> </r>`, nsA)},
		{"attributes take no default namespace", `<r xmlns="urn:a" xmlns:b="urn:b" x="1" b:y="2"/>`,
			fmt.Sprintf(`<r@%d xmlns@0="urn:a" b@%d="urn:b" x@0="1" y@%d="2"> </r>`, nsA, SpaceUnknown, nsB)},
		{"declared after use in the same tag", `<b:r b:y="2" xmlns:b="urn:b"/>`,
			fmt.Sprintf(`<b:r@%d y@%d="2" b@%d="urn:b"> </b:r>`, nsB, nsB, SpaceUnknown)},
		{"unlisted namespace", `<r xmlns="urn:other"/>`, fmt.Sprintf(`<r@%d xmlns@0="urn:other"> </r>`, SpaceUnknown)},
		{"xml prefix", `<r xml:space="preserve"/>`, fmt.Sprintf(`<r@0 space@%d="preserve"> </r>`, SpaceXML)},
		{"namespace written with a reference", `<r xmlns="urn&#58;a"/>`, fmt.Sprintf(`<r@%d xmlns@0="urn:a"> </r>`, nsA)},
		{"attribute named like a declaration", `<r xmlnsfoo="1"/>`, `<r@0 xmlnsfoo@0="1"> </r>`},
		{"sibling with another prefix after a nested declaration", `<a:r xmlns:a="urn:a"><a:x><b:y xmlns:b="urn:b"/></a:x><a:z/></a:r>`,
			fmt.Sprintf(`<a:r@%d a@%d="urn:a"> <a:x@%d> <b:y@%d b@%d="urn:b"> </b:y> </a:x> <a:z@%d> </a:z> </a:r>`, nsA, SpaceUnknown, nsA, nsB, SpaceUnknown, nsA)},
	}
	for _, c := range cases {
		eachWay(t, []byte(c.in), opts, func(way string, s *Scanner) {
			got, err := dump(s)
			if err != nil || got != c.want {
				t.Errorf("%s (%s):\n got %s (err %v)\nwant %s", c.name, way, got, err, c.want)
			}
		})
	}
}

func TestAttrLookup(t *testing.T) {
	s := NewBytes([]byte(`<r xmlns:a="urn:a" xmlns:b="urn:b" val="plain" a:val="in a" b:val="in &amp; b" a:id="7"/>`), &Options{Spaces: testSpaces})
	if s.Next() != Start || !s.Is(NoSpace, "r") || s.Is(nsA, "r") || s.Is(NoSpace, "x") {
		t.Fatalf("first token: kind or name wrong (%s@%d)", s.Name(), s.Space())
	}
	plain, ok1 := s.Attr(NoSpace, "val")
	inA, ok2 := s.Attr(nsA, "val")
	inB, ok3 := s.Attr(nsB, "val")
	// All three must stay valid together, including the one that needed decoding.
	if !ok1 || !ok2 || !ok3 || string(plain) != "plain" || string(inA) != "in a" || string(inB) != "in & b" {
		t.Errorf("got %q %q %q", plain, inA, inB)
	}
	if _, ok := s.Attr(nsC, "val"); ok {
		t.Error("found an attribute in a namespace it is not in")
	}
	if _, ok := s.Attr(NoSpace, "id"); ok {
		t.Error("a prefixed attribute matched NoSpace")
	}
	if v, ok := s.AttrAny("id"); !ok || string(v) != "7" {
		t.Errorf("AttrAny(id) = %q, %v", v, ok)
	}
	if _, ok := s.AttrAny("missing"); ok {
		t.Error("AttrAny found a missing attribute")
	}
	if s.NumAttr() != 6 {
		t.Errorf("NumAttr = %d", s.NumAttr())
	}
}

func TestSkipAndAppendText(t *testing.T) {
	s := NewBytes([]byte(`<r><skip><a>no</a><b/></skip><t>one <i>two</i> three</t><e/><after/></r>`), nil)
	s.Next() // r
	s.Next() // skip
	if !s.Skip() || s.Depth() != 1 {
		t.Fatalf("Skip left depth %d", s.Depth())
	}
	if s.Next() != Start || string(s.Local()) != "t" {
		t.Fatalf("after Skip: %s", s.Name())
	}
	if got := string(s.AppendText([]byte("> "))); got != "> one two three" {
		t.Errorf("AppendText = %q", got)
	}
	if s.Next() != Start || string(s.Local()) != "e" {
		t.Fatalf("after AppendText: %s", s.Name())
	}
	if !s.Skip() { // an empty element
		t.Fatal("Skip on an empty element failed")
	}
	if s.Next() != Start || string(s.Local()) != "after" {
		t.Errorf("after skipping an empty element: %s", s.Name())
	}
	// Skip reports false when the input ends first.
	s = NewBytes([]byte(`<r><a>`), nil)
	s.Next()
	if s.Skip() || s.Err() == nil {
		t.Error("Skip on truncated input reported success")
	}
}

func TestMalformed(t *testing.T) {
	cases := []struct {
		name, in string
		want     error
	}{
		{"unclosed element", `<a><b></b>`, ErrSyntax},
		{"mismatched end tag", `<a></b>`, ErrSyntax},
		{"crossed tags", `<a><b></a></b>`, ErrSyntax},
		{"end tag without start", `</a>`, ErrSyntax},
		{"unterminated tag", `<a x="1"`, ErrSyntax},
		{"unterminated attribute", `<a x="1></a>`, ErrSyntax},
		{"unquoted attribute", `<a x=1/>`, ErrSyntax},
		{"attribute without value", `<a x/>`, ErrSyntax},
		{"tag without name", `< a/>`, ErrSyntax},
		{"stray slash", `<a / >`, ErrSyntax},
		{"unterminated comment", `<a><!-- x`, ErrSyntax},
		{"unterminated cdata", `<a><![CDATA[x`, ErrSyntax},
		{"unterminated end tag", `<a></a`, ErrSyntax},
		{"lone <", `<a><`, ErrSyntax},
		{"unknown markup", `<a><!FOO></a>`, ErrSyntax},
		{"entity expansion attack", `<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;&lol;">]><lolz>&lol2;</lolz>`, ErrDTD},
		{"internal subset after external DTD", `<!DOCTYPE a SYSTEM "a.dtd" [<!ENTITY e "x">]><a>&e;</a>`, ErrDTD},
		{"empty internal subset", `<!DOCTYPE a []><a/>`, ErrDTD},
		{"second doctype", `<!DOCTYPE a><!DOCTYPE a><a/>`, ErrDTD},
		{"doctype in the root", `<a><!DOCTYPE a></a>`, ErrDTD},
		{"doctype after the root", `<a/><!DOCTYPE a>`, ErrDTD},
		{"unterminated doctype", `<!DOCTYPE a <a/>`, ErrSyntax},
		{"doctype at end of input", `<!DOCTYPE a "x>`, ErrSyntax},
		{"unsupported encoding", `<?xml version="1.0" encoding="EBCDIC"?><a/>`, ErrEncoding},
	}
	for _, c := range cases {
		eachWay(t, []byte(c.in), nil, func(way string, s *Scanner) {
			out, err := dump(s)
			if !errors.Is(err, c.want) {
				t.Errorf("%s (%s): error %v, want %v (tokens: %s)", c.name, way, err, c.want, out)
			}
			if s.Next() != EOF {
				t.Errorf("%s (%s): Next after an error returned a token", c.name, way)
			}
		})
	}
}

func TestRecover(t *testing.T) {
	opts := &Options{Recover: true}
	cases := []struct {
		name, in, want string
		repairs        int
	}{
		{"well formed input is untouched", `<a><b>x</b></a>`, `<a@0> <b@0> "x" </b> </a>`, 0},
		{"unclosed child", `<a><div>one<br>two</div><c/></a>`, `<a@0> <div@0> "one" <br@0> "two" </br> </div> <c@0> </c> </a>`, 1},
		{"several left open", `<a><b><c><d>x</b>y</a>`, `<a@0> <b@0> <c@0> <d@0> "x" </d> </c> </b> "y" </a>`, 1},
		{"end tag that closes nothing", `<a>x</nope>y</a>`, `<a@0> "xy" </a>`, 1},
		{"end tag before any start", `</a><b/>`, `<b@0> </b>`, 1},
		{"input ends with elements open", `<a><b>x`, `<a@0> <b@0> "x" </b> </a>`, 1},
		{"crossed tags", `<a><b></a></b>`, `<a@0> <b@0> </b> </a>`, 2},
	}
	for _, c := range cases {
		eachWay(t, []byte(c.in), opts, func(way string, s *Scanner) {
			got, err := dump(s)
			if err != nil || got != c.want || s.Stats.Repairs != c.repairs || s.Depth() != 0 {
				t.Errorf("%s (%s):\n got %s (err %v, repairs %d, depth %d)\nwant %s (repairs %d)", c.name, way, got, err, s.Stats.Repairs, s.Depth(), c.want, c.repairs)
			}
		})
	}
	// Markup that is cut off is kept: a value, a comment or a CDATA
	// section that runs to the end of the input is what there is of it.
	for _, in := range []string{`<a><b x="1`, `<a><!-- x`, `<a><![CDATA[x`} {
		s := NewBytes([]byte(in), opts)
		if _, err := dump(s); err != nil || s.Stats.Repairs == 0 {
			t.Errorf("%q with Recover: %v, %d repairs", in, err, s.Stats.Repairs)
		}
	}
}

// Recovering costs no more than reading: each repair searches at most the
// open elements, which MaxDepth bounds.
func TestRecoverReadsToTheEnd(t *testing.T) {
	const n = 100000
	in := "<a>" + strings.Repeat("</x>", n) + "</a>"
	s := NewBytes([]byte(in), &Options{Recover: true})
	if _, err := dump(s); err != nil || s.Stats.Repairs != n {
		t.Errorf("err %v, repairs %d", err, s.Stats.Repairs)
	}
}

// With many prefixes in scope the scanner switches to a table. The answers
// must be the same as with few, through shadowing and back out of it.
func TestManyNamespacePrefixes(t *testing.T) {
	var decl strings.Builder
	for i := range 40 {
		fmt.Fprintf(&decl, ` xmlns:n%d="urn:other%d"`, i, i)
	}
	in := `<r xmlns="urn:a" xmlns:b="urn:b"` + decl.String() + `>` +
		`<b:x b:k="1"/><c/><n7:y/>` +
		`<b:in xmlns:b="urn:c" xmlns:n7="urn:a"><b:x b:k="2"/><n7:y/><c xmlns=""/></b:in>` +
		`<b:x/><n7:y/><zz:q/></r>`
	want := []string{
		fmt.Sprintf("r@%d", nsA), fmt.Sprintf("b:x@%d k@%d", nsB, nsB), fmt.Sprintf("c@%d", nsA), fmt.Sprintf("n7:y@%d", SpaceUnknown),
		fmt.Sprintf("b:in@%d", nsC), fmt.Sprintf("b:x@%d k@%d", nsC, nsC), fmt.Sprintf("n7:y@%d", nsA), "c@0",
		fmt.Sprintf("b:x@%d", nsB), fmt.Sprintf("n7:y@%d", SpaceUnknown), fmt.Sprintf("zz:q@%d", SpaceUnknown),
	}
	// zz is not declared: an error in well-formed reading, a namespace not
	// known with Recover.
	eachWay(t, []byte(in), &Options{Spaces: testSpaces}, func(way string, s *Scanner) {
		var got []string
		for s.Next() != EOF {
			if s.Kind() == Start {
				got = append(got, string(s.Name()))
			}
		}
		if !errors.Is(s.Err(), ErrSyntax) || !strings.Contains(s.Err().Error(), `prefix "zz" is not declared`) || len(got) != len(want)-1 {
			t.Errorf("%s strict: err %v, %d starts", way, s.Err(), len(got))
		}
	})
	eachWay(t, []byte(in), &Options{Spaces: testSpaces, Recover: true}, func(way string, s *Scanner) {
		var got []string
		for s.Next() != EOF {
			if s.Kind() != Start {
				continue
			}
			item := fmt.Sprintf("%s@%d", s.Name(), s.Space())
			for i := 0; i < s.NumAttr(); i++ {
				if space, local, _ := s.AttrAt(i); string(local) == "k" {
					item += fmt.Sprintf(" k@%d", space)
				}
			}
			got = append(got, item)
		}
		if s.Err() != nil || strings.Join(got, " | ") != strings.Join(want, " | ") {
			t.Errorf("%s: err %v\n got %v\nwant %v", way, s.Err(), got, want)
		}
	})
	// A scanner reused for a document with few prefixes forgets the old ones.
	s := NewBytes([]byte(in), &Options{Spaces: testSpaces})
	for s.Next() != EOF {
	}
	s.ResetBytes([]byte(`<b:x/>`), &Options{Spaces: testSpaces, Recover: true})
	if s.Next() != Start || s.Space() != SpaceUnknown {
		t.Errorf("after reset: b:x has space %d", s.Space())
	}
	s.ResetBytes([]byte(`<b:x/>`), &Options{Spaces: testSpaces})
	if s.Next() != EOF || !errors.Is(s.Err(), ErrSyntax) {
		t.Errorf("after reset, strict: %v", s.Err())
	}
}

func TestSyntaxErrorCarriesOffset(t *testing.T) {
	s := NewBytes([]byte(`<a><b></c></a>`), nil)
	_, err := dump(s)
	if err == nil || !strings.Contains(err.Error(), "byte 6") || !strings.Contains(err.Error(), "</c>") {
		t.Errorf("error = %v", err)
	}
}

func TestLimits(t *testing.T) {
	deep := strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)
	eachWay(t, []byte(deep), &Options{MaxDepth: 100}, func(way string, s *Scanner) {
		if _, err := dump(s); err != nil {
			t.Errorf("depth at the limit (%s): %v", way, err)
		}
	})
	eachWay(t, []byte(deep), &Options{MaxDepth: 99}, func(way string, s *Scanner) {
		if _, err := dump(s); !errors.Is(err, ErrDepth) {
			t.Errorf("depth over the limit (%s): %v", way, err)
		}
	})
	// A default-configured scanner stops a document nested a million deep.
	bomb := strings.Repeat("<a>", 1_000_000)
	if _, err := dump(NewBytes([]byte(bomb), nil)); !errors.Is(err, ErrDepth) {
		t.Errorf("deep nesting with defaults: %v", err)
	}

	// A tag longer than MaxTokenBytes is cut there (Stats.TagsCut), and
	// the scan reads on (v0.6.2: ErrTokenTooLarge); text is read in
	// pieces.
	giant := `<a x="` + strings.Repeat("v", 5000) + `"/>`
	s := New(strings.NewReader(giant), &Options{BufferSize: 64, MaxTokenBytes: 1024})
	if out, err := dump(s); err != nil || s.Stats.TagsCut != 1 || !strings.HasSuffix(out, "</a>") || strings.Count(out, "v") != 1024-3-len(`<a x="`) {
		t.Errorf("giant attribute: %v %+v %d bytes", err, s.Stats, strings.Count(out, "v"))
	}
	s = New(strings.NewReader(giant), &Options{BufferSize: 64, MaxTokenBytes: 8192})
	if _, err := dump(s); err != nil {
		t.Errorf("attribute under the limit: %v", err)
	}
	long := "<a>" + strings.Repeat("text ", 4000) + "</a>"
	s = New(strings.NewReader(long), &Options{BufferSize: 64, MaxTokenBytes: 128})
	out, err := dump(s)
	if err != nil || len(out) < 20000 {
		t.Errorf("long text in a small window: err %v, %d bytes", err, len(out))
	}
}

// Text larger than the window arrives in pieces. No piece may end inside a
// character, a reference or a CR LF pair.
func TestChunkedTextIsCutCleanly(t *testing.T) {
	unit := "aé日😀&amp;&#x1F600;\r\n&lt;b"
	body := strings.Repeat(unit, 300)
	want := strings.Repeat("aé日😀&😀\n<b", 300)
	for _, size := range []int{4, 5, 6, 7, 8, 9, 13, 16, 31, 64} {
		for _, wrap := range []string{"<a>%s</a>", "<a><![CDATA[%s]]></a>"} {
			in := fmt.Sprintf(wrap, body)
			expect := want
			if strings.Contains(wrap, "CDATA") {
				expect = strings.ReplaceAll(body, "\r\n", "\n") // no decoding inside CDATA
			}
			s := New(strings.NewReader(in), &Options{BufferSize: size})
			var got []byte
			pieces := 0
			for {
				k := s.Next()
				if k == EOF {
					break
				}
				if k == Text {
					pieces++
					piece := s.Text()
					if !bytes.Equal(bytes.ToValidUTF8(piece, []byte("?")), piece) {
						t.Fatalf("window %d: a piece is not valid UTF-8: %q", size, piece)
					}
					got = append(got, piece...)
				}
			}
			if s.Err() != nil || string(got) != expect {
				t.Fatalf("window %d, %s: err %v, text differs (got %d bytes, want %d)", size, wrap, s.Err(), len(got), len(expect))
			}
			if pieces < 2 {
				t.Errorf("window %d: text arrived in %d piece; the test does not exercise chunking", size, pieces)
			}
		}
	}
}

func TestLargeCommentAndPI(t *testing.T) {
	in := "<a><!--" + strings.Repeat("- -> x ", 5000) + "--><b/></a>"
	for _, size := range []int{4, 5, 64} {
		got, err := dump(New(strings.NewReader(in), &Options{BufferSize: size, MaxTokenBytes: 256}))
		if err != nil || got != `<a@0> <b@0> </b> </a>` {
			t.Errorf("window %d: %s, %v", size, got, err)
		}
	}
}

func utf16Bytes(s string, order binary.AppendByteOrder, bom bool) []byte {
	var out []byte
	if bom {
		out = order.AppendUint16(out, 0xFEFF)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestEncodings(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-16"?><a x="é">日本語 😀 &amp; done</a>`
	const want = `<a@0 x@0="é"> "日本語 😀 & done" </a>`
	inputs := map[string][]byte{
		"utf-16le with mark":    utf16Bytes(doc, binary.LittleEndian, true),
		"utf-16be with mark":    utf16Bytes(doc, binary.BigEndian, true),
		"utf-16le without mark": utf16Bytes(doc, binary.LittleEndian, false),
		"utf-16be without mark": utf16Bytes(doc, binary.BigEndian, false),
		"utf-8 mislabelled":     []byte(doc),
		"latin-1":               []byte("<?xml version='1.0' encoding='ISO-8859-1'?><a x=\"\xE9\">caf\xE9 \xA9</a>"),
		"windows-1252":          []byte("<?xml version=\"1.0\" encoding=\"windows-1252\"?><a x=\"\xE9\">\x93quoted\x94 \x80 5 \x85</a>"),
	}
	wants := map[string]string{
		"latin-1":      `<a@0 x@0="é"> "café ©" </a>`,
		"windows-1252": `<a@0 x@0="é"> "“quoted” € 5 …" </a>`,
	}
	for name, in := range inputs {
		w := want
		if v, ok := wants[name]; ok {
			w = v
		}
		eachWay(t, in, nil, func(way string, s *Scanner) {
			got, err := dump(s)
			if err != nil || got != w {
				t.Errorf("%s (%s):\n got %s (err %v)\nwant %s", name, way, got, err, w)
			}
		})
	}
	// Damaged UTF-16 must not stop the scan or produce invalid UTF-8.
	bad := utf16Bytes("<a>x", binary.LittleEndian, true)
	bad = append(bad, 0x3D, 0xD8) // a high surrogate with nothing after it
	bad = append(bad, utf16Bytes("y</a>", binary.LittleEndian, false)...)
	bad = append(bad, 0x41) // half a code unit
	got, _ := dump(NewBytes(bad, nil))
	if !strings.Contains(got, "x\uFFFDy") {
		t.Errorf("damaged UTF-16: %q", got)
	}
}

func TestRepairsAreCounted(t *testing.T) {
	s := NewBytes([]byte(`<a x="R&D">&nbsp; & &amp;</a>`), nil)
	for s.Next() != EOF {
		if s.Kind() == Start {
			s.Attr(NoSpace, "x")
		}
	}
	if s.Err() != nil || s.Stats.Repairs != 3 {
		t.Errorf("err %v, repairs %d, want 3", s.Err(), s.Stats.Repairs)
	}
}

func TestCharRefsReplacedAreCounted(t *testing.T) {
	s := NewBytes([]byte(`<a x="&#0;" y="&#65;">&#0;&#xD800;&#x110000;&#1;&#x41;</a>`), nil)
	var text []byte
	for k := s.Next(); k != EOF; k = s.Next() {
		switch k {
		case Start:
			// A value read twice is decoded, and counted, once.
			for range 2 {
				if v, _ := s.Attr(NoSpace, "x"); string(v) != "\uFFFD" {
					t.Errorf("x = %q", v)
				}
			}
			s.Attr(NoSpace, "y")
		case Text:
			text = append(text, s.Text()...)
		}
	}
	if s.Err() != nil || string(text) != "\uFFFD\uFFFD\uFFFD\x01A" {
		t.Errorf("err %v, text %q", s.Err(), text)
	}
	if s.Stats.CharRefsReplaced != 4 || s.Stats.Repairs != 4 {
		t.Errorf("replaced %d, repairs %d, want 4 and 4", s.Stats.CharRefsReplaced, s.Stats.Repairs)
	}
}

// Text and attribute values are valid UTF-8 whatever the input: a byte
// that is not part of a character is U+FFFD, counted in InvalidUTF8.
// Valid text beyond ASCII is handed on as it is.
func TestInvalidUTF8IsReplaced(t *testing.T) {
	in := "<a x=\"caf\xe9\" y=\"\xff&amp;\" z=\"d\u00e9j\u00e0\">t\xe9xt <![CDATA[c\xc3]]> \u00e9t\u00e9 &amp;\x80</a>"
	s := NewBytes([]byte(in), nil)
	var text []byte
	for k := s.Next(); k != EOF; k = s.Next() {
		switch k {
		case Start:
			for range 2 { // read twice: replaced and counted once
				x, _ := s.Attr(NoSpace, "x")
				y, _ := s.Attr(NoSpace, "y")
				z, _ := s.Attr(NoSpace, "z")
				if string(x) != "caf\uFFFD" || string(y) != "\uFFFD&" || string(z) != "d\u00e9j\u00e0" {
					t.Errorf("attributes %q %q %q", x, y, z)
				}
			}
		case Text:
			text = append(text, s.Text()...)
		}
	}
	if s.Err() != nil || string(text) != "t\uFFFDxt c\uFFFD \u00e9t\u00e9 &\uFFFD" {
		t.Errorf("err %v, text %q", s.Err(), text)
	}
	if s.Stats.InvalidUTF8 != 5 {
		t.Errorf("InvalidUTF8 %d, want 5", s.Stats.InvalidUTF8)
	}
}

// Names are valid UTF-8 too: an element's, at its Start and its End, an
// attribute's, and a processing instruction's target. Each byte mended is
// counted once, and end tags still match their start tags by the bytes as
// written.
func TestInvalidUTF8InNames(t *testing.T) {
	in := "<?t\xffx d?><p:r\xe9 xmlns:p=\"u\" xmlns:a\xff=\"w\" a\xff:b\xfe=\"1\" c=\"2\"><n\u00e9/><p:r\xe9/></p:r\xe9>"
	for _, recover := range []bool{false, true} {
		s := NewBytes([]byte(in), &Options{Recover: recover, Markup: true})
		var got []string
		for k := s.Next(); k != EOF; k = s.Next() {
			switch k {
			case PI:
				got = append(got, "?"+string(s.Target()))
			case Start:
				got = append(got, "<"+string(s.Name())+"|"+string(s.Local()))
				for i := 0; i < s.NumAttr(); i++ {
					_, local, _ := s.AttrAt(i)
					_, ulocal, _ := s.AttrURIAt(i)
					got = append(got, string(s.AttrNameAt(i))+"|"+string(local)+"|"+string(ulocal))
				}
			case End:
				got = append(got, "/"+string(s.Name())+"|"+string(s.Local()))
			}
		}
		want := "?t\uFFFDx <p:r\uFFFD|r\uFFFD xmlns:p|p|p xmlns:a\uFFFD|a\uFFFD|a\uFFFD a\uFFFD:b\uFFFD|b\uFFFD|b\uFFFD c|c|c " +
			"<n\u00e9|n\u00e9 /n\u00e9|n\u00e9 <p:r\uFFFD|r\uFFFD /p:r\uFFFD|r\uFFFD /p:r\uFFFD|r\uFFFD"
		if s.Err() != nil || strings.Join(got, " ") != want {
			t.Errorf("recover %v: err %v\n%q\nwant\n%q", recover, s.Err(), strings.Join(got, " "), want)
		}
		// t\xffx, the outer r\xe9, xmlns:a\xff, a\xff:b\xfe and the inner
		// r\xe9.
		if s.Stats.InvalidUTF8 != 6 || s.Stats.Repairs != 0 {
			t.Errorf("recover %v: InvalidUTF8 %d, want 6; repairs %d", recover, s.Stats.InvalidUTF8, s.Stats.Repairs)
		}
	}
	// An end tag matches its start tag byte for byte, the bytes that are
	// not UTF-8 included (an end tag written with a space too); names
	// that differ only in such bytes are different names, though both
	// read as U+FFFD: in strict reading an error, with Recover an end
	// tag that closes nothing.
	s := NewBytes([]byte("<a\xff><b\xfe></b\xfe ></a\xff>"), nil)
	n := 0
	for k := s.Next(); k != EOF; k = s.Next() {
		n++
	}
	if s.Err() != nil || n != 4 || s.Stats.InvalidUTF8 != 2 {
		t.Errorf("strict: %d tokens, err %v, InvalidUTF8 %d", n, s.Err(), s.Stats.InvalidUTF8)
	}
	for _, in := range []string{"<a\xff></a\xfe>", "<r xmlns:\x87=\"u\" xmlns:\x89=\"u\"><\x87:f></\x89:f></r>", "<a\xff></a\xef\xbf\xbd>"} {
		s = NewBytes([]byte(in), nil)
		for s.Next() != EOF {
		}
		if !errors.Is(s.Err(), ErrSyntax) || !strings.Contains(s.Err().Error(), "does not match") {
			t.Errorf("strict %q: %v", in, s.Err())
		}
		s = NewBytes([]byte(in), &Options{Recover: true})
		for s.Next() != EOF {
		}
		if s.Err() != nil || s.Stats.Repairs == 0 {
			t.Errorf("recover %q: %v, %d repairs", in, s.Err(), s.Stats.Repairs)
		}
	}
}

// A Start token has the whole name of its element, however long. The End
// token has what was kept of it: the first MaxNameKept bytes or fewer, cut
// where a character starts. The names are two-byte characters after a
// one-byte start, so the cut falls inside a character.
func TestLongNameAtStart(t *testing.T) {
	e := strings.Repeat(string(rune(0xE9)), 1500)
	bad := string([]byte{0xFF})
	names := []string{
		"p:x" + e,       // a prefix
		"x" + e + "x:y", // the colon past the cut
		"x" + bad + e,   // mended at the Start token
		"p:x" + bad + e, // mended, with a prefix
		"x" + e[:1021],  // MaxNameKept bytes, not cut
		"x" + e[:1023],  // one byte more, cut
	}
	for _, name := range names {
		want := strings.ToValidUTF8(name, string(utf8.RuneError))
		colon := strings.IndexByte(want, ':')
		cut := len(want) > MaxNameKept
		decl := ""
		if i := strings.IndexByte(name, ':'); i > 0 && name[:i] != "p" {
			decl = ` xmlns:` + name[:i] + `="v"` // the long name's prefix, declared
		}
		in := `<r xmlns:p="u"` + decl + `><` + name + ` a="1">t</` + name + `></r>`
		for _, recover := range []bool{false, true} {
			for _, s := range []*Scanner{
				NewBytes([]byte(in), &Options{Recover: recover}),
				New(strings.NewReader(in), &Options{Recover: recover, BufferSize: 64}),
			} {
				var start, end, endLocal, text string
				var held []byte
				for k := s.Next(); k != EOF; k = s.Next() {
					d := s.Depth()
					switch {
					case k == Start && d == 2:
						start, held = string(s.Name()), s.Name()
						if got := string(s.Local()); got != want[colon+1:] {
							t.Errorf("%.8q: local %d bytes, want %d", name, len(got), len(want)-colon-1)
						}
						if _, local, value := s.AttrAt(0); string(local) != "a" || string(value) != "1" {
							t.Errorf("%.8q: attribute %q=%q", name, local, value)
						}
					case k == Text && d == 2:
						text = string(s.Text())
					case k == End && d == 1:
						end, endLocal = string(s.Name()), string(s.Local())
						// The name of the Start token, held while the
						// element is open, is unchanged after the window
						// has moved on.
						if string(held) != want {
							t.Errorf("%.8q: the held name changed", name)
						}
					}
				}
				if s.Err() != nil || start != want || text != "t" {
					t.Errorf("%.8q recover %v: err %v; start %d bytes, want %d; text %q", name, recover, s.Err(), len(start), len(want), text)
				}
				if !cut {
					if end != want || s.Stats.NamesCut != 0 {
						t.Errorf("%.8q: end %d bytes, want %d; NamesCut %d", name, len(end), len(want), s.Stats.NamesCut)
					}
					continue
				}
				if !strings.HasPrefix(want, end) || len(end) > MaxNameKept || len(end) < MaxNameKept-3 || !utf8.ValidString(end) || s.Stats.NamesCut != 1 {
					t.Errorf("%.8q: end %d bytes; NamesCut %d", name, len(end), s.Stats.NamesCut)
				}
				if wantLocal := end[min(colon+1, len(end)):]; endLocal != wantLocal {
					t.Errorf("%.8q: end local %d bytes, want %d", name, len(endLocal), len(wantLocal))
				}
			}
		}
	}
}

func TestResetReusesBuffers(t *testing.T) {
	s := NewBytes([]byte(`<a><b>&amp;</b></a>`), nil)
	first, _ := dump(s)
	s.ResetBytes([]byte(`<c x="&lt;"/>`), nil)
	second, err := dump(s)
	if err != nil || first != `<a@0> <b@0> "&" </b> </a>` || second != `<c@0 x@0="<"> </c>` {
		t.Errorf("%s / %s (%v)", first, second, err)
	}
	s.Reset(strings.NewReader(`<d>text</d>`), nil)
	third, err := dump(s)
	if err != nil || third != `<d@0> "text" </d>` {
		t.Errorf("%s (%v)", third, err)
	}
	// An error does not survive a reset.
	s.ResetBytes([]byte(`<a>`), nil)
	dump(s)
	s.ResetBytes([]byte(`<a/>`), nil)
	if out, err := dump(s); err != nil || out != `<a@0> </a>` {
		t.Errorf("after an error: %s (%v)", out, err)
	}
	// Nor does a root element or a declaration already read: the next
	// document may have its own declaration.
	s.ResetBytes([]byte(`<!DOCTYPE a><a/>`), nil)
	dump(s)
	s.ResetBytes([]byte(`<!DOCTYPE b><b/>`), nil)
	if out, err := dump(s); err != nil || out != `<b@0> </b>` {
		t.Errorf("declaration after a reset: %s (%v)", out, err)
	}
}

func TestReaderErrorIsReported(t *testing.T) {
	boom := errors.New("disk on fire")
	s := New(io.MultiReader(strings.NewReader("<a><b>"), &failingReader{boom}), nil)
	if _, err := dump(s); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
	s = New(&stuckReader{}, nil)
	if _, err := dump(s); !errors.Is(err, io.ErrNoProgress) {
		t.Errorf("stuck reader: %v", err)
	}
}

type failingReader struct{ err error }

func (f *failingReader) Read([]byte) (int, error) { return 0, f.err }

type stuckReader struct{}

func (stuckReader) Read([]byte) (int, error) { return 0, nil }

func TestInputIsNotModified(t *testing.T) {
	in := []byte("<a x=\"1\r\n2&amp;\">t\r\n&lt;<![CDATA[c\r\nd]]></a>")
	orig := append([]byte(nil), in...)
	if _, err := dump(NewBytes(in, nil)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(in, orig) {
		t.Error("NewBytes modified its input")
	}
}

// Reading a part must not allocate once the scanner's buffers have grown.
func TestNoAllocationPerToken(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<worksheet xmlns="urn:a" xmlns:r="urn:b"><sheetData>`)
	for r := 1; r <= 200; r++ {
		fmt.Fprintf(&sb, `<row r="%d" spans="1:4">`, r)
		for c := 0; c < 4; c++ {
			fmt.Fprintf(&sb, `<c r="%c%d" s="1" t="s"><v>%d</v></c><c r:id="x" t="inlineStr"><is><t xml:space="preserve">a &amp; b</t></is></c>`, 'A'+c, r, r*c)
		}
		sb.WriteString(`</row>`)
	}
	sb.WriteString(`</sheetData></worksheet>`)
	data := []byte(sb.String())
	opts := &Options{Spaces: testSpaces}
	s := NewBytes(data, opts)
	scan := func() {
		s.ResetBytes(data, opts)
		for {
			switch s.Next() {
			case Start:
				if s.Is(nsA, "c") {
					s.Attr(NoSpace, "r")
					s.Attr(nsB, "id")
				}
			case Text:
				_ = s.Text()
			case EOF:
				if s.Err() != nil {
					t.Fatal(s.Err())
				}
				return
			}
		}
	}
	scan() // grow the buffers
	if n := testing.AllocsPerRun(20, scan); n != 0 {
		t.Errorf("%v allocations per document, want 0", n)
	}
	// The same through a reader.
	r := bytes.NewReader(data)
	read := func() {
		r.Reset(data)
		s.Reset(r, opts)
		for s.Next() != EOF {
		}
	}
	read()
	if n := testing.AllocsPerRun(20, read); n != 0 {
		t.Errorf("%v allocations per document through a reader, want 0", n)
	}
}

// A prefix not declared is not well-formed (Namespaces in XML, Prefix
// Declared): an element's is an error by default, at its tag; an
// attribute's is an error when the attribute is read (Attr, AttrAt,
// AttrURI, AttrURIAt, AttrAny), not before. With Recover either is a
// namespace not known (SpaceUnknown). "xml" is declared by the
// specification, and an xmlns: attribute declares.
func TestUndeclaredPrefix(t *testing.T) {
	for _, c := range []struct {
		in, prefix string
	}{
		{`<q:r/>`, "q"},
		{`<r xmlns:p="u"><p:a/><q:b/></r>`, "q"},
		{`<r><a xmlns:q="u"/><q:b/></r>`, "q"}, // out of scope
		{`<xmlns:r/>`, "xmlns"},
	} {
		s := NewBytes([]byte(c.in), nil)
		for s.Next() != EOF {
		}
		if !errors.Is(s.Err(), ErrSyntax) || !strings.Contains(s.Err().Error(), fmt.Sprintf("prefix %q is not declared", c.prefix)) {
			t.Errorf("%s: %v", c.in, s.Err())
		}
		s = NewBytes([]byte(c.in), &Options{Recover: true})
		unknown := false
		for s.Next() != EOF {
			unknown = unknown || s.Kind() == Start && s.Space() == SpaceUnknown
		}
		if s.Err() != nil || !unknown {
			t.Errorf("%s with Recover: %v, unknown %v", c.in, s.Err(), unknown)
		}
	}
	// An attribute's prefix: an error once the attribute is read, by any
	// of the ways that give its value or namespace; none while it is not.
	const in = `<r xmlns:p="u" p:ok="1" q:x="2" y="3"/>`
	for name, read := range map[string]func(s *Scanner){
		"Attr":      func(s *Scanner) { s.Attr(SpaceUnknown, "x") },
		"AttrAny":   func(s *Scanner) { s.AttrAny("x") },
		"AttrURI":   func(s *Scanner) { s.AttrURI("", "x") },
		"AttrAt":    func(s *Scanner) { s.AttrAt(2) },
		"AttrURIAt": func(s *Scanner) { s.AttrURIAt(2) },
	} {
		s := NewBytes([]byte(in), nil)
		if s.Next() != Start {
			t.Fatal(s.Err())
		}
		if v, ok := s.Attr(NoSpace, "y"); !ok || string(v) != "3" || s.Err() != nil {
			t.Fatalf("%s: an unprefixed attribute: %q %v %v", name, v, ok, s.Err())
		}
		if _, ok := s.AttrURI("u", "ok"); !ok || s.Err() != nil {
			t.Fatalf("%s: a declared prefix: %v", name, s.Err())
		}
		read(s)
		if !errors.Is(s.Err(), ErrSyntax) || !strings.Contains(s.Err().Error(), `prefix "q" is not declared`) || s.Next() != EOF {
			t.Errorf("%s: %v", name, s.Err())
		}
		s = NewBytes([]byte(in), &Options{Recover: true})
		s.Next()
		read(s)
		if sp, _, v := s.AttrAt(2); s.Err() != nil || sp != SpaceUnknown || string(v) != "2" {
			t.Errorf("%s with Recover: %v %d %q", name, s.Err(), sp, v)
		}
	}
	for _, in := range []string{
		`<r q:x="1"/>`, // not read: no error
		`<r xml:space="preserve"/>`, `<p:r xmlns:p="u" p:a="1" xmlns:q="v" q:b="2"><q:c/></p:r>`, `<r xmlns:p="u"><p:a/></r>`,
	} {
		s := NewBytes([]byte(in), nil)
		for s.Next() != EOF {
			for i := range s.NumAttr() {
				if _, local, _ := s.AttrAt(i); string(local) == "x" {
					break // the attribute with the prefix not declared is not read
				}
			}
		}
		if s.Err() != nil && in != `<r q:x="1"/>` {
			t.Errorf("%s: %v", in, s.Err())
		}
	}
	s := NewBytes([]byte(`<r q:x="1"/>`), nil)
	for s.Next() != EOF {
	}
	if s.Err() != nil {
		t.Errorf("an attribute not read: %v", s.Err())
	}
	// Declarations are read whatever their prefix: xmlns is not looked up.
	s = NewBytes([]byte(`<r xmlns:p="u"/>`), nil)
	s.Next()
	if sp, local, _ := s.AttrAt(0); s.Err() != nil || sp != SpaceUnknown || string(local) != "p" {
		t.Errorf("a declaration: %v %d %q", s.Err(), sp, local)
	}
	// Inside an element Skip passes over, whose declarations are not
	// read, nothing is checked; after it, as before.
	s = NewBytes([]byte(`<r><s xmlns:q="u"><q:a q:b="1"/></s><q:c/></r>`), nil)
	for s.Next() != EOF {
		if s.Kind() == Start && string(s.Local()) == "s" {
			s.Skip()
		}
	}
	if !errors.Is(s.Err(), ErrSyntax) || !strings.Contains(s.Err().Error(), `prefix "q" is not declared`) {
		t.Errorf("after Skip: %v", s.Err())
	}
}
