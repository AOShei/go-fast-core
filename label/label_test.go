package label

import (
	"strings"
	"testing"
)

func TestBullet(t *testing.T) {
	for _, c := range []struct{ text, font, want string }{
		{"•", "Arial", "•"}, {"–", "Arial", "–"}, {"o", "Courier New", "o"}, {"-", "", "-"}, {"*", "", "*"},
		// In a symbol font a character is a code, in the private range or
		// out of it.
		{"\uf0b7", "Symbol", "•"}, {"·", "Symbol", "•"}, {"\uf0a7", "Wingdings", "▪"}, {"§", "Wingdings", "▪"},
		{"ü", "Wingdings", "✓"}, {"q", "Wingdings", "❑"}, {"\uf0d8", "wingdings", "⮚"}, {"v", "Wingdings", "❖"},
		{"\uf021", "Wingdings", "🖉"}, {"\uf0e0", "Wingdings 3", "🡶"}, {"\uf097", "Webdings", "🗣"},
		// A code the font has no character for, a private-use character
		// in an ordinary font, and nothing at all, are a plain bullet:
		// something stood there.
		{"\uf0ff", "Wingdings", "•"}, {"\ue000", "Arial", "•"}, {"", "Arial", "•"}, {"x", "Arial", "•"},
		// A ligature is not written as a bullet, nor is a control
		// character.
		{"\ufb01", "Arial", "•"}, {"\u0085", "Arial", "•"}, {"\u200b→", "Arial", "→"},
	} {
		if got := Bullet(c.text, c.font); got != c.want {
			t.Errorf("Bullet(%q, %q) = %q, want %q", c.text, c.font, got, c.want)
		}
	}
}

func TestNumerals(t *testing.T) {
	for n, want := range map[int]string{1: "I", 4: "IV", 9: "IX", 14: "XIV", 40: "XL", 1994: "MCMXCIV", 3999: "MMMCMXCIX", 0: "", 4000: "", -1: ""} {
		if got := Roman(n); got != want {
			t.Errorf("Roman(%d) = %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int]string{1: "A", 26: "Z", 27: "AA", 28: "BB", 53: "AAA", 0: "", 781: ""} {
		if got := Letters(n); got != want {
			t.Errorf("Letters(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAlpha(t *testing.T) {
	for v, want := range map[int]string{0: "", -3: "", 1: "A", 26: "Z", 27: "AA", 28: "AB", 52: "AZ", 53: "BA", 702: "ZZ", 703: "AAA"} {
		if got := Alpha(v); got != want {
			t.Errorf("Alpha(%d) = %q, want %q", v, got, want)
		}
	}
	if len(Alpha(int(^uint(0)>>1))) > 16 {
		t.Error("the largest int does not fit")
	}
}

func TestRomanN(t *testing.T) {
	for _, c := range []struct {
		v, k int
		want string
	}{
		{3999, 3, "MMMCMXCIX"}, {4000, 3, ""}, {4000, 64, "MMMM"}, {64999, 64, strings.Repeat("M", 64) + "CMXCIX"},
		{65000, 64, ""}, {999, 0, "CMXCIX"}, {1000, 0, ""}, {0, 64, ""}, {-5, 64, ""}, {5, -1, ""},
	} {
		if got := RomanN(c.v, c.k); got != c.want {
			t.Errorf("RomanN(%d, %d) = %q, want %q", c.v, c.k, got, c.want)
		}
	}
	// Roman is RomanN with three thousands.
	for v := -2; v < 4100; v++ {
		if Roman(v) != RomanN(v, 3) {
			t.Fatalf("Roman(%d)", v)
		}
	}
}

func TestLettersN(t *testing.T) {
	for _, c := range []struct {
		v, k int
		want string
	}{{780, 30, strings.Repeat("Z", 30)}, {781, 30, ""}, {781, 64, strings.Repeat("A", 31)}, {1664, 64, strings.Repeat("Z", 64)}, {1665, 64, ""}, {1, 0, ""}} {
		if got := LettersN(c.v, c.k); got != c.want {
			t.Errorf("LettersN(%d, %d) = %q, want %q", c.v, c.k, got, c.want)
		}
	}
	for v := -2; v < 800; v++ {
		if Letters(v) != LettersN(v, 30) {
			t.Fatalf("Letters(%d)", v)
		}
	}
}

// ParseRoman reads back every numeral RomanN writes, in either case, and
// nothing else: each string of the numeral letters up to five long is
// read only if it is the numeral of its value.
func TestParseRoman(t *testing.T) {
	for v := 1; v <= 64999; v++ {
		s := RomanN(v, MaxParseThousands)
		if n, ok := ParseRoman(s); !ok || n != v {
			t.Fatalf("ParseRoman(%q) = %d, %v", s, n, ok)
		}
		if n, ok := ParseRoman(strings.ToLower(s)); !ok || n != v {
			t.Fatalf("ParseRoman(%q) = %d, %v", strings.ToLower(s), n, ok)
		}
	}
	written := map[string]int{}
	for v := 1; v <= 64999; v++ {
		written[RomanN(v, MaxParseThousands)] = v
	}
	var all func(prefix string, n int)
	all = func(prefix string, n int) {
		if prefix != "" {
			n2, ok := ParseRoman(prefix)
			want, is := written[prefix]
			if ok != is || ok && n2 != want {
				t.Fatalf("ParseRoman(%q) = %d, %v", prefix, n2, ok)
			}
		}
		if n == 0 {
			return
		}
		for _, c := range "IVXLCDM" {
			all(prefix+string(c), n-1)
		}
	}
	all("", 5)
	for _, s := range []string{"", "IIII", "VX", "IL", "MMMMM" + strings.Repeat("M", 60), "x1", "iv ", "Iv"} {
		n, ok := ParseRoman(s)
		if ok != (s == "Iv") || s == "Iv" && n != 4 {
			t.Errorf("ParseRoman(%q) = %d, %v", s, n, ok)
		}
	}
}
