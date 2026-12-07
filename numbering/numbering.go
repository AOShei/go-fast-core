// Package numbering counts the labels of Word's numbered lists: the
// definitions of their levels (start, format, label template, restart,
// legal numbering), the instances that use a definition with overrides,
// and the counters that run through a document.
//
// Word numbers lists the same way in .docx, .doc and .rtf, and go-fast-
// ooxml, go-fast-msbin and go-fast-rtf each had a copy of this engine
// (ooxml's internal/wml/numbering.go, msbin's and rtf's copies of it), so
// that a document numbers its lists the same in every format. It is here
// once, with every fix the copies had: an override's level kept only
// where the override gives one (rtf: a document may have hundreds of
// overrides), and a definition that defers to a numbering style (ooxml).
// Each library reads its format's tables into Lists; the counting and the
// writing of labels are here. Numbers are written with package label.
package numbering

import (
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core/label"
)

// MaxLevels is the number of levels a list has.
const MaxLevels = 9

// Level is the definition of one level of a list.
type Level struct {
	// Start is the first number of the level.
	Start int
	// Format is how the number is written, by the name Word's numFmt
	// gives it: decimal, decimalZero, upperRoman, lowerRoman,
	// upperLetter, lowerLetter, ordinal, cardinalText, ordinalText,
	// decimalEnclosedCircle, chicago, bullet, none. A format not known
	// here is written in decimal (FormatNumber).
	Format string
	// Text is the label's template: "%1.%2." gives the numbers of levels
	// 1 and 2 with the characters between; for a bullet, its character.
	Text string
	// Restart says when the level starts again: -1 (Word's default)
	// after any higher level, 0 never, n after level n (1-based).
	Restart int
	// Legal writes the numbers of the other levels in the label in
	// decimal (isLgl).
	Legal bool
	// Style is the paragraph style this level belongs to, as the format
	// names it (Word's pStyle), for LevelOfStyle; empty for none.
	Style string
	// Font is the font of the label, which decides what a bullet is.
	Font string
	// Set says the level is defined.
	Set bool
}

// NewLevel returns a level with Word's defaults: start 1, decimal,
// restarting after any higher level, defined.
func NewLevel() Level {
	return Level{Start: 1, Format: "decimal", Restart: -1, Set: true}
}

// Definition is a list's definition (Word's abstractNum).
type Definition struct {
	Levels [MaxLevels]Level
	// StyleLink names the numbering style this definition is the
	// definition of; NumStyle the numbering style this definition defers
	// to, whose definition is used in its place (see LinkStyles).
	StyleLink, NumStyle string
}

// Override is what an instance changes in a level of its definition.
type Override struct {
	// Start, where HasStart says there is one, is where the level starts
	// again the first time the instance uses it.
	Start    int
	HasStart bool
	// Level replaces the definition's level, where the override gives
	// one; nil for none, which is most overrides.
	Level *Level
}

// Instance is a list as paragraphs refer to it (Word's num): a definition
// and its overrides.
type Instance struct {
	Definition int
	Override   [MaxLevels]Override
}

// Lists is the numbering of a document: its definitions and instances by
// their numbers.
type Lists struct {
	Definitions map[int]*Definition
	Instances   map[int]*Instance
}

// New returns empty Lists.
func New() *Lists {
	return &Lists{Definitions: map[int]*Definition{}, Instances: map[int]*Instance{}}
}

// LinkStyles puts in place of a definition that defers to a numbering
// style (NumStyle) the definition that style is linked to (StyleLink),
// as Word does. Call it once the definitions are read.
func (n *Lists) LinkStyles() {
	for id, d := range n.Definitions {
		if d.NumStyle == "" {
			continue
		}
		for _, target := range n.Definitions {
			if target.StyleLink == d.NumStyle {
				n.Definitions[id] = target
				break
			}
		}
	}
}

// Level returns the definition of a level of a list instance, the
// override's where it gives one, and nil if the instance or the level is
// not defined.
func (n *Lists) Level(numID, ilvl int) *Level {
	lv, _, _ := n.level(numID, ilvl)
	return lv
}

func (n *Lists) level(numID, ilvl int) (*Level, *Instance, int) {
	if n == nil || ilvl < 0 || ilvl >= MaxLevels {
		return nil, nil, 0
	}
	inst := n.Instances[numID]
	if inst == nil {
		return nil, nil, 0
	}
	if lv := inst.Override[ilvl].Level; lv != nil && lv.Set {
		return lv, inst, inst.Definition
	}
	d := n.Definitions[inst.Definition]
	if d == nil || !d.Levels[ilvl].Set {
		return nil, nil, 0
	}
	return &d.Levels[ilvl], inst, inst.Definition
}

// LevelOfStyle returns the level of an instance's definition that belongs
// to the paragraph style (Level.Style), or -1.
func (n *Lists) LevelOfStyle(numID int, style string) int {
	if n == nil || style == "" {
		return -1
	}
	inst := n.Instances[numID]
	if inst == nil {
		return -1
	}
	d := n.Definitions[inst.Definition]
	if d == nil {
		return -1
	}
	for i := range d.Levels {
		if d.Levels[i].Set && d.Levels[i].Style == style {
			return i
		}
	}
	return -1
}

// counter is the running state of one list definition.
type counter struct {
	value   [MaxLevels]int
	started [MaxLevels]bool
}

// Counter is the numbering state of a document while it is read: the
// zero value starts every list at its start.
type Counter struct {
	counters map[int]*counter         // by definition
	applied  map[int]*[MaxLevels]bool // by instance: start overrides already used
}

