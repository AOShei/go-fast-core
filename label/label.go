// Package label writes the labels a reader sees in front of list items
// and on pages: bullets, and numbers as letters and Roman numerals, and
// reads Roman numerals back. Moved here from go-fast-ooxml and
// go-fast-msbin (internal/label, the same in both), with Alpha, the
// lettering HTML, RTF and OpenDocument use, and the page labels of
// go-fast-pdf.
package label

import (
	"strings"
	"unicode"

	"github.com/AOShei/go-fast-core/symbol"
)

// Bullet returns the character a reader sees for a bullet definition.
// Bullets are usually stored as a code of a symbol font, often in the
// private range; the code is translated by the font's table, and a code
// with no character, or a bullet with nothing to show, becomes a plain
// bullet.
func Bullet(text, font string) string {
	// In a symbol font every character is a code, not only those in the
	// private range: "§" in Wingdings is a small square.
	f := symbol.ByName(font)
	for _, r := range text {
		code, coded := symbol.Code(r)
		switch {
		case coded && (f != symbol.None || r >= 0xF000):
			if f == symbol.None {
				return "•" // a symbol code with no symbol font named
			}
			if c, ok := f.Rune(code); ok && c != ' ' {
				return string(c)
			}
			return "•"
		case r >= 0xFB00 && r <= 0xFB06:
			continue // a ligature is not a bullet, and is not written as one
		case r == 'o' || r == '-' || r == '*' || r > 0x7F && unicode.IsPrint(r):
			return string(r)
		}
	}
	return "•"
}

// Roman writes a number from 1 to 3999 in capital Roman numerals, and ""
// for any other: RomanN with three thousands, as Office numbers lists.
func Roman(v int) string { return RomanN(v, 3) }

// RomanN writes a number in capital Roman numerals, with an M for each
// thousand, at most thousands of them: from 1 to thousands*1000+999. It
// returns "" for any other number. A PDF's page labels have no bound of
// their own; go-fast-pdf writes up to 64 thousands.
func RomanN(v, thousands int) string {
	if v < 1 || thousands < 0 || v/1000 > thousands {
		return ""
	}
	var sb strings.Builder
	sb.Grow(v/1000 + 15)
	for ; v >= 1000; v -= 1000 {
		sb.WriteByte('M')
	}
	for _, p := range numerals {
		for v >= p.n {
			sb.WriteString(p.s)
			v -= p.n
		}
	}
	return sb.String()
}

var numerals = [...]struct {
	n int
	s string
}{{900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}

// MaxParseThousands bounds the Ms ParseRoman reads: the most RomanN
// writes for a PDF's page labels.
const MaxParseThousands = 64

// ParseRoman reads a Roman numeral, in capitals or small letters (or
// both), and reports whether s is one: exactly what RomanN writes for its
// value, with at most MaxParseThousands thousands. "IIII", "VX" and ""
// are not numerals.
func ParseRoman(s string) (int, bool) {
	if s == "" || len(s) > MaxParseThousands+15 {
		return 0, false
	}
	v := 0
	for i := 0; i < len(s); i++ {
		d := digit(s[i])
		if d == 0 {
			return 0, false
		}
		if i+1 < len(s) && digit(s[i+1]) > d {
			v -= d
		} else {
			v += d
		}
	}
	if v < 1 || !strings.EqualFold(s, RomanN(v, MaxParseThousands)) {
		return 0, false
	}
	return v, true
}

func digit(c byte) int {
	switch c | 0x20 {
	case 'i':
		return 1
	case 'v':
		return 5
	case 'x':
		return 10
	case 'l':
		return 50
	case 'c':
		return 100
	case 'd':
		return 500
	case 'm':
		return 1000
	}
	return 0
}

// Letters writes 1 as A, 26 as Z, 27 as AA, 28 as BB: Office repeats
// the letter, it does not count in base 26 (see Alpha). It is LettersN
// with 30 repeats, and returns "" for a number past 780.
func Letters(v int) string { return LettersN(v, 30) }

// LettersN writes a number as Letters does, the letter repeated at most
// repeats times: from 1 to 26*repeats. It returns "" for any other
// number. go-fast-pdf writes page labels with up to 64 repeats.
func LettersN(v, repeats int) string {
	if v < 1 || repeats < 1 || (v-1)/26 >= repeats {
		return ""
	}
	return strings.Repeat(string(rune('A'+(v-1)%26)), (v-1)/26+1)
}

// Alpha writes 1 as A, 26 as Z, 27 as AA, 28 as AB: it counts in base 26
// without a zero, as CSS's upper-alpha, RTF and OpenDocument (without
// letter synchronisation) do. It returns "" for a number below 1.
func Alpha(v int) string {
	if v < 1 {
		return ""
	}
	var b [16]byte
	i := len(b)
	for v > 0 {
		v--
		i--
		b[i] = byte('A' + v%26)
		v /= 26
	}
	return string(b[i:])
}
