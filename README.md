# go-fast-core

The shared document model and extractor interface for the go-fast-* extraction libraries. Standard library only.

Every extractor (`go-fast-pdf`, `go-fast-ooxml`, `go-fast-odf`, `go-fast-html`, `go-fast-rtf`, `go-fast-email`, `go-fast-msbin`, `go-fast-xml`) returns the same `*gofastcore.Document`, so chunkers, indexers and knowledge-graph builders are written once and work for every format.

```go
import "github.com/go-fast-docs/go-fast-core" // package gofastcore
```

**Status: schema version 0.4.** The module's version is its latest tag, listed in [CHANGELOG.md](CHANGELOG.md); the schema version is the `schema_version` in every document and changes only as [Schema evolution](#schema-evolution) says. Schema 0.1 was agreed with the PDF extractor over two review rounds on 2026-11-18. Schema 0.2 (2026-11-20) replaced the hidden-text verdicts with what a file declares about display; see [What the file declares](#what-the-file-declares). Schema 0.3 (2026-12-01, module v0.2.0) removed the stored kind `generator`, narrowed `Continued` (go-fast is not a chunker) and fixed `part.no_text` at info. Schema 0.4 (module v0.3.0) moved a code block's language from `Attrs["language"]` to `Block.Language`. Changes are in [CHANGELOG.md](CHANGELOG.md). Changes not yet released are in [`changelog.d`](changelog.d), one file for each.

## Series conventions

