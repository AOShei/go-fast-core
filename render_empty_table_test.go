package gofastcore

import (
	"strings"
	"testing"
)

// A table whose cells hold no text shows nothing: Markdown and text write
// nothing for it, and JSON keeps it with its cells' details. A cell of
// white space alone holds text.
func TestEmptyTableNotRendered(t *testing.T) {
	empty := Block{Kind: KindTable, Origin: OriginNative, Table: &Table{
		Rows:  [][]string{{"", ""}, {"", ""}},
		Cells: []CellDetail{{Row: 0, Col: 1, Formula: `IF(A1>0,"","")`}},
	}, Loc: Location{Range: "C1:D2"}}
	doc := &Document{SchemaVersion: SchemaVersion, Source: Source{Format: "xlsx"}, Parts: []Part{{Kind: PartSheet, Number: 1, Name: "S", Blocks: []Block{
		{Kind: KindParagraph, Text: "before"},
		empty,
		{Kind: KindParagraph, Text: "after"},
	}}}}
	doc.Parts[0].Finish()
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text(); got != "before\n\nafter\n" {
		t.Errorf("text %q", got)
	}
	if got := doc.Markdown(); got != "before\n\nafter\n" {
		t.Errorf("markdown %q", got)
	}
	var sb strings.Builder
	if err := doc.WriteMarkdown(&sb, &RenderOptions{LocMarkers: true}); err != nil || strings.Contains(sb.String(), "C1:D2") {
		t.Errorf("loc markers %q %v", sb.String(), err)
	}
	if js, err := doc.AppendJSON(nil, nil); err != nil || !strings.Contains(string(js), `IF(A1>0,\"\",\"\")`) || !strings.Contains(string(js), `"rows"`) {
		t.Errorf("JSON lost the table: %s", js)
	}
	// White space alone is text.
	doc.Parts[0].Blocks[1].Table.Rows[1][0] = " "
	if got := doc.Text(); got != "before\n\n\t\n \t\n\nafter\n" {
		t.Errorf("table of a space %q", got)
	}
}
