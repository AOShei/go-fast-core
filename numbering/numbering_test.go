package numbering

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// lv is a defined level.
func lv(start int, format, text string) Level {
	l := NewLevel()
	l.Start, l.Format, l.Text = start, format, text
	return l
}

// wordLists are the definitions of go-fast-ooxml's test of list labels
// (word_behaviour_test.go, wordNumbering).
func wordLists() *Lists {
	n := New()
	d0 := &Definition{}
	d0.Levels[0] = lv(1, "decimal", "%1.")
	d0.Levels[1] = lv(1, "lowerLetter", "(%2)")
	d0.Levels[2] = lv(1, "lowerRoman", "%1.%2.%3")
	d1 := &Definition{}
	d1.Levels[0] = lv(1, "bullet", string(rune(0xF0B7)))
	d1.Levels[0].Font = "Symbol"
	d1.Levels[1] = lv(1, "bullet", "o")
	d1.Levels[1].Font = "Courier New"
	d2 := &Definition{}
	d2.Levels[0] = lv(1, "decimal", "%1")
	d2.Levels[0].Style = "Heading1"
	d2.Levels[1] = lv(1, "decimal", "%1.%2")
	d2.Levels[1].Style = "Heading2"
	d3 := &Definition{}
	d3.Levels[0] = lv(4, "upperRoman", "Article %1")
	d3.Levels[1] = lv(1, "decimal", "%1.%2")
	d3.Levels[1].Legal = true
	d3.Levels[2] = lv(1, "decimal", "[%3]")
	d3.Levels[2].Restart = 0
	n.Definitions[0], n.Definitions[1], n.Definitions[2], n.Definitions[3] = d0, d1, d2, d3
	for id, def := range map[int]int{1: 0, 2: 1, 3: 0, 4: 0, 5: 2, 6: 3} {
		n.Instances[id] = &Instance{Definition: def}
	}
	n.Instances[4].Override[0] = Override{Start: 1, HasStart: true}
	return n
}

type step struct {
	numID, ilvl int
	marker      string
	ordered, ok bool
}

func run(t *testing.T, name string, n *Lists, steps []step) {
	t.Helper()
	var c Counter
	for i, s := range steps {
		m, ord, ok := c.Next(n, s.numID, s.ilvl)
		if m != s.marker || ord != s.ordered || ok != s.ok {
			t.Errorf("%s, step %d (list %d level %d): %q %v %v, want %q %v %v", name, i, s.numID, s.ilvl, m, ord, ok, s.marker, s.ordered, s.ok)
		}
	}
}

// go-fast-ooxml's TestWordListLabels: levels, a deeper level using the
// others' numbers, another instance carrying on, one that overrides the
// start beginning again, bullets in a symbol font, and lists not defined.
func TestWordListLabels(t *testing.T) {
	run(t, "labels", wordLists(), []step{
		{1, 0, "1.", true, true}, {1, 0, "2.", true, true}, {1, 1, "(a)", true, true}, {1, 1, "(b)", true, true},
		{1, 2, "2.b.i", true, true}, {1, 0, "3.", true, true}, {1, 1, "(a)", true, true},
		{3, 0, "4.", true, true}, {4, 0, "1.", true, true}, {4, 0, "2.", true, true},
		{2, 0, string(rune(0x2022)), false, true}, {2, 1, "o", false, true},
		{9, 0, "", false, false}, {1, 5, "", false, false}, {1, -1, "", false, false}, {1, MaxLevels, "", false, false},
	})
}

// go-fast-ooxml's TestWordNumberedHeadingsAndFormats: headings numbered
// by a definition, Roman numerals, legal numbering, a level that never
// restarts, and an empty paragraph that takes a number.
func TestWordNumberedHeadingsAndFormats(t *testing.T) {
	n := wordLists()
	if n.LevelOfStyle(5, "Heading2") != 1 || n.LevelOfStyle(5, "Heading9") != -1 || n.LevelOfStyle(99, "Heading1") != -1 || n.LevelOfStyle(5, "") != -1 {
		t.Error("LevelOfStyle")
	}
	run(t, "headings", n, []step{
		{5, 0, "1", true, true}, {5, 1, "1.1", true, true}, {5, 1, "1.2", true, true}, {5, 0, "2", true, true}, {5, 1, "2.1", true, true},
		{6, 0, "Article IV", true, true}, {6, 1, "4.1", true, true}, {6, 2, "[1]", true, true}, {6, 2, "[2]", true, true},
		{6, 0, "Article V", true, true}, {6, 1, "5.1", true, true}, {6, 2, "[3]", true, true},
		{6, 0, "Article VI", true, true}, // an empty paragraph takes a number
		{6, 0, "Article VII", true, true},
	})
}

