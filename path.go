package gofastcore

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// PathOK reports whether a name taken from a file (a ZIP member, a
// storage or stream of a compound file, a package's part) can be given
// as a path: Location.Path, Part.Path, a child's Source.Origin.Loc.Path.
// It is a path only if it is valid UTF-8, not empty, and holds no
// control character (C0, DEL, C1, newline and tab among them). Validate
// requires every string to be valid UTF-8 with no control character but
// newline and tab, and a path that held one could not be followed. A
// file's names may hold anything, so an extractor checks each with
// PathOK and gives no path where it does not hold; what the name is for
// (a member, a child) is read all the same.
func PathOK(name string) bool {
	return name != "" && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}
