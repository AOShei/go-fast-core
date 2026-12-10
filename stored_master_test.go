package gofastcore

import (
	"slices"
	"strings"
	"testing"
)

// The content of a master no slide uses is in the stored part, marked
// master: it validates, and it is left out of rendering unless asked for
// by kind or with Stored. What a master puts on a slide that uses it is
// the slide's, and is rendered with it (as furniture, where it is a
// header or footer).
func TestStoredMaster(t *testing.T) {
	if !slices.Contains(StoredKindNames(), StoredMaster) {
		t.Fatalf("StoredKindNames lacks %s", StoredMaster)
	}
	d := New("pptx")
	d.Parts = []Part{
		{Kind: PartSlide, Number: 1, Name: "Opening", Blocks: []Block{
			{Kind: KindHeading, Level: 1, Text: "Opening"},
			{Kind: KindFooter, Text: "Used master"},
		}},
		{Kind: PartStored, Number: 2, Blocks: []Block{
			{Kind: KindHeader, Text: "Unused layout", Attrs: map[string]string{AttrStored: StoredMaster, AttrName: "Title Only"}},
			{Kind: KindCode, Text: "Action run macro: Main", Attrs: map[string]string{AttrStored: StoredMacro}},
		}},
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	render := func(opts *RenderOptions) string {
		var sb strings.Builder
		d.WriteText(&sb, opts)
		return sb.String()
	}
	check := func(name, got string, want, not []string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q missing in %q", name, w, got)
			}
		}
		for _, w := range not {
			if strings.Contains(got, w) {
				t.Errorf("%s: %q present in %q", name, w, got)
			}
		}
	}
	check("default", render(nil), []string{"Opening"}, []string{"Used master", "Unused layout", "Main"})
	check("furniture", render(&RenderOptions{Furniture: true}), []string{"Used master"}, []string{"Unused layout"})
	check("master", render(&RenderOptions{StoredKinds: []string{StoredMaster}, Furniture: true}), []string{"Unused layout"}, []string{"Main"})
	check("all", render(&RenderOptions{Stored: true, Furniture: true}), []string{"Unused layout", "Main"}, nil)
}
