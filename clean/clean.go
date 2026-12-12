// From go-fast-odf's internal/clean, itself go-fast-ooxml's with two fixes
// (a cut never splits a character; the cut flag counts only what is not
// white space), shared by every library since go-fast-core v0.1.12.

// Package clean turns bytes read from a file into strings that obey the
// text conventions of the shared document model: valid UTF-8, no control
// characters other than line feed and tab, and for prose no surrounding
// white space and no presentation-form ligatures.
//
// Content is kept where it can be: what is changed is how it is written.
// Line and page separators become line feeds, ligatures become their
// letters. The only thing removed is control characters that have no
// meaning as text, and they are counted so the caller can report it.
package clean

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// Flags select the conventions to apply beyond validity and control
// characters, which always apply.
type Flags uint8

const (
	// Trim removes leading and trailing white space.
	Trim Flags = 1 << iota
	// Ligatures expands U+FB00 to U+FB06 to their letters.
	Ligatures

	// Prose is what block text and table cells need.
	Prose = Trim | Ligatures
	// Verbatim is for code: nothing beyond validity and control characters.
	Verbatim Flags = 0
)

// String returns b as a string that obeys the conventions selected by
// flags, and the number of control characters it had to remove.
func String(b []byte, flags Flags) (s string, removed int) {
	// The usual case needs no work: printable ASCII with nothing to trim.
	if Plain(b) {
		if flags&Trim != 0 {
			return string(trimASCII(b)), 0
		}
		return string(b), 0
	}
	out, removed := Append(make([]byte, 0, len(b)), b, flags)
	if flags&Trim != 0 {
		return string(bytes.TrimFunc(out, unicode.IsSpace)), removed
	}
	return string(out), removed
}

// Plain reports whether b is printable ASCII, with line feeds and tabs:
// text that obeys the conventions as it stands, apart from trimming.
func Plain(b []byte) bool {
	// Printable ASCII found eight bytes at a time, as Append finds it; a
	// byte that stops it is a line feed or tab, or b is not plain.
	for i := 0; i < len(b); i++ {
		if i += printable(b[i:]); i == len(b) {
			break
		}
		if c := b[i]; c != '\n' && c != '\t' {
			return false
		}
	}
	return true
}

// Append appends b to dst in the form the conventions ask for, and returns
// the extended slice and the number of control characters it removed. It
// does not trim: a caller that builds a paragraph out of pieces trims the
// whole once, and the offsets of the pieces stay true until then.
func Append(dst, b []byte, flags Flags) ([]byte, int) {
	removed := 0
	for i := 0; i < len(b); {
		// Most text needs nothing done: printable ASCII (found eight bytes
		// at a time), and the characters beyond it that the conventions
		// leave as they are. A stretch of it is found and copied in one
		// piece.
		if n := kept(b[i:], flags); n > 0 {
			dst = append(dst, b[i:i+n]...)
			i += n
			if i == len(b) {
				break
			}
		}
		c := b[i]
		if c < 0x80 {
			i++
			switch {
			case c == '\r':
				// Carriage returns reach here from character references;
				// a pair with a line feed is one line end.
				if i < len(b) && b[i] == '\n' {
					i++
				}
				dst = append(dst, '\n')
			case c == '\v' || c == '\f':
				dst = append(dst, '\n') // line and page separators are line ends
			case (c < 0x20 && c != '\n' && c != '\t') || c == 0x7F:
				removed++
			default:
				dst = append(dst, c)
			}
			continue
		}
		// Beyond ASCII: the character is checked by the ranges its bytes
		// may take, and only those the conventions change are looked at
		// further, by their bytes; the rest are copied as they are.
		if c >= 0xC3 && c <= 0xDF && i+1 < len(b) && b[i+1]&0xC0 == 0x80 {
			// Two bytes that need nothing done (not U+0080 to U+00BF,
			// where the C1 controls and U+0085 are): the usual case
			// beyond ASCII, copied without a call.
			dst = append(dst, c, b[i+1])
			i += 2
			continue
		}
		n := charset.UTF8Len(b[i:])
		switch {
		case n == 0:
			dst = append(dst, "\uFFFD"...) // an invalid byte
			i++
			continue
		case n == 2 && c == 0xC2 && b[i+1] == 0x85,
			n == 3 && c == 0xE2 && b[i+1] == 0x80 && (b[i+2] == 0xA8 || b[i+2] == 0xA9):
			dst = append(dst, '\n') // next line, line separator, paragraph separator
		case n == 2 && c == 0xC2 && b[i+1] < 0xA0:
			removed++ // a C1 control character, U+0080 to U+009F
		case n == 3 && flags&Ligatures != 0 && c == 0xEF && b[i+1] == 0xAC && b[i+2] <= 0x86:
			// U+FB00 to U+FB06: the letters, by the series' rule.
			dst = append(dst, ligature(b[i+2])...)
		default:
			dst = append(dst, b[i:i+n]...)
		}
		i += n
	}
	return dst, removed
}

// MaxLabel bounds a label. Names and messages are short, but a title
// used as a name is a line of text, and in a script of three bytes a
// character 512 bytes held only 170: 4 KiB holds any real one.
const MaxLabel = 4 << 10

