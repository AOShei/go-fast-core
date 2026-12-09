package xmlscan

// Tests of the phase 1 review's findings, by number.

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"
)

// smallReads returns at most n bytes per Read, as a decoder does.
type smallReads struct {
	r     io.Reader
	n     int
	reads int
}

func (s *smallReads) Read(p []byte) (int, error) {
	s.reads++
	return s.r.Read(p[:min(len(p), s.n)])
}

// Finding 13: an attribute value is decoded once, and its expansion is
// held only to the bound.
func TestXMLAttrDecodedOnce(t *testing.T) {
	calls := 0
	res := func(name []byte) ([]byte, Resolution) {
		calls++
		if string(name) == "e" {
			return []byte(strings.Repeat("y", 1000)), Expand
		}
		return nil, Keep
	}
	src := `<r xmlns:p="&u;" a="` + strings.Repeat("&e;", 3000) + `"><p:x/></r>`
	s := xNewBytes([]byte(src), &Options{Resolve: res, ExpansionLimit: -1, MaxValueBytes: 100000})
	if s.Next() != Start {
		t.Fatal("no start")
	}
	for i := range s.NumAttr() {
		s.AttrURIAt(i)
		s.AttrURIAt(i)
	}
	_, _, v := s.AttrURIAt(1)
	if len(v) != 100000 || len(s.attrBuf) > 101000 || s.Stats.ValuesCut != 1 {
		t.Errorf("value %d, buffer %d, cut %d", len(v), len(s.attrBuf), s.Stats.ValuesCut)
	}
	// One lookup of u, and of e only as far as the bound.
	if calls > 2+101 {
		t.Errorf("%d lookups", calls)
	}
}

// Finding 3: open elements keep bounded names, and offsets stay valid.
func TestXMLLongNamesKept(t *testing.T) {
	long := strings.Repeat("n", 5000)
	src := "<" + long + "1><" + long + "2><" + long + "2>t</" + long + "2></" + long + "2></" + long + "1>"
	s := xNewBytes([]byte(src), nil)
	ends := 0
	for k := s.Next(); k != EOF; k = s.Next() {
		if len(s.names) > 3*MaxNameKept {
			t.Fatalf("%d bytes of names", len(s.names))
		}
		if k == End {
			ends++
		}
	}
	if ends != 3 || s.Stats.Repairs != 0 || s.Stats.NamesCut != 3 {
		t.Errorf("%d ends, %d repairs, %d cut", ends, s.Stats.Repairs, s.Stats.NamesCut)
	}
}

// Finding 4: a long tag read in small pieces is not parsed again for
// every piece.
func TestXMLLongTagSmallReads(t *testing.T) {
	// A long attribute name is scanned byte by byte.
	src := `<r a` + strings.Repeat("x", 4<<20) + `="v"/>`
	r := &smallReads{r: strings.NewReader(src), n: 512}
	s := xNew(r, nil)
	begin := time.Now()
	for s.Next() != EOF {
	}
	if s.Err() != nil {
		t.Fatal(s.Err())
	}
	if d := time.Since(begin); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

// Phase 5: an unclosed comment in the internal subset with no "]>" after
// it runs to the end of the input, which ends the declaration there,
// counted as a repair. With the token limit at 4 KiB the declaration is
// cut there (Stats.DoctypesCut, a bound's cut): the Doctype token holds
// its first 4 KiB, and the rest of it, the comment to the end of the input,
// is passed over, as it is without the limit: the "<r>" in the comment is
// not read as an element, nor the comment as text. (The input then has no
// element, RuleNoRoot.)
func TestXMLDoctypeUnclosedCommentAtWindow(t *testing.T) {
	src := `<!DOCTYPE r [ <!-- ` + strings.Repeat("x", 8000) + `<r>Hello</r>`
	for _, limit := range []int{0, 4096} {
		eachWay(t, []byte(src), &Options{Markup: true, MaxTokenBytes: limit}, func(way string, s *Scanner) {
			var kinds []Kind
			var text int
			for k := s.Next(); k != EOF; k = s.Next() {
				kinds = append(kinds, k)
				if k == Doctype {
					text = len(s.Text())
				}
			}
			cut, want := 0, len(src)-len("<!DOCTYPE")-len(">") // the last '>' taken as its end
			if limit > 0 {
				cut, want = 1, limit-len("<!DOCTYPE")
			}
			if s.Err() != nil || len(kinds) != 1 || kinds[0] != Doctype || text != want ||
				s.Stats.Repairs != 1 || s.Stats.DoctypesCut != cut || s.Stats.Cuts() != cut || s.Stats.Malformed != (Malformed{RuleNoRoot: 1}) {
				t.Errorf("limit %d, %s: %v, tokens %v, doctype of %d bytes (want %d), %+v", limit, way, s.Err(), kinds, text, want, s.Stats)
			}
		})
	}
}

// Finding 5: constructs passed over without a token still give the
// caller the chance to stop.
func TestXMLInterruptWhileSkipping(t *testing.T) {
	stop := errors.New("stop")
	for _, src := range []string{
		"<r>" + strings.Repeat("</x>", 100000) + "</r>",
		strings.Repeat("<a>", 600) + strings.Repeat("<b>", 100000),
	} {
		calls := 0
		s := xNewBytes([]byte(src), &Options{Interrupt: func() error {
			calls++
			if calls == 2 {
				return stop
			}
			return nil
		}})
		for s.Next() != EOF {
		}
		if !errors.Is(s.Err(), stop) || s.Offset() > int64(len(src))/10 {
			t.Errorf("err %v at %d of %d", s.Err(), s.Offset(), len(src))
		}
	}
}

// Finding 2: the prefix table holds the prefixes in scope and at most
// maxSlotsKept others, not every prefix ever declared.
func TestXMLPrefixTableShrinks(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<r xmlns:q="urn:q">`)
	for i := range 2000 {
		b.WriteString(`<a xmlns:p` + strconv.Itoa(i) + `="u"><q:b/></a>`)
	}
	b.WriteString(`<q:c/></r>`)
	s := xNewBytes([]byte(b.String()), nil)
	for k := s.Next(); k != EOF; k = s.Next() {
		if k == Start && string(s.Local()) == "c" && string(s.URI()) != "urn:q" {
			t.Errorf("q:c in %q", s.URI())
		}
	}
	if len(s.slots) > maxSlotsKept+2 || len(s.heads) > maxSlotsKept+2 {
		t.Errorf("%d prefixes, %d slots", len(s.slots), len(s.heads))
	}
}
