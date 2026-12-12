package gofastcore

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func markdownOf(blocks ...Block) string {
	d := New("docx")
	p := Part{Kind: PartBody, Number: 1, Blocks: blocks}
	p.Finish()
	d.Parts = append(d.Parts, p)
	return d.Markdown()
}

func paragraphs(texts ...string) []Block {
	var bs []Block
	for _, s := range texts {
		bs = append(bs, Block{Kind: KindParagraph, Text: s})
	}
	return bs
}

// A paragraph that begins as a CommonMark HTML block (kinds 1 to 7) or a
// link reference definition stays a paragraph: the block would take it,
// and up to its end the paragraphs after it, as HTML, and a definition is
// not shown (CORE-R2).
func TestMarkdownEscapesHTMLBlocksAndDefinitions(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"<!-- brouillon : à revoir", `\<!-- brouillon : à revoir`},
		{"<script> est la balise des scripts.", `\<script> est la balise des scripts.`},
		{"<pre> garde les espaces.", `\<pre> garde les espaces.`},
		{"<style>", `\<style>`},
		{"<?php echo 1;", `\<?php echo 1;`},
		{"<!DOCTYPE html>", `\<!DOCTYPE html>`},
		{"<![CDATA[x]]>", `\<![CDATA[x]]>`},
		{"<div class=\"x\">", `\<div class="x">`},
		{"</table>", `\</table>`},
		{"<b>", `\<b>`},
		{"<foo-bar a='1'/>", `\<foo-bar a='1'/>`},
		{"[1]: https://example.org/rapport", `\[1]: https://example.org/rapport`},
		{"[Annexe A]: /docs/annexe-a.pdf", `\[Annexe A]: /docs/annexe-a.pdf`},
		{"[^3]: une note", `\[^3]: une note`},
		{`[a\]b]: x`, `\[a\]b]: x`},
		{"[une étiquette sur deux lignes", `\[une étiquette sur deux lignes`},
		// Not a block or a definition: as they are.
		{"< 5 ans", "< 5 ans"},
		{"<3", "<3"},
		{"a <div> b", "a <div> b"},
		{"[1] Dupont, 2020.", "[1] Dupont, 2020."},
		{"[sic] dit-il.", "[sic] dit-il."},
	} {
		md := markdownOf(paragraphs("Avant.", c.text, "Après.")...)
		if want := "Avant.\n\n" + c.want + "\n\nAprès.\n"; md != want {
			t.Errorf("%q: Markdown\n got %q\nwant %q", c.text, md, want)
		}
	}
	// On a line after the first, in a quote and in a list item.
	md := markdownOf(
		Block{Kind: KindParagraph, Text: "Ligne.\n<pre>\n[x]: y"},
		Block{Kind: KindQuote, Text: "<!-- citation"},
		Block{Kind: KindListItem, Level: 1, Text: "<div>"},
	)
	if want := "Ligne.\n\\<pre>\n\\[x]: y\n\n> \\<!-- citation\n\n- \\<div>\n"; md != want {
		t.Errorf("later lines:\n got %q\nwant %q", md, want)
	}
	// A link the renderer writes at the start of a line stays a link.
	md = markdownOf(Block{Kind: KindParagraph, Text: "Voir ici.", Spans: []Span{{Start: 0, End: 4, Href: "https://example.org"}}})
	if want := "[Voir](<https://example.org>) ici.\n"; md != want {
		t.Errorf("link:\n got %q\nwant %q", md, want)
	}
}

// A footnote is a paragraph that begins with its mark, escaped, so that
// every renderer shows it: a footnote definition that nothing refers to
// is left out by GFM renderers (CORE-R3).
func TestMarkdownFootnoteIsAParagraph(t *testing.T) {
	md := markdownOf(
		Block{Kind: KindParagraph, Text: "Le chiffre d'affaires a crû."},
		Block{Kind: KindFootnote, Marker: "1", Text: "Source : rapport annuel 2025."},
		Block{Kind: KindFootnote, Marker: "i", Text: "Audited.\n# not a heading"},
		Block{Kind: KindFootnote, Text: "No mark."},
	)
	want := "Le chiffre d'affaires a crû.\n\n" +
		"\\[^1]: Source : rapport annuel 2025.\n\n" +
		"\\[^i]: Audited.\n\\# not a heading\n\n" +
		"No mark.\n"
	if md != want {
		t.Errorf("Markdown\n got %q\nwant %q", md, want)
	}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "[^") {
			t.Errorf("a footnote definition: %q", line)
		}
	}
}

