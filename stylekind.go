package gofastcore

import (
	"strings"
)

// AttrStyle names the paragraph style a heading came from where its
// level alone does not say: StyleTitle or StyleSubtitle.
const AttrStyle = "style"

// Values of Attrs[AttrStyle].
const (
	StyleTitle    = "title"
	StyleSubtitle = "subtitle"
)

// StyleKind is what the name of a paragraph style declares, as
// KindOfStyle reads it.
type StyleKind struct {
	// Kind is KindHeading, KindQuote, KindCode or KindThematicBreak.
	Kind Kind
	// Level is a heading's level as the name gives it, 1 to 10 (Title 1,
	// Subtitle 2, "heading 3" 3): a caller clamps one deeper than 6 and
	// puts the real level in Attrs[AttrLevel]. A quote's is 1.
	Level uint8
	// Style is the value of Attrs[AttrStyle] for a title or a subtitle,
	// and empty otherwise.
	Style string
}

// KindOfStyle returns what the name of a paragraph style declares, the
// same for go-fast-ooxml, go-fast-msbin, go-fast-odf and go-fast-rtf, and
// false for a name that declares nothing. Word stores the names of its
// built-in styles in English whatever the language of its interface (in
// .docx, .doc and .rtf alike), and LibreOffice writes the same names, its
// spaces escaped in a style's name ("Preformatted_20_Text"); the case
// does not matter. The names:
//
//	Title                                         heading 1, Attrs["style"] "title"
//	Subtitle                                      heading 2, Attrs["style"] "subtitle"
//	Heading 1 to Heading 10                       heading of that level
//	Quote, Intense Quote, Quotations, Block Text  quote
//	Preformatted Text, HTML Preformatted,         code
//	Plain Text, Source Code, Code, Macro Text
//	Horizontal Line                               thematic break
//
// A style's own outline level, where the format gives one, says more
// than its name, and a caller reads it first.
func KindOfStyle(name string) (StyleKind, bool) {
	n := strings.ToLower(strings.TrimSpace(unescapeODF(name)))
	switch n {
	case "title":
		return StyleKind{Kind: KindHeading, Level: 1, Style: StyleTitle}, true
	case "subtitle":
		return StyleKind{Kind: KindHeading, Level: 2, Style: StyleSubtitle}, true
	case "quote", "intense quote", "quotations", "block text":
		return StyleKind{Kind: KindQuote, Level: 1}, true
	case "preformatted text", "html preformatted", "plain text", "source code", "code", "macro text":
		return StyleKind{Kind: KindCode}, true
	case "horizontal line":
		return StyleKind{Kind: KindThematicBreak}, true
	}
	if rest, ok := strings.CutPrefix(n, "heading "); ok {
		switch {
		case len(rest) == 1 && rest[0] >= '1' && rest[0] <= '9':
			return StyleKind{Kind: KindHeading, Level: rest[0] - '0'}, true
		case rest == "10":
			return StyleKind{Kind: KindHeading, Level: 10}, true
		}
	}
	return StyleKind{}, false
}

// unescapeODF reads the escapes OpenDocument writes in a style's name
// for the characters a name may not hold: "_20_" is a space, and any
// "_hh_" with two hexadecimal digits the byte hh.
func unescapeODF(s string) string {
	if !strings.Contains(s, "_") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '_' && i+3 < len(s) && s[i+3] == '_' {
			if h, ok := hexByte(s[i+1], s[i+2]); ok {
				b.WriteByte(h)
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func hexByte(a, b byte) (byte, bool) {
	d := func(c byte) (byte, bool) {
		switch {
		case c >= '0' && c <= '9':
			return c - '0', true
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10, true
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	x, ok1 := d(a)
	y, ok2 := d(b)
	return x<<4 | y, ok1 && ok2
}