// Next advances the list for a paragraph of instance numID at level ilvl
// (0-based) and returns its label and whether the list is ordered. ok is
// false where the instance or level is not defined: the paragraph is not
// a list item.
//
// Counters belong to the definition, not to the instance: two instances
// of one definition continue each other's numbering unless the second
// overrides the start, which is how Word behaves. A level starts again
// after a higher level as its Restart says. A level not yet used shows
// its first value in a deeper level's label.
func (c *Counter) Next(n *Lists, numID, ilvl int) (marker string, ordered, ok bool) {
	lv, inst, defID := n.level(numID, ilvl)
	if lv == nil {
		return "", false, false
	}
	if c.counters == nil {
		c.counters = map[int]*counter{}
		c.applied = map[int]*[MaxLevels]bool{}
	}
	ct := c.counters[defID]
	if ct == nil {
		ct = &counter{}
		c.counters[defID] = ct
	}
	used := c.applied[numID]
	if used == nil {
		used = &[MaxLevels]bool{}
		c.applied[numID] = used
	}
	start := lv.Start
	if o := &inst.Override[ilvl]; o.HasStart && !used[ilvl] {
		start, ct.started[ilvl] = o.Start, false
	}
	used[ilvl] = true
	if ct.started[ilvl] {
		ct.value[ilvl]++
	} else {
		ct.value[ilvl], ct.started[ilvl] = start, true
	}
	// Deeper levels start again, unless their definition says otherwise.
	for k := ilvl + 1; k < MaxLevels; k++ {
		restart := -1
		if deeper := n.Level(numID, k); deeper != nil {
			restart = deeper.Restart
		}
		if restart == 0 || (restart > 0 && ilvl > restart-1) {
			continue
		}
		ct.started[k] = false
	}

	ordered = lv.Format != "bullet" && lv.Format != "none"
	if lv.Format == "none" && lv.Text == "" {
		return "", false, true
	}
	if lv.Format == "bullet" {
		return label.Bullet(lv.Text, lv.Font), false, true
	}
	var sb strings.Builder
	for i := 0; i < len(lv.Text); i++ {
		ch := lv.Text[i]
		if ch != '%' || i+1 == len(lv.Text) || lv.Text[i+1] < '1' || lv.Text[i+1] > '9' {
			sb.WriteByte(ch)
			continue
		}
		i++
		k := int(lv.Text[i] - '1')
		ref := n.Level(numID, k)
		if ref == nil {
			continue
		}
		v := ct.value[k]
		if !ct.started[k] {
			v = ref.Start // a level not yet used shows its first value
		}
		format := ref.Format
		if lv.Legal && k != ilvl {
			format = "decimal"
		}
		sb.WriteString(FormatNumber(v, format))
	}
	return strings.TrimSpace(sb.String()), ordered, true
}

// FormatNumber writes a counter value in one of Word's number formats
// (Level.Format). A format it does not know, or a value the format cannot
// write (a Roman numeral past 3,999), is written in decimal, which keeps
// the value if not its look; bullet and none write nothing.
func FormatNumber(v int, format string) string {
	switch format {
	case "none", "bullet":
		return ""
	case "decimalZero":
		if v >= 0 && v < 10 {
			return "0" + strconv.Itoa(v)
		}
	case "upperRoman":
		if r := label.Roman(v); r != "" {
			return r
		}
	case "lowerRoman":
		if r := label.Roman(v); r != "" {
			return strings.ToLower(r)
		}
	case "upperLetter":
		if l := label.Letters(v); l != "" {
			return l
		}
	case "lowerLetter":
		if l := label.Letters(v); l != "" {
			return strings.ToLower(l)
		}
	case "ordinal":
		if v > 0 {
			return strconv.Itoa(v) + ordinalSuffix(v)
		}
	case "cardinalText":
		if w := cardinal(v); w != "" {
			return strings.ToUpper(w[:1]) + w[1:]
		}
	case "ordinalText":
		if w := ordinalWord(v); w != "" {
			return strings.ToUpper(w[:1]) + w[1:]
		}
	case "decimalEnclosedCircle":
		if v >= 1 && v <= 20 {
			return string(rune(0x2460 + v - 1))
		}
	case "chicago":
		if v >= 1 && v <= 40 {
			return strings.Repeat(chicagoMarks[(v-1)%4], (v-1)/4+1)
		}
	}
	return strconv.Itoa(v)
}

// chicagoMarks are the marks of Chicago-style notes: asterisk, dagger,
// double dagger, section sign.
var chicagoMarks = [4]string{"*", string(rune(0x2020)), string(rune(0x2021)), string(rune(0xA7))}

func ordinalSuffix(v int) string {
	if v%100 >= 11 && v%100 <= 13 {
		return "th"
	}
	switch v % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

var (
	ones    = []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens    = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
	ordOnes = []string{"", "first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth", "thirteenth", "fourteenth", "fifteenth", "sixteenth", "seventeenth", "eighteenth", "nineteenth"}
	ordTens = []string{"", "", "twentieth", "thirtieth", "fortieth", "fiftieth", "sixtieth", "seventieth", "eightieth", "ninetieth"}
)

// cardinal and ordinalWord spell 1 to 99 in English, the only language
// they know; other values fall back to digits.
func cardinal(v int) string {
	switch {
	case v < 1 || v > 99:
		return ""
	case v < 20:
		return ones[v]
	case v%10 == 0:
		return tens[v/10]
	}
	return tens[v/10] + "-" + ones[v%10]
}

func ordinalWord(v int) string {
	switch {
	case v < 1 || v > 99:
		return ""
	case v < 20:
		return ordOnes[v]
	case v%10 == 0:
		return ordTens[v/10]
	}
	return tens[v/10] + "-" + ordOnes[v%10]
}
