package symbol

import (
	"testing"
	"unicode/utf8"
)

// The tables as generate.py made them: each code a valid character or
// none, as many characters per font as the sources give, and characters
// a reader knows these fonts by where they should be.
func TestTables(t *testing.T) {
	for _, c := range []struct {
		font   Font
		mapped int
	}{{Symbol, 189}, {Wingdings, 222}, {Wingdings2, 217}, {Wingdings3, 208}, {Webdings, 223}} {
		n := 0
		for code := 0x20; code <= 0xFF; code++ {
			r, ok := c.font.Rune(byte(code))
			if !ok {
				if r != 0 {
					t.Errorf("font %d 0x%X: %U without ok", c.font, code, r)
				}
				continue
			}
			n++
			if !utf8.ValidRune(r) || r < 0x20 || r >= 0xD800 && r < 0xE000 {
				t.Errorf("font %d 0x%X: %U is not a character", c.font, code, r)
			}
		}
		if n != c.mapped {
			t.Errorf("font %d: %d codes mapped, want %d", c.font, n, c.mapped)
		}
		for code := range 0x20 {
			if _, ok := c.font.Rune(byte(code)); ok {
				t.Errorf("font %d: control code 0x%X mapped", c.font, code)
			}
		}
	}
	for _, c := range []struct {
		font Font
		code byte
		want rune
	}{
		{Symbol, 'a', 0x03B1},      // GREEK SMALL LETTER ALPHA
		{Symbol, 'A', 0x0391},      // GREEK CAPITAL LETTER ALPHA
		{Symbol, '5', '5'},         // digits are themselves
		{Symbol, 0xA5, 0x221E},     // INFINITY
		{Symbol, 0xB3, 0x2265},     // GREATER-THAN OR EQUAL TO
		{Symbol, 0xD6, 0x221A},     // SQUARE ROOT
		{Wingdings, 'J', 0x263A},   // WHITE SMILING FACE
		{Wingdings, 'L', 0x2639},   // WHITE FROWNING FACE
		{Wingdings, 0x9F, 0x2022},  // BULLET
		{Wingdings, 0xFC, 0x2713},  // CHECK MARK
		{Wingdings, 0xFE, 0x1F5F9}, // BALLOT BOX WITH BOLD CHECK
		{Wingdings2, 'P', 0x1F5F8}, // LIGHT CHECK MARK
		{Webdings, 'a', 0x2714},    // HEAVY CHECK MARK
	} {
		if r, ok := c.font.Rune(c.code); !ok || r != c.want {
			t.Errorf("font %d 0x%X: %U %v, want %U", c.font, c.code, r, ok, c.want)
		}
	}
	if _, ok := None.Rune('a'); ok {
		t.Error("None maps a code")
	}
}

func TestByNameAndCode(t *testing.T) {
	for name, want := range map[string]Font{"Symbol": Symbol, " wingdings ": Wingdings, "Wingdings 2": Wingdings2, "WINGDINGS 3": Wingdings3, "Webdings": Webdings, "Arial": None, "": None} {
		if got := ByName(name); got != want {
			t.Errorf("ByName(%q) = %d, want %d", name, got, want)
		}
	}
	for r, want := range map[rune]int{0x1F: -1, 0x20: 0x20, 0xFF: 0xFF, 0x100: -1, 0xF01F: -1, 0xF020: 0x20, 0xF0FF: 0xFF, 0xF100: -1} {
		code, ok := Code(r)
		if ok != (want >= 0) || ok && int(code) != want {
			t.Errorf("Code(%U) = 0x%X %v", r, code, ok)
		}
	}
}

func TestTranslate(t *testing.T) {
	r := func(cps ...rune) string { return string(cps) }
	// Typed codes, and the private range Office uses for symbol codes; a
	// character past 0xFF is not a code and is copied.
	got, missing := Wingdings.Translate(nil, []byte(r('J', 0xF04A, 0x0100)))
	if string(got) != r(0x263A, 0x263A, 0x0100) || missing != 0 {
		t.Errorf("Wingdings: %q %d", got, missing)
	}
	// A code the font has no character for is U+FFFD, counted.
	var none byte
	for code := 0x20; code <= 0xFF; code++ {
		if _, ok := Symbol.Rune(byte(code)); !ok {
			none = byte(code)
			break
		}
	}
	if got, missing := Symbol.Translate([]byte("x"), []byte{none}); string(got) != r('x', 0xFFFD) || missing != 1 {
		t.Errorf("unmapped: %q %d", got, missing)
	}
	// Two fonts: typed codes in one, the private range in the other; None
	// leaves its characters alone.
	got, _ = Translate(nil, []byte(r('a', 0xF04A)), None, Wingdings)
	if string(got) != r('a', 0x263A) {
		t.Errorf("typed None, private Wingdings: %q", got)
	}
	got, _ = Translate(nil, []byte(r('a', 0xF061)), Symbol, None)
	if string(got) != r(0x03B1, 0xF061) {
		t.Errorf("typed Symbol, private None: %q", got)
	}
}
