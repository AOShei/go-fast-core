package numbering

import "testing"

// The formats made of a language's words or suffixes are written in the
// document's language: French for a French tag, English for any other
// (CORE-R18).
func TestFormatNumberFrench(t *testing.T) {
	for _, c := range []struct {
		format string
		v      int
		want   string
	}{
		{"ordinal", 1, "1er"}, {"ordinal", 2, "2e"}, {"ordinal", 3, "3e"}, {"ordinal", 11, "11e"}, {"ordinal", 21, "21e"}, {"ordinal", 101, "101e"},
		{"cardinalText", 1, "Un"}, {"cardinalText", 2, "Deux"}, {"cardinalText", 16, "Seize"}, {"cardinalText", 17, "Dix-sept"},
		{"cardinalText", 20, "Vingt"}, {"cardinalText", 21, "Vingt-et-un"}, {"cardinalText", 22, "Vingt-deux"},
		{"cardinalText", 61, "Soixante-et-un"}, {"cardinalText", 70, "Soixante-dix"}, {"cardinalText", 71, "Soixante-et-onze"},
		{"cardinalText", 77, "Soixante-dix-sept"}, {"cardinalText", 80, "Quatre-vingts"}, {"cardinalText", 81, "Quatre-vingt-un"},
		{"cardinalText", 90, "Quatre-vingt-dix"}, {"cardinalText", 91, "Quatre-vingt-onze"}, {"cardinalText", 99, "Quatre-vingt-dix-neuf"},
		{"cardinalText", 100, "100"},
		{"ordinalText", 1, "Premier"}, {"ordinalText", 2, "Deuxième"}, {"ordinalText", 3, "Troisième"}, {"ordinalText", 4, "Quatrième"},
		{"ordinalText", 5, "Cinquième"}, {"ordinalText", 9, "Neuvième"}, {"ordinalText", 11, "Onzième"}, {"ordinalText", 21, "Vingt-et-unième"},
		{"ordinalText", 30, "Trentième"}, {"ordinalText", 71, "Soixante-et-onzième"}, {"ordinalText", 80, "Quatre-vingtième"},
		{"ordinalText", 85, "Quatre-vingt-cinquième"}, {"ordinalText", 99, "Quatre-vingt-dix-neuvième"},
		{"decimal", 3, "3"}, {"upperRoman", 4, "IV"}, {"lowerLetter", 2, "b"},
	} {
		for _, lang := range []string{"fr-FR", "fr", "FR-ca", "fr_BE"} {
			if got := FormatNumberIn(c.v, c.format, lang); got != c.want {
				t.Errorf("%s %d in %s = %q, want %q", c.format, c.v, lang, got, c.want)
			}
		}
	}
	// Any other language, and none, is English.
	for _, lang := range []string{"", "en-US", "de-DE", "fry", "f"} {
		for _, c := range [][3]string{{"ordinal", "1st", "21st"}, {"cardinalText", "One", "Twenty-one"}, {"ordinalText", "First", "Twenty-first"}} {
			if got := FormatNumberIn(1, c[0], lang); got != c[1] {
				t.Errorf("%s 1 in %q = %q", c[0], lang, got)
			}
			if got := FormatNumberIn(21, c[0], lang); got != c[2] {
				t.Errorf("%s 21 in %q = %q", c[0], lang, got)
			}
		}
	}
	if FormatNumber(1, "ordinal") != "1st" {
		t.Error("FormatNumber is English")
	}
}

// The labels of a list are written in the language of its Lists.
func TestLabelsInLanguage(t *testing.T) {
	n := New()
	n.Language = "fr-FR"
	lv := NewLevel()
	lv.Format, lv.Text = "ordinal", "%1"
	n.Definitions[1] = &Definition{Levels: [MaxLevels]Level{lv}}
	n.Instances[1] = &Instance{Definition: 1}
	var c Counter
	var got []string
	for range 3 {
		m, _, _ := c.Next(n, 1, 0)
		got = append(got, m)
	}
	if got[0] != "1er" || got[1] != "2e" || got[2] != "3e" {
		t.Errorf("%q", got)
	}
}
