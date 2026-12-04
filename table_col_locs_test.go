package gofastcore

import (
	"encoding/json"
	"strings"
	"testing"
)

func colLocsDoc(locs []Location) *Document {
	return &Document{SchemaVersion: SchemaVersion, Source: Source{Format: "xlsx"}, Parts: []Part{{Kind: PartSheet, Number: 1, Blocks: []Block{{
		Kind:  KindTable,
		Table: &Table{Rows: [][]string{{"Month", "Sales"}, {"Jan", "3"}}, HeaderRows: 1, ColLocs: locs},
	}}}}}
}

// A chart's table gives the cells each column plots, its sheet named.
func TestTableColLocs(t *testing.T) {
	doc := colLocsDoc([]Location{{Range: "Sheet1!A2:A2"}, {Range: "'Q1 data'!B2:B2"}})
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	want := `"col_locs":[{"range":"Sheet1!A2:A2"},{"range":"'Q1 data'!B2:B2"}]`
	for name, f := range map[string]func() ([]byte, error){
		"encoding/json": func() ([]byte, error) { return json.Marshal(doc) },
		"AppendJSON":    func() ([]byte, error) { return doc.AppendJSON(nil, nil) },
	} {
		data, err := f()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s: col_locs not written as expected: %s", name, data)
		}
		var back Document
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		if got := back.Parts[0].Blocks[0].Table.ColLocs; len(got) != 2 || got[1].Range != "'Q1 data'!B2:B2" {
			t.Errorf("%s: col_locs after a round trip: %+v", name, got)
		}
	}
	data, _ := colLocsDoc(nil).AppendJSON(nil, nil)
	if strings.Contains(string(data), "col_locs") {
		t.Fatalf("col_locs written for a table without them: %s", data)
	}
	for name, locs := range map[string][]Location{
		"one entry for two columns": {{Range: "A1"}},
		"three for two":             {{}, {}, {}},
		"negative length":           {{}, {Length: -1}},
	} {
		if err := colLocsDoc(locs).Validate(); err == nil {
			t.Errorf("%s: Validate accepted it", name)
		}
	}
}
