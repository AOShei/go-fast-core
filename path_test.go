package gofastcore

import "testing"

func TestPathOK(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"word/media/image1.png", true},
		{"ObjectPool/_989232967", true},
		{"OEBPS/chapitre-été.xhtml", true},
		{"日本/文書.xml", true},
		{"", false},
		{"a\x00", false},
		{"a\tb", false},
		{"a\nb", false},
		{"a\x1f", false},
		{"a\x7f", false},
		{"a\u0080", false},
		{"a\u009f", false},
		{"a\xff", false},
		{"a\xc3", false},
	} {
		if got := PathOK(c.name); got != c.want {
			t.Errorf("%q: %v, want %v", c.name, got, c.want)
		}
	}
}

// A name PathOK holds for is a path Validate takes, in each place a path
// stands.
func FuzzPathOK(f *testing.F) {
	for _, s := range []string{"word/document.xml", "a\u0080", "a\x00", "\xff", "_é"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if !PathOK(name) {
			return
		}
		d := New("doc")
		d.Parts = []Part{{Kind: PartBody, Number: 1, Path: name,
			Blocks: []Block{{Kind: KindParagraph, Text: "Text.", Loc: Location{Path: name}}}}}
		c := New("child")
		c.Source.Origin = &ChildPlace{Loc: Location{Path: name}}
		c.Warn(SeverityInfo, WarnPartNoText, "")
		d.Children = []*Document{c}
		if err := d.Validate(); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
	})
}
