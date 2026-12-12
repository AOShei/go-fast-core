package clean

import "testing"

// A name's white space is kept as the file states it, whatever its
// characters: a name with an accented letter or a no-break space is not
// collapsed where a name of printable ASCII is not (CORE-R9). Line ends
// and tabs, which a label may not hold, are a space each.
func TestLabelKeepsStatedWhiteSpace(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Q1  Results", "Q1  Results"},
		{"Q1  Résultats", "Q1  Résultats"},
		{"Jean-Luc  Dupré", "Jean-Luc  Dupré"},
		{"Chiffre d’affaires : 2024", "Chiffre d’affaires : 2024"},
		{"Total !", "Total !"},
		{"Service :", "Service :"},
		{"A\tB", "A B"},
		{"A\t\tB", "A  B"},
		{"é\tB", "é B"},
		{"x\r\ny", "x y"},
		{"  Zoë  Martin  ", "Zoë  Martin"},
		{"we\x01ird\u0085line", "weird line"},
	} {
		if got := Label(c.in); got != c.want {
			t.Errorf("Label(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := Name(c.in); got != c.want {
			t.Errorf("Name(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
