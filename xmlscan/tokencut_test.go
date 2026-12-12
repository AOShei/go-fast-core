package xmlscan

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-fast-docs/go-fast-core/limittest"
)

// dumpAll is dump with every kind of token: a run of Text tokens is one
// entry, and so is a run of Comment tokens, whatever the pieces; with
// spans, each entry ends with its span, a run's from its first start to
// its last end.
func dumpAll(s *Scanner, spans bool) (string, error) {
	var sb strings.Builder
	var run []byte
	var runKind Kind
	var runStart, runEnd int64
	flush := func() {
		if runKind != EOF {
			fmt.Fprintf(&sb, "%v%q", runKind, run)
			if spans {
				fmt.Fprintf(&sb, "@%d-%d", runStart, runEnd)
			}
			sb.WriteByte(' ')
		}
		run, runKind = nil, EOF
	}
	for {
		k := s.Next()
		start, end := s.Span()
		if k != runKind || k != Text && k != Comment {
			flush()
		}
		switch k {
		case Text, Comment:
			if runKind == EOF {
				runKind, runStart = k, start
			}
			run = append(run, s.Text()...)
			runEnd = end
			continue
		case Start:
			fmt.Fprintf(&sb, "<%s", s.Name())
			for i := 0; i < s.NumAttr(); i++ {
				space, local, value := s.AttrAt(i)
				fmt.Fprintf(&sb, " %s@%d=%q", local, space, value)
			}
			sb.WriteString(">")
		case End:
			fmt.Fprintf(&sb, "</%s>", s.Name())
		case PI:
			fmt.Fprintf(&sb, "<?%s %q?>", s.Target(), s.Text())
		case Doctype:
			fmt.Fprintf(&sb, "<!%q>", s.Text())
		case EOF:
			return strings.TrimSpace(sb.String()), s.Err()
		}
		if spans {
			fmt.Fprintf(&sb, "@%d-%d", start, end)
		}
		sb.WriteByte(' ')
	}
}

func (k Kind) String() string {
	return [...]string{"EOF", "Start", "End", "Text", "Comment", "PI", "Doctype"}[k]
}

// cutCounts are the counts of Stats a cut at the token limit makes.
func cutCounts(st *Stats) string {
	return fmt.Sprintf("tags %d, PIs %d, doctypes %d, references %d", st.TagsCut, st.PIsCut, st.DoctypesCut, st.RefsCut)
}

// eachReader is eachWay, with also a reader that gives its last bytes
// with io.EOF (iotest.DataErrReader) and one that gives a byte at a time:
// the bytes read past a full window to see whether the input ends there
// are kept, with what the reader said after them.
func eachReader(t *testing.T, input []byte, opts *Options, check func(name string, s *Scanner)) {
	t.Helper()
	eachWay(t, input, opts, check)
	check("data with EOF", New(iotest.DataErrReader(bytes.NewReader(input)), opts))
	check("one byte at a time", New(iotest.OneByteReader(bytes.NewReader(input)), opts))
}

