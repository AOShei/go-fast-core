package blocktext

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// The contract of spans with display reasons: taking their ranges out of
// the text (DisplayedText) gives the text the file shows, the text a
// reader builds when it is not given that content at all. Each case is
// built twice: once with everything, the hidden passages in spans with
// display reasons, and once with the hidden passages left out.
func TestShownText(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	for i := range 50000 {
		if err := randomShown(r, i, i%5 == 4); err != "" {
			t.Fatal(err)
		}
	}
}

func FuzzShown(f *testing.F) {
	for i := range 20 {
		f.Add(uint64(i), uint64(i*7+1))
	}
	f.Fuzz(func(t *testing.T, a, b uint64) {
		if err := randomShown(rand.New(rand.NewPCG(a, b)), 0, (a^b)%5 == 4); err != "" {
			t.Fatal(err)
		}
	})
}

// shownCases are the cases named in the documentation.
func TestShownCases(t *testing.T) {
	type op struct {
		text   string
		hidden bool
		m      Mode
	}
	h := func(s string) op { return op{text: s, hidden: true} }
	v := func(s string) op { return op{text: s} }
	k := func(s string, hidden bool) op { return op{text: s, hidden: hidden, m: Keep} }
	for _, c := range []struct {
		name  string
		ops   []op
		text  string
		shown string
	}{
		{"Word hides the space with the word", []op{k("Closing", false), k(" hidden", true), k(".", false)}, "Closing hidden.", "Closing."},
		{"the space is outside", []op{k("Closing ", false), k("hidden", true), k(".", false)}, "Closing hidden.", "Closing ."},
		{"Word keeps two spaces", []op{k("a ", false), k("x", true), k(" b", false)}, "a x b", "a  b"},
		{"HTML joins two spaces", []op{v("a "), h("x"), v(" b")}, "a x b", "a b"},
		{"HTML space inside", []op{v("Closing"), h(" hidden"), v(".")}, "Closing hidden.", "Closing."},
		{"HTML space outside", []op{v("Closing "), h("hidden"), v(".")}, "Closing hidden.", "Closing ."},
		{"HTML space inside, then outside", []op{v("a"), h("x "), v(" b")}, "ax b", "a b"},
		{"HTML hidden space", []op{v("a"), h(" "), v("b")}, "a b", "ab"},
		{"HTML at the start", []op{h("x"), v(" b")}, "x b", "b"},
	} {
		var b Builder
		for _, o := range c.ops {
			var s Span
			if o.hidden {
				s = b.Open(gofastcore.Span{Display: gofastcore.DisplayHidden})
			}
			b.AppendString(o.text, o.m)
			if o.hidden {
				b.Close(s)
			}
		}
		text, spans, display := b.Finish()
		blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
		if got := blk.DisplayedText(gofastcore.DisplayHidden); text != c.text || got != c.shown {
			t.Errorf("%s: %q %+v shows %q, want %q %q", c.name, text, spans, got, c.text, c.shown)
		}
	}
}

