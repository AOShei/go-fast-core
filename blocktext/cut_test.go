package blocktext

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/clean"
)

func TestCut(t *testing.T) {
	var b Builder
	b.AppendString("one ", Collapse)
	h := b.Open(bold)
	b.AppendString("two three", Collapse)
	at := b.CutPoint(9)
	if at != 7 {
		t.Fatalf("CutPoint(9) = %d, want 7", at)
	}
	text, spans, _, took := b.Cut(at)
	if want := []gofastcore.Span{span(4, 7, bold)}; text != "one two" || !reflect.DeepEqual(spans, want) || took != 8 {
		t.Fatalf("Cut = %q %+v %d, want %q %+v 8", text, spans, took, "one two", want)
	}
	if string(b.Text()) != "three" {
		t.Fatalf("Text = %q after the cut", b.Text())
	}
	b.AppendString(" four", Collapse)
	b.Close(h)
	b.AppendString(" five", Collapse)
	text, spans, _ = b.Finish()
	if want := []gofastcore.Span{span(0, 10, bold)}; text != "three four five" || !reflect.DeepEqual(spans, want) {
		t.Fatalf("Finish = %q %+v, want %q %+v", text, spans, "three four five", want)
	}
}

// A span closed before the cut that crosses it is in both blocks; one
// that ends before it is in the first only.
func TestCutClosedSpans(t *testing.T) {
	var b Builder
	h := b.Open(bold)
	b.AppendString("ab", Keep)
	b.Close(h)
	b.AppendString(" ", Keep)
	h = b.Open(gofastcore.Span{Href: "x"})
	b.AppendString("cd  ef", Keep)
	b.Close(h)
	text, spans, _, took := b.Cut(5)
	if want := []gofastcore.Span{span(0, 2, bold), span(3, 5, gofastcore.Span{Href: "x"})}; text != "ab cd" || !reflect.DeepEqual(spans, want) || took != 7 {
		t.Fatalf("Cut = %q %+v %d, want %q %+v 7", text, spans, took, "ab cd", want)
	}
	text, spans, _ = b.Finish()
	if want := []gofastcore.Span{span(0, 2, gofastcore.Span{Href: "x"})}; text != "ef" || !reflect.DeepEqual(spans, want) {
		t.Fatalf("Finish = %q %+v, want %q %+v", text, spans, "ef", want)
	}
}

// Cutting where a word starts, as go-fast-xml cuts a text while reading:
// the word is kept whole for the next block.
func TestCutWord(t *testing.T) {
	var b Builder
	b.AppendString("alpha beta", Collapse)
	pos := len(b.Text()) - len("beta")
	b.AppendString("gamma", Collapse) // a token that continues the word
	text, _, _, took := b.Cut(pos - 1)
	if text != "alpha" || took != pos || string(b.Text()) != "betagamma" {
		t.Fatalf("Cut = %q %d, text %q; want %q %d %q", text, took, b.Text(), "alpha", pos, "betagamma")
	}
}

func TestCutPoint(t *testing.T) {
	e := string(rune(0xE9))
	for _, c := range []struct {
		text  string
		limit int
		want  int
	}{
		{"short", 10, 5},
		{"a b c d e f", 6, 5},               // the last white space at or before 6
		{"a bcdefghij", 6, 6},               // white space only in the first half: the word is cut
		{"abc" + e + e + "d", 4, 3},         // not inside a character
		{string(rune(0x1F600)) + "x", 1, 4}, // at least one character
	} {
		var b Builder
		b.AppendString(c.text, Keep)
		if got := b.CutPoint(c.limit); got != c.want {
			t.Errorf("CutPoint(%d) of %q = %d, want %d", c.limit, c.text, got, c.want)
		}
	}
}

// With KeepIndent and KeepTrailing, the white space at the cut stays.
func TestCutKeep(t *testing.T) {
	b := Builder{KeepIndent: true, KeepTrailing: true}
	b.AppendString("  a  b  ", Keep)
	text, _, _, took := b.Cut(4)
	if text != "  a " || took != 4 || string(b.Text()) != " b" {
		t.Fatalf("Cut = %q %d, text %q", text, took, b.Text())
	}
}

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
// AppendClean; or one is cut at random places and the other not, and
// then each letter has the same spans, style and display reasons.
func TestRandomPairs(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for i := range 20000 {
		if err := randomPair(r, i, i%2 == 0); err != "" {
			t.Fatal(err)
		}
	}
}