// TestTokenCut: a construct longer than MaxTokenBytes is cut there,
// counted in Stats (TagsCut, PIsCut, DoctypesCut, RefsCut, which Cuts
// adds up for limit.exceeded), and the scan reads on after it, the same
// every way the input comes in, the spans of what follows as they are
// without the bound. Up to v0.6.2 each of these ended the scan with
// ErrTokenTooLarge (a comment or CDATA section of bytes that continue no
// character did too).
func TestTokenCut(t *testing.T) {
	v := strings.Repeat("v", 100)
	n := strings.Repeat("n", 70)
	var attrs string
	for i := range 20 {
		attrs += fmt.Sprintf(` a%02d="1"`, i)
	}
	const limit = 64
	room := limit - 3 // what a start tag cut keeps, but a closing quote and "/>"
	for _, c := range []struct {
		name, in string
		opts     Options
		want     string // the tokens read with the bound
		cuts     string // cutCounts
		err      string
	}{
		{"value", `<r><a x="1" big="` + v + `" y="2">after</a></r>`, Options{},
			`<r> <a x@0="1" big@0="` + v[:room-len(`<a x="1" big="`)] + `"> Text"after" </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"value and MaxValueBytes", `<r><a x="1" big="` + v + `" y="2">after</a></r>`, Options{MaxValueBytes: 10},
			`<r> <a x@0="1" big@0="vvvvvvvvvv" y@0="2"> Text"after" </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"value, then the end of an empty-element tag", `<r><a big="` + v + `"/>after</r>`, Options{},
			`<r> <a big@0="` + v[:room-len(`<a big="`)] + `"> </a> Text"after" </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"value cut short of a reference", `<r><a big="x` + strings.Repeat("é", 20) + `&amp;` + v + `"/>after</r>`, Options{MaxValueBytes: 42},
			`<r> <a big@0="x` + strings.Repeat("é", 20) + `"> </a> Text"after" </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"value cut short of a character", `<r><a big="x` + strings.Repeat("é", 50) + `"/>after</r>`, Options{MaxValueBytes: 40},
			`<r> <a big@0="x` + strings.Repeat("é", 19) + `"> </a> Text"after" </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"element name", `<r><` + n + ` a="1">t</` + n + `></r>`, Options{},
			`<r> <` + n[:room-1] + `> Text"t" </` + n[:room-1] + `> </r>`, "tags 2, PIs 0, doctypes 0, references 0", ""},
		{"too many attributes", `<r><a` + attrs + `>t</a></r>`, Options{},
			`<r> <a` + strings.ReplaceAll(attrs[:7*8], `="1"`, `@0="1"`) + `> Text"t" </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"processing instruction", `<r><?p ` + v + `?>after</r>`, Options{Markup: true},
			`<r> <?p "` + v[:limit-len("<?p ")] + `"?> Text"after" </r>`, "tags 0, PIs 1, doctypes 0, references 0", ""},
		{"processing instruction, not a token", `<r><?p ` + v + `?>after</r>`, Options{},
			`<r> Text"after" </r>`, "tags 0, PIs 1, doctypes 0, references 0", ""},
		{"document type declaration, not a token", `<!DOCTYPE r SYSTEM "` + v + `"><r>t</r>`, Options{},
			`<r> Text"t" </r>`, "tags 0, PIs 0, doctypes 1, references 0", ""},
		{"document type declaration, a token", `<!DOCTYPE r SYSTEM "` + v + `"><r>t</r>`, Options{Markup: true},
			fmt.Sprintf("<!%q> <r> Text\"t\" </r>", ` r SYSTEM "`+v[:limit-len(`<!DOCTYPE r SYSTEM "`)]), "tags 0, PIs 0, doctypes 1, references 0", ""},
		{"internal subset past the bound, not a token", `<!DOCTYPE r SYSTEM "` + v + `" [<!ENTITY a "b">]><r/>`, Options{},
			``, "tags 0, PIs 0, doctypes 1, references 0", "xmlscan: a document type declaration with an internal subset is not accepted (at byte 0)"},
		{"character reference", `<r>&#` + strings.Repeat("0", 100) + `65;after</r>`, Options{},
			`<r> Text"&#` + strings.Repeat("0", 100) + `65;after" </r>`, "tags 0, PIs 0, doctypes 0, references 1", ""},
		{"entity reference in a window shorter than its name", `<r>&` + strings.Repeat("e", 63) + `;after</r>`, Options{Recover: true},
			`<r> Text"&` + strings.Repeat("e", 63) + `;after" </r>`, "tags 0, PIs 0, doctypes 0, references 1", ""},
		{"error past the bound", `<r><a big="` + v + `" c d="1">t</a></r>`, Options{},
			`<r>`, "tags 1, PIs 0, doctypes 0, references 0", "xmlscan: malformed XML at byte 3: attribute without a value"},
		{"end of the input in a tag", `<r><a big="` + v, Options{Recover: true},
			`<r> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"end of the input in a tag, not recovered", `<r><a big="` + v, Options{},
			`<r>`, "tags 1, PIs 0, doctypes 0, references 0", "xmlscan: malformed XML at byte 3: unexpected end of input"},
		{"no closing quote", `<r><a big="` + v + `<b/>after</r>`, Options{Recover: true},
			`<r> <a big@0="` + v[:room-len(`<a big="`)] + `"> <b> </b> Text"after" </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"no closing quote, with a '>'", `<r><a big="x>` + v + `<b/>after</r>`, Options{Recover: true},
			`<r> <a big@0="x"> <b> </b> Text"after" </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
	} {
		opts := c.opts
		opts.MaxTokenBytes = limit
		eachReader(t, []byte(c.in), &opts, func(way string, s *Scanner) {
			got, err := dumpAll(s, false)
			if got != c.want || fmt.Sprint(err) != fmt.Sprint(errorOrNil(c.err)) || cutCounts(&s.Stats) != c.cuts {
				t.Errorf("%s, %s: %v %s\n%s\nwant\n%s", c.name, way, err, cutCounts(&s.Stats), got, c.want)
			}
			if s.Stats.Cuts() == 0 || !strings.Contains(s.Stats.CutMessage(), "token limit") {
				t.Errorf("%s, %s: Cuts %d, %q", c.name, way, s.Stats.Cuts(), s.Stats.CutMessage())
			}
		})
	}
}

func errorOrNil(s string) error {
	if s == "" {
		return nil
	}
	return errors.New(s)
}

// TestTokenCutFound: what the differential against v0.6.2 and
// FuzzTokenCut found the first cutting left to ErrTokenTooLarge. A window
// full of text that starts with a CR, or a character cut short, before a
// '&' that runs past it: safeCut keeps them back with the '&', and they
// are read first (textBefore). A start tag cut whose white space had no
// room before what ends it: a value without quotes, with Recover, ran on
// past the '<' that ends the tag, and an error without it was not seen,
// also where an attribute with no name followed it (tagDone keeps one
// byte of it). A value without quotes cut to nothing
// before a reference: the attribute is left out. A comment whose window
// holds a line break and then bytes that continue no character: chunkEnd
// went back over them, and over the line break, to nothing.
func TestTokenCutFound(t *testing.T) {
	d, v := strings.Repeat("0", 30), strings.Repeat("v", 40)
	for _, c := range []struct {
		name, in string
		opts     Options
		want     string
		cuts     string
		err      string
	}{
		{"CR before a reference", "<r>\r&#" + d + "65;</r>", Options{MaxTokenBytes: 16},
			`<r> Text"\n&#` + d + `65;" </r>`, "tags 0, PIs 0, doctypes 0, references 1", ""},
		{"a character cut short before a reference", "<r>t\xe2&#" + d + "65;</r>", Options{MaxTokenBytes: 16},
			`<r> Text"t` + "\ufffd" + `&#` + d + `65;" </r>`, "tags 0, PIs 0, doctypes 0, references 1", ""},
		{"a value without quotes, then '<'", "<r><a x=" + v + " <b/></r>", Options{Recover: true, MaxTokenBytes: 16},
			`<r> <a x@0="vvvvvvvv"> <b> </b> </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
		{"an error after white space", "<r><a bbbbbbbbbbb   y/></r>", Options{MaxTokenBytes: 16},
			`<r>`, "tags 1, PIs 0, doctypes 0, references 0", "xmlscan: malformed XML at byte 3: attribute without a value"},
		{"an error after white space and no name", "<r><aaaaaaaaaaaa   =x/></r>", Options{MaxTokenBytes: 16},
			`<r>`, "tags 0, PIs 0, doctypes 0, references 0", "xmlscan: malformed XML at byte 3: attribute without a value"},
		{"a comment's line break, then bytes that continue no character", "<r><!--x\r\n" + strings.Repeat("\xad", 30) + "--></r>", Options{Markup: true, MaxTokenBytes: 16},
			`<r> Comment"x\n` + strings.Repeat("\ufffd", 30) + `" </r>`, "tags 0, PIs 0, doctypes 0, references 0", ""},
		{"a value without quotes cut to nothing", "<r><a b=&amp" + v + " c='1'/></r>", Options{Recover: true, MaxTokenBytes: 16},
			`<r> <a c@0="1"> </a> </r>`, "tags 1, PIs 0, doctypes 0, references 0", ""},
	} {
		eachReader(t, []byte(c.in), &c.opts, func(way string, s *Scanner) {
			got, err := dumpAll(s, false)
			if strings.TrimSpace(got) != c.want || fmt.Sprint(err) != fmt.Sprint(c.err) && (c.err != "" || err != nil) || cutCounts(&s.Stats) != c.cuts {
				t.Errorf("%s, %s: %v, %s\n%s\nwant %q, %s\n%s", c.name, way, err, cutCounts(&s.Stats), got, c.err, c.cuts, c.want)
			}
		})
	}
}

// TestTokenCutSpans: what follows a construct cut at the token limit has
// the spans it has without the bound, and the Start token of a tag cut
// spans all of it. (The PI token of a processing instruction cut spans
// what it holds, as a Doctype token cut does: it is handed out before
// the rest is read.)
func TestTokenCutSpans(t *testing.T) {
	v := strings.Repeat("v", 100)
	for _, in := range []string{
		`<r><a x="1" big="` + v + `" y="2">after</a></r>`,
		`<r><a big="` + v + `"/>after</r>`,
		`<r><` + strings.Repeat("n", 70) + `>t</` + strings.Repeat("n", 70) + `>after</r>`,
		`<r><a>t</a ` + v + `>after</r>`,
		`<r><?p ` + v + `?>after</r>`,
		`<r><!--` + v + `-->after</r>`,
	} {
		for _, opts := range []Options{{Spans: true}, {Spans: true, Recover: true, Markup: true}} {
			plain, _ := dumpAll(NewBytes([]byte(in), &opts), true)
			opts.MaxTokenBytes = 64
			eachReader(t, []byte(in), &opts, func(way string, s *Scanner) {
				got, err := dumpAll(s, true)
				noPI := func(d string) []string { return spanRE.FindAllString(piRE.ReplaceAllString(d, ""), -1) }
				if gs, ps := noPI(got), noPI(plain); err != nil || fmt.Sprint(gs) != fmt.Sprint(ps) {
					t.Errorf("%.30s, %s: %v\n%s\nwithout the bound:\n%s", in, way, err, got, plain)
				}
			})
		}
	}
}

var spanRE, piRE = regexp.MustCompile(`@[0-9]+-[0-9]+`), regexp.MustCompile(`<\?[^ ]* "[^"]*"\?>@[0-9]+-[0-9]+`)

// TestTokenCutSameAsWithout: where a construct is longer than the token
// limit and the bound cuts nothing of it (white space between attributes,
// in an end tag; text and comments, read in pieces; a comment or CDATA
// section of bytes that continue no character, which v0.6.2 read until
// the window was full and ended with ErrTokenTooLarge), the input reads
// as it does without the bound, and nothing is counted as cut.
func TestTokenCutSameAsWithout(t *testing.T) {
	for _, in := range []string{
		`<r><a` + strings.Repeat(" ", 100) + `b="1"` + strings.Repeat("\n", 100) + `c = '2'` + strings.Repeat("\t", 100) + `/>t</r>`,
		`<r><a>t</a` + strings.Repeat(" ", 100) + `></r>`,
		`<r><a>t</a ` + strings.Repeat("x", 100) + `></r>`,
		`<r><!--` + strings.Repeat("\x80", 200) + `-->after<![CDATA[` + strings.Repeat("\xbf", 200) + `]]></r>`,
		`<r>` + strings.Repeat("text ", 100) + `<!--` + strings.Repeat("comment ", 100) + `--></r>`,
		`<r><a b="x>` + `<c/>after</a></r>`,
	} {
		for _, opts := range []Options{{}, {Recover: true, Markup: true}} {
			want, wantErr := dumpAll(NewBytes([]byte(in), &opts), false)
			plain := NewBytes([]byte(in), &opts)
			dumpAll(plain, false)
			opts.MaxTokenBytes = 64
			eachReader(t, []byte(in), &opts, func(way string, s *Scanner) {
				got, err := dumpAll(s, false)
				if got != want || fmt.Sprint(err) != fmt.Sprint(wantErr) || s.Stats != plain.Stats {
					t.Errorf("%.30q, %s: %v %+v\n%s\nwithout the bound: %v %+v\n%s", in, way, err, s.Stats, got, wantErr, plain.Stats, want)
				}
			})
		}
	}
}

// TestTokenCutSkip: Skip passes over an element with a tag cut at the
// token limit inside, and the scan reads on after it; nothing is counted,
// as nothing inside is given (CORE-R11; until then the two tags cut were
// counted).
func TestTokenCutSkip(t *testing.T) {
	n := strings.Repeat("n", 70)
	in := `<r><s><a big="` + strings.Repeat("v", 100) + `"/><` + n + `></` + n + `></s>after</r>`
	eachReader(t, []byte(in), &Options{MaxTokenBytes: 64}, func(way string, s *Scanner) {
		s.Next() // <r>
		s.Next() // <s>
		if !s.Skip() {
			t.Fatalf("%s: Skip: %v", way, s.Err())
		}
		got, err := dumpAll(s, false)
		if err != nil || got != `Text"after" </r>` || s.Stats.TagsCut != 0 {
			t.Errorf("%s: %v %+v %s", way, err, s.Stats, got)
		}
	})
}

// TestTokenCutReaderError: a reader's error that comes with the bytes
// read past a full window, or right after them, ends the scan there, as
// it ends it anywhere: after what came before it is read.
func TestTokenCutReaderError(t *testing.T) {
	stop := errors.New("stop")
	in := []byte(`<r><a big="` + strings.Repeat("v", 100) + `">after</a></r>`)
	for n := 60; n <= 72; n++ {
		var want string
		for _, r := range []io.Reader{
			io.MultiReader(bytes.NewReader(in[:n]), iotest.ErrReader(stop)),
			iotest.DataErrReader(io.MultiReader(bytes.NewReader(in[:n]), iotest.ErrReader(stop))),
			iotest.OneByteReader(io.MultiReader(bytes.NewReader(in[:n]), iotest.ErrReader(stop))),
		} {
			s := New(r, &Options{MaxTokenBytes: 64})
			got, err := dumpAll(s, false)
			if !errors.Is(err, stop) {
				t.Errorf("%d bytes: %v %s", n, err, got)
			}
			if want == "" {
				want = got
			} else if got != want {
				t.Errorf("%d bytes: %s, want %s", n, got, want)
			}
		}
	}
}

// repeatReader gives n bytes c.
type repeatReader struct {
	c byte
	n int
}

func (r *repeatReader) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, io.EOF
	}
	m := min(len(p), r.n)
	for i := range p[:m] {
		p[i] = r.c
	}
	r.n -= m
	return m, nil
}

