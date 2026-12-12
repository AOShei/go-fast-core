package xmlscan

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// dumpDeep is dump with each Start and End token's depth and namespace
// URI, and each attribute's.
func dumpDeep(s *Scanner) (string, error) {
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
			fmt.Fprintf(&sb, "<%s@%d{%s}#%d", s.Name(), s.Space(), s.URI(), s.Depth())
			for i := 0; i < s.NumAttr(); i++ {
				space, local, value := s.AttrAt(i)
				fmt.Fprintf(&sb, " %s@%d=%q", local, space, value)
			}
			sb.WriteString("> ")
		case End:
			flush()
			fmt.Fprintf(&sb, "</%s@%d{%s}#%d> ", s.Name(), s.Space(), s.URI(), s.Depth())
		case Text:
			text = append(text, s.Text()...)
		case EOF:
			flush()
			return strings.TrimSpace(sb.String()), s.Err()
		}
	}
}

// DeepNames changes nothing for input nested no deeper than MaxDepth: the
// same tokens, the same error, nothing counted.
func TestDeepNamesUnderLimit(t *testing.T) {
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
		for _, recover := range []bool{false, true} {
			plain := NewBytes([]byte(in), &Options{Spaces: testSpaces, MaxDepth: 100, Recover: recover})
			want, wantErr := dumpDeep(plain)
			eachWay(t, []byte(in), &Options{Spaces: testSpaces, MaxDepth: 100, Recover: recover, DeepNames: true}, func(way string, s *Scanner) {
				got, gotErr := dumpDeep(s)
				if got != want || errorText(gotErr) != errorText(wantErr) {
					t.Errorf("%q (%s, recover %v): with DeepNames\n%s %v\nwithout\n%s %v", in, way, recover, got, gotErr, want, wantErr)
				}
				if s.Stats != plain.Stats {
					t.Errorf("%q (%s): counted %+v, without %+v", in, way, s.Stats, plain.Stats)
				}
			})
		}
	}
}

// Past the bound, the elements are given as tokens with their names, their
// namespaces and attributes, at their depth: the same as a scan with no
// bound reads, but for the counts.
func TestDeepNamesAsUnbounded(t *testing.T) {
	inputs := []string{
		`<w:document xmlns:w="urn:w" xmlns:x="urn:x"><w:body>` + strings.Repeat(`<w:tbl><w:tr><w:tc x:k="v">`, 40) +
			`<w:p><w:r><w:t xml:space="preserve"> deep </w:t><w:delText>gone</w:delText><w:instrText>PAGE</w:instrText></w:r></w:p>` +
			strings.Repeat(`</w:tc></w:tr></w:tbl>`, 40) + `<w:p><w:r><w:t>after</w:t></w:r></w:p></w:body></w:document>`,
		`<r>` + strings.Repeat(`<a><b/>`, 30) + `x` + strings.Repeat(`<c k="1"/></a>`, 30) + `<after/></r>`,
		`<r xmlns="urn:d">` + strings.Repeat(`<a>`, 20) + `<!-- c --><![CDATA[<z>]]>&amp;` + strings.Repeat(`</a >`, 20) + `</r>`,
	}
	for _, in := range inputs {
		for _, max := range []int{2, 3, 7, 50} {
			unb := NewBytes([]byte(in), &Options{Spaces: testSpaces, MaxDepth: 1 << 20})
			want, wantErr := dumpDeep(unb)
			if wantErr != nil {
				t.Fatalf("%q: %v", in, wantErr)
			}
			for _, spans := range []bool{false, true} {
				eachWay(t, []byte(in), &Options{Spaces: testSpaces, MaxDepth: max, DeepNames: true, Spans: spans}, func(way string, s *Scanner) {
					got, err := dumpDeep(s)
					if err != nil || got != want {
						t.Fatalf("max %d (%s): got\n%s %v\nwant\n%s", max, way, got, err, want)
					}
					st := s.Stats
					if st.DeepNamed == 0 && max < 20 {
						t.Errorf("max %d (%s): nothing counted", max, way)
					}
					if st.Flattened != 0 || st.DeepBindings != 0 || st.Cuts() != st.DeepNamed {
						t.Errorf("max %d (%s): %+v", max, way, st)
					}
					st.DeepNamed = 0
					if st != unb.Stats {
						t.Errorf("max %d (%s): %+v, without a bound %+v", max, way, st, unb.Stats)
					}
				})
			}
		}
	}
}