// Each list item is an item of its own in a CommonMark or GFM renderer:
// a marker Markdown does not read as one begins the text of a bullet item,
// and an item is indented under the item it belongs to, never into the
// text of the one before it or into indented code (CORE-R8).
func TestMarkdownListItemsApart(t *testing.T) {
	item := func(level uint8, marker, text string) Block {
		return Block{Kind: KindListItem, Level: level, Ordered: marker != "-", Marker: strings.TrimPrefix(marker, "-"), Text: text}
	}
	for _, c := range []struct {
		name   string
		blocks []Block
		want   string
	}{
		{"letters", []Block{
			{Kind: KindParagraph, Text: "Les parties s'engagent à :"},
			item(1, "a)", "respecter le délai ;"),
			item(1, "b)", "payer le prix ;"),
			item(1, "c)", "informer l'autre partie."),
		}, "Les parties s'engagent à :\n\n- a) respecter le délai ;\n- b) payer le prix ;\n- c) informer l'autre partie.\n"},
		{"clauses", []Block{
			item(1, "4.2.1", "Scope"),
			item(1, "4.2.2", "Definitions"),
			item(1, "Article 1", "Objet"),
			item(1, "(i)", ""),
		}, "- 4.2.1 Scope\n- 4.2.2 Definitions\n- Article 1 Objet\n- (i)\n"},
		{"Markdown markers kept", []Block{
			item(1, "1.", "Un"),
			item(1, "2.", "Deux"),
			item(1, "", "Sans marque"),
			item(1, "3)", "Trois"),
		}, "1. Un\n2. Deux\n1. Sans marque\n3) Trois\n"},
		{"nested under the text of their item", []Block{
			item(1, "10.", "Dix"),
			item(2, "a)", "sous-point"),
			item(3, "-", "puce"),
			item(2, "b)", "autre\nsuite"),
			item(1, "-", "fin"),
		}, "10. Dix\n    - a) sous-point\n      - puce\n    - b) autre\n      suite\n- fin\n"},
		{"a level skipped", []Block{
			item(1, "-", "un"),
			item(3, "-", "trois"),
			item(5, "-", "cinq"),
			item(2, "-", "deux"),
		}, "- un\n  - trois\n    - cinq\n  - deux\n"},
		{"resumed after a paragraph", []Block{
			item(1, "-", "un"),
			item(2, "-", "deux"),
			{Kind: KindParagraph, Text: "Entre."},
			item(3, "-", "trois"),
			item(3, "-", "trois bis"),
		}, "- un\n  - deux\n\nEntre.\n\n- trois\n- trois bis\n"},
		{"first under its item: ordered from 3, or empty", []Block{
			item(1, "1.", "Un"),
			item(2, "3.", "trois"),
			item(2, "4.", "quatre"),
			item(1, "-", "x"),
			item(2, "-", ""),
			item(2, "-", "y"),
			item(1, "-", "z"),
			item(2, "01)", "un"),
		}, "1. Un\n\n   3. trois\n   4. quatre\n- x\n\n  - \n  - y\n- z\n  01) un\n"},
		{"marker that is structure", []Block{
			item(1, "#", "dièse"),
			item(1, "-", "- tiret"),
		}, "- \\# dièse\n- \\- tiret\n"},
	} {
		if md := markdownOf(c.blocks...); md != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, md, c.want)
		}
	}
}

// A continued list item goes on in the text of the item it continues.
func TestMarkdownContinuedListItem(t *testing.T) {
	d := New("pdf")
	d.Parts = []Part{
		{Kind: PartPage, Number: 1, Blocks: []Block{
			{Kind: KindListItem, Level: 1, Text: "un"},
			{Kind: KindListItem, Level: 2, Ordered: true, Marker: "a)", Text: "début"},
		}},
		{Kind: PartPage, Number: 2, Blocks: []Block{
			{Kind: KindListItem, Level: 2, Ordered: true, Continued: true, Text: "suite"},
			{Kind: KindListItem, Level: 2, Ordered: true, Marker: "b)", Text: "autre"},
		}},
	}
	if md, want := d.Markdown(), "- un\n  - a) début\n    suite\n  - b) autre\n"; md != want {
		t.Errorf("got %q\nwant %q", md, want)
	}
}

// A quoted value of a place line holding "--" is read back whole by
// strconv.Unquote, in Markdown as in text (CORE-R14).
func TestLocMarkerDoubleHyphenUnquotes(t *testing.T) {
	values := []string{"main--intro", "a---b", "--", "x--\"--y", "a b-"}
	quoted := regexp.MustCompile(`anchor=("(?:[^"\\]|\\.)*")`)
	for _, v := range values {
		d := New("html")
		p := Part{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "Bienvenue.", Loc: Location{Offset: 1, Length: 2, Anchor: v}}}}
		p.Finish()
		d.Parts = append(d.Parts, p)
		for _, md := range []bool{true, false} {
			var sb strings.Builder
			if md {
				d.WriteMarkdown(&sb, &RenderOptions{LocMarkers: true})
			} else {
				d.WriteText(&sb, &RenderOptions{LocMarkers: true})
			}
			line, _, _ := strings.Cut(sb.String(), "\n")
			m := quoted.FindStringSubmatch(line)
			if m == nil {
				t.Errorf("%q md=%v: no quoted anchor in %q", v, md, line)
				continue
			}
			got, err := strconv.Unquote(m[1])
			if err != nil || got != v {
				t.Errorf("%q md=%v: %q unquotes to %q, %v", v, md, m[1], got, err)
			}
			if md && strings.Count(line, "--") != 2 { // "<!--" and "-->"
				t.Errorf("%q: a comment with \"--\" inside: %q", v, line)
			}
		}
	}
}