// TestTokenCutMemory: a value of 200 MiB, read through a reader and from
// memory, is cut at the token limit, and the scan reads on to the text
// after it, holding memory in proportion to the limit (limittest.Ceiling
// of it), not to the value: the window, and the kept part of the tag.
func TestTokenCutMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("reads 200 MiB")
	}
	const size = 200 << 20
	head, tail := `<r>before<image href="data:image/png;base64,`, `" width="10"/>after</r>`
	data := make([]byte, 0, len(head)+size+len(tail))
	data = append(data, head...)
	data = append(data, bytes.Repeat([]byte("A"), size)...)
	data = append(data, tail...)
	for _, limit := range []int64{limittest.Low, limittest.High} {
		for _, c := range []struct {
			way      string
			maxValue int
		}{{"reader", 0}, {"reader", 1 << 20}, {"bytes", 0}, {"bytes", 1 << 20}} {
			way := c.way
			var got []string
			var err error
			var st Stats
			u := limittest.Measure(func() {
				var s *Scanner
				if way == "reader" {
					r := io.MultiReader(strings.NewReader(head), &repeatReader{c: 'A', n: size}, strings.NewReader(tail))
					s = New(r, &Options{MaxTokenBytes: int(limit), MaxValueBytes: c.maxValue})
				} else {
					s = NewBytes(data, &Options{MaxTokenBytes: int(limit), MaxValueBytes: c.maxValue})
				}
				for k := s.Next(); k != EOF; k = s.Next() {
					switch k {
					case Start:
						href, _ := s.Attr(NoSpace, "href")
						width, _ := s.Attr(NoSpace, "width")
						got = append(got, fmt.Sprintf("<%s %d %s>", s.Name(), len(href), width))
					case Text:
						got = append(got, string(s.Text()))
					}
				}
				err, st = s.Err(), s.Stats
				s.Release()
			})
			t.Logf("%s, MaxValueBytes %d, limit %d MiB: %v", way, c.maxValue, limit>>20, u)
			// The value is cut to MaxValueBytes, and the attribute after
			// it kept; without it, to the room the limit leaves, and the
			// attribute after it left out.
			want := fmt.Sprintf("[<r 0 > before <image %d 10> after]", c.maxValue)
			if c.maxValue == 0 {
				want = fmt.Sprintf("[<r 0 > before <image %d > after]", int(limit)-3-len(`<image href="`))
			}
			if err != nil || fmt.Sprint(got) != want || st.TagsCut != 1 || st.Cuts() != 1 {
				t.Errorf("%s, limit %d MiB: %v %+v %v, want %s", way, limit>>20, err, st, got, want)
			}
			if u.Peak > limittest.Ceiling(limit) {
				t.Errorf("%s, limit %d MiB: held %d MiB, more than %d MiB", way, limit>>20, u.Peak>>20, limittest.Ceiling(limit)>>20)
			}
		}
	}
}