// FuzzPairs runs randomPair from the input.
func FuzzPairs(f *testing.F) {
	f.Add(uint64(1), uint64(2), false)
	f.Add(uint64(3), uint64(4), true)
	f.Fuzz(func(t *testing.T, a, c uint64, cuts bool) {
		if err := randomPair(rand.New(rand.NewPCG(a, c)), 0, cuts); err != "" {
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

func randomPair(r *rand.Rand, seed int, cuts bool) string {
	var a, b Builder
	a.KeepIndent, a.KeepTrailing = r.IntN(4) == 0, r.IntN(4) == 0
	if r.IntN(2) == 0 {
		a.Flags = clean.Ligatures
	}
	b.KeepIndent, b.KeepTrailing, b.Flags = a.KeepIndent, a.KeepTrailing, a.Flags
	var log strings.Builder
	fmt.Fprintf(&log, "indent=%v trailing=%v flags=%d cuts=%v: ", a.KeepIndent, a.KeepTrailing, a.Flags, cuts)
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
			if cuts {
				b.AppendString(s, Keep)
			} else {
				b.AppendClean([]byte(s))
			}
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
		default:
			if !cuts || len(b.Text()) == 0 {
				continue
			}
			var at int
			switch r.IntN(3) {
			case 0:
				at = b.CutPoint(1 + r.IntN(len(b.Text())+2))
			case 1:
				at = r.IntN(len(b.Text()) + 1)
				for at > 0 && at < len(b.Text()) && !utf8.RuneStart(b.Text()[at]) {
					at--
				}
			default:
				i := strings.LastIndexAny(string(b.Text()), " \t\n")
				if i < 0 {
					continue
				}
				at = i
			}
			old := string(b.Text())
			var q piece
			var took int
			q.text, q.spans, q.display, took = b.Cut(at)
			if string(b.Text()) != old[took:] {
				return fail("Cut(%d) took %d of %q, leaving %q", at, took, old, b.Text())
			}
			gb = append(gb, q)
			fmt.Fprintf(&log, "cut(%d) ", at)
		}
		if !cuts && (string(a.Text()) != string(b.Text()) || a.Len() != b.Len()) {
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
			if err := checkPiece(p, a.KeepIndent, a.KeepTrailing, a.Flags); err != "" {
				return fail("%s", err)
			}
		}
		if !cuts {
			if !reflect.DeepEqual(pa[i], pb[i]) {
				return fail("block %d: %+v, AppendClean's %+v", i, pa[i], pb[i])
			}
			continue
		}
		for _, q := range pb[i] {
			if err := checkPiece(q, a.KeepIndent, a.KeepTrailing, a.Flags); err != "" {
				return fail("%s", err)
			}
		}
		if la, lb := marks(pa[i]), marks(pb[i]); !reflect.DeepEqual(la, lb) {
			return fail("block %d: letters %v, cut %v\n%+v\n%+v", i, la, lb, pa[i], pb[i])
		}
	}
	return ""
}

// checkPiece checks a block that Cut or Finish gave: valid, trimmed but as the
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

// marks lists each letter of blocks, white space left out, with what
// covers it: the links of its spans, its style, and its display reasons,
// the block's whole ones included.
func marks(blocks []piece) []string {
	var out []string
	for _, q := range blocks {
		var on gofastcore.Display
		for _, s := range q.spans {
			on |= s.Display
		}
		whole := q.display &^ on
		for i, c := range q.text {
			if unicode.IsSpace(c) {
				continue
			}
			var hrefs []string
			var style gofastcore.Style
			display := whole
			for _, s := range q.spans {
				if s.Start <= i && i < s.End {
					if s.Href != "" {
						hrefs = append(hrefs, s.Href)
					}
					style |= s.Style
					display |= s.Display
				}
			}
			sort.Strings(hrefs)
			out = append(out, fmt.Sprintf("%c%v/%d/%d", c, hrefs, style, display))
		}
	}
	return out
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