// The spans of the tokens past the bound are where they are in the input.
func TestDeepNamesSpans(t *testing.T) {
	in := `<r><a><b k="v">x</b><c/></a></r>`
	unb := NewBytes([]byte(in), &Options{Spans: true})
	want, _ := dumpAll(unb, true)
	s := NewBytes([]byte(in), &Options{Spans: true, MaxDepth: 1, DeepNames: true})
	got, err := dumpAll(s, true)
	if err != nil || got != want {
		t.Errorf("got\n%s %v\nwant\n%s", got, err, want)
	}
}

// A paragraph nested 600 deep: its elements past the bound are tokens, its
// text with them, and what follows is read.
func TestDeepNamesReadsOn(t *testing.T) {
	const depth = 600
	in := `<doc><p>before</p><p>` + strings.Repeat(`<span s="1">`, depth) + `<t>deep</t>` + strings.Repeat(`</span>`, depth) + `</p><p>after</p></doc>`
	eachWay(t, []byte(in), &Options{DeepNames: true}, func(way string, s *Scanner) {
		var text []string
		deepest, spans := 0, 0
		for k := s.Next(); k != EOF; k = s.Next() {
			switch k {
			case Text:
				text = append(text, string(s.Text()))
			case Start:
				if string(s.Name()) == "span" {
					spans++
					if v, ok := s.Attr(NoSpace, "s"); !ok || string(v) != "1" {
						t.Fatalf("%s: span's attribute %q %v", way, v, ok)
					}
				}
				if string(s.Name()) == "t" && s.Depth() != depth+3 {
					t.Errorf("%s: t at depth %d", way, s.Depth())
				}
			}
			deepest = max(deepest, s.Depth())
		}
		if err := s.Err(); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
		if got := strings.Join(text, "|"); got != "before|deep|after" {
			t.Errorf("%s: text %q", way, got)
		}
		if deepest != depth+3 || spans != depth {
			t.Errorf("%s: deepest %d, %d spans", way, deepest, spans)
		}
		// doc and p take two levels: the rest of the spans and t are past
		// the bound.
		if want := depth + 1 - (DefaultMaxDepth - 2); s.Stats.DeepNamed != want || s.Stats.Flattened != 0 {
			t.Errorf("%s: %+v, want %d", way, s.Stats, want)
		}
		const msg = "bounds of the XML scanner reached: 91 elements nested too deep read without their end tags matched to their start tags"
		if got := s.Stats.CutMessage(); got != msg {
			t.Errorf("%s: message %q", way, got)
		}
	})
}

// An end tag past the bound closes the innermost element open there,
// whatever its name, and its End token has the name it writes: counted,
// not matched. One within the bound is matched as ever.
func TestDeepNamesEndNotMatched(t *testing.T) {
	in := `<r><a><b>x</c></d></r>`
	s := NewBytes([]byte(in), &Options{MaxDepth: 1, DeepNames: true})
	got, err := dumpDeep(s)
	if want := `<r@0{}#1> <a@0{}#2> <b@0{}#3> "x" </c@0{}#2> </d@0{}#1> </r@0{}#0>`; err != nil || got != want {
		t.Errorf("got\n%s %v\nwant\n%s", got, err, want)
	}
	s = NewBytes([]byte(`<r><a>x</b></r>`), &Options{MaxDepth: 2, DeepNames: true})
	if _, err := dumpDeep(s); !errors.Is(err, ErrSyntax) {
		t.Errorf("within the bound: %v", err)
	}
}

