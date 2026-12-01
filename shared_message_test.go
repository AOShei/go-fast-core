package gofastcore

import "testing"

func TestActiveContentMessage(t *testing.T) {
	vba := Active{N: 1, One: "VBA project (macros)", Many: "VBA projects (macros)", Stored: true}
	dde := Active{One: "DDE field", Many: "DDE fields"}
	script := Active{One: "script", Many: "scripts", Stored: true}
	with := func(a Active, n int) Active { a.N = n; return a }
	for _, c := range []struct {
		items []Active
		want  string
	}{
		{nil, ""},
		{[]Active{with(dde, 0)}, ""},
		{[]Active{vba}, "1 VBA project (macros) (read as text into the stored part); none of it is run"},
		{[]Active{with(dde, 1)}, "1 DDE field; none of it is run"},
		{[]Active{with(dde, 1), with(script, 3)}, "3 scripts (read as text into the stored part), 1 DDE field; none of it is run"},
		{[]Active{with(dde, 2), with(dde, 1)}, "3 DDE fields; none of it is run"},
		// One kind, read as stored text in one place and not in another.
		{[]Active{with(dde, 1), {N: 1, One: "DDE field", Stored: true}}, "2 DDE fields (read as text into the stored part); none of it is run"},
	} {
		if got := ActiveContentMessage(c.items); got != c.want {
			t.Errorf("%+v: %q, want %q", c.items, got, c.want)
		}
	}
}

func TestLimitMessages(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{TextLimitMessage("the sheet is cut off there"), "the limit on text (Limits.MaxTextBytes) was reached; the sheet is cut off there"},
		{TextLimitMessage(""), "the limit on text (Limits.MaxTextBytes) was reached"},
		{DecodeLimitMessage("pictures from there on are named and not read"), "the limit on decoded bytes (Limits.MaxDecodedBytes) was reached; pictures from there on are named and not read"},
		{DecodeLimitMessage(""), "the limit on decoded bytes (Limits.MaxDecodedBytes) was reached"},
	} {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
}