// go-fast-rtf's TestListNumbers, as its list table defines the lists: a
// template around two levels, a level that does not restart, a symbol
// font's bullets, an override that starts again, and an instance of a
// definition another uses, which carries on.
func TestRTFListNumbers(t *testing.T) {
	n := New()
	d10 := &Definition{}
	d10.Levels[0] = lv(1, "decimal", "%1.")
	d10.Levels[1] = lv(1, "lowerLetter", "%1.%2)x")
	d10.Levels[2] = lv(3, "lowerRoman", "(%3")
	d10.Levels[2].Restart = 0
	d20 := &Definition{}
	d20.Levels[0] = lv(1, "bullet", string(rune(0xF0B7)))
	d20.Levels[0].Font = "Symbol"
	d20.Levels[1] = lv(1, "bullet", string(rune(0xA7)))
	d20.Levels[1].Font = "Wingdings"
	d30 := &Definition{}
	d30.Levels[0] = lv(4, "upperRoman", "Art%1")
	n.Definitions[10], n.Definitions[20], n.Definitions[30] = d10, d20, d30
	n.Instances[1] = &Instance{Definition: 10}
	n.Instances[2] = &Instance{Definition: 20}
	n.Instances[3] = &Instance{Definition: 30}
	n.Instances[3].Override[0] = Override{Start: 7, HasStart: true}
	n.Instances[4] = &Instance{Definition: 10}
	run(t, "rtf", n, []step{
		{1, 0, "1.", true, true}, {1, 1, "1.a)x", true, true}, {1, 1, "1.b)x", true, true}, {1, 2, "(iii", true, true},
		{1, 0, "2.", true, true}, {1, 0, "3.", true, true}, // a paragraph with no text counts
		{1, 1, "3.a)x", true, true}, {1, 2, "(iv", true, true}, {4, 0, "4.", true, true},
		{2, 0, string(rune(0x2022)), false, true}, {2, 1, string(rune(0x25AA)), false, true},
		{3, 0, "ArtVII", true, true}, {3, 0, "ArtVIII", true, true}, {3, 0, "ArtIX", true, true},
	})
}

// msbin's and rtf's lists: an override that gives a level of its own
// replaces the definition's at that level only; one that gives none
// leaves it.
func TestOverrideLevel(t *testing.T) {
	n := New()
	d := &Definition{}
	d.Levels[0] = lv(1, "decimal", "%1.")
	d.Levels[1] = lv(1, "lowerLetter", "%2)")
	n.Definitions[0] = d
	own := lv(10, "upperRoman", "<%1>")
	n.Instances[1] = &Instance{Definition: 0}
	n.Instances[1].Override[0].Level = &own
	n.Instances[1].Override[1].Level = &Level{} // not set: the definition's
	run(t, "override", n, []step{{1, 0, "<X>", true, true}, {1, 1, "a)", true, true}, {1, 0, "<XI>", true, true}})
	if n.Level(1, 1) != &d.Levels[1] || n.Level(1, 0) != &own {
		t.Error("Level")
	}
}

// A definition that defers to a numbering style takes the definition
// linked to it (go-fast-ooxml's numStyleLink and styleLink).
func TestLinkStyles(t *testing.T) {
	n := New()
	styled := &Definition{StyleLink: "LegalList"}
	styled.Levels[0] = lv(1, "upperLetter", "%1:")
	deferring := &Definition{NumStyle: "LegalList"}
	n.Definitions[1], n.Definitions[2] = styled, deferring
	n.Instances[7] = &Instance{Definition: 2}
	if _, _, ok := new(Counter).Next(n, 7, 0); ok {
		t.Fatal("a deferring definition has levels before LinkStyles")
	}
	n.LinkStyles()
	run(t, "link", n, []step{{7, 0, "A:", true, true}, {7, 0, "B:", true, true}})
}