// TestTokenCutMessage: what CutMessage says of each cut at the token
// limit.
func TestTokenCutMessage(t *testing.T) {
	for st, want := range map[Stats]string{
		{TagsCut: 1}:               "bounds of the XML scanner reached: 1 tag longer than the token limit cut",
		{TagsCut: 2, PIsCut: 1}:    "bounds of the XML scanner reached: 2 tags longer than the token limit cut, 1 processing instruction cut to the token limit",
		{PIsCut: 3}:                "bounds of the XML scanner reached: 3 processing instructions cut to the token limit",
		{RefsCut: 1}:               "bounds of the XML scanner reached: 1 reference longer than the token limit kept as written",
		{RefsCut: 2, ValuesCut: 1}: "bounds of the XML scanner reached: 1 attribute value cut, 2 references longer than the token limit kept as written",
	} {
		if got := st.CutMessage(); got != want || st.Cuts() == 0 {
			t.Errorf("%+v: %q (Cuts %d), want %q", st, got, st.Cuts(), want)
		}
	}
}

// FuzzTokenCut holds that the token limit only cuts: read under a small
// MaxTokenBytes, an input whose reading counts no cut (Stats.Cuts) reads
// as it does without the bound (its tokens, text and comments in pieces
// joined, its error and every count of Stats), and no input ends the scan
// with ErrTokenTooLarge. Bytes read past a full window are kept, read
// through a reader that gives its last bytes with io.EOF.
func FuzzTokenCut(f *testing.F) {
	for _, c := range malformedCases {
		f.Add([]byte(c.in), uint8(0), uint8(3))
	}
	f.Add([]byte(`<r><a x="1" big="`+strings.Repeat("v", 40)+`" y="2">after</a></r>`), uint8(4), uint8(0))
	f.Add([]byte(`<r><?p `+strings.Repeat("x", 40)+`?>&#`+strings.Repeat("0", 40)+`65;</r>`), uint8(2), uint8(2))
	f.Add([]byte(`<!DOCTYPE r SYSTEM "`+strings.Repeat("z", 40)+`"><r><a`+strings.Repeat(" ", 40)+`/></r>`), uint8(9), uint8(1))
	for i, src := range doctypeLiteralSeeds() {
		f.Add([]byte(src), uint8(i), uint8(i&3)) // with Markup and without, with Recover and without
	}
	f.Fuzz(func(t *testing.T, data []byte, limit, flags uint8) {
		opts := Options{Recover: flags&1 != 0, Markup: flags&2 != 0, Spaces: testSpaces}
		small := opts
		small.MaxTokenBytes = MinTokenBytes + int(limit%48)
		s := NewBytes(data, &small)
		got, err := dumpAll(s, false)
		if errors.Is(err, ErrTokenTooLarge) {
			t.Fatalf("limit %d: %v", small.MaxTokenBytes, err)
		}
		r := New(iotest.DataErrReader(bytes.NewReader(data)), &small)
		if got2, err2 := dumpAll(r, false); got2 != got || fmt.Sprint(err2) != fmt.Sprint(err) || r.Stats != s.Stats {
			t.Fatalf("limit %d, a reader: %v %+v\n%s\nfrom memory: %v %+v\n%s", small.MaxTokenBytes, err2, r.Stats, got2, err, s.Stats, got)
		}
		if s.Stats.Cuts() != 0 {
			return
		}
		plain := NewBytes(data, &opts)
		want, wantErr := dumpAll(plain, false)
		if got != want || fmt.Sprint(err) != fmt.Sprint(wantErr) || s.Stats != plain.Stats {
			t.Fatalf("limit %d: %v %+v\n%s\nwithout the bound: %v %+v\n%s", small.MaxTokenBytes, err, s.Stats, got, wantErr, plain.Stats, want)
		}
	})
}