// stated sets KeepStated on both builders; it is not drawn from r, so
// that the seeds give the cases they gave.
func randomShown(r *rand.Rand, seed int, stated bool) string {
	var all, shown Builder
	indent, trailing := r.IntN(4) == 0, r.IntN(4) == 0
	all.KeepIndent, all.KeepTrailing = indent, trailing
	shown.KeepIndent, shown.KeepTrailing = indent, trailing
	all.KeepStated, shown.KeepStated = stated, stated
	if stated && seed%2 == 0 {
		indent = true
		all.KeepIndent, shown.KeepIndent = true, true
	}
	if r.IntN(2) == 0 {
		all.Flags = 2
		shown.Flags = 2
	}
	var log strings.Builder
	type open struct {
		h       Span
		display bool
	}
	var opens []open
	hiding := 0
	collapsed := r.IntN(2) == 0
	mixed := r.IntN(3) == 0
	r.IntN(3) // whether it cut blocks, when Cut was offered: drawn still, so that seeds give the cases they gave
	var pieces []gofastcore.Block
	both := func(f func(b *Builder)) {
		f(&all)
		if hiding == 0 {
			f(&shown)
		}
	}
	for range 1 + r.IntN(30) {
		m := Mode(r.IntN(3))
		if collapsed {
			m = Collapse
		}
		switch op := r.IntN(15); {
		case op < 4:
			l := letters[r.IntN(len(letters))]
			both(func(b *Builder) { b.AppendString(l, m) })
			fmt.Fprintf(&log, "text(%q,%d) ", l, m)
		case op < 6:
			s := spaces[r.IntN(len(spaces))]
			both(func(b *Builder) { b.AppendString(s, m) })
			fmt.Fprintf(&log, "space(%q,%d) ", s, m)
		case op == 6:
			both(func(b *Builder) { b.LineBreak() })
			log.WriteString("br ")
		case op == 7:
			both(func(b *Builder) { b.Space() })
			log.WriteString("sp ")
		case op == 8:
			both(func(b *Builder) { b.LineEnd() })
			log.WriteString("le ")
		case op == 9 && !collapsed:
			both(func(b *Builder) { b.Break() })
			log.WriteString("brk ")
		case op == 9:
			c := []string{"a b", " x", "y ", "\tz\n"}[r.IntN(4)]
			both(func(b *Builder) { b.AppendClean([]byte(c)) })
			fmt.Fprintf(&log, "clean(%q) ", c)
		case op == 10:
			c := []rune{'a', ' ', '\n', '\t', 0xA0, 0xE9}[r.IntN(6)]
			both(func(b *Builder) { b.AppendRune(c, m) })
			fmt.Fprintf(&log, "rune(%q,%d) ", c, m)
		case op == 11:
			// A span with display reasons, sometimes with a style too.
			// A span with display reasons, of one of two reasons when the
			// case mixes them, sometimes with a style too.
			s := gofastcore.Span{Display: gofastcore.DisplayHidden}
			if mixed && r.IntN(2) == 0 {
				s.Display = gofastcore.DisplayNoInk
			}
			if r.IntN(3) == 0 {
				s.Style = gofastcore.StyleBold
			}
			opens = append(opens, open{all.Open(s), true})
			hiding++
			fmt.Fprintf(&log, "hide%d ", len(opens))
		case op == 12:
			opens = append(opens, open{all.Open(gofastcore.Span{Href: "l"}), false})
			fmt.Fprintf(&log, "link%d ", len(opens))
		default:
			if len(opens) == 0 {
				continue
			}
			k := r.IntN(len(opens))
			o := opens[k]
			all.Close(o.h)
			if o.display {
				hiding--
			}
			opens = append(opens[:k], opens[k+1:]...)
			log.WriteString("close ")
		}
	}
	text, spans, display := all.Finish()
	want, _, _ := shown.Finish()
	pieces = append(pieces, gofastcore.Block{Text: text, Spans: spans, Display: display})
	kind := gofastcore.KindParagraph
	if indent || trailing || stated {
		kind = gofastcore.KindCode
	}
	var got []string
	for k := range pieces {
		blk := &pieces[k]
		blk.Kind = kind
		if blk.Text != "" {
			doc := gofastcore.New("test")
			p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Blocks: []gofastcore.Block{*blk}}
			p.Finish()
			doc.Parts = append(doc.Parts, p)
			if err := doc.Validate(); err != nil {
				return fmt.Sprintf("%d: indent=%v trailing=%v stated=%v: %s\n%q %+v: %v", seed, indent, trailing, stated, log.String(), blk.Text, blk.Spans, err)
			}
		}
		got = append(got, blk.DisplayedText(gofastcore.DisplayAny))
	}
	if len(pieces) > 1 {
		// A cut at white space the spans cover splits what the text
		// shown has as one word: the letters are compared, in order.
		if g := strings.Join(strings.Fields(strings.Join(got, " ")), ""); g != strings.Join(strings.Fields(want), "") {
			return fmt.Sprintf("%d: cut: %s\n%+v shows %q, want %q", seed, log.String(), pieces, g, want)
		}
		return ""
	}
	if got[0] != want && !(got[0] == "" && strings.TrimSpace(want) == "") && !(!deletable(want, text, spans) && swapped(got[0], want)) {
		return fmt.Sprintf("%d: indent=%v trailing=%v stated=%v: %s\n%q %+v shows %q, want %q", seed, indent, trailing, stated, log.String(), text, spans, got[0], want)
	}
	return ""
}