// None: no label, not ordered, still a list item; and a template that
// names a level not defined leaves it out.
func TestNoneAndUndefinedLevels(t *testing.T) {
	n := New()
	d := &Definition{}
	d.Levels[0] = lv(1, "none", "")
	d.Levels[1] = lv(1, "none", "-")
	d.Levels[2] = lv(1, "decimal", "%1/%5/%3%")
	n.Definitions[0] = d
	n.Instances[1] = &Instance{Definition: 0}
	run(t, "none", n, []step{{1, 0, "", false, true}, {1, 1, "-", false, true}, {1, 2, "//1%", true, true}})
}

func TestFormatNumber(t *testing.T) {
	for _, c := range []struct {
		v      int
		format string
		want   string
	}{
		{3, "decimal", "3"}, {7, "decimalZero", "07"}, {12, "decimalZero", "12"},
		{14, "upperRoman", "XIV"}, {14, "lowerRoman", "xiv"}, {4000, "upperRoman", "4000"},
		{28, "upperLetter", "BB"}, {2, "lowerLetter", "b"},
		{1, "ordinal", "1st"}, {2, "ordinal", "2nd"}, {3, "ordinal", "3rd"}, {11, "ordinal", "11th"}, {112, "ordinal", "112th"}, {23, "ordinal", "23rd"},
		{21, "cardinalText", "Twenty-one"}, {40, "cardinalText", "Forty"}, {100, "cardinalText", "100"},
		{3, "ordinalText", "Third"}, {42, "ordinalText", "Forty-second"}, {30, "ordinalText", "Thirtieth"},
		{1, "decimalEnclosedCircle", string(rune(0x2460))}, {20, "decimalEnclosedCircle", string(rune(0x2473))}, {21, "decimalEnclosedCircle", "21"},
		{1, "chicago", "*"}, {2, "chicago", string(rune(0x2020))}, {6, "chicago", string(rune(0x2020)) + string(rune(0x2020))}, {41, "chicago", "41"},
		{5, "bullet", ""}, {5, "none", ""}, {5, "japaneseCounting", "5"}, {-2, "lowerLetter", "-2"},
	} {
		if got := FormatNumber(c.v, c.format); got != c.want {
			t.Errorf("FormatNumber(%d, %q) = %q, want %q", c.v, c.format, got, c.want)
		}
	}
}

// Any definitions and any sequence of paragraphs: no panic, labels in
// UTF-8 and trimmed.
func FuzzNumbering(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, "%1.%2.%3", 3)
	f.Add([]byte{255, 0, 3, 3, 9, 1}, "Art %1 %9", -5)
	formats := []string{"decimal", "decimalZero", "upperRoman", "lowerRoman", "upperLetter", "lowerLetter", "ordinal", "cardinalText", "ordinalText", "decimalEnclosedCircle", "chicago", "bullet", "none", "other"}
	f.Fuzz(func(t *testing.T, ops []byte, text string, start int) {
		n := New()
		d := &Definition{}
		for i := range d.Levels {
			d.Levels[i] = lv(start+i, formats[(i+len(text))%len(formats)], text)
			d.Levels[i].Restart = i%3 - 1
			d.Levels[i].Legal = i%4 == 1
		}
		n.Definitions[0] = d
		n.Instances[0] = &Instance{Definition: 0}
		n.Instances[1] = &Instance{Definition: 0}
		n.Instances[1].Override[0] = Override{Start: start, HasStart: true, Level: &d.Levels[2]}
		if len(ops) > 0 && ops[0]&1 == 1 {
			n.Language = "fr-FR"
		}
		// Every format writes something for a value, in French as in
		// English, but bullet and none.
		for _, format := range formats[:11] {
			if FormatNumberIn(start, format, "fr") == "" || FormatNumberIn(start, format, "") == "" {
				t.Fatalf("%s of %d empty", format, start)
			}
		}
		var c Counter
		for _, op := range ops {
			m, _, _ := c.Next(n, int(op>>7), int(op&0x7F)%(MaxLevels+2)-1)
			if !utf8.ValidString(m) && utf8.ValidString(text) || strings.TrimSpace(m) != m {
				t.Fatalf("label %q", m)
			}
		}
	})
}