// Prefixes past the bound are resolved with the declarations in force at
// the bound. An element that declares namespaces past it has them not
// read: it and what is inside it are in no namespace known, its attributes
// with a prefix too, until it ends; xml stays bound.
func TestDeepNamesNamespaces(t *testing.T) {
	in := `<r xmlns="urn:d" xmlns:a="urn:a"><a:x a:k="1">` +
		`<a:y xmlns:a="urn:b" a:k="2" xml:lang="fr"><a:z a:k="3"/><q/></a:y>` +
		`<a:w a:k="4"/><v/></a:x></r>`
	spaces := map[string]Space{"urn:a": FirstSpace, "urn:b": FirstSpace + 1, "urn:d": FirstSpace + 2}
	eachWay(t, []byte(in), &Options{Spaces: spaces, MaxDepth: 1, DeepNames: true}, func(way string, s *Scanner) {
		got, err := dumpDeep(s)
		want := `<r@5{urn:d}#1 xmlns@0="urn:d" a@2="urn:a"> <a:x@3{urn:a}#2 k@3="1"> ` +
			`<a:y@2{}#3 a@2="urn:b" k@2="2" lang@1="fr"> <a:z@2{}#4 k@2="3"> </a:z@2{}#3> <q@2{}#4> </q@2{}#3> </a:y@2{}#2> ` +
			`<a:w@3{urn:a}#3 k@3="4"> </a:w@3{urn:a}#2> <v@5{urn:d}#3> </v@5{urn:d}#2> </a:x@3{urn:a}#1> </r@5{urn:d}#0>`
		if err != nil || got != want {
			t.Errorf("%s: got\n%s %v\nwant\n%s", way, got, err, want)
		}
		if s.Stats.DeepBindings != 1 || s.Stats.DeepNamed != 6 {
			t.Errorf("%s: %+v", way, s.Stats)
		}
		if msg := s.Stats.CutMessage(); !strings.HasSuffix(msg, ", 1 namespace declaration of an element nested too deep not read") {
			t.Errorf("%s: message %q", way, msg)
		}
	})
	// A prefix not declared past the bound ends the scan, as anywhere;
	// with Recover it is a namespace not known, counted.
	bad := `<r><a><q:b/></a></r>`
	if _, err := dumpDeep(NewBytes([]byte(bad), &Options{MaxDepth: 1, DeepNames: true})); !errors.Is(err, ErrSyntax) || !strings.Contains(err.Error(), `prefix "q" is not declared`) {
		t.Errorf("undeclared: %v", err)
	}
	s := NewBytes([]byte(bad), &Options{MaxDepth: 1, DeepNames: true, Recover: true})
	got, err := dumpDeep(s)
	if want := `<r@0{}#1> <a@0{}#2> <q:b@2{}#3> </q:b@2{}#2> </a@0{}#1> </r@0{}#0>`; err != nil || got != want || s.Stats.Malformed[RuleNamespace] != 1 {
		t.Errorf("undeclared with Recover: got\n%s %v %+v\nwant\n%s", got, err, s.Stats, want)
	}
	// Inside an element that declares, a prefix it may declare is no
	// error.
	s = NewBytes([]byte(`<r><a xmlns:q="urn:q"><q:b q:k="v"/></a></r>`), &Options{MaxDepth: 1, DeepNames: true})
	got, err = dumpDeep(s)
	if want := `<r@0{}#1> <a@2{}#2 q@2="urn:q"> <q:b@2{}#3 k@2="v"> </q:b@2{}#2> </a@2{}#1> </r@0{}#0>`; err != nil || got != want {
		t.Errorf("declared past the bound: got\n%s %v\nwant\n%s", got, err, want)
	}
}

// Elements left open past the bound at the end of the input are closed
// with Recover by End tokens with no name; without it the scan ends with
// ErrSyntax, as for elements within the bound.
func TestDeepNamesCutOff(t *testing.T) {
	in := `<r><a><b><c>x`
	eachWay(t, []byte(in), &Options{MaxDepth: 2, DeepNames: true, Recover: true}, func(way string, s *Scanner) {
		got, err := dumpDeep(s)
		if want := `<r@0{}#1> <a@0{}#2> <b@0{}#3> <c@0{}#4> "x" <@2{}#3> <@2{}#2> </a@0{}#1> </r@0{}#0>`; err != nil || strings.ReplaceAll(got, "</@", "<@") != want {
			t.Errorf("%s: got\n%s %v\nwant\n%s", way, got, err, want)
		}
		if s.Depth() != 0 || s.Stats.Repairs != 1 || s.Stats.DeepNamed != 2 {
			t.Errorf("%s: depth %d, %+v", way, s.Depth(), s.Stats)
		}
	})
	if _, err := dumpDeep(NewBytes([]byte(in), &Options{MaxDepth: 2, DeepNames: true})); !errors.Is(err, ErrSyntax) {
		t.Errorf("without Recover: %v", err)
	}
}

