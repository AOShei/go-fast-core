package fieldcode

import (
	"strings"
	"testing"
)

func TestType(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{` INCLUDEPICTURE "logo.png" \d `, "INCLUDEPICTURE"},
		{"includetext c:\\a.doc", "INCLUDETEXT"},
		{"\t\r\nDDEAUTO excel x", "DDEAUTO"},
		{`INCLUDETEXT"c:\\a.doc"`, "INCLUDETEXT"},
		{`PAGE\* MERGEFORMAT`, "PAGE"},
		{`"INCLUDETEXT" x`, "INCLUDETEXT"},
		{`"a\\b" x`, `A\B`},
		{`"unclosed`, "UNCLOSED"},
		{`INCLUREIMAGE "a.jpg" \d`, "INCLUREIMAGE"},
		{"", ""},
		{"   ", ""},
		{`\* MERGEFORMAT`, ""},
		{strings.Repeat("A", MaxType), strings.Repeat("A", MaxType)},
		{strings.Repeat("A", MaxType+1), ""},
		{`"` + strings.Repeat("A", MaxType+1) + `"`, ""},
	} {
		if got := Type(c.code); got != c.want {
			t.Errorf("Type(%q) = %q, want %q", c.code, got, c.want)
		}
		if got := Type([]byte(c.code)); got != c.want {
			t.Errorf("Type([]byte(%q)) = %q, want %q", c.code, got, c.want)
		}
	}
}

func TestKindOf(t *testing.T) {
	for _, c := range []struct {
		code string
		want Kind
	}{
		{`INCLUDEPICTURE "a.png"`, External},
		{`includetext a.doc`, External},
		{`INCLUDE a.doc`, External},
		{`LINK Excel.Sheet.8 "a.xls" "" \a`, External},
		{`IMPORT a.wmf`, External},
		{`DDE excel a.xls`, Active},
		{`DDEAUTO excel a.xls`, Active},
		{`MACROBUTTON Sauver Cliquez ici`, Macro},
		{` macrobutton "Normal.NewMacros.Run" Click`, Macro},
		{`GOTOBUTTON Fin Aller à la fin`, Other}, // jumps inside the document
		{`PRINT "showpage"`, Other},
		{`MACROBUTTONS x`, Other},
		{`HYPERLINK "http://a"`, Other},
		{`PAGE`, Other},
		{`INCLUDEPICTURES x`, Other},
		{`INCLUREIMAGE "a.jpg"`, Other}, // localized: only the number of a .doc says
		{``, Other},
	} {
		if got := KindOf(Type(c.code)); got != c.want {
			t.Errorf("KindOf(Type(%q)) = %v, want %v", c.code, got, c.want)
		}
	}
}

func TestKindOfNumber(t *testing.T) {
	want := map[byte]Kind{0x43: External, 0x44: External, 0x24: External, 0x38: External, 0x37: External, 0x2D: Active, 0x2E: Active, 0x33: Macro}
	for n := 0; n < 256; n++ {
		if got := KindOfNumber(byte(n)); got != want[byte(n)] {
			t.Errorf("KindOfNumber(%#x) = %v, want %v", n, got, want[byte(n)])
		}
		if want[byte(n)] != Other && !KnownNumber(byte(n)) {
			t.Errorf("KnownNumber(%#x) = false for a field that is counted", n)
		}
	}
	for _, n := range []byte{0x00, 0x01, 0x02, 0x04, 0x09, 0x0B, 0x22, 0x4A, 0x4C, 0x4D, 0x4E, 0x52, 0x56, 0x60, 0xFF} {
		if KnownNumber(n) {
			t.Errorf("KnownNumber(%#x) = true", n)
		}
	}
	for _, n := range []byte{0x03, 0x21, 0x3A, 0x58, 0x5F} {
		if !KnownNumber(n) {
			t.Errorf("KnownNumber(%#x) = false", n)
		}
	}
}

func FuzzType(f *testing.F) {
	for _, s := range []string{`INCLUDEPICTURE "a" \d`, `"a\\b"`, " \t", `"`, `\`, "DDE x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, code string) {
		typ := Type(code)
		if len(typ) > 4*MaxType {
			t.Fatalf("type of %d bytes", len(typ))
		}
		if typ != Type([]byte(code)) {
			t.Fatal("string and []byte differ")
		}
		_ = KindOf(typ)
	})
}

func TestKindString(t *testing.T) {
	for k, want := range map[Kind]string{Other: "other", External: "external", Active: "active", Macro: "macro"} {
		if got := k.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", k, got, want)
		}
	}
}
