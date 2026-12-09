package xmlscan

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// errStop stands for a reader's error that ends its input where a limit
// cuts it, as go-fast-ooxml's budget reader does (opc.ErrBudget).
var errStop = errors.New("stopped by a limit")

// stopReader hands out its data step bytes at a time, then err: with the
// last bytes (with) or after them.
type stopReader struct {
	data []byte
	step int
	err  error
	with bool
}

func (r *stopReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := min(r.step, len(p), len(r.data))
	copy(p, r.data[:n])
	r.data = r.data[n:]
	if r.with && len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

// endWays reads input every way its end can come: all at once, in pieces
// to a clean end of input (with clean), and in pieces to an error from the
// reader, given with the last bytes or after them. A window of 128 bytes
// (MaxTokenBytes) has the scanner read text and comments in pieces, and
// read tags again from their start.
func endWays(t *testing.T, input []byte, opts *Options, clean bool, check func(way string, s *Scanner)) {
	t.Helper()
	if clean {
		o := *opts
		check("bytes", NewBytes(input, &o))
	}
	for _, size := range []int{1, 3, 7, 4096} {
		o := *opts
		o.BufferSize = max(size, 4)
		if size == 7 {
			o.MaxTokenBytes = 128 // more than any tag or declaration of wellFormed
		}
		if clean {
			check(fmt.Sprintf("reader/%d", size), New(&slowReader{data: input, step: size}, &o))
		}
		for _, with := range []bool{false, true} {
			o := *opts
			o.BufferSize = max(size, 4)
			check(fmt.Sprintf("reader/%d, error with the last bytes %v", size, with), New(&stopReader{data: input, step: size, err: errStop, with: with}, &o))
		}
	}
}

// wellFormed are inputs that break no rule of XML, with every construct
// the end of the input can cut short.
var wellFormed = []struct {
	name string
	in   string
	opts Options
	unit int // the bytes of a code unit of the encoding: a clean end cuts none
}{
	{"prolog, text, references, sections", "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE r SYSTEM \"r.dtd\">\n<!-- a comment - with dashes -->\n<?pi data ]]>?>\n" +
		"<r xmlns=\"urn:a\" xmlns:p=\"urn:b\" a=\"1\" p:b=\"&#233;&amp;x\" c=\"]]>\">text &#233; &#xE9; &#0000065; &amp; &lt; \u00e9 ]] > ]]&gt;" +
		"<![CDATA[ cdata ]] ]> ]]><p:c/><!-- c - d --><?q x?>&quot;&apos;</r>\n<!-- after --> <?after ]]>?>\n", Options{}, 0},
	{"long names in references", "<r>&amp;&#x10FFFF;&#1114111;&#x00000000000041;" + strings.Repeat("&lt;", 20) + "</r>", Options{}, 0},
	{"entities resolved", "<r>&e;&long" + strings.Repeat("x", MaxEntityName-4) + ";&f;</r>", Options{Resolve: func(name []byte) ([]byte, Resolution) {
		if string(name) == "f" {
			return []byte("<b>&#65;</b>"), Expand
		}
		return []byte("x"), Insert
	}, ExpansionLimit: -1}, 0},
	{"internal subset", "<!DOCTYPE r [\n<!ELEMENT r ANY>\n<!ENTITY e \"x&#65;]]>\"> <!-- c - d --> <?p x?> <!ATTLIST r a CDATA '>'>\n]>\n<r>&#65;</r>", Options{Markup: true}, 0},
	{"comments and sections around the root", "<!---->\n<r><![CDATA[]]><![CDATA[a]]]]><!---x-->\n</r>\n<!-- - -->", Options{Markup: true}, 0},
	{"UTF-16", "\xFF\xFE" + utf16le("<?xml version=\"1.0\" encoding=\"UTF-16\"?><r a=\"&#65;\">&#233;<!-- - --></r>"), Options{}, 2},
	{"UTF-16 without a byte order mark", utf16be("<r>&#65;</r>"), Options{}, 2},
	{"byte order mark of UTF-8", "\xEF\xBB\xBF<r>\u00e9</r>", Options{}, 3},
}

// TestMalformedCutAnywhere: XML that breaks no rule, cut anywhere, is
// counted as breaking none, whatever ends it: the end of the bytes, a
// clean end of a reader's input, or a reader's error, with or without
// Recover and Markup. What the end cuts short is not a place where the
// input breaks a rule: whoever cut it reports the cut (a reader's
// error), and the scanner reports what the end leaves open as it did
// (ErrSyntax, or with Recover, Repairs). The one count the end may make
// is RuleNoRoot, which is about the end: at a clean end before any
// element. In UTF-16, a clean end inside a code unit leaves a byte the
// decoder reads as U+FFFD, a character: what precedes it is not at the
// end, and those cuts are left to an error.
//
// Where a reader's error ends the input, what is read does not depend on
// how the reader divides it, nor on whether the error comes with the
// last bytes or after them: the tokens, the counts and the error are
// the same every way; and a character the error cuts short is left out,
// not read as U+FFFD.
func TestMalformedCutAnywhere(t *testing.T) {
	for _, c := range wellFormed {
		for _, extra := range []Options{{}, {Recover: true}, {Markup: true}, {Recover: true, Markup: true}} {
			opts := c.opts
			opts.Spaces = testSpaces
			opts.Recover = opts.Recover || extra.Recover
			opts.Markup = opts.Markup || extra.Markup
			whole := NewBytes([]byte(c.in), &opts)
			if _, err := dump(whole); err != nil || whole.Stats.Malformed.Total() != 0 {
				t.Fatalf("%s: whole: %v %v", c.name, err, whole.Stats.Malformed)
			}
			for k := 0; k <= len(c.in); k++ {
				first, firstWay := "", ""
				endWays(t, []byte(c.in[:k]), &opts, c.unit == 0 || k%c.unit == 0, func(way string, s *Scanner) {
					tokens, err := dump(s)
					m := s.Stats.Malformed
					if m[RuleNoRoot] > 0 && err == nil && !s.started {
						m[RuleNoRoot] = 0
					}
					if m.Total() != 0 {
						t.Errorf("%s, %+v, cut at %d %q, %s: %v (%v)", c.name, extra, k, c.in[max(0, k-12):k], way, s.Stats.Malformed, err)
					}
					if !errors.Is(err, errStop) {
						return
					}
					if s.Stats.InvalidUTF8 != 0 || strings.ContainsRune(tokens, utf8.RuneError) || strings.Contains(tokens, `\ufffd`) {
						t.Errorf("%s, %+v, cut at %d %q, %s: a character cut short read as U+FFFD (%d)", c.name, extra, k, c.in[max(0, k-12):k], way, s.Stats.InvalidUTF8)
					}
					got := fmt.Sprintf("%s %v %v", tokens, s.Stats, err)
					if first == "" {
						first, firstWay = got, way
					} else if got != first {
						t.Errorf("%s, %+v, cut at %d %q: %s:\n%s\n%s:\n%s", c.name, extra, k, c.in[max(0, k-12):k], way, got, firstWay, first)
					}
				})
			}
		}
	}
}

// TestReaderErrorAfterAFullWindow: the bytes in the window when a reader's
// error comes are read before it, as are the bytes that come with it,
// though the error comes on a read of its own after the window was full.
func TestReaderErrorAfterAFullWindow(t *testing.T) {
	in := []byte("<r>" + strings.Repeat("x", 4089) + "&#23") // as long as the window
	var first string
	for _, step := range []int{len(in), 1000} {
		for _, with := range []bool{false, true} {
			s := New(&stopReader{data: in, step: step, err: errStop, with: with}, &Options{BufferSize: len(in)})
			tokens, err := dump(s)
			got := fmt.Sprintf("%s %v %v", tokens, s.Stats, err)
			if !errors.Is(err, errStop) || !strings.Contains(tokens, `xx&#23"`) || s.Stats.Malformed.Total() != 0 {
				t.Errorf("pieces of %d, error with the last bytes %v: %v %v, %.40q...", step, with, err, s.Stats.Malformed, tokens[max(0, len(tokens)-40):])
			}
			if first == "" {
				first = got
			} else if got != first {
				t.Errorf("pieces of %d, error with the last bytes %v: not as the first way", step, with)
			}
		}
	}
}

// endCases are constructs the end of the input cuts short (cut), which
// count nothing but what the bytes read show (cutWant: what no bytes that
// followed could mend), and the same constructs with a byte after them
// that shows the rule broken (whole), which count as they did.
var endCases = []struct {
	name      string
	opts      Options
	cut       string
	cutWant   map[Rule]int
	whole     string
	wholeWant map[Rule]int
}{
	{"character reference, no digits", Options{}, `<r>&#`, nil, `<r>&# </r>`, map[Rule]int{RuleCharRef: 1}},
	{"character reference, digits", Options{}, `<r>&#12`, nil, `<r>&#12a</r>`, map[Rule]int{RuleCharRef: 1}},
	{"character reference, hexadecimal", Options{}, `<r>&#x1F`, nil, `<r>&#x1Fg</r>`, map[Rule]int{RuleCharRef: 1}},
	{"character reference after text read in pieces", Options{}, "<r>" + strings.Repeat("x y ", MaxChunk/2) + "&#1", nil,
		"<r>" + strings.Repeat("x y ", MaxChunk/2) + "&#1 </r>", map[Rule]int{RuleCharRef: 1}},
	{"ampersand", Options{}, `<r>&`, nil, `<r>& </r>`, map[Rule]int{RuleAmpersand: 1}},
	{"entity name", Options{}, `<r>&amp`, nil, `<r>&amp </r>`, map[Rule]int{RuleAmpersand: 1}},
	{"entity name cut in a character", Options{}, "<r>&caf\xC3", nil, "<r>&caf\xC3\xA9 </r>", map[Rule]int{RuleAmpersand: 1}},
	{"entity name too long", Options{}, "<r>&" + strings.Repeat("a", MaxEntityName+1), map[Rule]int{RuleAmpersand: 1},
		"<r>&" + strings.Repeat("a", MaxEntityName+1) + ";</r>", map[Rule]int{RuleAmpersand: 1}},
	{"entity name with resolver", Options{Resolve: func([]byte) ([]byte, Resolution) { return nil, Keep }}, `<r>&e`, nil, `<r>&e </r>`, map[Rule]int{RuleAmpersand: 1}},
	{"reference outside the root", Options{}, `<r/>&#1`, map[Rule]int{RuleTextOutside: 1}, `<r/>&#1 `, map[Rule]int{RuleTextOutside: 1, RuleCharRef: 1}},
	{"control character", Options{}, "<r>x\x01", map[Rule]int{RuleChar: 1}, "<r>x\x01</r>", map[Rule]int{RuleChar: 1}},
	{"non-character cut in its bytes", Options{}, "<r>x\xEF\xBF", nil, "<r>x\xEF\xBF\xBF</r>", map[Rule]int{RuleChar: 1}},
	{"attribute without space", Options{}, `<r><a x="1"y`, nil, `<r><a x="1"y="2"/></r>`, map[Rule]int{RuleAttrSpace: 1}},
	{"element name", Options{}, `<r><a$`, nil, `<r><a$/></r>`, map[Rule]int{RuleName: 1}},
	{"attribute name", Options{Recover: true}, `<r><a $x="1"`, nil, `<r><a $x="1"/></r>`, map[Rule]int{RuleName: 1}},
	{"attribute given twice", Options{}, `<r><a x="1" x="2"`, nil, `<r><a x="1" x="2"/></r>`, map[Rule]int{RuleDuplicateAttr: 1}},
	{"qualified name", Options{}, `<r><a:b:c`, nil, `<r><a:b:c xmlns:a="u"/></r>`, map[Rule]int{RuleQName: 1}},
	{"attribute prefix", Options{}, `<r><a p:x="1"`, nil, `<r><a p:x="1"/></r>`, map[Rule]int{RuleNamespace: 1}},
	{"element prefix", Options{Recover: true}, `<r><p:a`, nil, `<r><p:a/></r>`, map[Rule]int{RuleNamespace: 1}},
	{"less-than in a value", Options{}, `<r><a x="<`, nil, `<r><a x="<"/></r>`, map[Rule]int{RuleLessThanInValue: 1}},
	{"comment ending with a dash", Options{}, `<r><!-- a -`, nil, `<r><!-- a ---></r>`, map[Rule]int{RuleComment: 1}},
	{"comment ending with two dashes", Options{}, `<r><!-- a --`, nil, `<r><!-- a -- --></r>`, map[Rule]int{RuleComment: 1}},
	{"comment ending with two dashes, as tokens", Options{Markup: true}, `<r><!-- a --`, nil, `<r><!-- a -- --></r>`, map[Rule]int{RuleComment: 1}},
	{"comment ending with three dashes", Options{Recover: true}, `<r><!-- a ---`, map[Rule]int{RuleComment: 1}, `<r><!-- a ---></r>`, map[Rule]int{RuleComment: 1}},
	{"comment holding two dashes", Options{Recover: true, Markup: true}, `<r><!-- a -- b`, map[Rule]int{RuleComment: 1}, `<r><!-- a -- b --></r>`, map[Rule]int{RuleComment: 1}},
	{"long comment ending with two dashes", Options{Markup: true}, "<r><!--" + strings.Repeat("a b ", MaxChunk/2) + "--", nil,
		"<r><!--" + strings.Repeat("a b ", MaxChunk/2) + "-- --></r>", map[Rule]int{RuleComment: 1}},
	{"brackets in text", Options{}, `<r>]]`, nil, `<r>]]></r>`, map[Rule]int{RuleCDATAEnd: 1}},
	{"brackets in a value", Options{Recover: true}, `<r><a b="]]>`, nil, `<r><a b="]]>"/>]]></r>`, map[Rule]int{RuleCDATAEnd: 1}},
	{"brackets in a processing instruction", Options{Recover: true}, `<r><?p ]]>`, nil, `<r><?p ]]>?>]]></r>`, map[Rule]int{RuleCDATAEnd: 1}},
	{"end tag", Options{}, `<r></r x`, nil, `<r></r x>`, map[Rule]int{RuleEndTag: 1}},
	{"less-than outside the root", Options{Recover: true}, `<r/><`, nil, `<r/>< `, map[Rule]int{RuleTextOutside: 1}},
	{"comment opener outside the root", Options{Recover: true}, `<r/><!-`, nil, `<r/><!-x`, map[Rule]int{RuleTextOutside: 1}},
	{"CDATA opener outside the root", Options{Recover: true}, `<r/><![CDA`, nil, `<r/><![CDAx`, map[Rule]int{RuleTextOutside: 1}},
	{"doctype opener outside the root", Options{Recover: true}, `<r/><!doc`, nil, `<r/><!dox`, map[Rule]int{RuleTextOutside: 1}},
	{"text outside the root", Options{Recover: true}, `<r/>x`, map[Rule]int{RuleTextOutside: 1}, `<r/>x`, map[Rule]int{RuleTextOutside: 1}},
	{"second root", Options{}, `<r/><a`, nil, `<r/><a/>`, map[Rule]int{RuleSecondRoot: 1}},
	{"declaration late", Options{}, `<r/><?xml ver`, nil, `<r/><?xml version="1.0"?>`, map[Rule]int{RuleDeclaration: 1}},
	{"declaration syntax", Options{}, `<?xml version="1.0" standalone="yes" encoding="UTF-8"`, nil,
		`<?xml version="1.0" standalone="yes" encoding="UTF-8"?><r/>`, map[Rule]int{RuleDeclarationSyntax: 1}},
	{"doctype syntax", Options{Markup: true}, `<!DOCTYPE r SYSTEM`, nil, `<!DOCTYPE r SYSTEM><r/>`, map[Rule]int{RuleDoctypeSyntax: 1}},
	{"doctype out of place", Options{Markup: true}, `<r/><!DOCTYPE r SYSTEM "x`, map[Rule]int{RuleDoctype: 1}, `<r/><!DOCTYPE r>`, map[Rule]int{RuleDoctype: 1}},
}

// TestMalformedAtTheEnd: what the end of the input cuts short is not
// counted, all at once, in pieces, to a clean end or a reader's error; the
// same constructs, with a byte after them that shows the rule broken, are.
// What the bytes read show broken whatever would follow is counted at a
// clean end (cutWant), and where a reader's error ends the input, if the
// scanner reads it: an error ends the scan before a comment or a
// declaration it cuts short is read. RuleNoRoot, which is about the end,
// is TestMalformedNoRoot's.
func TestMalformedAtTheEnd(t *testing.T) {
	for _, c := range endCases {
		t.Run(c.name, func(t *testing.T) {
			var cutWant, wholeWant Malformed
			for r, n := range c.cutWant {
				cutWant[r] = n
			}
			for r, n := range c.wholeWant {
				wholeWant[r] = n
			}
			opts := c.opts
			opts.Spaces = testSpaces
			endWays(t, []byte(c.cut), &opts, true, func(way string, s *Scanner) {
				_, err := dump(s)
				m := s.Stats.Malformed
				m[RuleNoRoot] = 0
				want := cutWant
				if errors.Is(err, errStop) {
					// What the error cuts short is not read: a comment,
					// a declaration; text before it is.
					for r := range NumRules {
						want[r] = min(want[r], m[r])
					}
				}
				if m != want {
					t.Errorf("cut, %s: %v, want %v (%v)", way, m, want, err)
				}
			})
			eachWay(t, []byte(c.whole), &opts, func(way string, s *Scanner) {
				_, err := dump(s)
				if s.Stats.Malformed != wholeWant {
					t.Errorf("whole, %s: %v, want %v (%v)", way, s.Stats.Malformed, wholeWant, err)
				}
			})
		})
	}
}

// TestMalformedNoRoot: an input that ends cleanly before any element is
// counted in RuleNoRoot; one a reader's error ends is not: the error says
// what ended it.
func TestMalformedNoRoot(t *testing.T) {
	for _, in := range []string{``, ` `, `<?xml version="1.0"?>`, `<!-- c -->`} {
		endWays(t, []byte(in), &Options{}, true, func(way string, s *Scanner) {
			_, err := dump(s)
			want := Malformed{RuleNoRoot: 1}
			if err != nil {
				want = Malformed{}
			}
			if s.Stats.Malformed != want {
				t.Errorf("%q, %s: %v, want %v (%v)", in, way, s.Stats.Malformed, want, err)
			}
		})
	}
}

// TestMalformedAttrsCutOnce: attributes past MaxAttrs are counted once
// however often their tag is read again from its start, and not at all in
// a tag the end of the input cuts short.
func TestMalformedAttrsCutOnce(t *testing.T) {
	for pad := 4040; pad < 4096; pad++ {
		in := "<r>" + strings.Repeat("x", pad) + `<a x="1" y="2" z="3" w="4" v="5" u="6"/></r>`
		s := New(&slowReader{data: []byte(in), step: 4096}, &Options{MaxAttrs: 1, BufferSize: 4096})
		if _, err := dump(s); err != nil || s.Stats.AttrsCut != 5 {
			t.Errorf("tag at %d: AttrsCut %d, want 5 (%v)", pad+3, s.Stats.AttrsCut, err)
		}
		in = in[:len(in)-6]
		endWays(t, []byte(in), &Options{MaxAttrs: 1}, true, func(way string, s *Scanner) {
			if dump(s); s.Stats.AttrsCut != 0 {
				t.Errorf("cut short, tag at %d, %s: AttrsCut %d, want 0", pad+3, way, s.Stats.AttrsCut)
			}
		})
	}
}

// FuzzMalformedAtTheEnd holds that what is counted of an input a reader's
// error cuts anywhere is counted of the whole input too, read the same
// way: a place is counted only where the bytes read show the rule broken,
// whatever bytes would follow them, so nothing is counted for what the
// error cuts short. The input is read all at once, and in pieces into
// windows of 64 bytes (where a bound, MaxTokenBytes, acts as it does on
// the whole input); with Recover, with Markup and without either. Where
// the whole input ends with an error, the cuts before where it stopped
// are compared.
func FuzzMalformedAtTheEnd(f *testing.F) {
	for _, c := range malformedCases {
		f.Add([]byte(c.in))
	}
	for _, c := range wellFormed {
		f.Add([]byte(c.in))
	}
	for _, c := range endCases {
		f.Add([]byte(c.whole))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1024 {
			return
		}
		for _, opts := range []Options{{}, {Recover: true}, {Markup: true}} {
			opts.Spaces = testSpaces
			for _, way := range []struct {
				step, window int
				with         bool
			}{{len(data) + 1, 0, true}, {3, 64, false}} {
				o := opts
				o.MaxTokenBytes = way.window
				whole := New(&slowReader{data: data, step: way.step}, &o)
				last := len(data)
				if _, err := dump(whole); err != nil {
					// What is read of a construct an error stops in
					// depends on where the windows end (FuzzMalformed):
					// the cuts before it are compared. The offset of
					// converted input is in its UTF-8.
					if whole.converted {
						continue
					}
					last = int(whole.Offset())
				}
				for k := 0; k <= last; k++ {
					s := New(&stopReader{data: data[:k], step: way.step, err: errStop, with: way.with}, &o)
					_, err := dump(s)
					for r := range NumRules {
						if s.Stats.Malformed[r] > whole.Stats.Malformed[r] {
							t.Fatalf("%+v, cut at %d (%q), pieces of %d: %v, whole: %v (%v)", opts, k, data[max(0, k-16):k], way.step, s.Stats.Malformed, whole.Stats.Malformed, err)
						}
					}
					if s.Stats.InvalidUTF8 > whole.Stats.InvalidUTF8 {
						t.Fatalf("%+v, cut at %d (%q), pieces of %d: %d bytes not UTF-8, whole: %d", opts, k, data[max(0, k-16):k], way.step, s.Stats.InvalidUTF8, whole.Stats.InvalidUTF8)
					}
				}
			}
		}
	})
}