// Damaged markup past the bound still ends the scan, as with FlattenDeep.
func TestDeepNamesStillStrict(t *testing.T) {
	cases := map[string]string{
		"stray < inside":       `<r>` + strings.Repeat("<a>", 5) + `a < b` + strings.Repeat("</a>", 5) + `</r>`,
		"bad attribute inside": `<r>` + strings.Repeat("<a>", 5) + `<a x=1/>` + strings.Repeat("</a>", 5) + `</r>`,
		"end tag too many":     `<r>` + strings.Repeat("<a>", 5) + strings.Repeat("</a>", 7),
	}
	for name, in := range cases {
		eachWay(t, []byte(in), &Options{MaxDepth: 3, DeepNames: true}, func(way string, s *Scanner) {
			if _, err := dumpDeep(s); !errors.Is(err, ErrSyntax) {
				t.Errorf("%s (%s): %v", name, way, err)
			}
		})
	}
}

// Skip passes over an element past the bound, or one with elements past
// it inside, and AppendText gathers the text inside either.
func TestDeepNamesSkip(t *testing.T) {
	in := `<r><a>` + strings.Repeat("<b>", 10) + "x" + strings.Repeat("</b>", 10) + `</a><c>y</c></r>`
	for _, recover := range []bool{false, true} {
		opts := &Options{MaxDepth: 4, DeepNames: true, Recover: recover}
		s := NewBytes([]byte(in), opts)
		s.Next() // r
		s.Next() // a
		if !s.Skip() {
			t.Fatalf("skip: %v", s.Err())
		}
		if s.Next() != Start || string(s.Name()) != "c" || s.Depth() != 2 {
			t.Fatalf("after skip: %v %s %d %v", s.Kind(), s.Name(), s.Depth(), s.Err())
		}
		// What Skip passes over is not cut for the caller: nothing of
		// it is given (CORE-R11; until then the 8 elements were counted,
		// with Recover and without).
		if s.Stats.DeepNamed != 0 {
			t.Errorf("counted %+v", s.Stats)
		}

		s.ResetBytes([]byte(in), opts)
		for s.Next() != EOF && s.Depth() < 7 {
		}
		if !s.Skip() {
			t.Fatalf("skip from past the bound: %v", s.Err())
		}
		if s.Next() != End || string(s.Name()) != "b" || s.Depth() != 5 {
			t.Fatalf("after skip from past the bound: %v %s %d", s.Kind(), s.Name(), s.Depth())
		}

		s.ResetBytes([]byte(in), opts)
		s.Next()
		s.Next()
		if got := string(s.AppendText(nil)); got != "x" || s.Depth() != 1 {
			t.Errorf("text %q, depth %d, %v", got, s.Depth(), s.Err())
		}
	}
}

// An empty-element tag past the bound gives a Start and an End with its
// name, Depth counting it after the Start and not after the End, whether
// Skip is called on its Start or not, and where the input ends right after
// it, the elements left open are closed after its End.
func TestDeepNamesEmptyElement(t *testing.T) {
	in := `<r><a><b><e x="1"/><f/>t</b></a></r>`
	eachWay(t, []byte(in), &Options{MaxDepth: 2, DeepNames: true}, func(way string, s *Scanner) {
		got, err := dumpDeep(s)
		if want := `<r@0{}#1> <a@0{}#2> <b@0{}#3> <e@0{}#4 x@0="1"> </e@0{}#3> <f@0{}#4> </f@0{}#3> "t" </b@0{}#2> </a@0{}#1> </r@0{}#0>`; err != nil || got != want {
			t.Errorf("%s: got\n%s %v\nwant\n%s", way, got, err, want)
		}
	})
	s := NewBytes([]byte(in), &Options{MaxDepth: 2, DeepNames: true})
	for s.Next() != Start || string(s.Name()) != "e" {
	}
	if !s.Skip() || s.Depth() != 3 {
		t.Fatalf("skip: depth %d, %v", s.Depth(), s.Err())
	}
	if s.Next() != Start || string(s.Name()) != "f" || s.Depth() != 4 {
		t.Fatalf("after skip: %v %s %d", s.Kind(), s.Name(), s.Depth())
	}
	cut := `<r><a><b><e/>`
	eachWay(t, []byte(cut), &Options{MaxDepth: 2, DeepNames: true, Recover: true}, func(way string, s *Scanner) {
		got, err := dumpDeep(s)
		if want := `<r@0{}#1> <a@0{}#2> <b@0{}#3> <e@0{}#4> </e@0{}#3> <@2{}#2> </a@0{}#1> </r@0{}#0>`; err != nil || strings.ReplaceAll(got, "</@", "<@") != want {
			t.Errorf("%s: got\n%s %v\nwant\n%s", way, got, err, want)
		}
	})
}