// kept returns the length of the text b begins with that Append keeps
// as it is: printable ASCII, and valid characters of two and three bytes
// but those Append changes (U+0080 to U+009F and U+0085, the line and
// paragraph separators U+2028 and U+2029, and with Ligatures U+FB00 to
// U+FB06). Characters of four bytes, rarer, are left to Append's
// general way.
func kept(b []byte, flags Flags) int {
	i := 0
	for i < len(b) {
		i += printable(b[i:])
		if i == len(b) {
			break
		}
		c := b[i]
		switch {
		case c >= 0xC3 && c <= 0xDF:
			// U+00C0 to U+07FF: no character here is changed.
			if i+1 < len(b) && b[i+1]&0xC0 == 0x80 {
				i += 2
				continue
			}
		case c == 0xC2:
			// U+00A0 to U+00BF are kept; U+0080 to U+009F are not.
			if i+1 < len(b) && b[i+1] >= 0xA0 && b[i+1] <= 0xBF {
				i += 2
				continue
			}
		case c >= 0xE0 && c <= 0xEF:
			if i+2 >= len(b) || b[i+2]&0xC0 != 0x80 {
				break
			}
			lo, hi := byte(0x80), byte(0xBF)
			switch c {
			case 0xE0:
				lo = 0xA0 // not an overlong form
			case 0xED:
				hi = 0x9F // not a surrogate
			}
			d := b[i+1]
			if d < lo || d > hi {
				break
			}
			if c == 0xE2 && d == 0x80 && (b[i+2] == 0xA8 || b[i+2] == 0xA9) ||
				c == 0xEF && d == 0xAC && b[i+2] <= 0x86 && flags&Ligatures != 0 {
				break // a separator, or a ligature written as letters
			}
			i += 3
			continue
		}
		break
	}
	return i
}

// printable returns the length of the run of printable ASCII (0x20 to
// 0x7E) that b begins with.
func printable(b []byte) int {
	const ones, highs = 0x0101010101010101, 0x8080808080808080
	n := 0
	for len(b)-n >= 8 {
		x := binary.LittleEndian.Uint64(b[n:])
		// A byte with its high bit set, a byte under 0x20, or 0x7F: the
		// last two by the borrow of a subtraction, which is exact for
		// the lowest such byte and that is all that is asked.
		y := x ^ (0x7F * ones)
		if (x|(x-0x20*ones)|(y-ones)&^y)&highs != 0 {
			break
		}
		n += 8
	}
	for n < len(b) && b[n] >= 0x20 && b[n] < 0x7F {
		n++
	}
	return n
}

// Label makes a string that came from the file fit to appear as a name, an
// identifier or part of a message in the output: valid UTF-8, no control
// characters, no line breaks, trimmed, and of bounded length. A line end
// or a tab is written as a space, each one; other white space (a run of
// spaces, a no-break space) is kept as it is, whatever the name's
// characters. It is for
// part names, content types, addresses and error text, which a file
// controls as much as it controls its content.
func Label(s string) string { return bounded(s, MaxLabel) }

// MaxAddress bounds an address. Addresses run longer than names: one with
// a query or a token in it is often over a thousand bytes, and one cut
// short leads nowhere. This is more than servers accept.
const MaxAddress = 8 << 10

const maxAddress = MaxAddress

// Address is Label for the target of a link: the same cleaning, with room
// for the length addresses have. A caller that puts an address into the
// document counts it against the text the document may hold, since one
// address may be linked to any number of times.
func Address(s string) string { return bounded(s, maxAddress) }

// LabelCut is Label that also reports whether the bound left out
// anything but white space.
func LabelCut(s string) (string, bool) { return Bounded(s, MaxLabel) }

// AddressCut is Address that also reports whether the bound left out
// anything but white space.
func AddressCut(s string) (string, bool) { return Bounded(s, maxAddress) }

// Bounded is Label with a bound of the caller's, for values that are
// content and so run longer than names. It reports whether the bound left
// out anything but white space.
func Bounded(s string, limit int) (string, bool) {
	cut := len(s) > limit && strings.TrimSpace(s[limit:]) != ""
	return bounded(s, limit), cut
}

func bounded(s string, limit int) string {
	plain := len(s) <= limit
	for i := 0; plain && i < len(s); i++ {
		if c := s[i]; c >= 0x80 || c < 0x20 || c == 0x7F {
			plain = false
		}
	}
	if plain {
		return strings.TrimSpace(s)
	}
	if len(s) > limit {
		s = charset.CutUTF8(s, limit) // so that no character is split
	}
	out, _ := String([]byte(s), Trim)
	if strings.ContainsAny(out, "\n\t") {
		// What is left of the controls: each line end and tab a space.
		// Other white space is kept as the file states it, as it is in a
		// name of printable ASCII.
		out = strings.Map(func(r rune) rune {
			if r == '\n' || r == '\t' {
				return ' '
			}
			return r
		}, out)
	}
	return out
}

// Name is Label for a name that is text to be read, such as the name of
// an author: its ligatures are written as their letters as well.
func Name(s string) string {
	v, _ := NameCut(s)
	return v
}

// NameCut is Name that also reports whether the bound left out anything
// but white space.
func NameCut(s string) (string, bool) {
	s, cut := LabelCut(s)
	return ligatures(s), cut
}

func ligatures(s string) string {
	if strings.IndexByte(s, 0xEF) < 0 {
		return s // every ligature starts with this byte
	}
	out, _ := String([]byte(s), Ligatures)
	return out
}

func trimASCII(b []byte) []byte {
	for len(b) > 0 && isASCIISpace(b[0]) {
		b = b[1:]
	}
	for len(b) > 0 && isASCIISpace(b[len(b)-1]) {
		b = b[:len(b)-1]
	}
	return b
}

func isASCIISpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' }