// deletable reports whether want can be had by deleting bytes of text
// between the letters the spans with display reasons leave: the white
// space of want between two letters found in the white space of text
// between the same two. When it cannot, the text shown is not the text
// less some ranges: what the spans cover changed how white space shown
// was written (a line feed or tab hidden that white space shown joined,
// a LineEnd that acted on text hidden), and only the white space may
// differ (see align).
func deletable(want, text string, spans []gofastcore.Span) bool {
	hid := make([]bool, len(text))
	for _, sp := range spans {
		if sp.Display != 0 {
			for k := sp.Start; k < sp.End; k++ {
				hid[k] = !white(text[k])
			}
		}
	}
	i, j := 0, 0
	for {
		// The white space up to the next letter shown, in each.
		var tw []byte
		for i < len(text) && (hid[i] || white(text[i])) {
			if !hid[i] {
				tw = append(tw, text[i])
			}
			i++
		}
		k := 0
		for j < len(want) && white(want[j]) {
			for k < len(tw) && tw[k] != want[j] {
				k++
			}
			if k == len(tw) {
				return false
			}
			k++
			j++
		}
		if i == len(text) || j == len(want) {
			return i == len(text) && j == len(want)
		}
		if text[i] != want[j] {
			return false
		}
		i, j = i+1, j+1
	}
}

// swapped reports whether got is want with its white space written
// otherwise: the same once each run of white space is one space, and
// both are trimmed, as a block is.
func swapped(got, want string) bool {
	return strings.Join(strings.Fields(got), " ") == strings.Join(strings.Fields(want), " ")
}

// The examples of the README's text conventions, span for span.
func TestShownReadme(t *testing.T) {
	hidden := gofastcore.Span{Display: gofastcore.DisplayHidden}
	for _, c := range []struct {
		name   string
		before string
		hidden string
		after  string
		m      Mode
		want   gofastcore.Span
	}{
		{"Word hides the space with the word", "Closing", " hidden", ".", Keep, gofastcore.Span{Start: 7, End: 14, Display: gofastcore.DisplayHidden}},
		{"HTML: the space after goes with it", "a ", "x", " b", Collapse, gofastcore.Span{Start: 2, End: 4, Display: gofastcore.DisplayHidden}},
		{"Word: two spaces are shown", "a ", "x", " b", Keep, gofastcore.Span{Start: 2, End: 3, Display: gofastcore.DisplayHidden}},
	} {
		var b Builder
		b.AppendString(c.before, c.m)
		h := b.Open(hidden)
		b.AppendString(c.hidden, c.m)
		b.Close(h)
		b.AppendString(c.after, c.m)
		text, spans, _ := b.Finish()
		if len(spans) != 1 || spans[0] != c.want {
			t.Errorf("%s: %q %+v, want %+v", c.name, text, spans, c.want)
		}
	}
}

// A line break hidden in a span keeps the white space shown before it,
// and the span covers the line feed: taking the span out gives the text
// the file shows (go-fast-ooxml's cases, Word's w:br in a w:vanish run).
func TestHiddenLineBreak(t *testing.T) {
	hid := gofastcore.Span{Display: gofastcore.DisplayHidden}
	for _, c := range []struct {
		name  string
		build func(b *Builder)
		text  string
		shown string
	}{
		{"break alone", func(b *Builder) {
			b.AppendClean([]byte("four "))
			h := b.Open(hid)
			b.LineBreak()
			b.Close(h)
			b.AppendClean([]byte("five."))
		}, "four \nfive.", "four five."},
		{"break and text", func(b *Builder) {
			b.AppendClean([]byte("one "))
			h := b.Open(hid)
			b.LineBreak()
			b.AppendClean([]byte("two"))
			b.Close(h)
			b.AppendClean([]byte(" three."))
		}, "one \ntwo three.", "one  three."},
		{"hard break", func(b *Builder) {
			b.AppendString("a ", Collapse)
			h := b.Open(hid)
			b.Break()
			b.Close(h)
			b.AppendString("b", Collapse)
		}, "a \nb", "a b"},
		{"line end", func(b *Builder) {
			b.AppendString("a ", Collapse)
			h := b.Open(hid)
			b.LineEnd()
			b.Close(h)
			b.AppendString("b", Collapse)
		}, "a \nb", "a b"},
		{"shown break drops the space", func(b *Builder) {
			b.AppendString("a ", Collapse)
			b.LineBreak()
			b.AppendString("b", Collapse)
		}, "a\nb", "a\nb"},
	} {
		var b Builder
		b.Flags = clean.Ligatures
		c.build(&b)
		text, spans, display := b.Finish()
		blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
		if got := blk.DisplayedText(gofastcore.DisplayHidden); text != c.text || got != c.shown {
			t.Errorf("%s: %q %+v shows %q, want %q %q", c.name, text, spans, got, c.text, c.shown)
		}
	}
}
