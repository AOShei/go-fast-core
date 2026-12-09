package headercode

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestText(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		// The cases of go-fast-ooxml's test, where this came from.
		{"&CRapport annuel", "Rapport annuel"},
		{"&LConfidentiel&CPage &P of &N&R&D", "Confidentiel\tPage &[Page] of &[Pages]\t&[Date]"},
		{`&L&"Arial,Bold"&14&KFF0000Titre&B gras&B`, "Titre gras"},
		{"Just text", "Just text"},
		{"A && B", "A & B"},
		{"&R&F &A", "&[File] &[Tab]"},
		{"&K01+050Theme colour", "Theme colour"},
		{"", ""},
		{"&", "&"},

		// Sections: given left, centre, right whatever their order in the
		// code; text before any is the centre's; a section begun again
		// goes on; empty ones are left out, with their tab.
		{"&Rright&Ccentre&Lleft", "left\tcentre\tright"},
		{"before&Rright", "before\tright"},
		{"&Lone&Rthree&L two", "one two\tthree"},
		{"&L&C&R", ""},
		{"&L  \t &Rx", "x"},
		{"&L a &R b ", "a\tb"},
		{"&Cx&Cy", "xy"},

		// Every field.
		{"&P&N&D&T&F&A&Z&G", "&[Page]&[Pages]&[Date]&[Time]&[File]&[Tab]&[Path]&[Picture]"},
		{"Page &P / &N", "Page &[Page] / &[Pages]"},

		// What sets how the text looks.
		{"&Bbold&B &Iitalic&I &Uu&U &Ee&E &Ss&S &Xx&X &Yy&Y &Oo&O &Hh&H", "bold italic u e s x y o h"},
		{`&"Times New Roman,Regular"x`, "x"},
		{`&"-,Bold Italic"x`, "x"},
		{`&"unterminated font x`, ""},
		{"&8small&72large", "smalllarge"},
		{"&123456789x", "x"},
		{"&KFF0000red", "red"},
		{"&K02-025dark", "dark"},
		{"&KFF", ""},
		{"&K", ""},

		// An "&" and what follows it that is no code.
		{"A & B", "A B"},
		{"a&qb", "ab"},
		{"x&", "x&"},
		{"&&&", "&&"},
		{"&&&&", "&&"},
		{"R&&D", "R&D"},

		// Text beyond ASCII.
		{"&CÉté à l'école", "Été à l'école"},
		{"&L日本語&R中文", "日本語\t中文"},
		{"&é", "é"},
		{"a&日b", "a日b"},
		{"&Ké", "é"},
		{"&KFFé00", "é00"},
		{"&KFF0000é", "é"},
	} {
		if got := Text(c.code); got != c.want {
			t.Errorf("Text(%q) = %q, want %q", c.code, got, c.want)
		}
	}
}

// reference is the reader go-fast-ooxml (internal/sml) and go-fast-msbin
// (internal/xls) each had, line for line, before they used this package.
// Text reads every code as it did, but where a character beyond ASCII
// follows "&" or stands in a colour's code: there the reference cut the
// character, leaving bytes that are not UTF-8.
func reference(code string) string {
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
			if j := strings.IndexByte(code[i+1:], '"'); j >= 0 {
				i += j + 1
			} else {
				i = len(code)
			}
		case d >= '0' && d <= '9':
			for i+1 < len(code) && code[i+1] >= '0' && code[i+1] <= '9' {
				i++
			}
		case d == 'K':
			i += min(6, len(code)-i-1)
		default:
			if f, ok := fields[d]; ok {
				sections[cur].WriteString(f)
			}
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

// asReference reports whether the reference reads code whole: no
// character beyond ASCII follows "&" or stands in the six bytes after
// "&K".
func asReference(code string) bool {
	for i := 0; i < len(code); i++ {
		if code[i] != '&' || i+1 == len(code) {
			continue
		}
		i++
		switch d := code[i]; {
		case d >= utf8.RuneSelf:
			return false
		case d == '"':
			if j := strings.IndexByte(code[i+1:], '"'); j >= 0 {
				i += j + 1
			} else {
				return true
			}
		case d == 'K':
			end := min(i+7, len(code))
			for _, b := range []byte(code[i+1 : end]) {
				if b >= utf8.RuneSelf {
					return false
				}
			}
			i = end - 1
		}
	}
	return true
}

func TestTextAsReference(t *testing.T) {
	codes := []string{"&", "&&", "&L", "&C", "&R", "&P", "&N", "&D", "&T", "&F", "&A", "&Z", "&G",
		"&B", "&q", `&"`, `"`, "&1", "&12", "3", "&K", "&KFF0000", "&K01+050", " ", "\t", "x", "é", "日"}
	// Every sequence of up to four pieces.
	var walk func(prefix string, n int)
	count := 0
	walk = func(prefix string, n int) {
		if asReference(prefix) {
			count++
			if got, want := Text(prefix), reference(prefix); got != want {
				t.Fatalf("Text(%q) = %q, the reference %q", prefix, got, want)
			}
		}
		if n == 0 {
			return
		}
		for _, c := range codes {
			walk(prefix+c, n-1)
		}
	}
	walk("", 4)
	if count < 400_000 {
		t.Errorf("only %d codes compared", count)
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{
		"&LConfidentiel&CPage &P of &N&R&D", `&L&"Arial,Bold"&14&KFF0000Titre&B gras&B`,
		"A && B", "&K01+050Theme colour", "&CÉté", "&é", "&KFFé00", "&",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, code string) {
		got := Text(code)
		if utf8.ValidString(code) && !utf8.ValidString(got) {
			t.Fatalf("Text(%q) = %q, not UTF-8", code, got)
		}
		if asReference(code) {
			if want := reference(code); got != want {
				t.Fatalf("Text(%q) = %q, the reference %q", code, got, want)
			}
		}
		if len(got) > 8*len(code) {
			t.Fatalf("Text(%q) is %d bytes", code, len(got))
		}
	})
}
