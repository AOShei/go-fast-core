// Package headercode reads the code in which Excel writes a sheet's page
// headers and footers: the same code in a .xlsx sheet's headerFooter
// elements (ECMA-376 Part 1, oddHeader, oddFooter and the others) and in
// a .xls sheet's Header and Footer records ([MS-XLS] 2.4.136, 2.4.124),
// so go-fast-ooxml and go-fast-msbin read it here, the same way.
//
// The code is text with "&" codes in it. Three of them begin the left,
// centre and right sections of the header (&L, &C, &R); others stand for
// fields Excel fills in when it prints (&P the page number, &N the number
// of pages, &D the date, &T the time, &F the file's name, &A the sheet's
// name, &Z the file's path, &G a picture); "&&" is a single "&"; the rest
// set how the text looks: a font (&"Arial,Bold"), a size in points
// (&14), a colour (&KFF0000, or a theme colour and a tint, &K01+050),
// bold, italic, underlined, struck, raised, lowered, outlined or shadowed
// text (&B, &I, &U, &E, &S, &X, &Y, &O, &H).
package headercode

import (
	"strings"
	"unicode/utf8"
)

// Text returns the text of a header's or footer's code: its left, centre
// and right sections (text before any is the centre's), in that order,
// each with the white space at its ends removed, a tab between two that
// are not empty. A field is written as Excel's own dialog names it (&P
// "&[Page]", &N "&[Pages]", &D "&[Date]", &T "&[Time]", &F "&[File]", &A
// "&[Tab]", &Z "&[Path]", &G "&[Picture]"), "&&" as a single "&", and the
// codes that set how the text looks are left out, as is "&" with any
// other ASCII character after it. A character beyond ASCII is never part
// of a code: after "&" the "&" is left out and the character kept whole,
// and it ends a colour's code early. An "&" at the very end is kept.
func Text(code string) string {
	var sections [3]strings.Builder
	cur := 1
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c != '&' || i+1 == len(code) {
			sections[cur].WriteByte(c)
			continue
		}
		i++
		switch d := code[i]; {
		case d == '&':
			sections[cur].WriteByte('&')
		case d == 'L':
			cur = 0
		case d == 'C':
			cur = 1
		case d == 'R':
			cur = 2
		case d == '"':
			// A font: &"name,style".
			if j := strings.IndexByte(code[i+1:], '"'); j >= 0 {
				i += j + 1
			} else {
				i = len(code)
			}
		case d >= '0' && d <= '9':
			// A size in points.
			for i+1 < len(code) && code[i+1] >= '0' && code[i+1] <= '9' {
				i++
			}
		case d == 'K':
			// A colour: six hexadecimal digits, or a theme colour and
			// a tint (01+050); all ASCII, so a character beyond it ends
			// the code early, kept whole.
			for n := 0; n < 6 && i+1 < len(code) && code[i+1] < utf8.RuneSelf; n++ {
				i++
			}
		case d >= utf8.RuneSelf:
			// Not a code: the character is text, kept whole.
			sections[cur].WriteByte(d)
		default:
			if f, ok := fields[d]; ok {
				sections[cur].WriteString(f)
			}
			// Anything else sets how the text looks: bold (&B), italic
			// (&I), underlined (&U, &E), struck (&S), raised (&X),
			// lowered (&Y), outlined (&O), shadowed (&H).
		}
	}
	var parts []string
	for i := range sections {
		if t := strings.TrimSpace(sections[i].String()); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\t")
}

// fields are the fields of a header's code, as Excel's dialog writes
// them.
var fields = map[byte]string{
	'P': "&[Page]", 'N': "&[Pages]", 'D': "&[Date]", 'T': "&[Time]",
	'F': "&[File]", 'A': "&[Tab]", 'Z': "&[Path]", 'G': "&[Picture]",
}
