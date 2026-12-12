package numfmt

import (
	"bytes"
	"testing"
)

// TextKept keeps a cell's text as it is, space at its ends included, and
// leaves out the space the format adds at the ends: padding, as the
// accounting formats' text section has, and literal spaces.
func TestTextKept(t *testing.T) {
	for _, c := range []struct {
		code, text, want string
		result           Result
	}{
		{`_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, "x", "x", Shown},
		{`_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, "  au bord  ", "  au bord  ", Shown},
		{`@ @`, " twice ", " twice ", Shown},
		{`"a "@" b"`, " x ", "a  x  b", Shown},
		{`" "@`, "x", "x", Shown},
		{`"Name: "@`, "  Ada", "Name:   Ada", Shown},
		{`0;0;0;" kg "`, " x ", " x ", Blank},
		// White space alone is text the format hides, as other text is:
		// kept and reported (CORE-R20; until then "kg" and "", Shown).
		{`0;0;0;" kg "`, "  ", "  ", Blank},
		{";;;", "  ", "  ", Blank},
		{`0;0;0;" kg "`, "", "kg", Shown},
		{";;;", "", "", Shown},
		{";;;", " unseen ", " unseen ", Blank},
		{`General`, "  x  ", "  x  ", Shown},
		{`@`, "  x  ", "  x  ", Shown},
		{`@`, "\n x\t", "\n x\t", Shown},
	} {
		got, result := Parse(c.code).TextKept(nil, c.text)
		if string(got) != c.want || result != c.result {
			t.Errorf("%q of %q = %q (%v), want %q (%v)", c.code, c.text, got, result, c.want, c.result)
		}
	}
}

// For text with no space at its ends, TextKept is Text trimmed, over the
// built-in formats and those of TestTextThroughAFormat; and it appends.
func TestTextKeptIsTextTrimmed(t *testing.T) {
	codes := []string{"General", "0.00", "@", `"Name: "@`, `0;-0;0;"<"@">"`, `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, ";;", ";;;", `0;0;0;"-"`, "@ @"}
	for id := range 60 {
		codes = append(codes, Builtin(id))
	}
	for _, code := range codes {
		f := Parse(code)
		for _, text := range []string{"x", "a b", "", "été"} {
			out, r1 := f.Text(nil, text)
			kept, r2 := f.TextKept([]byte("before"), text)
			if r1 != r2 || string(kept) != "before"+string(bytes.TrimSpace(out)) {
				t.Errorf("%q of %q: TextKept %q (%v), Text %q (%v)", code, text, kept, r2, out, r1)
			}
		}
	}
}