- **Naming.** Every package carries the brand prefix: `gofastcore`, `gofastpdf`, `gofasthtml`. No package in the series shares a name with a standard library package, so callers never need an import alias.
- **Layout.** A library's public API is in its module root. Implementation goes under `internal/`, the CLI under `cmd/`. No `pkg/` directory.
- **Format-specific settings.** `Options` holds only what every format understands. Settings for one format (for PDF: the most one stream may decode to, the cache budgets, whether tables are found by their rules, whether text outside the page is left out) are fields on that library's extractor value: `(&gofastpdf.Extractor{...}).Extract(...)`.
- **Dependencies.** `go-fast-core` imports only the standard library. A library's package imports only the standard library and `go-fast-core`, never another extractor; its command may import another go-fast extractor to hand on embedded documents (see [Embedded documents](#embedded-documents)), but only lightly and only one way: no two modules of the series may depend on each other, directly or through others. Core is the hub, and routing between formats is the umbrella command `gofast`'s; a library's command that meets an embedded document it cannot read lists it and leaves it to `gofast`. Any other dependency must be challenged.
- **Go version.** Every module of the series requires the oldest Go release the Go team still supports (it supports the two newest), and its CI tests that release and the latest stable one. When Go ships a new release, each module raises its minimum at its next release. Today that is Go 1.26. The JSON a document is written as does not depend on the toolchain (see JSON).
- **Pinned versions.** A library requires `go-fast-core`, and a command other go-fast modules, at a tag or at the pseudo-version of a pushed commit. No `replace` directive or `go.work` file is committed.
- **Bounded input.** Every input is read within `Options.Limits`: what a file decides (its size, how much it decompresses to, how much text it becomes, how many parts and how deep its embedded documents go) is bounded. Reaching a bound truncates the document with a `limit.exceeded` warning, or is `ErrLimitExceeded` when there is no document yet. The same holds for the fixed bounds a library keeps of its own (the longest field instruction it reads, the most columns of a table): what they cut or leave out is reported with `limit.exceeded`, never dropped silently. This covers anything that would appear in the output: text, table cells, notes, metadata values, names (authors, sheet, slide and attachment names, the name an embedded document is given), labels and addresses. A bound on data used only inside the library (a lookup key, an internal part name, a style name used only to match) loses nothing and needs no warning. A bound small enough that ordinary files reach it (a subject of 90 Chinese characters is 270 bytes) is raised, not warned about. The code is `limit.exceeded`, at severity `error`, for every such cut; a library does not report the same event under a code of its own. Warnings are bounded too: see [Warnings](#warnings).
- **Nothing fetched or run.** The libraries never run what a file contains (macros, scripts, actions) and never fetch or send anything a file refers to. They report that it is there (`input.active_content`, `input.external_reference`).
- **Layering.** The shared model is the common denominator across formats. An extractor may offer a richer native API beside it (for PDF: word and line boxes, font names and sizes, glyph positions). Those details stay out of core.
- **Preserve content.** Anything that is real content, whether it carries meaning or provides context, is preserved where possible. Normalizing a representation is fine (a ligature to its letters, `\r\n` to `\n`); dropping or flattening something the author put there is not. This is why tabs are kept in text, running headers and footers are tagged instead of removed, and an attachment that cannot be extracted is still listed.
- **Report what the file declares; never judge.** Content the file says is not shown, or draws with no ink, is extracted like any other and carries that declaration. The libraries do not judge whether text is visible, suspicious or safe. See [What the file declares](#what-the-file-declares).
- **No OCR.** The go-fast libraries extract what the file contains. They report what they found and leave the next step to the caller.
- **Not a text splitter or chunker.** The libraries prepare a document's content for retrieval systems and knowledge bases: easy to process, with every block citable back to the precise place in the source (`Loc`, `Table.RowLocs`). They never split text, a block or a table by size or count. Blocks follow the document's own structure (a paragraph, a heading, a table, a cell, a record, a member of a data file), however long. Splitting text into chunks has to be tuned to the embedding model and the system being built, so it is the consumer's job. A bound for safety (see Bounded input) truncates and reports `limit.exceeded`; it never cuts a block into pieces that continue. The only pieces are those the source itself makes across a part boundary (a paragraph over a page break) and those a caller asks for (a sheet read in bands of rows the caller chooses).

## The model

```
Document
├── Source      format, name, MIME, size
├── Metadata    title, authors, dates, language, extra
├── Outline[]   the source's own table of contents (PDF bookmarks, epub nav)
├── Parts[]     the format's natural unit: page, slide, sheet, chapter, message, body;
│   │           and, last, what the file stores and shows nowhere (stored)
│   ├── Blocks[]    content in reading order
│   └── Warnings[]  what went wrong in this part
├── Children[]  embedded documents (attachments, archive members), each a full Document
└── Warnings[]  what went wrong for the document as a whole
```

A block has a `Kind`, usually `Text`, and kind-specific fields:

| Kind | Text | Level | Other fields |
|---|---|---|---|
| `heading` | heading text | 1–6 | `Marker` for a numbered heading; `Attrs["level"]` if the source level is deeper than 6; `Attrs["style"]` `title` or `subtitle` for a heading the paragraph style Title or Subtitle made |
| `paragraph` | paragraph text | | `Marker` |
| `list_item` | item text without the marker | nesting depth, from 1 | `Ordered`, `Marker` |
| `table` | empty | | `Table` (rows of cell strings, header row count, which may be every row where the file declares a table's only rows headers, merges, details of cells); `Attrs`: `name`, `role` (`chart`, `pivot`), for a chart `chart`, `x_axis`, `y_axis` |
| `image` | alt text or description | | `Image` (id, MIME, pixel size, optional bytes, the address the image links to when it is a link) |
| `code` | verbatim code | | `Language` |
| `quote` | quoted text | nesting depth, from 1 | `Marker` |
| `caption` | caption text | | `Marker` |
| `footnote` | note text | | `Marker` |
| `formula` | LaTeX, UnicodeMath or plain text | | `Marker` (its number); `Attrs["notation"]`: `latex`, `unicodemath`, `plain` |
| `note` | speaker note, comment, text removed by a tracked change, field instruction, or the values of a drop-down list | | `Marker`; `Attrs`: `type`, `author`, `date`, `field` |
| `header`, `footer` | running page header/footer | | `Marker` |
| `thematic_break` | empty | | |

A `thematic_break` is a break between topics or scenes that the source declares: an HTML `<hr>`, a Markdown `---`, Word's horizontal line, an empty paragraph in LibreOffice's Horizontal Line paragraph style (`Horizontal_20_Line`, which is how LibreOffice writes an `<hr>`). A named style counts as a declaration, as a heading style does. It is always `native`: a bordered or ruled paragraph, a drawn line or a row of asterisks is formatting, not a declared break, and no break is inferred from it (`Validate` rejects an `inferred` one). It is a boundary a chunker can split on. It has no text, is never `Continued`, and `Markdown()` writes it as `---`; `Text()` writes nothing for it, since blocks are already separated by a blank line. Page, column and section breaks are layout, not content, and are not emitted as blocks: a paged format already has its pages as parts.

Every block may also carry:

- `Origin`: `native` when the source declares the block's kind, level and boundaries (a docx style, an HTML tag, a tagged-PDF element, a PDF outline entry), `inferred` when the extractor deduced them from geometry or fonts. Absent in JSON means `native`. It does not cover the block's position in the reading order: a PDF image is `native` even though where it falls among the text is inferred.
- `Display`: the reasons the file declares that content in this block is not shown (`hidden`) or drawn with no ink (`no_ink`). Absent in JSON means the file declares neither, which says nothing about whether a reader can see the text. See [What the file declares](#what-the-file-declares).
- `Continued`: this block continues the nearest block of the same kind before it: the last one of the previous part, such as a paragraph split by a page break or a table that goes on over the next page, or a piece a caller asked for (a sheet read in bands of rows). Nothing is split by size (see [Series conventions](#series-conventions)), so a block never continues one in the same part, and `Validate` rejects one that follows a block of its kind in its part. A continued table has the columns of the table it continues. The renderers run a continued block on to the one it continues when that is the block written just before it, or when only footnotes stand between them (the notes at the foot of the page where a paragraph is cut): the continued block is then written first and the footnotes after it. Any other block written between the two, such as a footer included by `Furniture`, keeps them apart, and a part rendered by itself has no block before it.
- `Loc`: where it came from. `BBox` for paged formats, `Range` (A1 notation) for sheets, `Offset`/`Length` (bytes) for formats with a byte span a reader can open (text and markup, RTF, mail, and the XML members of a package, named by `Path` where they are not the part's `Path`; a `length` with no `offset` begins at byte 0, since JSON leaves out an offset of 0), `Chars`/`CharsLength` for a format counted in characters (a Word 97-2003 document's character positions, UTF-16 code units; 32 bits, as Word keeps them), `Page` for the page on which the program that saved a flowing document last laid the block out, where the file records it (a declared fact about that layout, which another program may break differently; a format with a part per page gives the page as the part), `PageLabel` (JSON `page_label`) for the page the file says the block is on, by the label a reader cites it by (`xii`, `47`: an e-book's page-break marker or page list, naming the pages of a printed edition, or a PDF's page labels), given only where the file states it and as the file writes it, never numbered by an extractor (it is not `Page`, which counts the file's own last layout; a block may have either or both; a format with a part per page gives it on every place on a labelled page, each block, table row and attached file, and the part's `Name` may give it too: PDF's page labels, in `Name` where the label is not the page's number), `Anchor` for formats where the source itself names its blocks (a Word paragraph id, an HTML `id`, an e-book fragment), `Element` for the path of element names from the root to the element a block of markup was made from (`Publication/Texte/Paragraphe`, prefixes as written; not an identifier: every element at that path has it). This is what lets a retrieval hit be cited. A table may also say where each row came from, in `Table.RowLocs` (JSON `row_locs`): empty, or one location per row; and where each column's values came from, in `Table.ColLocs` (JSON `col_locs`): the cells a chart's series plots, as a `Range` that names its sheet (`Sheet1!B2:B10`).
- `Spans`: inline bold/italic/link ranges over `Text` (optional), the identifiers the source gives places inside the block (`anchor`, with the links; an HTML `id` on an element in a paragraph), and the ranges that carry a `Display` reason (always present when the reason applies to only part of a block).

A part may carry `Path`: where it stands in a file that is a package of members (an EPUB chapter's member path). A link a block makes to another part of the same document (`Span.Href`, `Image.Href`) is written with that part's `Path`, then `#` and the fragment, so that it can be followed to the part and to the block whose `Loc.Anchor` is the fragment, or to the span inside a block whose `Anchor` is: a note reference in one chapter to its endnote in another, and the endnote's link back to the reference.
- `Attrs`: format-specific key/values with no dedicated field.

### Labels, notes and deep headings

- **`Marker` is the label a reader sees with a block**: the label of a list item (`3.`, `(a)`, `4.2.1`), the number of a numbered heading (`2.3`), the mark of a footnote, the label of a box or a clause (`À savoir`, `Article 3`), a formula's number. It is content (a contract refers to "clause 4.2"), it is kept out of `Text`, and `Markdown()` and `Text()` put it back: in front of a heading, list item or footnote in their own form (`## 2.3 Scope`; in Markdown a list item's marker that Markdown does not read as one, `a)` or `4.2.1`, begins the text of a bullet item, `- a) text`, so that every item stays an item of its own, and a footnote is a paragraph that begins `\[^1]: `, not a footnote definition, which renderers leave out when nothing refers to it), in front of any other block with text followed by a space, and after a formula (in Markdown as `\tag*{(1)}` inside a LaTeX display, else on the line after). A block run on to the one before it has none of its own. Code, tables, images and breaks take none.
- **`note` blocks say what they are in `Attrs`**, under keys every format spells the same way (constants `AttrNoteType`, `AttrAuthor`, `AttrDate`):

  | `type` | Meaning |
  |---|---|
  | `comment` | A reviewer's comment or annotation attached to the content |
  | `deletion` | Text removed by a tracked change. The document's text is given as if the change were accepted; the removed text is kept here |
  | `speaker` | The speaker's notes of a slide |
  | `field` | The instruction of a field whose result is in the text (`HYPERLINK ...`, `MERGEFIELD Name`). It is never shown, but that is what a field is, not a declaration: no `Display` reason. It is stored data: always marked `stored=field_code`, so the renderers leave it out unless asked |
  | `attribute` | Text a markup element keeps in an attribute rather than in its content (`aria-label`, `title`, `placeholder`, an image map area's `alt`), at the element's place, with the attribute's name in `attribute`; and, with `ImagesNone`, an image's alternative text, where the image stood, with the format's own name for it in `attribute` (`Alt`, `alt`, `descr`, `svg:desc`, `Content-Description`). No `Display` reason of its own: the note of an image's alternative text carries the reasons the file declares for the image, those its `image` block has when images are given (a hidden image's alternative text is not given as shown) |
  | `headers` | The headers of a message that a mail program does not show, one `Name: value` per line. No `Display` reason |
  | `mime_preamble`, `mime_epilogue` | The text of a multipart message body before its first part and after its last, which no mail program shows. No `Display` reason |
  | `choices` | The values a control offers to choose from (a spreadsheet cell's drop-down, a drop-down form field or content control, a PDF choice field), one per line in the source's order. A list taken from cells elsewhere is given as the reference to them (`=Lists!$A$1:$A$12`), since those values are already in the text. It follows the control's block, or on a sheet stands at the cells it is for (`Loc.Range`), with the control's name in `field` where the source names one. No `Display` reason |

  `author` and `date` are as the source gives them.
- **The values of `type` (on a note), `role` and `stored` are closed sets**, the `Note*`, `Role*` and `Stored*` constants: every format means the same by each, so a consumer can filter on them across formats. A library writes no other value, and `Validate` rejects one. A value a library needs is added to core; a fact only one format has goes under a key of that library's own. `role` says what a block stands for when its kind alone does not: `chart` and `pivot` on a table, `headers` on the block of a message's headers a mail program shows, `signature` on a block of a message's signature.
- **A table's cells can say more than their text** (`Table.Cells`, an entry only for a cell that has something): where the cell links to (`href`, with `Spans`), the formula whose result it shows (`formula`, never evaluated), and the type of the value it stores with the value where the text does not show it in full (`type`: `number`, `date`, `bool`, `error`, `text`; `value`), both with `Options.Cells`. The renderers write the links, never formulas or values: a formula can hold text nobody sees on the sheet.
- **Data the file stores and never shows** is read as data, never run, evaluated or followed, with `Attrs["stored"]` saying what it is: `pivot_cache` (the records of a pivot table whose source is gone), `defined_name`, `document_variable`, `custom_xml`, `field_code` (the instruction of a field: every `field` note carries it, and `Validate` checks that), `macro`, `markup_comment` (an HTML or XML `<!-- -->` comment, which no reader displays; it stays where it stands; a reviewer's comment is a `comment` note and is not stored), `form_field` (a field of a form shown on no page), `after_end` (data after the logical end of the file: after an RTF document's closing brace, after a PDF's last `%%EOF`, appended to a zip; the part also carries an `input.trailing_data` warning), `manifest_item` (a resource a publication lists and no chapter shows, such as an EPUB's unused image), `stylesheet` (the text of a style sheet, an HTML `<style>`), `custom_property` (a property the author or a program defined, with its name in `name`: Office's custom properties, OpenDocument's user-defined metadata, RTF `\userprops`, a PDF's document information keys the standard does not define; every library gives them so, not in `Metadata.Extra` and not as `document_variable`, which is Word's variables for fields and macros), `structured_data` (data a page carries for programs and does not show: a JSON-LD script, microdata or RDFa items), `building_block` (a reusable piece a document or template keeps for its author to insert and does not show in its body: a Word glossary entry such as AutoText, a cover page, a text box or the placeholder text of a content control, with its name in `name` and its gallery in `gallery`), `element_data` (values an element carries for programs and does not show: an attribute whose value is a code or keyword, such as a link's type, audience or language, or a label a reading profile gives an element, with the source in `name`; text a reader is shown, such as a link's title, is an `attribute` note instead), `shape_data` (the data a shape of a drawing carries and does not draw, such as Visio's shape data: a table after the shape's own text in its page), `linked_data` (a copy the file keeps of data from an outside source it links to, such as a Visio data recordset: a table in the stored part), `master` (the content of a presentation's master, layout or master page that no slide or page uses, such as a template's: its text, pictures and tables as a slide that used it would be given them, with the master's or layout's name in `name`, in the stored part, where the actions of its shapes are `macro`; given only with `Options.UnusedMasters`, flag `-unused-masters`; a master a slide uses is given on that slide, below). `StoredKindNames()` lists them. The program that wrote the file is metadata (`Metadata.Application`), never stored data. Being stored records where the text came from; it sets no `Display` reason. What belongs to the file and to no page, sheet or slide goes in a part of kind `stored`: at most one, the last, with no part-level reason. Stored data that belongs to a page, sheet or slide (the scripts of a PDF page) stays in that part, marked with `Attrs["stored"]`, so that its place is kept: so do the actions of the shapes a presentation's master or layout puts on a slide, given on every slide that shows them, as their text is. The renderers leave out the stored part, and every block marked stored wherever it is, unless `RenderOptions.Stored` is set; `RenderOptions.StoredKinds` includes only the kinds it names (for example only `markup_comment`), in the stored part and elsewhere. To collect all stored data, check `Attrs["stored"]` on every block, not only the stored part. `Options.Parts` selects it only with the whole document, and a reader that gives parts one at a time gives it last.
- **The value of a form field or control** that its own appearance does not show (a PDF form field, a Word form field or content control) is a block at its place, with the field's name in `Attrs["field"]` (`AttrField`).
- **Heading levels are 1 to 6.** A source with deeper levels (Word has nine) has them clamped to 6, with the real level in `Attrs["level"]`, and the part carries the `structure.heading_level_clamped` warning at severity `info`. Levels above six are not allowed because Markdown has none.

### Design decisions

- **Flat blocks, no section tree.** Hierarchy is implied by heading levels. Extractors emit in one pass and page workers stay independent.
- **Parts are self-contained.** A part owns its blocks and its warnings. A page worker fills one `Part` with no shared state and no locking, and a part handed on by itself is complete.
- **Structure first, Markdown derived.** `Markdown()` and `Text()` render the blocks. Extractors never emit Markdown strings. `Markdown()` writes links, of text and of table cells, as `[text](<address>)`; other inline formatting is not rendered, and `Text()` has no links. What would make Markdown read the start of a line as structure is escaped, so that a paragraph stays a paragraph: a heading, quote, list or rule marker, a code fence, a `<` followed by a letter, `/`, `!` or `?`, which may start an HTML block (`<div`, `<!--`, `<?php`; a line that begins `<https://…>` is so written `\<https://…>`, its brackets shown as text, not as a link), and a link reference definition (`[1]: https://…`). Inline characters are not escaped. A list item is written under the nearest item before it at a lower level, at the column where that item's text begins, so a level the source skips is no deeper in Markdown, and a list that resumes after another block begins at the margin.
- **Provenance, not confidence.** `Origin` says whether structure was declared or guessed. There is no numeric score: heuristics do not produce calibrated probabilities. A consumer that needs certainty treats `inferred` blocks as plain text and chunks by size.
- **Tables are `[][]string`.** Merged cells put their text top-left and are listed in `Merges`; the other cells a merge covers are empty, but for a covered cell that holds content of its own, which keeps it in its own grid cell, as the file states it there (OpenDocument's covered table cells, ODF 1.3 Part 3 §9.1.5; spreadsheets keep the values of cells a merge covers). Numbers appear as the source displays them: thousands separators, decimals, percent and currency signs as formatted. A table whose cells hold no text (every cell `""`) shows nothing, and `Markdown()` and `Text()` write nothing for it; JSON keeps the block, with its cells' details: a spreadsheet's cells that show nothing but hold a formula, given as a table of their own with `Options.Cells`, so that the Markdown and text are the same with `Cells` and without. A cell holding white space alone holds text.
- **A spreadsheet cell's text is what the cell holds, white space at its ends included**, as a field of a CSV or TSV file is: a cell that holds `  au bord  ` gives `"  au bord  "`, and one that holds a space alone is not empty (a spreadsheet counts it as not blank). The rule that block text has no white space at its ends (Text conventions) is for blocks, not for cells. Where the format says which white space is the cell's, that is followed: in an .xlsx string only white space marked `xml:space="preserve"` is, and in OpenDocument only what `text:s`, `text:tab` and `text:line-break` write, the rest collapsing as the format says. What a number format adds around the text (padding, a literal space) is not the cell's and is not kept at the ends (`numfmt.Format.TextKept`). `Markdown()` writes a cell's text as it is: a Markdown table ignores the spaces at a cell's ends when it is shown, and a line break at an end is a `<br>` there.
- **Dates and times stored as values are written in ISO 8601**, whatever the display format: `2026-03-04`, `2026-03-04T14:30:00`, `14:30:00`. This is the one exception to "as displayed", and it applies where the source holds a date as a value with a display format beside it (a spreadsheet cell), not to dates written as text. The reason is that `03/04/2026` means two different days depending on where the file was made, and the file does not always say. The exception standardises and loses nothing: every component the value holds is kept, so a cell with a time of day keeps it, and a fraction of a second is kept where there is one.
- **Furniture is kept but tagged.** Running headers and footers are `header`/`footer` blocks; the renderers drop them by default.
- **Partial results beat errors.** A document that is 95% readable returns with warnings. An error means nothing usable came out.

## Extractor contract

1. All strings are valid UTF-8 and follow the text conventions below.
2. A block is at least a paragraph-sized unit, never a fragment of a line or word.
3. Blocks are in reading order. Where the format does not declare order (PDF), order is the extractor's best inference.
4. A top-level document has at least one part.
5. `Part.Number` is the part's 1-based ordinal in the source. Numbers strictly increase but need not be contiguous: extracting pages 40–60 yields parts numbered 40 to 60.
6. A block that runs across a part boundary is either assigned to the part where it starts or split, with `Continued` set on the later piece. Nothing else is split: a block or a table is never cut by size or count, however large (go-fast is not a chunker; see [Series conventions](#series-conventions)).
7. `Table` is set exactly on `table` blocks, `Image` exactly on `image` blocks.
8. `Extract` is safe to call from many goroutines and honors context cancellation.
9. Content the file declares not shown or not inked is extracted like any other and carries the reason in `Display`, never dropped. Nothing else about visibility is judged. Every extractor calls `part.Finish()` on each finished part.
10. `Document.Parts`, `Part.Blocks` and `Table.Rows` are never nil, so JSON has `[]` and never `null`. A table has at least one row and one column.
11. Output is deterministic: the same input and options give the same document whatever `Options.Workers` is, including where a limit truncates it.

`doc.Validate()` checks everything mechanical in rules 1, 4, 5, 6 (no block continues one of its own part), 7 and 10, and in rule 9 that `part.Finish()` was called, plus spans, tables, merges, warnings, enum values and the closed sets of `stored`, `type` and `role`. Run it on every test fixture and fuzz output:

```go
doc, err := gofastpdf.Extract(ctx, f, size, nil)
if err != nil { t.Fatal(err) }
if err := doc.Validate(); err != nil { t.Fatal(err) }
```

### Text conventions

- Text is in logical order, the order in which it is read and typed, also for right-to-left scripts. An extractor that cannot guarantee this for some input says so with a warning.
- Soft line breaks inside a paragraph are joined with a single space. A `\n` in `Text` means a hard break.
- End-of-line hyphenation is resolved only when the extractor is certain. Otherwise the hyphen stays and the lines are joined with no space: `inter-` + `national` gives `inter-national`, so a real compound such as `well-` + `known` comes out right.
- **Ligature characters are written as their letters, everywhere.** The seven presentation-form ligatures U+FB00 to U+FB06 come out as `ff`, `fi`, `fl`, `ffi`, `ffl`, `st`, `st` in every piece of text a library extracts: block text, table cells, markers, part names, outline titles, alt text, and the title, subject, authors and keywords in the metadata. The output is for retrieval, and a search for "office" must find a document that spells it with U+FB01. Nothing wider is done: this is not compatibility normalization, and no other character is rewritten. Strings that identify or address something are left as the source has them: a link target, an image ID, an anchor, the source's file name. Use `Ligature` or `ExpandLigatures` from this package; no library keeps its own table.
- No string contains a control character (NUL, form feed, carriage return, ...) other than `\n` and `\t`.
- Block text is not empty and has no leading or trailing whitespace.
- A span covers at least one character. A span with a style or a link covers no white space at its start or its end, in every kind of block, code included. White space here is what Go's `unicode.IsSpace` says, at a span's ends as at a block's: the no-break space (U+00A0) and the narrow one French puts before `;` `?` `!` (U+202F) are white space, the zero-width space (U+200B) is not.
- Display reasons cover what the file declares, white space included, so that taking their ranges out of the text gives the text the file shows: where Word hides " hidden" in "Closing hidden.", the span is " hidden", and the text without it is "Closing.". Where the format collapses white space, they also cover the white space that collapsing joins or drops once the passage is gone: in HTML `a <span hidden>x</span> b` gives "a x b" with "x " hidden, as a browser shows "a b", while Word's "a " + hidden "x" + " b" shows two spaces and has "x" hidden. `blocktext` settles this for the readers built on it. One case cannot be written as ranges: white space shown that joined white space of another kind in a hidden passage (a line feed or tab) stays as the text has it. A hidden line break keeps the white space shown before it: Word's "four ", a hidden `w:br` and "five." give "four \nfive." with the line feed hidden, which shows as "four five.". A span with display reasons alone may start or end with white space, or be white space only. Where a style or link and a reason cover the same range with white space at its ends, they are two spans: the reason on the range, the style or link on the range less that white space.
- Code blocks that the source declares as code are verbatim: the ligature and whitespace rules do not apply to them, because there the character is what the author typed. Code that an extractor infers from layout (PDF) has no such claim, and its ligatures are expanded like any other text.
- Unicode normalization form is not guaranteed (normalization is not in the standard library).

`Validate` enforces the rules it can check mechanically: no control characters in any string, no unexpanded ligatures in any of the text listed above (code blocks excepted), trimmed non-empty block text, and styles and links with no white space at their ends.

### JSON

`parts`, `blocks` and `rows` are always arrays, `[]` when empty and never `null`, so a consumer can iterate them without a nil check on a failed page or an unextracted child.

The model has no custom JSON marshalers: `encoding/json` checks again, byte by byte, whatever a `MarshalJSON` returns, which would make `json.Marshal` and `json.Encoder` slower than they are without one. The guarantee comes from the lists never being nil: `New` creates an empty parts list, `part.Finish()` makes an empty blocks list, and a table has at least one row and one column. `Validate` rejects a nil list.

`Document.AppendJSON(dst, opts)` (and `Part.AppendJSON`, `Block.AppendJSON`, for a command that writes a document a part or a block at a time) writes the bytes `encoding/json` writes, faster: no reflection, and no allocation once `dst` has room; only the keys of a part, a block and a span come in another order (below). `JSONOptions` says how: `EscapeHTML` as `json.Encoder.SetEscapeHTML(true)` (what `json.Marshal` does), `Prefix` and `Indent` as `json.Encoder.SetIndent`. The zero options, or nil, give what a `json.Encoder` writes after `SetEscapeHTML(false)`, as the commands of the series write, without the newline `Encode` adds:

```go
opts := &gofastcore.JSONOptions{Indent: "  "} // as SetEscapeHTML(false) and SetIndent("", "  ")
buf, err := doc.AppendJSON(buf[:0], opts)
if err != nil {
	return err
}
_, err = out.Write(append(buf, '\n'))
```

The bytes are the same whatever toolchain builds the program: those of `encoding/json` in Go 1.27, which is built on `encoding/json/v2` (the `jsonv2` experiment, on by default there). The first implementation of `encoding/json`, which Go 1.25 and 1.26 build (and Go 1.27 with `GOEXPERIMENT=nojsonv2`), differs on two points, and there `AppendJSON` does not follow it: a byte that is not UTF-8 is written as U+FFFD itself, in UTF-8 (bytes `EF BF BD`), where the first implementation writes the six characters `\ufffd` (both read back as the same string); and nesting deeper than 10,000 objects and arrays (a chain of about 5,000 children) is refused, indented or not, where the first implementation refuses it only when it indents. Everything else is byte for byte what either writes, but for the order of keys below. Tests compare the writer with `encoding/json` on generated documents of every shape, under both implementations (under the first, after bringing its output to the Go 1.27 form), and check the two differences on their own.

`AppendJSON` writes the keys of a part, a block and a span in the order of the schema, which is the order their fields were declared in up to v0.6.5: `kind`, `level`, `text`, `origin`, `display`, `continued`, `ordered`, `marker` and the rest of a block; `start`, `end`, `style`, `href`, `anchor`, `display` of a span; `kind`, `number`, `name`, `path`, `width`, `height`, `display`, `blocks`, `warnings` of a part. The fields of `Part`, `Block` and `Span` are now declared in the order that makes each as small as its fields allow, the fields of one or two bytes together: on a 64-bit system a `Block` is 248 bytes (256 in v0.6.6, before `Location.Chars` and `CharsLength` were 32 bits, and 264 in v0.6.5; a block allocated alone takes 256, not 288), a `Span` 56, not 64, and a `Part` 112, not 120. A `Block` stays at 248 bytes or less: from 256, the arrays of a `[]Block` grown by append take 10 to 20 percent more (an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class; `TestModelLayout`). `encoding/json` writes keys in the order of the fields, so `json.Marshal` of a document now gives the same keys with the same values as `AppendJSON`, with those of each part, block and span in another order. The commands of the series write with `AppendJSON` and `JSONWriter`, so their output is the same bytes as before. The tests compare the writer with `encoding/json`'s output for mirrors of the three types declared in the order of the schema, which `TestJSONMirror` holds to the same fields, tags and types.

`AppendJSONString(dst, s, opts)` writes one string as `AppendJSON` writes the strings of the model, for a command that writes some values itself (a table a row at a time, say) and wants them in the same form as the rest whatever the toolchain.

### Coordinates

`Part.Width`/`Height` and `Loc.BBox` describe the part **as displayed**: origin top-left, y increasing downward. For PDF that is the CropBox after `/Rotate` and `UserUnit` are applied, in points. A box drawn at `BBox` on a rendered image of the page encloses the block.

### Span offsets are bytes

`Span.Start` and `Span.End` are **byte offsets into the UTF-8 text**, not character offsets. They always fall on character boundaries. Languages that index strings by code point must convert. In Python:

```python
text.encode("utf-8")[span["start"]:span["end"]].decode("utf-8")
```

### Images

Every image is a block unless the caller asks for none (`ImagesNone`): where a picture stands is context, its alternative text is text its author wrote, and a caller may want to look at the picture itself (`ImagesData`). With `ImagesNone` the alternative text is still given, as a note where the image stood: `type` `attribute`, with the format's own name for it in `attribute`, as for any attribute note (PDF `Alt`, HTML `alt`, Word `descr`, OpenDocument `svg:desc` or `svg:title`, a MIME part's `Content-Description`). The note has the place of the `image` block it stands for and the `Display` reasons that block would have, so that what the file declares of the image (`hidden`) is declared of its text; an image with no alternative text, or one that is empty or white space alone, gives no note. `Image.ID` identifies the image resource, not the block. `Image.Href` is where the image links to when the image itself is a link (a picture inside a link, a picture with a link of its own): it is given whatever `Options.Spans` says: it belongs to the image, as `Image.ID` does, not to the spans over text. `Markdown()` writes it as a link around the image. Each area of an image map has a link of its own and is not this. Equal IDs mean equal bytes, and several blocks may share one ID (a logo on every page). With `ImagesData`, the bytes are guaranteed only on the first block with a given ID in document order; repeats may omit them.

## Warnings

A warning is a fact about what happened. It never recommends an action.

```json
{"code": "part.image_only", "severity": "warning", "message": "1 image, no text operators"}
```

Warnings local to a part are in `Part.Warnings`; those about the whole file are in `Document.Warnings`. `doc.AllWarnings()` iterates both, and `part.Has(code)` tests one part.

**A shared code is raised once** per part, or once per document for what belongs to the document as a whole, with a count; a warning that could be raised many times (once per code page, per charset label, per chapter, per kind of reference) is one warning whose message counts them, and where it counts several kinds, it names each in that one message (`UnreadContentMessage`, `ExternalReferenceMessage`, `ActiveContentMessage`). `limit.exceeded` is the exception: one for each bound reached, since each cuts something different. As a bound for the rest, `Part.Warn` and `Document.Warn` keep at most `MaxWarnings` (1000) warnings on a part or a document; past it they count the rest in one last `warnings.omitted` warning, whose severity is the highest of those it counts.

| Severity | Meaning |
|---|---|
| `info` | Something notable happened; the output is complete. Content left out of the output (not read, dropped, cut) is never `info` |
| `warning` | The output is present but incomplete or degraded, or it is one of more than one way the input can be read |
| `error` | Content is missing or untrustworthy |

**Active content is `info`.** `input.active_content` says that the input holds something meant to be run. What it holds is read as text: the code of a macro or a script into the stored part, or onto its page where it belongs to one (`Attrs["stored"]` `macro`), the instruction of a field into the field's note (`field_code`). Only running it is withheld, and running is not content of the file, so nothing is left out of the output. Code a library does not read as text (a compiled or encrypted macro, a binary OLE action, anything whose text is not given) is left out, and is counted in `input.unread_content` as well, at `warning`: the two are separate facts, each raised with its own code.

Shared codes (constants `Warn*`):

| Code | What happened |
|---|---|
| `part.failed` | The part could not be parsed; its blocks are missing or incomplete |
| `part.no_text` | The part was parsed and contains no text and no images. Info: nothing is missing from the output, the part has none |
| `part.image_only` | The part was parsed and contains no text, but does contain image content. Reported whatever `Options.Images` is set to |
| `text.tracked_changes` | The part has tracked changes. Its text is given as if all were accepted; each deletion is kept as a `note` block of type `deletion` |
| `structure.heading_level_clamped` | The part has headings deeper than six levels; each has level 6 and its real level in `Attrs["level"]` |
| `text.unmapped_glyphs` | Some text has no Unicode mapping in the source and appears as U+FFFD or is absent |
| `text.control_characters_removed` | Control characters (Unicode Cc) with no meaning as text were removed, as the text conventions require: NUL, ESC, the C1 controls and the like, not tabs, line ends or what the format reads as white space or a break. The message says how many. Info |
| `text.encoding_detected` | The input declares no character encoding and is not UTF-8; it was read in the encoding its bytes were recognised as, which the message names. An extractor uses one only where it is certain, and otherwise refuses the input. Warning |
| `image.unsupported_encoding` | Image data was requested and an image uses an encoding the extractor cannot deliver; its block has no data |
| `input.repaired` | The input was structurally damaged and was read by a recovery path. XML that breaks a rule of XML the scanner reads past, keeping what is written, is reported with it at severity `warning`, once per document (or once per part, for XML read for that part alone), with `Malformed.Message()` as the message, the same in every library (XML scanner, "What breaks the rules of XML is reported"); so is a document type declaration with an internal subset passed over unread, with `xmlscan.InternalSubsetMessage(n)` (XML scanner, "A document type declaration that declares anything") |
| `input.unread_content` | The input holds content of a kind the extractor does not read (an equation, a sound clip, a plug-in, code it does not read as text: see "Active content is `info`"); the message names each kind with how many there are. Every library words the message with `UnreadContentMessage(items)`: "2 text boxes drawn on a chart, 1 equation", the most numerous first, a kind named in the singular or the plural as its number asks. Warning |
| `input.stream_damaged` | A stream or member of the file other than its main content (styles, properties, a manifest, a VBA project) could not be read to its end; what was read is used, and the message names it. Warning |
| `input.decrypted` | The input was encrypted and was decrypted (`Metadata.Encrypted` is set); the message names the scheme and which password or certificate opened it. Info |
| `input.trailing_data` | Data follows the logical end of the file; its text is in the stored part with `Attrs["stored"]` `after_end`. The message says how many bytes follow the end |
| `input.active_content` | The input contains something meant to be run, or an instruction to run something: macros, scripts, an action that starts a program or opens a file. It is never run. Info: its code or script text is read as text into the stored part (or, for a field, into its note), and only running it is withheld (see above). Code that is not read as text is also counted in `input.unread_content`, at warning. Every library words the message with `ActiveContentMessage(items)`: each kind with its number, whether it was read into the stored part, and "none of it is run" |
| `input.external_reference` | The input refers to a file or address outside itself other than by an ordinary hyperlink: a remote template, a linked picture, an action that sends or loads data. Nothing is fetched or sent. The number the message gives is of the places that refer outside: each picture, object, field or action that does, and each reference of the file as a whole (a template, a data source) once; the same address used in two places counts twice, and a field together with the linked picture or object it shows is one place. Every library words the message with `ExternalReferenceMessage(n, detail)` |
| `input.ambiguous` | The input can be read as two different documents depending on the program, such as an archive that names a member twice in two ways |
| `table.region_split` | A sparse area of a sheet was written as tables of one row each instead of one mostly empty table; the message gives the count. Info |
| `table.formula_no_value` | Cells hold formulas with no stored result, so they are empty; formulas are not evaluated. Info |
| `limit.exceeded` | A limit was reached during extraction, one of `Options.Limits` or a fixed bound of the extractor; the output is cut or left out there, and the message says what. Every library words the text and decode budgets with `TextLimitMessage(what)` and `DecodeLimitMessage(what)` ("the limit on text (Limits.MaxTextBytes) was reached; the sheet is cut off there"), and the XML scanner's cuts with `Stats.CutMessage()` |
| `warnings.omitted` | More than `MaxWarnings` warnings were raised on the part or document; the rest are counted here, and the message begins with their number. Added by `Warn` at the end of the list; warnings an extractor appends to the list directly can follow it |
| `child.not_extracted` | An embedded document is listed but was not extracted |
| `child.unsupported` | No extractor handles the embedded document's format, or it uses an unimplemented feature |
| `child.encrypted` | The embedded document is encrypted and was not opened (no password, the wrong one, or no key for the certificate it is encrypted for) |
| `child.failed` | Extraction of an embedded document failed for any other reason |

An extractor may add codes of its own under a format prefix, such as `pdf.font_missing`, for events only its format has. **An event a shared code describes is always raised with that code, at the severity given here, and never with a code of the extractor's own**: a caller handles "control characters were removed" with one code, whatever the format. Where a library removes control characters, decrypts, or recognises an encoding, it says so with the shared code, not silently.

This is how a caller handles scanned pages without go-fast knowing anything about OCR:

```go
for i := range doc.Parts {
    p := &doc.Parts[i]
    if p.Has(gofastcore.WarnPartImageOnly) {
        sendToMyOCR(path, p.Number) // the caller's decision, not ours
    }
}
```

## What the file declares

The libraries report what a file declares about its content; they do not judge whether text is visible or harmful, and the absence of a reason says nothing about either. Threat detection is outside these libraries.

Everything a file contains is extracted, including content the file says is not to be shown. Where the file declares that, the block, span, table region or part carries the reason in `Display`:

| Reason | The file declares |
|---|---|
| `hidden` | The content is switched off: hidden formatting or the hidden attribute; a hidden sheet, row, column, slide, shape, layer or annotation; what a master puts on a slide that the slide switches off; `display:none` |
| `no_ink` | The text is drawn with no paint: no fill, full transparency, PDF text render mode 3 or 7 |

**What counts as declared.** A reason is set only where the file states it, in one switch or one value of the content or of something containing it. Following the file's own inheritance (a style, an ancestor element) to find that switch counts. If deciding needs **two values compared** or **a threshold**, it is not a declaration and is not reported: colour against background (white on white included), a size against a minimum, a box against the page or against another box, the coverage of an image, an evaluated condition. Each library's README lists, one line each, the declarations it reports for its format.

**Characters are kept.** Zero-width characters, Unicode tag characters, bidirectional controls and variation selectors stay in the text as the file has them, subject only to the [text conventions](#text-conventions). No reason or warning is set for them.

**Scanned PDFs.** The searchable text layer of a scanned page is drawn with no ink, so it carries `no_ink`. Excluding `no_ink` leaves that text out.

### Where the reason is

- **`Block.Display`** lists every reason declared anywhere in the block, so `b.Display != 0` is the only test needed.
- **Part of a block.** When a reason applies to only a passage, a `Span` with `Display` set marks the range; for a table, a `DisplayCells` region marks the cells. A reason that appears on a span or region applies only there; one that appears on none applies to the whole block, and so does one on a span that covers the whole text or a region that covers the whole table. `b.DisplayWhole()` and `b.DisplayedText(exclude)` do this arithmetic: `DisplayedText` takes the ranges out, which gives the text the file shows, as the span covers the white space the passage takes with it (see the text conventions); `b.SetDisplayWhole(reasons)` declares reasons for the whole block, taking them off its spans and regions.
- **`Part.Display`** marks a whole hidden sheet or slide; its blocks carry the same reasons (`Part.Finish`), for the whole block: where a span or region of a block also carries the part's reason (a hidden column of a hidden sheet, a hidden passage of a hidden slide), `Finish` keeps it, as the file declares it, and adds a span over the whole text or a region over the whole table with that reason, so that `DisplayWhole` and `DisplayedText` give the part's reason for the whole block.
- There is no warning for content that carries a reason. Warnings are for facts about the extraction: damage, limits, unsupported features, encryption, trailing data.

```json
{"kind": "paragraph", "display": "hidden",
 "text": "Shown one. Hidden sentence. Shown two.",
 "spans": [{"start": 11, "end": 28, "display": "hidden"}]}
```

A reason added by a newer extractor decodes as `unknown` and is kept.

### Using it

`Markdown()` and `Text()` include everything by default. To leave declared content out of rendered output:

```go
// Everything with a declared reason:
doc.WriteText(w, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayAny})

// Hidden content only, keeping the no-ink text layer of scanned pages:
doc.WriteText(w, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayHidden})
```

Exclusion cuts exactly the ranges that carry the reason.

### For extractor authors

1. Set a reason only where your format declares it (the rule above), on the block, span, table region or part. List those declarations in your README, and say plainly that colour, size, position and overlap are not judged.
2. Never merge declared content into another block without marking the range.
3. Call `part.Finish()` once per finished part, including a failed or blank one. It copies `Part.Display` to the blocks, for the whole of each block (a span or region with the same reason is kept, and one over the whole block added), and makes an empty blocks list non-nil. `Validate` fails if it was skipped.
4. Don't remove or flag invisible characters, and never describe output as safe, suspicious or malicious.
5. **Paragraphs made into one block** (a note, a comment, a footnote, a header or footer, a table cell, a title of several paragraphs) are joined by `blocktext.Lines`, one line each, and a table among them by `Lines.AddTable`. A line hidden whole goes with the line break that sets it apart, and a table's hidden rows and columns with theirs, so that taking the spans out leaves no empty line.
6. **A table in a header or footer** is one block, written as lines (rule 5): rows on lines, cells separated by tabs. Its cells are text, as in every table: a cell with hidden text is hidden whole (a `Table.Display` region), and its formatting and links are not kept.
7. **A note is hidden only when the hidden switch covers the note's own content.**
   - A footnote or endnote whose reference mark alone is hidden is not hidden. In Word its text is in another part, with formatting of its own, about which the file declares nothing.
   - In OpenDocument, `text:note-body` stands inside the hidden span, so the switch covers it and the note is hidden.
   - A comment on hidden text is not hidden.
   - Pictures and text boxes in a hidden run are hidden: the run holds them.
8. **The text of a block made of paragraphs (rule 5) is those paragraphs and their tables, and nothing else.**
   - What else stands among them follows the block as blocks of their own, as it would follow a paragraph: text a tracked change removed, field codes, comments, notes inside a note, and pictures.
   - A footnote reading "Note kept, page 7." with a word a tracked change removed and a `PAGE` field gives a footnote block `Note kept, page 7.`, followed by the removed word and the field code as notes. It does not give `Note kept, page 7.\ngone\nPAGE`.
   - For a table cell, they follow the table. This reaches what the file writes inside the cell. A drawing a sheet anchors at a cell (a shape, a picture, a chart drawn over the sheet) is not in the cell, and stays at the cell it is anchored to.
9. **A note follows the block it stands in.**
   - A footnote, an endnote or a comment that stands in a block's text, by a reference to it or written there, is a block of its own after that block. It does not cut the block in two, and it does not wait for the end of the document or of the page.
   - Several notes in one block follow it in the order in which they stand in it.
   - A note in a label (a list label, a heading's number) follows the block the label marks. A note in a table cell follows the table (rule 8).
   - A note the file attaches to an object rather than to text follows that object's blocks. A comment on a shape follows the shape's text; a comment on a sheet's cell stands at that cell (after the table, for a table's cell: rule 8). One whose shape gives no block, or one attached only to a point of the page or to the page as a whole, follows the page's own content.
   - A note found by its place on the page rather than by a reference, as in a PDF, stays where it is printed.
10. **A picture comes before the text that goes with it in one object.** Where one frame or shape holds both a picture and text (a picture with a text box in the same frame, text written on a picture, a shape filled with a picture that has text of its own), its `image` block comes first and the text follows, as the frame's content reads in order. With `ImagesNone` there is no image block (its alternative text is a note at its place), and the text stands where it would have followed it.

## Extractor interface

```go
type Extractor interface {
    Formats() []string
    Extract(ctx context.Context, r io.ReaderAt, size int64, opts *Options) (*Document, error)
}
```

`Options` (zero value: text, structure and a block for every image, whole input, all CPUs):

| Field | Purpose |
|---|---|
| `Workers` | Goroutines inside one document; 0 means all CPUs |
| `Images` | `ImagesMeta`, the default: a block for every image, with its place, size and alternative text. `ImagesData`: the bytes too. `ImagesNone`: no image blocks; an image's alternative text, text its author wrote, is kept as a note where the image stood (`type` `attribute`, `attribute` the format's own name for it, with the `Display` reasons the image block would have) |
| `Spans` | Ask for inline formatting and links |
| `Password` | Tried on encrypted input, and passed down to embedded documents. An extractor that decrypts the input sets `Metadata.Encrypted` (see below) |
| `Keys` | Private keys (`crypto.Decrypter`) tried on input encrypted for a certificate: the one whose public half matches a recipient the file names. Passed down like `Password` |
| `Cells` | Ask for the formulas, types and stored values of table cells in `Table.Cells` |
| `UnusedMasters` | Ask for the masters, layouts and master pages of a presentation that no slide or page uses, in the stored part as stored kind `master`; go-fast-ooxml, go-fast-msbin and go-fast-odf all read them only when asked, so a .pptx, .ppt and .odp of one presentation give the same. Passed down to embedded documents |
| `Parts` | `PartRange{First, Last}`, inclusive part numbers; zero value means all; a range that selects nothing is `ErrNoPartsSelected` |
| `Limits` | `MaxInputBytes`, `MaxDecodedBytes`, `MaxTextBytes`, `MaxParts`, `MaxDepth`. Zero means the default; negative means no limit |
| `Child` | Function that extracts embedded documents; see below |
| `Name` | Recorded as `Source.Name` |

### Encrypted input

An extractor that decrypts its input sets `Metadata.Encrypted`. The field states what the input was, not who supplied the password: it is set also when the file opens with a password its format defines for files meant to open without one (a PDF with an empty user password, an Excel workbook encrypted with `VelvetSweatshop`). The document also carries `input.decrypted` (info), whose message names the scheme and the password or certificate used; the field is what a caller tests. Input that is not decrypted is an error (`ErrPasswordRequired`, `ErrWrongPassword`, `ErrKeyRequired`), or `child.encrypted` for an embedded document.

### Errors

Extractors wrap these, so test with `errors.Is`: `ErrPasswordRequired`, `ErrWrongPassword`, `ErrKeyRequired`, `ErrUnsupported`, `ErrMalformed`, `ErrLimitExceeded`, `ErrNoPartsSelected`.

`ErrLimitExceeded` means a limit stopped the extraction before there was anything to return. That is always so for `MaxInputBytes`, and it is so for any other limit reached before the input could even be identified (a decompression bomb in the part that says what the file is). A limit reached once there is a document truncates it and adds a `limit.exceeded` warning with severity `error`; an error is never returned together with a document. `MaxParts` returns the first `MaxParts` parts of the requested range, also where the part count is known up front.

### How much text a file may become

A file can be small and say a great deal: one long string that every cell of a sheet refers to, a form drawn on every page of a PDF. What is repeated is stored once, so `MaxDecodedBytes` does not see it, and the document that results writes the text out as often as it occurs. A workbook of 110 KB can become 2 GiB of text this way.

`Limits.MaxTextBytes` bounds it: the text of blocks and the cells of tables, counted as often as they occur, in a document and the documents embedded in it together. The default is 256 MiB (`DefaultMaxTextBytes`). A part that reaches it is cut off there with `limit.exceeded`.

Every block takes `BlockCost` (128) bytes from the budget beyond its text, and every cell of a table `CellCost` (16) beyond its text, empty cells included: a file decides how many blocks and cells there are as freely as it decides how long a string is. A PDF page that draws one image 100,000 times needs six bytes of content for each; the 300,000 image blocks of 1.8 MB of content held 189 MB. `BlockCost` is about what a block takes written down with no text; `CellCost` is what a cell takes in memory. At the default limit a document has at most two million blocks.

Text outside blocks counts in the same way wherever the file decides both how long it is and how often it occurs: the titles of the outline, a part name that is put together for every part (a PDF page label with its prefix), list markers, link targets, the details of table cells. An extractor may instead hold such a string to the length of a name and leave it uncounted: the number of blocks and parts, which the other limits bound, then bounds it. Metadata occurs once and is not counted.

The outline is counted before the first part, and a part's name with the part, so that where a document is cut does not depend on the number of workers. When the budget is spent in the outline, the entries read so far are kept and the document carries `limit.exceeded`.

An extractor counts with a `TextBudget`:

```go
ctx, budget := gofastcore.WithTextBudget(ctx, opts.Limits)
defer budget.Close()
...
if !budget.Take(gofastcore.BlockCost + len(text)) {
    // keep what there is, warn limit.exceeded on the part, stop reading
}
...
opts.ExtractChild(ctx, name, mime, reader, size) // this ctx: the child shares the budget
```

The context carries the budget to the extractor of an embedded document, of whatever library: its `WithTextBudget` gives it no more than its parent has left, and its `Close` takes what it used from its parent. Embedded documents are extracted one after another, so the result does not depend on timing. An extractor that reads a document again from the start, to cut it at the same place whatever the number of workers, calls `Reset` first. One that has stopped at the limit by a count of its own (an outline already cut there) calls `Exhaust`, so that nothing is left for what follows.

The limit on decompressed bytes is shared in the same way, for the same reason turned around: each document's own count stops a bomb, and a document that embeds thousands of bombs, each just inside the limit, would cost thousands of limits. `WithDecodeBudget(ctx, opts.Limits, default)` gives the budget for one reading; before an embedded document is handed to `ExtractChild` the extractor sees to it that the budget says what the document has left (`Take` as it goes, or `Settle(left)` from a count of its own), and the child, reading within what it is given, takes what it used from its parent on `Close`.

### Embedded documents

An email attachment may be a PDF; a PDF may embed a spreadsheet. Extractors do not import each other. The caller injects a dispatcher as `Options.Child`, and an extractor hands every embedded file to `opts.ExtractChild(...)`, appending the result to `Children`:

```go
doc.Children = append(doc.Children, opts.ExtractChild(ctx, name, mime, reader, size))
```

An extractor that gives the child's bytes up (a buffer it made for them and never writes into again, as a decoded attachment) hands them over as `OwnedBytes(data)` rather than `bytes.NewReader(data)`. An extractor that reads its whole input into memory (go-fast-pdf) takes them with `BytesOf(r, size)` and reads them in place instead of copying them, and its document may share their memory; a buffer given back to a pool, or a slice of one, is never handed over as owned.

`ExtractChild` always returns a document, so every embedded file is at least listed with its name and size. When the child was not extracted, the result has no parts and one warning whose code says why: `limit.exceeded` (error: the depth limit, `Limits.MaxDepth`, was reached, as Bounded input has it for every cut), `child.not_extracted` (warning: no `Child` supplied, or nothing to hand over), `child.unsupported`, `child.encrypted` or `child.failed`. The last three are chosen from the error the child extractor returned, so a dispatcher should return `ErrUnsupported` for formats it has no extractor for.

The renderers leave children out unless `RenderOptions.Children` is set. Then each child follows the document's own parts, depth first, after a line that names it (`<!-- child 2: report.pdf -->` in Markdown, `[child 2: report.pdf]` in text; a nested child is `child 2.1`), and the same options apply to it. JSON always has the children.

**Where a child stands in its parent.** An extractor that knows where an embedded document stands sets the child's `Source.Origin` (`ChildPlace`): the parent's `Part` and the place in it (`Loc`: the box of an object on a page or slide, the byte span of an attachment in a message, the member of a package in `Loc.Path`), and gives the parent's block that stands for it (an object's picture, a picture a message shows) `Attrs["child"]` (`AttrChild`) = the child's number among that document's children, from 1. **`Document.Separate`** gives the document and each child at any depth as documents of their own, without their `Children`, parent first, depth first, each child's `Origin` completed with its `Path` among the children (`3`, `3.1`, as the renderers label them) and its parent's name: what a pipeline indexes separately and still traces to its place. Every command's `-children=separate` writes them so, in JSON as in Markdown and text (`RenderFlags.Separate`); in Markdown and text such a child begins with the line that names it and its parent (`<!-- child 2.1: report.pdf in mail.eml -->`), as it would stand after its parent's parts.

A library never imports another extractor. A command (`cmd/gofast<lib>`) may, to build its `Child` dispatcher: go-fast-email's command hands HTML and RTF bodies to go-fast-html and go-fast-rtf. The library's package still imports only core and the standard library; the module's `go.mod` lists the other extractors because its command needs them.

### Commands

Every command offers the same flags for `RenderOptions`, with the same names, values and meaning: `-furniture`, `-stored[=kinds]`, `-part-markers`, `-loc-markers`, `-exclude-display[=reasons]` and `-children` (on by default; `-children=separate` writes each embedded document as a document of its own, `Document.Separate`). A command defines them with `AddRenderFlags` and sets its options with `Apply`, so that the list of kinds and reasons, and the parsing, are core's:

**Places in Markdown and text** (`RenderOptions.LocMarkers`, `-loc-markers`). Pipelines that chunk the rendered text rather than the JSON keep each block's citation: a line before each block that has a place gives its part and its `Loc`'s fields under their JSON names, `<!-- loc page 3 bbox=72,90,540,130 -->` in Markdown (a comment, not shown), `[loc body 1 path=word/footnotes.xml offset=20 length=8]` in text, and an e-book's page label so: `[loc chapter 2 page_label=xii offset=120 length=310]`. `offset` is written whenever `length` is, 0 included. A value that is empty or holds a space, a quote, `=`, `]`, `--`, a control character (a tab or line end too) or bytes that are not UTF-8 is quoted as Go quotes strings (`strconv.Unquote` gives it back); in Markdown, where `--` would end the comment, `--` inside the quotes is written `-\x2d`. A block run on to the one before it (`Continued`) is in that block's text and gets no line; a footnote written after its paragraph's continuation keeps its own part. In Markdown the line ends a list or quote.

```go
render := gofastcore.AddRenderFlags(flags)
flags.Parse(args)
ro := &gofastcore.RenderOptions{}
render.Apply(ro)
```

A command that reads files encrypted for a certificate (an Office file, a PDF with the public-key security handler, or one embedded in another document) offers `-key` the same way: `AddKeyFlag` defines it, each use reads the RSA private keys in a file (PEM, any number of keys among certificates, or one key in DER; PKCS #1 or #8; at most `MaxKeyFile` bytes; an encrypted key is refused), and `Keys()` gives them for `Options.Keys`. `ReadKeyFile` is the reader alone. An error names the file and never shows what it holds.

```go
keys := gofastcore.AddKeyFlag(flags)
flags.Parse(args)
opts.Keys = keys.Keys()
```

A command that reads presentations offers `-unused-masters` for `Options.UnusedMasters` the same way: `AddUnusedMastersFlag` defines it and returns its value.

```go
unused := gofastcore.AddUnusedMastersFlag(flags)
flags.Parse(args)
opts.UnusedMasters = *unused
```

`-stored` and `-exclude-display` take an optional value:

| Given | `-stored` | `-exclude-display` |
|---|---|---|
| the flag alone, `=true` or `=all` | every kind (`Stored`) | every reason (`DisplayAny`) |
| `=false` or `=` (empty) | off | off |
| names separated by `,` or `+` (`=markup_comment,field_code`, `=hidden`) | those kinds only (`StoredKinds`), in the stored part or in any other | those reasons only |
| a name that is not a kind or a reason | an error that lists the kinds (`StoredKindNames()`) | an error that lists the reasons (`hidden`, `no_ink`) |

All six flags are in every command, even where the library itself never writes that content: an embedded document read through `ExtractChild` may. A command may add a note of its own to a help text with `flags.Lookup(name).Usage += " (...)"`.

Two more helpers keep the commands alike:

- **`Document.Remarks()`** (or `Remarks(warnings)`, for the warnings a command that writes a document a part at a time gathered, its children's included) sums up, for standard error, what a document's warnings, its own, its parts' and its children's to 64 levels deep (a child that failed is listed with a warning of its own), say that a person running the command would want to know without reading the JSON: the codes of the warnings of severity error, sorted, each with its count when it occurs more than once (`warnings: child.failed, limit.exceeded (3)`), or nothing. A command writes it after the file's name, unless `-quiet`.
- **`PointToGofast(child)`** wraps a command's `Options.Child`: an embedded file it refuses with `ErrUnsupported` (listed with `child.unsupported`) gets a message that ends with `ReadByGofast`, "the command gofast of github.com/go-fast-docs/go-fast reads embedded files of every go-fast format". A library's command reads its own formats and those of the extractors it imports one way (Dependencies, above); the umbrella command `gofast` reads the rest.

```go
opts.Child = gofastcore.PointToGofast(dispatcher)
...
if note := doc.Remarks(); note != "" && !quiet {
	fmt.Fprintf(stderr, "%s: %s\n", path, note)
}
```

### Reading a document a part at a time

A library whose documents can be large offers, beside `Extract`, a `File`: a file opened once whose parts are read when they are asked for, so that a caller that handles a part and lets it go holds about one part at a time, however large the file. go-fast-ooxml and go-fast-msbin offer it with the same methods; go-fast-pdf (PDF, XPS and OpenXPS) with fewer, as below. go-fast-odf, go-fast-rtf, go-fast-html, go-fast-email and go-fast-xml offer none: they read a document whole.

| Method (go-fast-ooxml, go-fast-msbin) | What it gives |
|---|---|
| `Open(path, opts)`, `OpenBytes(data, opts)`, `OpenReaderAt(r, size, opts)` | the `*File`: functions with default settings, and methods of the library's `Extractor`. Opening identifies the file and reads its properties and what its parts share; the errors are those of `Extract` |
| `Close()` | closes the file if `Open` opened it; the `File` is not used after it |
| `Format()`, `Source()`, `Metadata()` | as in the document, known once the file is open |
| `NumParts()` | the number of parts, the stored part included |
| `Sheets()` | a workbook's sheets (number, name, hidden), without reading them; empty for other formats |
| `Parts(ctx)` | an `iter.Seq2[Part, error]` over the parts `Options.Parts` selects, in order, each read when the loop reaches it (a few ahead with more than one worker) and the caller's to keep or let go |
| `Part(ctx, n)` | the part numbered `n`, from 1, whether or not `Options.Parts` selects it |
| `Document(ctx)` | the document `Extract` returns |
| `Warnings()` | the document's own warnings, as in `Document.Warnings` |
| `Children(ctx)` | the embedded documents, as in `Document.Children`, through `Options.Child` |

What a caller can rely on:

- **The parts are the document's.** Each is the part `Document` gives, complete: its warnings are on it and `Part.Finish` has been called. The bytes of a picture that several parts show (`ImagesData`) come with the first of them.
- **The stored part comes last, and only with the whole document**: `Parts` gives it after the others when `Options.Parts` is the zero value, and not for a range.
- **What concerns the document as a whole is complete only once the parts are read.** `Warnings` gives those known when the file was opened and those that the parts read so far give rise to. `Children` gives the embedded files, with what the parts read so far left of `Limits.MaxTextBytes`; which files they are depends on the parts read (go-fast-ooxml gives those embedded in the parts read so far), and what it finds adds to `Warnings`. A program that writes a document a part at a time reads every part, then `Children`, then `Warnings`, and writes them in that order (`PartWriter`, below).
- **Errors.** `Parts` yields an error, with an empty part, and stops: when no part is selected (`ErrNoPartsSelected`), when the context ends, or when the file can no longer be read. A part that is damaged or cut short by a limit is no error: it comes with a warning that says so.
- **Concurrency.** A `File` is safe for concurrent use. A limit of `Options.Limits` counts over one pass (one call of `Document`, `Part` or `Children`, one run through `Parts`); passes made at the same time share it.

go-fast-ooxml adds `Outline()` (a presentation's sections, known once the file is open) and `Rows(ctx, n, band)`, a sheet read a band of rows at a time, for a sheet too long to hold.

go-fast-pdf's `File` has `Open`, `OpenBytes`, `OpenReaderAt`, `Close`, `Format`, `Metadata`, `Outline`, `Warnings`, `Parts` and `Document`, with these differences:

- `NumPages()` in place of `NumParts()`: the pages of the file, whatever range is selected; the stored part is not counted.
- No `Source`, `Sheets`, `Part(n)` or `Children`. A page by its number is `Page(n).Part()`, and that part is read by itself: compared with no other page (no running headers or footers but those it declares, no paragraph continued from the page before, headings by the type of that page alone), with image data on the first block that shows it on that page, and the limits applied to the page alone. The attached files come only with `Document`.
- `Parts` gives the parts that `Document` gives, each page compared with those around it before it is handed out, and the stored part last, as above. A part is never an error: a page that cannot be read is a part with `part.failed`. The error comes once, after the parts, when the context ended or a limit was reached (`ErrLimitExceeded`), where go-fast-ooxml and go-fast-msbin put `limit.exceeded` on the part that was cut.
- `Close` may be called twice; the parts handed out stay valid, and the methods then return `ErrClosed`.

### Writing a document a part at a time

`PartWriter` writes a document as a `File`'s parts come, so that what is held is about one part and never the whole document. `NewMarkdownRenderer` and `NewTextRenderer` give a `Renderer`, which writes what `WriteMarkdown` and `WriteText` write; `NewJSONWriter` a `JSONWriter`, which writes what `AppendJSON` writes. Each is opened on an `io.Writer` with the document's fields that come before its parts:

```go
head := &gofastcore.Document{SchemaVersion: gofastcore.SchemaVersion,
	Source: f.Source(), Metadata: f.Metadata(), Outline: f.Outline()}
pw := gofastcore.NewMarkdownRenderer(w, head, renderOpts) // or NewTextRenderer, or NewJSONWriter(w, head, jsonOpts)
for part, err := range f.Parts(ctx) {
	if err != nil {
		return err // nothing written if it is the first
	}
	if err := pw.WritePart(&part); err != nil {
		return err
	}
}
children, err := f.Children(ctx)
...
pw.WriteChildren(children)
pw.WriteWarnings(f.Warnings())
return pw.Close()
```

- **The bytes are those of the whole document.** `WriteMarkdown` and `WriteText` are built on `Renderer`, so a document gives the same bytes whether its parts are written one at a time or together. What one part leaves to the next is carried as it is within a `Document`: footnotes held back, to be written after a block that continues the one before them; the kind of the last block written and the columns of the last table, which decide whether a continued block of the next part is run on to it; the numbers of the children, which go on from one `WriteChildren` to the next. A `JSONWriter` writes the bytes `AppendJSON` writes, followed by a newline, as a `json.Encoder` ends a value; a document written with no part has `"parts": []`, never `null`. The tests write documents both ways and compare the bytes: documents that carry something from one part to the next, under every combination of the render options and in each JSON form the JSON tests use (`TestPartWriterEveryOption`), and the documents of `TestEverySinkRendersTheSame`, `TestJSONMatchesEncodingJSON`, `TestJSONEdgeCases` and the two fuzz targets.
- **The calls follow the document's fields**: `WritePart` for each part, then `WriteChildren` and `WriteWarnings` (each any number of times), then `Close`. A call out of that order, or after `Close`, is an error and writes nothing. Of the head, a `Renderer` takes `Source` only (a child written as a document of its own, `Separate`, begins with the line that names it); a `JSONWriter` takes the fields before the parts. A `Renderer`'s `WriteWarnings` writes nothing: Markdown and text have no warnings.
- **Nothing is written before the first call**, so a program that fails to read the first part leaves its output as it was. What a call gives is passed on to the writer before it returns, but for the footnotes a `Renderer` holds back; an error once something is written leaves the output cut short. A `JSONWriter` passes its JSON on at the start of any element of a list once 32 KiB are waiting: it holds about one block, row or cell beyond that.
- **Nothing of a part is kept** once `WritePart` returns, but the footnotes a `Renderer` holds back: it copies their blocks, which share their text, spans and table with the part, and those must not be changed before `Close`.

### Decompression

Package `inflate` (`github.com/go-fast-docs/go-fast-core/inflate`) decompresses deflate streams held in memory, about twice as fast as the standard library: on the deflated members of 3,783 ODT, ODS and ODP files, 3,770 MB/s against `compress/flate`'s 1,740. It came from go-fast-pdf, where it was written and measured. It uses the standard library only.

| | For | Output |
|---|---|---|
| `Raw(dst, src, limit)` | a zip member (RFC 1951) | appended to `dst` in one pass |
| `Zlib(dst, src, limit)` | a PDF stream (RFC 1950), Adler-32 checked | appended to `dst` in one pass |
| `NewRawReader(src, limit)` | a member too large to hold whole | an `io.Reader`, holding 96 KiB; `Reset` reuses it; `InputOffset` is where the stream ended |
| `NewGzipReader(src, limit)` | a `.gz` file (RFC 1952, a `.tar.gz`), one member after another, CRC-32 and size checked | an `io.Reader`, as `NewRawReader` |
| `Decompressor` | the deflated members of a `zip.Reader`: `zr.RegisterDecompressor(zip.Deflate, inflate.Decompressor)` | through a pooled `NewRawReader`; archive/zip checks the CRC-32 |

Each gives the bytes the standard library gives, also for a damaged stream: what was decompressed before the damage, with an error that says which kind it is (`ErrHeader`, `ErrCorrupt`, `ErrShort`, `ErrChecksum`). `limit` bounds the output; past it the output is cut and the error is `ErrLimit`. The tests and fuzz targets compare each with `compress/flate`, `compress/zlib` and `compress/gzip`. Through `Decompressor`, a damaged member can keep up to 32 KiB more of its output before the error than with `compress/flate` (or at most 4 KiB less): archive/zip drops the read that ends a member short of its size or passes it, and the reads are cut differently.

### Zip archives cut short

Package `ziprecover` (`github.com/go-fast-docs/go-fast-core/ziprecover`) opens a zip archive the same way for every library, including one cut short in transit (a stopped download, a crawl's size cap), which has lost the directory at its end. `Open(r, size, limits)` returns a `*zip.Reader` with `inflate.Decompressor` registered, or for a file that is not a zip, archive/zip's error (matching `ErrNotZip`). For a cut file it also returns a `*Recovery` saying what was found, and `Recovery.Message` gives the text of the `input.repaired` warning, worded the same in every library.

- **How members are found.** Recovery runs only when the directory cannot be read and the file begins with a member's header. It reads the headers in order from the first byte and stops at the first offset that holds none. It never searches for things that look like headers, so a header inside a member's data (a zip stored in the archive) is never taken for a member.
- **A member whose sizes follow its data** is decompressed to find where it ends, which also gives its size and CRC-32. Its directory entry is then written, and archive/zip checks every whole member's CRC-32 as usual.
- **A stored member whose sizes follow its data** ends at the first descriptor after it that gives the length it would have there, is followed by a header, and holds the CRC-32 of the bytes before it (carried on from one place that looks like a descriptor to the next, so that each byte is checksummed once and the time grows with the member's length, not its square). That cannot match by chance; go-fast-ooxml's code stopped at such a member, which Go's own zip writer makes (an EPUB's `mimetype`). If none is found, the member is taken as the one the file ends inside.
- **The member the file ends inside** is kept. Reading it ends in an error after the text that is there. For a stored member cut inside its descriptor, that text includes what is there of the descriptor, at most 15 bytes.
- **A zip stored inside a cut archive.** `archive/zip` alone would read that zip's directory as the file's own, so `Open` checks that the directory lists the member at the file's first byte, and recovers the file if it does not.
- **Names** are the caller's to clean: an archive whose names archive/zip calls insecure (with `GODEBUG=zipinsecurepath=0`) is read whole, not recovered, and one cut short is recovered as any other, its names as they are.
- **Bounds:** `Limits.MaxMembers`, the members recovery finds (`ErrTooManyMembers`; a sound archive's members are the caller's to count), and `Limits.MaxDecodedBytes`, the decompression done to find member ends (`ErrBudget`). Files of 4 GiB or more are not recovered, as a directory of the plain kind cannot describe them.
- **Speed and memory.** A file of up to 32 MiB is read into memory once to find member ends with `inflate`; a larger one is read from the file with `compress/flate`.

It was go-fast-ooxml's recovery, which go-fast-odf had copied.
- **Compared with that code** on 12,103 ODF, OOXML and EPUB files, each cut at 13 places (156,442 cuts), it finds the same members, sizes, CRC-32s and contents, with three exceptions:
  - the 937 cuts that end just after a stored zip, which that code read as the stored zip;
  - 6 cuts of a LibreOffice test file of stored members with descriptors (`dd-stored.docx`), where it reads 14 to 18 members, not 12;
  - the size recorded for a member damaged inside its data, which is now the rest of the file. It reads to the same text and the same error.
- **Speed:** opening those cuts takes 31% less CPU.

### Number formats

Package `numfmt` (`github.com/go-fast-docs/go-fast-core/numfmt`) shows a spreadsheet cell's value the way the cell shows it: through its number format (`"#,##0.00"` writes 1234.5 as `1,234.50`, `"0.0%"` writes 0.125 as `12.5%`), with up to four sections for positive numbers, negative numbers, zero and text. go-fast-ooxml (xlsx, xlsb, SpreadsheetML 2003, chart data) and go-fast-msbin (xls, chart data) use it, so that the same cell shows the same text from every format. OpenDocument files store what a cell shows, so go-fast-odf needs none. It uses the standard library only.

| | |
|---|---|
| `Parse(code)` | a format code, parsed; it does not fail: a code that cannot be understood gives General |
| `General()`, `Builtin(id)` | the General format; the code of a built-in format by its number |
| `Format.Number(dst, v, date1904)` | appends `v` as the format shows it, and a `Result`: `Shown`, `Blank` (the format shows nothing, so the value is written in full and the caller can say the cell hides it; but zero shown as nothing, an everyday choice, gives `""` and `Shown`) or `Date` |
| `Format.Text(dst, s)` | appends a cell's text as the format shows it, and a `Result`: `Shown`, or `Blank` where the format shows no text (`;;;`, or a fourth section with no `@`) and the cell holds some, white space alone included, which is written instead |
| `Format.TextKept(dst, s)` | appends a cell's text as the format shows it, the text as the cell holds it, white space at its ends included, and the white space the format adds before or after it (padding, a literal space) not written at the ends: what a reader gives as the cell's text |
| `AppendGeneral(dst, v)` | appends `v` in General: its digits, up to the fifteen a spreadsheet keeps |
| `Format.PlainText()`, `Format.IsDate()` | what the format is |
| `NewCache(entries)`, `Cache.Number(f, dst, v, date1904)`, `Cache.Reset()` | remembers what `Format.Number` made of recent values; see below |

Two things are not as displayed, on purpose. Dates and times are written in ISO 8601 whatever the format, since `03/04/2026` names two days depending on where the file was made. Padding (space the width of a digit or of a character, `?` or `_x`) is written as one space, a character repeated to fill the cell (`*x`) as nothing, as LibreOffice's text has it (`"$"* #,##0.00` gives `$1,234.50`), and space at the ends is removed: of a number, and with `TextKept` the format's own around a cell's text, whose own white space is kept. Numbers are rounded on their fifteen significant digits, half away from zero, as a spreadsheet does, so 0.1+0.2 shows as 0.3.

The behaviour is held to what LibreOffice shows: `testdata/libreoffice.tsv` has 7,392 pairs of format and value with LibreOffice's text, and the tests check every one. go-fast-ooxml's `TestNumberFormatTable -update` writes the table, from a workbook LibreOffice shows. It was go-fast-ooxml's engine, which go-fast-msbin had copied, moved here unchanged.

**A cache, for a sheet's repeated values.** A column often holds the same amount, date or code many times. `Cache.Number(f, dst, v, date1904)` gives what `f.Number(dst, v, date1904)` gives, always, and copies the text when the same format, value and date system came recently. The key is the `*Format`, so the formats must be parsed once per workbook, not once per cell.
- **Size.** `NewCache(entries)` takes the most entries the table may grow to, rounded down to a power of two, at most 2^20. Under one gives the nil `*Cache`, which remembers nothing and is `Format.Number`; so does a `Cache` not made by `NewCache`. The table starts at 64 entries and doubles, keeping its entries, each time it has missed as many values as it has entries. An entry is 24 bytes, plus its text in a buffer bounded at 64 bytes an entry. A full table of 4,096 entries holds about 368 KB.
- **One per sheet reader.** A `Cache` is not safe for concurrent use. `Reset` empties it when a sheet begins and keeps its memory; a reader that makes a new sheet reader for each sheet can keep its caches in a `sync.Pool` between sheets.
- **The size is the library's choice**, a trade of memory for speed measured in each library. A cache too small for a sheet's distinct values can cost more than it saves. go-fast-msbin measured its 1,111-workbook batch 7.9% faster with 4,096 entries (all workers), go-fast-ooxml its Common Crawl batch 1.6% faster with 256 (one worker), with the output unchanged.

### Shared readers

Code that more than one library needs lives here once, so that a fix is made once and every library reads the same bytes the same way. Each package came from the libraries that had a copy of it; where the copies differed, the one here keeps every fix.

| Package | What it reads | Came from |
|---|---|---|
| `charset` | text in a character encoding: UTF-8, UTF-16, the Windows code pages, the DOS code pages 437 and 850, Mac Roman, the WHATWG Encoding Standard's single-byte encodings, Shift_JIS, GBK, GB18030, EUC-KR, Big5 (with HKSCS), EUC-JP and ISO-2022-JP; by label (`Lookup`), by Windows code page (`CodePage`) or by a font's character set (`ForCharset`); whole (`Decode`, with a map back to source offsets), in pieces (`Decoder`, `NewReader`), a byte at a time (`Decoder.Byte`, `PageDecoder` for code pages that change from byte to byte, whose `ASCII` says when a run of ASCII may be taken as it is, with no call per byte) or as a string (`DecodeCodePage`); and what decides an encoding (`SniffText`, and `SniffHTML` with the HTML standard's `<meta>` prescan) | go-fast-html (shared with go-fast-xml), go-fast-email, go-fast-rtf (shared with go-fast-msbin), go-fast-ooxml |
| `xmlscan` | XML, as a stream of tokens, in bounded memory, without allocating per token; namespaces by number (`Options.Spaces`) and by URI | go-fast-ooxml, go-fast-odf, go-fast-xml |
| `opc` | the container of the Open Packaging Conventions (Word, Excel, PowerPoint, Visio, XPS): the zip archive, the content-types table, relationships, part names, interleaved parts, the decompression budget | go-fast-ooxml |
| `cfb` | compound files (the container of the binary Office formats, Outlook messages, encrypted Office files), and writes them (`Write`, `Export`); `cfbtest` builds them for tests | go-fast-msbin, go-fast-email, go-fast-ooxml |
| `clean` | strings to the text conventions: valid UTF-8, no control characters, line ends as line feeds, ligatures as letters, labels bounded (`MaxLabel`, 4 KiB); with `StringMap`, a map from offsets in the string back to the bytes it was made from | go-fast-ooxml and go-fast-msbin, go-fast-odf |
| `symbol` | the characters of the Symbol, Wingdings and Webdings fonts, as Unicode | go-fast-ooxml, go-fast-msbin |
| `label` | list labels and page labels: bullets, Roman numerals (`Roman` to 3,999, `RomanN` with a bound of the caller's, and `ParseRoman`, which reads back exactly what they write), letters as Office repeats them (`Letters`: AA, BB; `LettersN` with a bound of the caller's) | go-fast-ooxml, go-fast-msbin, go-fast-pdf |
| `blocktext` | the text of a block built from the pieces a reader finds (`Append`, or `AppendRune` a character at a time): white space collapsed or kept (`Collapse`, `Keep`, `KeepLineEnds`), line breaks, spans opened and closed around the text (`Open`, `Close`) and kept true through what the text does, the text cleaned as it is added (or, for text the reader has cleaned, `AppendClean`), trimmed and its display reasons placed when the block ends (`Finish`; `KeepIndent` and `KeepTrailing` keep the white space at an end, and `KeepStated` with `KeepIndent` the white space a file states at both ends, what is written in `Keep` mode, with `AppendClean` or as a line break, and not what collapsing made: a spreadsheet cell's text), spans with display reasons settled so that taking them out gives the text shown; `Pos`, where the next letter will land; lines joined into one block, a line feed between two, as a note's or a cell's paragraphs are, with a line hidden whole taking the line break that sets it apart (`Lines`; `KeepEnds` for a cell's lines built with `KeepStated`, which keeps the white space at the ends and the empty lines: a cell's paragraphs `a`, `` and `b` are `a\n\nb`), and a table among them as lines, its hidden rows and columns with their line breaks and tabs (`Lines.AddTable`) | go-fast-html, go-fast-odf, go-fast-rtf; written for the libraries that build text from runs |
| `vba` | the source of a VBA project, in any storage of a compound file (`Read`) or a vbaProject.bin (`ReadBytes`); `vbatest` builds projects for tests | go-fast-msbin, go-fast-ooxml |
| `rfc822` | Internet messages and MIME: the header section (each field with its place, `Offset` and `Length`), encoded words, parameters (as mail has them, RFC 2231, and as browsers read MHTML, `ParamsRelaxed`), multipart bodies (`Split`, and `SplitAnywhere` for MHTML; each part's place in `Offsets`), transfer encodings (`Base64`, with `Base64Bad` for whether the text was damaged, or both in one pass with `Base64Checked`; `QuotedPrintable`; `NewTransferMap` takes offsets in the decoded body back to the body as written), and mail's reading of character sets over `charset` (`DecodeCharset`: US-ASCII text that is valid UTF-8 is UTF-8, `utf-16` without a mark is big-endian; `DecodeCharsetMap` with a map back to the bytes). The maps let a library cite text it decoded by the bytes of the file, as go-fast-email does | go-fast-email, go-fast-html |
| `envelope` | what protects an encrypted package in its compound-file envelope (rights management, including the .NET classes' `EUL-` licences around XPS; a password or certificates; not stated), and one wording of it for the error (`Message`) | go-fast-ooxml, go-fast-pdf, go-fast-msbin |
| `fieldcode` | the instruction of a Word field, written the same in .doc, .docx and .rtf: its type (`Type`, the first word, in capitals), and whether the field refers outside the document (`External`: INCLUDEPICTURE, INCLUDETEXT, INCLUDE, LINK, IMPORT, DATABASE, RD), asks another program for data (`Active`: DDE, DDEAUTO) or runs a macro when clicked (`Macro`: MACROBUTTON, which a library counts in `input.active_content` as a "field that runs a macro", the kind go-fast-odf counts a `text:execute-macro` field as) or stands for an ActiveX control (`Control`: CONTROL, HTMLCONTROL, counted as an "ActiveX control", go-fast-rtf's kind for `\objocx`) or sends code to the printer when the document is printed (`Print`: PRINT, counted as a "field that sends code to the printer"), by its type (`KindOf`) or by the type number a .doc file stores, which does not depend on the language the instruction is written in (`KindOfNumber`); and whether it is a HYPERLINK field whose address runs a script when followed (`Script`, `ScriptLink`: a `javascript:` or `vbscript:` address, read as browsers read it, `ScriptAddress`; counted as an "address that runs a script (javascript:, vbscript:)", go-fast-html's kind for a link's) | go-fast-msbin, go-fast-ooxml, go-fast-rtf |
| `numbering` | the labels of Word's numbered lists, the same in .docx, .doc and .rtf: definitions of nine levels (start, format by Word's `numFmt` names, label template such as `%1.%2.`, restart, legal numbering, the label's font for bullets, the paragraph style a level belongs to), instances that use a definition with overrides of start or level, a definition that defers to a numbering style (`LinkStyles`), and the counters that run through a document (`Counter.Next`, which gives a paragraph's label and whether the list is ordered); numbers written by `FormatNumber` on top of `label`, and by `FormatNumberIn` in a language (`Lists.Language` for the labels): `ordinal`, `cardinalText` and `ordinalText` are a language's words and suffixes, written in French for a French tag (`1er`, `2e`; `Un`, `Vingt-et-un`, `Quatre-vingts`; `Premier`, `Deuxième`, as LibreOffice writes them, in the masculine, with France's forms for every French tag: no septante or nonante) and in English for every other language and none (`1st`, `One`, `First`), for 1 to 99, other values in decimal. Each library reads its format's tables into `Lists` | go-fast-ooxml, go-fast-msbin, go-fast-rtf |
| `oleobject` | what an embedded OLE object holds, so that its file is handed to `ExtractChild` and not the compound file around it (`Inspect`, `Object.Read`): a file in a stream (`\x01Ole10Native`, with the object packager's wrapping taken off and the file's own name, `Unpackage`; `Package`, an Office Open XML file; `CONTENTS`, a PDF for one), a Word, Excel or PowerPoint 97-2003 document (named with its extension and media type) or another program's compound document, written out as a compound file of its own; an equation (`Equation Native`, or an OLE1 class `EquationClass` names), which is counted as an equation in `input.unread_content`, not handed on; a link, by the `\x01Ole` stream's flag, counted as `input.external_reference`. `OLE1` reads RTF's OLE 1.0 objects. For the storages of a .doc or .xls file, an `oleObject*.bin` part, an OpenDocument "Object N" member and an RTF `\objdata` alike | go-fast-msbin |
| `order` | the reading order of the shapes of a drawn page (a slide, a notes page, a Visio page): from the top down, and from left to right among shapes that start beside each other (above the middle of the first of them); what lies wholly outside the page after what is on it; shapes whose place is not known last, in the order they are stored (`Sort`, with `Rank` to say which of the three a shape is). So the same presentation as .ppt and .pptx reads in one order | go-fast-ooxml |
| `headercode` | the code of Excel's page headers and footers, the same in .xlsx and .xls (`Text`): the left, centre and right sections (`&L`, `&C`, `&R`) in that order with a tab between two, the fields Excel fills in as its dialog names them (`&P` `&[Page]`, `&N` `&[Pages]`, `&D` `&[Date]`, `&T` `&[Time]`, `&F` `&[File]`, `&A` `&[Tab]`, `&Z` `&[Path]`, `&G` `&[Picture]`), `&&` a single `&`, and what sets how the text looks (font, size, colour, bold and the like) left out | go-fast-ooxml, go-fast-msbin |
| `entity` | HTML character references: the WHATWG standard's named references, the numeric ones with its replacement rules, and `Classic`, the names HTML 4 had | go-fast-html, go-fast-xml |

**Spans.** A span is a byte range of `Block.Text`, so every change to the text moves its spans. The functions that do it, each written out in two or more libraries before, are in the root package: `AppendSpan` (which extends the last span when the next piece has the same properties), `AppendSpansShifted` (text joined, or put before the spans), `AppendSpansIn` (the spans of a piece of the text: after a trim or a cut from the front; on character boundaries) and `b.MarkerInText()` (a marker made part of the text). `blocktext` places the display reasons of a block's spans when it ends (`Finish`).

**Paragraph styles that declare a kind.** A paragraph's style name says what it is in the four word-processing libraries alike, read by `KindOfStyle` from one table: Title is a heading of level 1 with `Attrs["style"]` `title`, Subtitle one of level 2 with `subtitle`; Heading 1 to Heading 10 are headings; Quote, Intense Quote, Quotations and Block Text are `quote`; Preformatted Text, HTML Preformatted, Plain Text, Source Code, Code and Macro Text are `code`; Horizontal Line is a thematic break. Word writes its built-in names in English in .docx, .doc and .rtf whatever the language of its interface, and LibreOffice writes the same names (with its escapes, `Preformatted_20_Text`), so no localized names are needed; the case does not matter. A style's outline level, where the format gives one, says more than its name.

**Decoding where the copies disagreed.** The answer here is the WHATWG Encoding Standard's: a byte a single-byte Windows code page leaves undefined in 0x80 to 0x9F is the C1 control of the same value (0x81 in windows-1252 is U+0081), not U+FFFD; the label ISO-8859-1 means windows-1252; GBK byte 0x80 is the euro sign; Mac Roman is Apple's table (0xDB the euro sign); a lead byte followed by an ASCII byte that makes no character with it is U+FFFD and the ASCII byte is read again; the user-defined areas of code pages 932 and 936 are Private Use Area characters, and Shift_JIS byte 0x80 is U+0080.

**The XML scanner's options.** By default it reads as go-fast-ooxml's and go-fast-odf's scanners did: well-formed XML, an error of syntax ends the scan (`ErrSyntax`), what breaks a rule it can read past is read as written and counted (below), comments and processing instructions are passed over, a document type declaration is accepted only if it declares nothing (no internal subset, before the root element, the only one), and an attribute's value is decoded when it is read. The encoding is the one a byte order mark or the XML declaration names, decoded by `charset`. What XML from anywhere needs is in options, so that a reader of Office XML does not pay for it:

| Option | |
|---|---|
| `Recover` | read on through damaged markup, counting each repair in `Stats.Repairs`: mismatched end tags, elements left open, a stray `<` or `&`, attributes without quotes or values, markup cut off at the end; elements deeper than `MaxDepth` read as part of their ancestor |
| `FlattenDeep` | elements deeper than `MaxDepth` read as part of their ancestor (their tags passed over, their text kept) and counted in `Stats.Flattened`, and the scan read on, as `Recover` reads them, with nothing else of `Recover`: damaged markup still ends the scan, and input no deeper than `MaxDepth` reads the same with it as without it. Without it or `Recover`, such nesting ends the scan with `ErrDepth`, and what follows is not read |
| `DeepNames` | elements deeper than `MaxDepth` given as Start and End tokens with their names, attributes and text, at their depth (`Depth` counts them), and the scan read on, in memory that does not grow with their depth: they are not kept on the scanner's stack, so an end tag past the bound closes the innermost element open there whatever its name (counted, not matched; its End token has the name it writes), and their prefixes are resolved with the namespace declarations in force at the bound. A namespace declaration past the bound is not read (`Stats.DeepBindings`): the element that makes it, and every element and prefixed attribute inside it, is in `SpaceUnknown` until it ends. Each such element is counted in `Stats.DeepNamed`, not `Flattened`. Otherwise as `FlattenDeep`, which it implies: damaged markup still ends the scan, and input no deeper than `MaxDepth` reads the same with it as without it. For a reader that reads text only inside elements of its own, which `FlattenDeep` would pass over |
| `Markup` | comments, processing instructions and the document type declaration as tokens |
| `Spans` | each token's offsets in the input (`Span`) |
| `Resolve`, `ExpansionLimit`, `MaxEntityDepth` | general entities expanded, within bounds |
| `Decoded` | the input is UTF-8 already, whatever its declaration says |
| `Bindings` | namespace declarations in scope before the first element (a part of a Flat OPC document) |
| `MaxAttrs`, `MaxValueBytes`, `MaxTokenBytes`, `MaxDepth` | bounds, the same for input in memory (`NewBytes`, whose window slides over it) as from a reader; names of open elements keep `MaxNameKept` bytes for their End tokens (a Start token has the whole name). A construct longer than `MaxTokenBytes` is cut there, counted, and the scan reads on after it, the same however the input comes in, with nothing longer than the bound held in memory: a start tag keeps its name and attributes as far as the bound holds them (white space between them taken as one byte; a value that does not fit, or is longer than `MaxValueBytes`, cut where a character starts and not inside a reference), the rest of it passed over to its `>` by the grammar of tags and not read, its Start token spanning the whole tag; an end tag whose name runs past the bound is matched to its start tag by its first `MaxNameKept` bytes and its length; a processing instruction's PI token (with `Markup`) holds what is in its first `MaxTokenBytes` bytes, the rest passed over to its `?>`; a document type declaration's Doctype token (with `Markup`) holds its first `MaxTokenBytes` bytes, the rest passed over to its end (without `Markup`, where it is no token, it is passed over to its end as one that fits is); a character reference longer than the bound (written with that many digits), or, with a bound below `MaxEntityName`, an entity reference that does not fit, is kept as written, as text. A `MaxTokenBytes` below `MinTokenBytes` (16) is taken as 16. `ErrTokenTooLarge` and `ErrReferenceTooLarge`, which ended the scan at such a construct up to v0.6.2, are no longer returned |

**What the bounds cut is reported.** The scanner counts each cut its bounds make in `Stats`: attributes past `MaxAttrs` (`AttrsCut`; a namespace declaration among them is still bound, as it changes what the names around it mean, and is not given as an attribute), values cut (`ValuesCut`), names kept in part for their End tokens (`NamesCut`), namespace declarations not read (`BindingsCut`), references not expanded (`EntitiesCut`), elements deeper than `MaxDepth` read as part of their ancestor (`Flattened`, "element nested too deep read as part of its ancestor") or, with `DeepNames`, given as tokens with their end tags not matched (`DeepNamed`, "element nested too deep read without its end tag matched to its start tag") and their namespace declarations not read (`DeepBindings`, "namespace declaration of an element nested too deep not read"), and the constructs longer than `MaxTokenBytes`: document type declarations cut there, with `Markup` or without (`DoctypesCut`, "document type declaration cut to the token limit"), tags (`TagsCut`, "tag longer than the token limit cut"; a value cut with its tag is counted there, not in `ValuesCut`), processing instructions (`PIsCut`, "processing instruction cut to the token limit") and references kept as written (`RefsCut`, "reference longer than the token limit kept as written"). A reader reports any of them that is not zero with `limit.exceeded` at severity `error`, as Bounded input asks of every cut: `Stats.Cuts()` is their sum, and `Stats.CutMessage()` the message, the same in every library. A reader that gathers the counts of several scanners does it with `Stats.AddCuts` (summed) or `Stats.MostCuts` (the larger of each, for a stream read twice), not field by field, so that a count added later is gathered too. Nothing inside an element `Skip` passes over is counted, its cuts included, as none of it is given, and an element nested deeper than `MaxDepth` inside one is passed over, not an error, without `FlattenDeep` too.

**What breaks the rules of XML is reported.** Where the input breaks a rule of XML 1.0 that the scanner reads past, with or without `Recover`, what is written is read as it is, and the place is counted in `Stats.Malformed`, by rule (`Rule`):

| Rule | Counted |
|---|---|
| `RuleLessThanInValue` | an attribute value holding `<`, once for each value that is read; `Recover` ends the value there instead, as a repair |
| `RuleAmpersand`, `RuleCharRef`, `RuleEntity` | a `&` that starts no reference, a character reference without its digits or `;`, a reference to an entity not declared (when `Resolve` is nil); in text or a value that is read; each is counted in `Stats.Repairs` too |
| `RuleChar` | a character XML does not allow: a control character (below U+0020 but tab, line feed and carriage return), U+FFFE or U+FFFF, written or by a character reference, in text, a value that is read, a comment, a processing instruction or a document type declaration |
| `RuleAttrSpace` | an attribute with no white space before it |
| `RuleName` | a name that holds a character names may not hold, or starts with one they may not start with: an element's, in its start tag and in its end tag, an attribute's, a processing instruction's target; or a processing instruction with no target |
| `RuleDuplicateAttr` | an attribute given twice in one tag: by the same name, or by the same namespace and local name under two prefixes; both are kept (`Attr` finds the first, `AttrAt` gives each) |
| `RuleQName` | a name Namespaces in XML does not allow: an element's (in its start tag and in its end tag) or an attribute's with two colons, nothing before or after its colon, or a part after it that does not start as a name starts; a colon in a processing instruction's target, or in the name of an entity or a notation a document type declaration declares |
| `RuleNamespace` | a prefix not declared, of an attribute (reading its value is then `ErrSyntax`, without `Recover`) or, with `Recover`, of an element (without it, `ErrSyntax`); a declaration that undeclares a prefix (`xmlns:p=""`), declares `xmlns`, binds `xml` to another namespace or another prefix to the namespace of `xml` or `xmlns`; a namespace name that is not a URI reference by the grammar of RFC 3986 |
| `RuleComment` | a comment holding `--`, or whose text ends with `-` |
| `RuleCDATAEnd` | `]]>` in text, as written (`]]&gt;` is allowed), wherever the text is cut into tokens |
| `RuleEndTag` | an end tag holding more than its name and white space |
| `RuleTextOutside` | text other than white space, a CDATA section or a reference before or after the root element |
| `RuleSecondRoot` | an element after the root element |
| `RuleNoRoot` | input read to its end without an element |
| `RuleDeclaration` | an XML declaration (`<?xml`, in any case) anywhere but at the start of the input |
| `RuleDoctype` | a document type declaration not written `<!DOCTYPE`, or, with `Markup`, one after the root element has begun or after another |
| `RuleDeclarationSyntax` | an XML declaration at the start not written as one must be: `version` and `1.` and digits, then perhaps `encoding` and a name, then perhaps `standalone` and `yes` or `no`, in that order, each after white space, in quotes |
| `RuleEncoding` | an XML declaration naming an encoding the input is not in, as its byte order mark or its bytes show: another than UTF-8 after the mark of UTF-8, another than UTF-16 in UTF-16, UTF-16 in input that reads as ASCII; it is read as before; with `Decoded`, the reader decoded the input and looks at this itself |
| `RuleDoctypeSyntax` | a document type declaration not written as one must be: a name, perhaps an external identifier, perhaps an internal subset whose markup declarations, comments, processing instructions and parameter-entity references are each written as XML writes them, with no parameter-entity reference inside a declaration; not what the declarations mean, since nothing is fetched or declared; one the scanner repairs is counted in `Repairs` instead, and one cut to `MaxTokenBytes` (`DoctypesCut`, with `Markup` or without) is not looked at |

**At the end of the input.** A place is counted only where the bytes read show a rule broken, whatever bytes would follow them. What the end of the input cuts short, which more bytes could complete, is not counted: a reference without its digits or `;` (`&#23`, `&amp` at the end), markup kept as text (a `]]>` in it, or as text outside the root element: a `<`, a `<!-`), the one or two `-` a comment ends with, a tag (what a tag breaks is counted when it is read whole). A character XML does not allow is counted where it is read, in what the end cuts short too: no bytes that follow could make it allowed. The end is reported by what ended the input: a reader's error, where a limit cut it (go-fast-ooxml's budget, `opc.ErrBudget`), which `Err` gives; and at a clean end as before: markup cut off is kept as text and a reference cut off kept as written, each counted in `Repairs`, and without `Recover` an element left open is `ErrSyntax`. `RuleNoRoot` is about the end itself, and is counted at a clean end only. So XML that breaks no rule counts none wherever a limit cuts it, and no count comes from where the cut falls. A reader's error ends the scan after the bytes that came before it are read, as far as they go, whether the error comes with them or on a read of its own: text to the error, and the content of a comment or a CDATA section in pieces but for its last few bytes (they may start its end); nothing the error cuts short is repaired as at a clean end (markup is not kept as text, a comment or a CDATA section is not ended there, and a reference it cuts short, `&am` or `&#23`, is text as written, to the error, not counted in `Repairs`), and a character it cuts short in the middle of its bytes is left out, not read as U+FFFD (as `charset.Reader` leaves one out of the input it decodes). The end of the replacement text of an entity is not the end of the input: that text is whole, and what its end cuts short is counted. In input decoded from an encoding other than UTF-16, a character a clean end cuts short is U+FFFD as the decoder reads it, a character like any other, so what comes before it is not at the end. In UTF-16, an odd last byte is part of the end, which cuts its code unit short (the code unit could be any character, `;`, `-` or `>` among them): at a clean end it is left out, and counted in `Repairs` when the scan reaches the end of the input, and what comes before it is read as at the end; so, left out and counted in `Repairs`, is all the input there is when it is the start of a byte order mark or of UTF-16 without one that a clean end cuts short (one byte, `\xFF`, `\xFE`, `\xEF` or a zero byte, or `\xEF\xBB`).

Every rule of well-formedness and of Namespaces in XML that the scanner reads past is counted, here, or in `Repairs` where `Recover` repairs what breaks it (a stray `<`, an end tag that closes no element); what it does not read cannot be, and three things are not counted for that reason: what is inside an element `Skip` passes over (its structure alone is read), an attribute value that is not read, and the name of an attribute past `MaxAttrs` (cut, and counted in `AttrsCut`). Also not counted: an encoding the XML declaration names that no byte order mark and no byte contradicts (a single-byte encoding named for bytes in another reads without a sign of it), and UTF-16 named in one byte order for input whose mark is of the other (the mark decides); with `Decoded`, any encoding named, as the scanner does not see the input as it was written (the reader that decoded it looks at the declaration itself); a namespace name in `Options.Spaces`, which the reader gives and which is taken to be a URI reference; and what is not a rule of well-formedness: what a document type declaration means, and validity. References to U+0000, to a surrogate or past U+10FFFF, and bytes that are not UTF-8, are read as U+FFFD and counted in `CharRefsReplaced` and `InvalidUTF8`, which a reader reports as it reports them now. go-fast-core's `opc` counts what the table of content types and the relationships parts it reads break (`Package.Malformed`), and a reader adds it to its own count; a reader that opens one file as several packages has each part's count given to it instead (`Package.SetMalformedFunc`), to count each part once. A reader reports a count that is not zero with `input.repaired` at severity `warning`, as it reports the scanner's cuts: once per document, the counts of all the XML it read summed (`Malformed.Add`; `Malformed.Most` for one stream read twice), or once per part for XML read for that part alone (an XPS page); with `Malformed.Message()` as the message, the same in every library: `3 places break the rules of XML, read as written: 2 attribute values holding "<", 1 "&" that starts no reference`.

**A document type declaration that declares anything.** Without `Markup` the scanner stops at the first document type declaration before the root element when it has an internal subset (`ErrDTD`), and what follows it is not read. One out of place, inside or after the root element or after another, it passes over to its end and reads on, as below, counting it in `Malformed` (`RuleDoctype`, with what else it breaks) and, when it has an internal subset, in `Stats.InternalSubsets`, so that a reader reading a part as a stream need not read it again (up to v0.6.3 that too was `ErrDTD`). A reader that must read on past one in the prolog scans with `Markup`, where the declaration is a `Doctype` token, and passes over it as it passes over a comment: nothing it declares is read or acted on, no entity is expanded but the five of XML (`Resolve` is nil) and nothing is fetched. A reference to an entity it declares is kept as written (`&e;`) and counted as one to an entity not declared (`RuleEntity`), and one out of place is counted as such (`RuleDoctype`), in what the reader reports with `Malformed.Message()`. `InternalSubset(Text())` tells a declaration with an internal subset as the scanner tells one without `Markup`; the reader counts them, with `Stats.InternalSubsets` of a scan without `Markup`, each once however often its part is read, and reports a count that is not zero with `input.repaired` at severity `warning`, with `InternalSubsetMessage(n)` as the message (or a part of it, beside `Malformed.Message()`), the same in every library: `1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared`. A declaration that declares nothing is passed over with or without `Markup`, and is not one of those counted. The declaration is read to its end as the grammar of XML reads it, with `Markup` and without, whole or in pieces of any size: a quoted literal (a system or public identifier, an entity's value, an attribute's default) to its closing quote whatever it holds, `<`, `>`, `[`, `]` and the other quote among them, and a comment or processing instruction in the internal subset to its end. With `Markup`, a literal outside the internal subset that holds a `<` may also be the sign of a quote left open, the declaration running into the first tag (`<!DOCTYPE r SYSTEM "a.dtd><r>`): it is read to its closing quote when what follows it is what may follow a literal (a `>`, a `[`, or white space and then one of those or another quote), and otherwise the declaration is ended at the first `>` in the literal before the `<`, or else before the `<` (counted in `Repairs`). What decides it must be in the window: where the window is full at the token limit first, the literal is read to its closing quote. Up to v0.6.3 every such literal was taken for a quote left open, so that a declaration with a `<` in its system identifier, which XML allows, was cut there with `Markup` and the rest of it read as markup. go-fast-core's `opc` reads the table of content types and the relationships parts as it always has, without `Markup`, and reads a part again from its start with `Markup` only when the scanner stops at a declaration in it, giving back to the decompression budget what the reading that stopped was charged (`opc.Charged`); read with `Markup` throughout, a declaration not written as XML requires could be read otherwise, and some parts read before would stop. A reader that reads its own parts so does the same: `opc.Charged(c)` is what a reader or closer that `Open`, `OpenPart`, `Chunks`, `Scan`, `ScanPart` or `ScanChunks` returned has taken from the budget so far, a chunk counted whole when it is taken, and `Refund(Charged(c))` puts the budget back as it was before the reading. it counts the declarations with an internal subset in `Package.Doctypes` (`Package.SetDoctypesFunc` for a reader that opens one file as several packages, as `SetMalformedFunc`), and a reader reports them as above. Up to v0.6.3 such a declaration in the table stopped `opc.Open` (`ErrDamaged`), and one in a relationships part stopped `Rels` with what was read before it.

Attributes are read by namespace number (`Attr`, `AttrAt`) or by URI (`AttrURI`, `AttrURIAt`). Windows are pooled: `Release` hands one back, `Reset` and `ResetBytes` reuse a scanner. The tests of all three scanners it came from pass, and so does the comparison with `encoding/xml` over the XML parts of the development corpus's zip packages (`TestAgainstEncodingXML`, where `encoding/xml` reads a part). Measured in instructions, against go-fast-ooxml's scanner on the reads of its own benchmarks: 2 to 4.5 percent more on its large generated documents, 1 to 2 percent more on a batch of corpus files (a third of the Office and OpenDocument files); against go-fast-xml's on its corpus, with `Recover`, `Markup` and `Spans`, 13 percent fewer.

### Testing that limits hold memory

Package `limittest` (`github.com/go-fast-docs/go-fast-core/limittest`) tests that a library's limits hold its memory, by one rule in every library. A small file can stand for far more than it is: a compressed member of gigabytes, one string a million cells refer to, entities that expand each other, a size that is only declared. The limits (`MaxDecodedBytes`, `MaxTextBytes`) must make such a file cost memory in proportion to the limit it is read under, not to what it stands for. Each library's `TestAmplification` holds its cases. It is for tests only.

- **The rule.** `Check(t, Case)` reads the case's input twice, under a byte limit of `Low` (4 MiB) and `High` (16 MiB), and fails the test if a run returns an error, holds more heap than `Ceiling(limit)` (`Factor` times the limit and `Base`: 16 times and 32 MiB), or takes longer than the case's `Time` (10 seconds by default, ten times that under the race detector). The input must stand for at least `Ratio` (100) times `High`, so that a reader that keeps what it stands for, or a share of it, fails by far at either limit.
- **Why 16 times.** What a limit lets a document keep costs more memory than the bytes the limit counts: a block is 248 bytes besides its text, and the collector takes back garbage late. A compressed document of 70-byte paragraphs held 228 MiB in go-fast-odf and 155 MiB in go-fast-ooxml under a `MaxDecodedBytes` of 16 MiB.
- **Measuring.** `Measure(fn)` runs `fn` after a collection and reports the most heap it held above what was held before (sampled every 100 microseconds from `runtime/metrics`, and at its end), what it allocated and how long it took. Functions measured at once see each other's heap, so a case does not run in parallel with other tests.
- **Stopping.** While a function is measured, a heap past `Abort` (4 GiB) ends the test process with exit status 2. A reader that ignores its limit fails the test, not the machine.
- **Inputs.** `Repeat` is `Head`, then `Body` `Count` times, then `Tail`. `Deflate` (RFC 1951), `Zlib` (RFC 1950, a PDF's FlateDecode) and `Zip` (members stored or, for a `Repeat`, deflated, sizes and CRC-32 right) build it compressed, without holding what it stands for: a segment of copies of `Body` is compressed once and repeated. Zeros compress about 1,000 times, a body of 70 to 90 bytes (a paragraph of XML) about 290 times, so an input that stands for 1,600 MiB is 1.6 to 6 MB. `Zeros(n)` is n zero bytes.

## Schema evolution

`schema_version` changes when a field is removed or its meaning changes. Additions do not change it, including new block kinds: a decoder that meets a kind, part kind, origin or severity it does not know maps it to that enum's `Unknown` value, and unknown style names are ignored. An unknown block renders as a paragraph. Re-encoding such a document writes `"unknown"`, so the original name is lost. `Validate` rejects `Unknown`, since extractors must never emit it.

## How each format maps

| Format (library) | Part kind | Notes |
|---|---|---|
| pdf (go-fast-pdf) | `page` | `BBox` on blocks; structure is `inferred` unless the PDF is tagged or the outline confirms a heading; `Loc.Anchor` from named destinations and the `/ID` of structure elements; where the file states page labels (`/PageLabels`), `Loc.PageLabel` on every block, table row and attached file of a labelled page, and `Name` the label where it is not the page's number (XPS states none) |
| docx and wordml (go-fast-ooxml), doc (go-fast-msbin), odt and fodt (go-fast-odf), rtf (go-fast-rtf) | one `body` | Heading styles and outline levels give levels; numbered headings and list items carry `Marker`; comments, tracked deletions and field instructions become `note`, and a drop-down form field or content control gives its values as a `note` of type `choices` after its block, with its name in `field`; `Loc.Anchor` is the paragraph id (docx, odt) or the bookmark that starts the paragraph (rtf, doc) |
| pptx (go-fast-ooxml), ppt (go-fast-msbin), odp and fodp (go-fast-odf) | `slide` | `Name` is the slide title; speaker notes become `note`. What a slide's master and layout put on it is the slide's: their own text, pictures and tables, and the actions of those shapes, are given on every slide that uses them, after the slide's own shapes, text as `header` or `footer` by the half of the slide it is in, each block with its box on the slide and its place in the master (`Loc.Path`, and bytes where the library gives them); the date, footer and slide-number placeholders filled as the slide declares them, a slide-number field showing the slide's number; what the slide switches off (PowerPoint's `showMasterSp`, OpenDocument's `presentation:background-objects-visible` and `presentation:display-*`, a .ppt slide's flags) is given all the same, with `hidden`; an action is counted once in `input.active_content` however many slides show it. The notes master's content follows each notes page, the handout master's comes once, after the first slide. The prompt text of placeholders ("Click to edit") is on no slide and is not given. A master or layout no slide uses is in the `stored` part (`master`) when `Options.UnusedMasters` asks for it (`-unused-masters`), and not read otherwise |
| vsdx (go-fast-ooxml), odg and fodg (go-fast-odf) | `page` | `Name` is the page name; the shapes' text. vsdx: `Width` and `Height`, shapes in reading order, with `Loc.BBox` where the file gives their position, a used background page as `header`/`footer` blocks on the pages in front of it, shape data as `shape_data` tables after each shape's text, data recordsets as `linked_data` tables in the `stored` part |
| xlsx and spreadsheetml (go-fast-ooxml), xls (go-fast-msbin), ods and fods (go-fast-odf) | `sheet` | `Name` is the sheet name; each used region is a `table` with `Loc.Range`; drop-down lists become `note` blocks of type `choices`; defined names and macro sheets go to the `stored` part |
| html, md, txt (go-fast-html) | one `body` | `Loc.Offset`/`Length` into the source; `Loc.Anchor` from `id` attributes; `Loc.PageLabel` from page-break markers (`role="doc-pagebreak"`, `epub:type="pagebreak"`) where a page has them |
| csv, tsv (go-fast-html) | one `sheet` | `Name` is the file name without its directory and extension (`a.csv` gives `a`); the rows are one `table` with `Loc.Range`, and each row's bytes in `Table.RowLocs` |
| ipynb (go-fast-html) | one `body` | Markdown cells read as Markdown; code cells are `code` blocks with the notebook's language; each output follows its cell with `Attrs["output"]`; `Loc.Anchor` is the cell id |
| json, yaml (go-fast-html) | one `body` | The text as written, in `code` blocks whose language is the format, one per member of the top-level value (its path in `Loc.Anchor`, its bytes in `Loc`); runs of records are tables with each row's bytes and path; a block per YAML document; text that does not parse is one `code` block |
| xml (go-fast-xml) | one `body`; a profile may start more parts, `body` or `chapter` | A schema with a profile (26 built in, or one the caller loads) is read as headings, lists, tables, notes and metadata, `native`; any other XML is read generically, a `paragraph` per element that holds text, `inferred`, with the element path in `Loc.Element`. `Loc.Offset`/`Length` are bytes of the file on every block, `Table.RowLocs` gives them per row, and `Loc.Anchor` is the id the profile names. The `feed` profile hands an item's HTML, `newsml-g2` an item's XHTML body, `boamp` a notice's HTML page, and the invoice and XLIFF profiles their base64 attachments, to `Options.ExtractChild`: HTML as `text/html` or `application/xhtml+xml`, an attachment under its own media type |
| epub (go-fast-html) | `chapter` | One per spine item; nav becomes `Outline`; `Loc.PageLabel` is the printed page a block is on, from the book's page list (EPUB 3 `page-list`, else EPUB 2 `pageList`) and its page-break markers (`epub:type="pagebreak"`, `role="doc-pagebreak"`), only where the book labels the page |
| eml, msg, mbox, tnef (go-fast-email) | `message` | One part per message. Every block of a message has `Loc.Anchor` = its Message-ID without the angle brackets (from the header, or an Outlook message's or TNEF stream's `PR_INTERNET_MESSAGE_ID`), which names the message wherever it is kept; a calendar's blocks have the component's UID. For a single message every header is in `Metadata.Extra`; in a mailbox the headers a mail program does not show are a `note` of type `headers`. Attachments in `Children` |

go-fast-ooxml reads the macro and template variants of docx, xlsx and pptx, binary workbooks (`.xlsb`), and any of these saved as one XML file (Flat OPC, with `Metadata.Extra["packaging"]` `flat_opc`), under those three format names; and Office 2003's XML formats under the names wordml (Word's XML Document) and spreadsheetml (Excel's XML Spreadsheet). It reads Visio 2013 and later under the format name vsdx: drawings, templates and stencils, with and without macros, which `Source.MIME` tells apart; a stencil's masters are parts after its pages. go-fast-msbin reads the templates and shows of the three binary formats, the workbooks of Excel 5 and 95 and the documents of Word 6 and 95, under the names doc, xls and ppt. go-fast-xml chooses a profile by the document's root element and names it in `Metadata.Extra["xml.profile"]`; its README lists the built-in profiles (Akoma Ntoso, BOAMP, Canadian federal laws, HL7 CDA, Cross Industry Invoice, CLML, DILA case law, DITA, DocBook, EU eForms, web feeds: RSS and Atom, Formex, JATS, Légifrance, NewsML-G2, NITF, patents, PubMed, S1000D, Service-Public, TED, TEI, TMX, UBL invoices, XLIFF 1.x and 2.x). Each library's README gives the details. go-fast-pdf's MIGRATION.md maps its API before the shared model to this one.

## Example output

```json
{
  "schema_version": "0.4",
  "source": {"format": "pdf", "name": "report.pdf"},
  "metadata": {"title": "Q3 Report", "authors": ["A. Writer"]},
  "outline": [{"title": "Q3 Report", "level": 1, "part": 1, "y": 72}],
  "parts": [
    {
      "kind": "page", "number": 1, "width": 612, "height": 792,
      "blocks": [
        {"kind": "heading", "level": 1, "text": "Q3 Report",
         "loc": {"bbox": {"x0": 72, "y0": 72, "x1": 300, "y1": 96}}},
        {"kind": "paragraph", "origin": "inferred", "text": "Revenue grew in every region."},
        {"kind": "table", "origin": "inferred", "table": {"header_rows": 1,
         "rows": [["Region", "Rev"], ["EMEA", "1.2M"]]}}
      ]
    },
    {
      "kind": "page", "number": 2, "width": 612, "height": 792,
      "blocks": [
        {"kind": "image", "loc": {"bbox": {"x0": 0, "y0": 0, "x1": 612, "y1": 792}},
         "image": {"id": "obj-14", "mime": "image/jpeg", "width": 2550, "height": 3300}}
      ],
      "warnings": [{"code": "part.image_only", "severity": "warning", "message": "1 image, no text operators"}]
    }
  ],
  "warnings": [{"code": "input.repaired", "severity": "info", "message": "xref rebuilt"}]
}
```

## Deferred

- **Streaming.** A document is read a part at a time through a library's `File` ([Reading a document a part at a time](#reading-a-document-a-part-at-a-time)) and written a part at a time through a `PartWriter` ([Writing a document a part at a time](#writing-a-document-a-part-at-a-time)). The parts a `File` gives are final, the same as those of the whole document: go-fast-pdf compares each page with those around it before it hands it out. There is no shared interface for the reading side (a `Sink` or a `File` in core): the libraries' `File`s differ as that section says. The JSON a `JSONWriter` writes is the document's own; a serialized form with one header line, one line per part and one trailer line, for non-Go consumers, is not defined.
- **Numeric confidence.** Only if measurements from the PDF layout work show that a score would be meaningful.
