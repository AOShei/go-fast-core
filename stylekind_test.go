package gofastcore

import "testing"

func TestKindOfStyle(t *testing.T) {
	for name, want := range map[string]StyleKind{
		"Title":                {Kind: KindHeading, Level: 1, Style: StyleTitle},
		" subtitle ":           {Kind: KindHeading, Level: 2, Style: StyleSubtitle},
		"heading 1":            {Kind: KindHeading, Level: 1},
		"Heading 9":            {Kind: KindHeading, Level: 9},
		"Heading_20_10":        {Kind: KindHeading, Level: 10},
		"Quote":                {Kind: KindQuote, Level: 1},
		"Intense Quote":        {Kind: KindQuote, Level: 1},
		"Quotations":           {Kind: KindQuote, Level: 1},
		"Block Text":           {Kind: KindQuote, Level: 1},
		"Preformatted_20_Text": {Kind: KindCode},
		"HTML Preformatted":    {Kind: KindCode},
		"Plain Text":           {Kind: KindCode},
		"Source Code":          {Kind: KindCode},
		"Code":                 {Kind: KindCode},
		"Macro Text":           {Kind: KindCode},
		"Horizontal_20_Line":   {Kind: KindThematicBreak},
		"Horizontal Line":      {Kind: KindThematicBreak},
		"Heading_5f_1_20_x":    {},
		"heading 0":            {},
		"heading 11":           {},
		"Heading":              {},
		"Normal":               {},
		"Text_20_body":         {},
		"heading 1 char":       {},
		"_20_":                 {},
		"Quote_2":              {},
		"List Bullet":          {},
		"Title_x":              {},
	} {
		got, ok := KindOfStyle(name)
		if got != want || ok != (want.Kind != 0) {
			t.Errorf("KindOfStyle(%q) = %+v %v, want %+v", name, got, ok, want)
		}
	}
}
