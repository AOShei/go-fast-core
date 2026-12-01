package xmlscan

import (
	"fmt"
	"strings"
	"testing"
)

// tokensAfterSkips reads doc, skipping every element named "s" with Skip
// (fast) or with Next until the element ends (as Skip read before), and
// writes down every token it is given and how the scan ends.
func tokensAfterSkips(doc string, fast bool, opts *Options) string {
	sc := NewBytes([]byte(doc), opts)
	if opts != nil && opts.BufferSize > 0 {
		sc = New(strings.NewReader(doc), opts) // read through a small window
	}
	var b strings.Builder
	for {
		k := sc.Next()
		switch k {
		case Start:
			fmt.Fprintf(&b, "<%s %d %q", sc.Name(), sc.Space(), sc.URI())
			for i := range sc.NumAttr() {
				space, local, v := sc.AttrAt(i)
				fmt.Fprintf(&b, " %d:%s=%q", space, local, v)
			}
			b.WriteString(">")
			if string(sc.Local()) == "s" {
				if fast {
					fmt.Fprint(&b, sc.Skip())
				} else {
					depth := len(sc.stack)
					ok := true
					for len(sc.stack) >= depth {
						if sc.Next() == EOF {
							ok = false
							break
						}
					}
					fmt.Fprint(&b, ok)
				}
			}
		case End:
			fmt.Fprintf(&b, "</%s %d>", sc.Name(), sc.Space())
		case Text:
			fmt.Fprintf(&b, "%q", sc.Text())
		case EOF:
			fmt.Fprintf(&b, "EOF %v depth %d", sc.Err(), len(sc.stack))
			return b.String()
		default:
			fmt.Fprintf(&b, "[%d %q]", k, sc.Text())
		}
	}
}

// Skip passes over the structure only, and the scan goes on as if it had
// read every token: '>' and quotes in values, namespaces declared inside
// the skipped element, comments, processing instructions and CDATA that
// hold what looks like tags, self-closing tags, elements of the same
// name nested, and errors in the structure (found as before).
func TestSkipFast(t *testing.T) {
	docs := []string{
		`<r><s a="1>2" b='x"y'><t/><u v="</s>">text &amp; more</u></s><after x="1">after</after></r>`,
		`<r xmlns="urn:d"><s xmlns="urn:inner" xmlns:p="urn:p"><p:x p:a="1"/><y/></s><z/><p:q/></r>`,
		`<r><s><!-- <s> </s> --><?pi <s>?><![CDATA[</s><s>]]><s><s/></s></s><k/></r>`,
		`<r><s/><k a="b"/></r>`,
		`<r><s a = "1"  b="2"  /><k/></r>`,
		`<r><s><x></y></s><k/></r>`,       // a mismatched end tag: an error, as before
		`<r><s><x a="1"></x>`,             // the input ends inside
		`<r><s><x a="1" <y/></x></s></r>`, // a '<' in a tag
		`<r><s>` + strings.Repeat(`<x a="12345678901234567890" b="&#233;">t</x>`, 2000) + `</s><k/></r>`,
	}
	for _, doc := range docs {
		for _, opts := range []*Options{nil, {Markup: true}, {Spans: true}, {BufferSize: 64}} {
			slow, fast := tokensAfterSkips(doc, false, opts), tokensAfterSkips(doc, true, opts)
			if slow != fast {
				t.Errorf("%.60q %+v:\nslow %s\nfast %s", doc, opts, slow, fast)
			}
		}
	}
	// Recover and Resolve read token by token, as before.
	for _, doc := range docs {
		opts := &Options{Recover: true}
		if slow, fast := tokensAfterSkips(doc, false, opts), tokensAfterSkips(doc, true, opts); slow != fast {
			t.Errorf("recover %.60q:\nslow %s\nfast %s", doc, slow, fast)
		}
	}
}

// FuzzSkip: on input the scanner reads without an error, Skip leaves the
// scan where reading token by token does. (Inside a skipped element an
// error in the text or the attributes is not looked for, so input with
// one may read further with Skip.)
func FuzzSkip(f *testing.F) {
	f.Add(`<r><s a="1>2"><t/>x</s><k b='c'/></r>`, false)
	f.Add(`<r xmlns:p="u"><s xmlns:p="v"><p:a/></s><p:b/></r>`, true)
	f.Add(`<r><s><!-- <s> --><![CDATA[</s>]]></s></r>`, false)
	f.Fuzz(func(t *testing.T, doc string, markup bool) {
		// Whole in memory, and through a small window, where a tag can
		// be cut by the window's end.
		for _, opts := range []*Options{{Markup: markup}, {Markup: markup, BufferSize: 16}} {
			slow := tokensAfterSkips(doc, false, opts)
			if !strings.HasSuffix(slow, "EOF <nil> depth 0") {
				continue
			}
			if fast := tokensAfterSkips(doc, true, opts); fast != slow {
				t.Fatalf("buffer %d:\nslow %s\nfast %s", opts.BufferSize, slow, fast)
			}
		}
	})
}