// Tags past the bound longer than the token limit are cut as any tag is.
func TestDeepNamesTagsCut(t *testing.T) {
	long := strings.Repeat("n", 40)
	in := `<r><a><` + long + ` k="` + strings.Repeat("v", 40) + `">x</` + long + `></a></r>`
	opts := &Options{MaxDepth: 1, DeepNames: true, MaxTokenBytes: 24}
	eachWay(t, []byte(in), opts, func(way string, s *Scanner) {
		got, err := dumpDeep(s)
		if err != nil || !strings.Contains(got, `"x" </nnnnn`) || !strings.HasSuffix(got, `</a@0{}#1> </r@0{}#0>`) {
			t.Errorf("%s: %s %v", way, got, err)
		}
		if s.Stats.TagsCut != 2 || s.Stats.DeepNamed != 2 {
			t.Errorf("%s: %+v", way, s.Stats)
		}
	})
}

// A document nested a million deep is read in memory that does not grow
// with its depth: every element is a token, none is kept.
func TestDeepNamesBomb(t *testing.T) {
	const n = 1_000_000
	in := strings.Repeat("<a>", n) + "x" + strings.Repeat("</a>", n)
	s := NewBytes([]byte(in), &Options{DeepNames: true})
	starts, ends, deepest := 0, 0, 0
	var text string
	for k := s.Next(); k != EOF; k = s.Next() {
		switch k {
		case Start:
			starts++
		case End:
			ends++
		case Text:
			text += string(s.Text())
		}
		deepest = max(deepest, s.Depth())
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if starts != n || ends != n || deepest != n || text != "x" || s.Stats.DeepNamed != n-DefaultMaxDepth {
		t.Errorf("starts %d ends %d deepest %d text %q %+v", starts, ends, deepest, text, s.Stats)
	}
	if cap(s.stack) > 2*DefaultMaxDepth || cap(s.names) > 4*DefaultMaxDepth {
		t.Errorf("stack grew to %d, names to %d", cap(s.stack), cap(s.names))
	}
}

// FuzzDeepNames holds DeepNames to what it promises: where the scan
// without it ends with no ErrDepth, the scan with it is the same, token
// for token, with the same error and the same counts; where the scan with
// it and a scan with no bound both end without error, and no namespace is
// declared past the bound, they read the same tokens, names, namespaces,
// attributes and depths, and count the same but for DeepNamed.
func FuzzDeepNames(f *testing.F) {
	for _, s := range []string{
		`<a><b><c><d><e>x</e></d></c></b></a>`,
		`<a xmlns:p="urn:a"><b><c><p:d p:k="v"><e/>y</p:d></c></b><f>z</f></a>`,
		`<a><b><c><d xmlns:q="urn:q"><q:e/></d></c></b></a>`,
		`<a><b><c><d><e></f></d></c></b></a>`,
		`<a><b><c><d><e>&x;</e></d></c></b></a>`,
		`<a><b><c>`,
		`<a><b><c><d xml:lang="fr"><e/></d></c></b></a>`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		const depth = 3
		for _, recover := range []bool{false, true} {
			plain := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: depth, Recover: recover})
			want, wantErr := dumpDeep(plain)
			deep := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: depth, Recover: recover, DeepNames: true})
			got, err := dumpDeep(deep)
			if !errors.Is(wantErr, ErrDepth) && plain.Stats.Flattened == 0 && (got != want || errorText(err) != errorText(wantErr) || deep.Stats != plain.Stats) {
				t.Fatalf("recover %v, under the limit, with DeepNames:\n%s %v %+v\nwithout:\n%s %v %+v", recover, got, err, deep.Stats, want, wantErr, plain.Stats)
			}
			if deep.Depth() != 0 && err == nil {
				t.Fatalf("recover %v: depth %d at the end", recover, deep.Depth())
			}
			if err != nil || recover || deep.Stats.DeepBindings > 0 {
				continue
			}
			unb := NewBytes(data, &Options{Spaces: testSpaces, MaxDepth: 1 << 20})
			unbounded, unbErr := dumpDeep(unb)
			if unbErr != nil || unb.Stats.NamesCut > 0 {
				continue
			}
			st := deep.Stats
			st.DeepNamed = 0
			if got != unbounded || st != unb.Stats {
				t.Fatalf("with DeepNames:\n%s %+v\nwith no bound:\n%s %+v", got, deep.Stats, unbounded, unb.Stats)
			}
		}
	})
}
