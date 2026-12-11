package blocktext

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

func TestAppendClean(t *testing.T) {
	for _, s := range []string{"", " ", "a", " a ", "\ta b\n", "\n\n", "x\t", "caf" + string(rune(0xE9)) + " \t "} {
		var a, c Builder
		a.AppendString("x", Keep)
		c.AppendString("x", Keep)
		a.AppendString(s, Keep)
		c.AppendClean([]byte(s))
		if string(a.Text()) != string(c.Text()) || a.Len() != c.Len() {
			t.Errorf("%q: AppendClean gives %q (%d), Append %q (%d)", s, c.Text(), c.Len(), a.Text(), a.Len())
		}
	}
}

// Random operations on two builders that should give the same: one
// appends clean text with Append in Keep mode, the other with
// AppendClean.
func TestRandomPairs(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for i := range 20000 {
		if err := randomPair(r, i, i%5 == 4); err != "" {
			t.Fatal(err)
		}
	}
}

// FuzzPairs runs randomPair from the input.
func FuzzPairs(f *testing.F) {
	f.Add(uint64(1), uint64(2))
	f.Add(uint64(3), uint64(4))
	f.Fuzz(func(t *testing.T, a, c uint64) {
		if err := randomPair(rand.New(rand.NewPCG(a, c)), 0, (a^c)%5 == 4); err != "" {
			t.Fatal(err)
		}
	})
}

// cleanPieces are text that clean.Append gives back unchanged, with
// white space at their ends and inside; the ligature only without
// clean.Ligatures.
var cleanPieces = []string{"a", "b c", "\tx", "y\n", " ", "\n\t ", string(rune(0xE9)), string(rune(0x20AC)) + " " + string(rune(0x20AC)), string(rune(0x1F600)) + "\t", string(rune(0xFB01)), nbsp + "x", "y" + nnbsp, nbsp}

type piece struct {
	text    string
	spans   []gofastcore.Span
	display gofastcore.Display
}

// stated sets KeepStated on both builders; it is not drawn from r, so
// that the seeds give the cases they gave.
func randomPair(r *rand.Rand, seed int, stated bool) string {
	var a, b Builder
	a.KeepIndent, a.KeepTrailing = r.IntN(4) == 0, r.IntN(4) == 0
	if r.IntN(2) == 0 {
		a.Flags = clean.Ligatures
	}
	b.KeepIndent, b.KeepTrailing, b.Flags = a.KeepIndent, a.KeepTrailing, a.Flags
	a.KeepStated, b.KeepStated = stated, stated
	if stated && seed%2 == 0 {
		a.KeepIndent, b.KeepIndent = true, true
	}
	var log strings.Builder
	fmt.Fprintf(&log, "indent=%v trailing=%v stated=%v flags=%d: ", a.KeepIndent, a.KeepTrailing, stated, a.Flags)
	type open struct{ ha, hb Span }
	var opens []open
	var pa, pb [][]piece // the blocks of each, grouped by Finish
	var ga, gb []piece
	n := 0
	fail := func(f string, args ...any) string {
		return fmt.Sprintf("%d: %s\n", seed, log.String()) + fmt.Sprintf(f, args...)
	}
	for range 1 + r.IntN(40) {
		m := Mode(r.IntN(3))
		switch op := r.IntN(14); {
		case op < 4:
			s := cleanPieces[r.IntN(len(cleanPieces))]
			if a.Flags&clean.Ligatures != 0 && s == string(rune(0xFB01)) {
				s = "fi"
			}
			pa0, pb0 := a.Pos(), b.Pos()
			a.AppendString(s, Keep)
			b.AppendClean([]byte(s))
			fmt.Fprintf(&log, "clean(%q) ", s)
			if err := checkPos(&a, pa0, s); err != "" {
				return fail("%s", err)
			}
			if err := checkPos(&b, pb0, s); err != "" {
				return fail("%s", err)
			}
		case op < 6:
			s := letters[r.IntN(len(letters))]
			if r.IntN(3) == 0 {
				s = controls[r.IntN(len(controls))]
			}
			pa0, pb0 := a.Pos(), b.Pos()
			a.AppendString(s, m)
			b.AppendString(s, m)
			fmt.Fprintf(&log, "text(%q,%d) ", s, m)
			if err := checkPos(&a, pa0, s); err != "" {
				return fail("%s", err)
			}
			if err := checkPos(&b, pb0, s); err != "" {
				return fail("%s", err)
			}
		case op == 6:
			s := spaces[r.IntN(len(spaces))]
			a.AppendString(s, m)
			b.AppendString(s, m)
			fmt.Fprintf(&log, "space(%q,%d) ", s, m)
		case op == 7:
			switch r.IntN(4) {
			case 0:
				a.LineBreak()
				b.LineBreak()
				log.WriteString("br ")
			case 1:
				a.Space()
				b.Space()
				log.WriteString("sp ")
			case 2:
				a.Break()
				b.Break()
				log.WriteString("break ")
			default:
				a.LineEnd()
				b.LineEnd()
				log.WriteString("lineend ")
			}
		case op == 8:
			n++
			s := gofastcore.Span{Href: fmt.Sprint(n)}
			if r.IntN(2) == 0 {
				s.Style = gofastcore.StyleBold
			}
			if r.IntN(3) == 0 {
				s.Display = gofastcore.DisplayHidden
			}
			opens = append(opens, open{a.Open(s), b.Open(s)})
			fmt.Fprintf(&log, "open%d ", n)
		case op == 9:
			if len(opens) == 0 {
				continue
			}
			k := r.IntN(len(opens))
			a.Close(opens[k].ha)
			b.Close(opens[k].hb)
			opens = append(opens[:k], opens[k+1:]...)
			fmt.Fprintf(&log, "close%d ", k)
		case op == 10:
			var p, q piece
			p.text, p.spans, p.display = a.Finish()
			q.text, q.spans, q.display = b.Finish()
			pa, pb = append(pa, append(ga, p)), append(pb, append(gb, q))
			ga, gb = nil, nil
			log.WriteString("finish ")
		}
		if string(a.Text()) != string(b.Text()) || a.Len() != b.Len() {
			return fail("text %q (%d), AppendClean's %q (%d)", a.Text(), a.Len(), b.Text(), b.Len())
		}
	}
	var p, q piece
	p.text, p.spans, p.display = a.Finish()
	q.text, q.spans, q.display = b.Finish()
	pa, pb = append(pa, append(ga, p)), append(pb, append(gb, q))
	if a.Removed != b.Removed {
		return fail("removed %d and %d", a.Removed, b.Removed)
	}
	for i := range pa {
		for _, p := range pa[i] {
			if err := checkPiece(p, a.KeepIndent, a.KeepTrailing || stated, a.Flags); err != "" {
				return fail("%s", err)
			}
		}
		if !reflect.DeepEqual(pa[i], pb[i]) {
			return fail("block %d: %+v, AppendClean's %+v", i, pa[i], pb[i])
		}
	}
	return ""
}

// checkPiece checks a block that Finish gave: valid, trimmed but as the
// builder keeps its ends, and no style or link with white space at an end.
func checkPiece(q piece, indent, trailing bool, flags clean.Flags) string {
	if q.text == "" {
		if len(q.spans) > 0 {
			return fmt.Sprintf("empty block with spans %+v", q.spans)
		}
		return ""
	}
	if !indent && strings.TrimLeftFunc(q.text, unicode.IsSpace) != q.text || !trailing && strings.TrimRightFunc(q.text, unicode.IsSpace) != q.text {
		return fmt.Sprintf("%q is not trimmed", q.text)
	}
	// Prose is trimmed and has its ligatures written as letters; code
	// is as the builder keeps it.
	kind := gofastcore.KindParagraph
	if indent || trailing || flags&clean.Ligatures == 0 {
		kind = gofastcore.KindCode
	}
	doc := gofastcore.New("test")
	p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Blocks: []gofastcore.Block{{Kind: kind, Text: q.text, Spans: q.spans, Display: q.display}}}
	p.Finish()
	doc.Parts = append(doc.Parts, p)
	if err := doc.Validate(); err != nil {
		return fmt.Sprintf("%q %+v: %v", q.text, q.spans, err)
	}
	for _, s := range q.spans {
		if t := q.text[s.Start:s.End]; (s.Style != 0 || s.Href != "") && strings.TrimFunc(t, unicode.IsSpace) != t {
			return fmt.Sprintf("%q %+v: span %q has white space at an end", q.text, q.spans, t)
		}
	}
	return ""
}

// checkPos checks that the first letter of s, just appended, starts at
// pos, what Pos gave before: when s starts with a letter that cleaning
// keeps (not white space, not a control character).
func checkPos(b *Builder, pos int, s string) string {
	c, _ := utf8.DecodeRuneInString(s)
	if s == "" || unicode.IsSpace(c) || unicode.IsControl(c) {
		return ""
	}
	want := string(c)
	if c >= 0xFB00 && c <= 0xFB06 && b.Flags&clean.Ligatures != 0 {
		want = gofastcore.Ligature(c)[:1]
	}
	if t := string(b.Text()); pos > len(t) || !strings.HasPrefix(t[pos:], want) {
		return fmt.Sprintf("Pos gave %d before %q; the text is %q", pos, s, t)
	}
	return ""
}
