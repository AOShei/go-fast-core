# Changelog

The module version is the Go module's tag. The schema version is the `schema_version` every document carries; it changes only when a field is removed or its meaning changes (README, "Schema evolution").

## v0.8.0 (schema 0.4)

- **`Markdown()`: a paragraph stays a paragraph, a list item an item and a footnote is kept** (README, "Structure first, Markdown derived", "Labels, notes and deep headings", "Places in Markdown and text"). Four defects of the review of 2026-12-11, each a test that failed before:
  - **The start of an HTML block and a link reference definition are escaped** (CORE-R2). A paragraph that began `<div>`, `<!--` or `<?php` was read by CommonMark as raw HTML, shown as nothing or as markup, and one that began `[1]: https://…` as a link definition, not shown at all. A `<` followed by a letter, `/`, `!` or `?` at the start of a line, which may start an HTML block, is now written `\<` (so is the `<` of a line that begins `<https://…>`, whose brackets are then shown as text, not read as a link), and a `[` that begins a definition (`[x]:`, or a label not closed on its line) `\[`. `TestMarkdownEscapesHTMLBlocksAndDefinitions`.
  - **A footnote is a paragraph that begins with its escaped marker, `\[^1]: text`** (CORE-R3, Andrew's decision). It was a footnote definition, `[^1]: text`, which GFM renderers drop when nothing in the text refers to it, as nothing does where the reference is not written as `[^1]`. `TestMarkdownFootnoteIsAParagraph`; `TestContinuedPastFootnotes` and the other tests of footnotes expect the new form.
  - **Each list item is an item of its own, its marker kept as text where Markdown reads none** (CORE-R8, Andrew's decision). A marker Markdown does not read as one (`a)`, `(i)`, `4.2.1`, `Article 3`) was written in place of `-`, and the item ran on into the one before it as one paragraph. Such a marker now begins the text of a bullet item (`- a) text`). An item is written under the nearest item before it at a lower level, at the column where that item's text begins (a level the source skips is no deeper in Markdown), and a blank line comes before an item that could not otherwise start under its parent's text (an ordered item not starting at 1, or an empty one, which would be read as a heading underline). Checked with markdown-it (CommonMark and GFM) and pandoc on 5,000 and 800 random lists of nested numbered, lettered and bulleted items, empty ones and continuations: every item read as written, at its level; go-fast-html reads the Markdown back with the same items. `TestMarkdownListItemsApart`, `TestMarkdownContinuedListItem`; `TestMarkdown` expects `- a. UK flat` under its parent.
  - **A place's value holding `--` is quoted so that it does not end the Markdown comment** (CORE-R14). `-loc-markers` wrote it inside `<!-- loc … -->` as it was, and `--` ended the comment early. A value with `--` is now quoted, and in Markdown its `--` written `-\x2d`, so `strconv.Unquote` gives the value back exactly. `TestLocMarkerDoubleHyphenUnquotes`; `TestLocMarkers` expects the new Markdown.
  - Measured with each library's command (go-fast-email, html, msbin, odf, ooxml, pdf, rtf, xml at their main branches) built against go-fast-core's main branch and against the four branches of this round together, over the files of each command's formats in the shared corpus and the libraries' own corpora: 14,203 development files and 4,489 held-out files (by hash), none missing. Markdown changes, in the development and held-out files, with `-loc-markers` and without: go-fast-xml 3,557 and 1,181 (almost all nested list items, written under their parent's text, at its column and not 4 spaces in, and with `-loc-markers`, whose line ends a list, at the margin where 4 spaces made them code), go-fast-msbin 324 and 75, go-fast-pdf 83 and 41, go-fast-ooxml 40 and 0, go-fast-html 37 and 19, go-fast-odf 11 and 2, go-fast-email 9 and 4, go-fast-rtf 4 and 0; in the development files these are the list items, footnotes (`\[^1]: `), a line beginning `<` or `[` escaped, and markers kept as text (`- 4.2.1 use all…`, `- (1) item1`). What the commands write in JSON, their messages and exit statuses are unchanged by this change.
- **A hidden part's reason is the whole block's, also where a narrower span or region declares it too** (CORE-R1; README, "What the file declares", and Part.Display; `Part.Finish`, `Block.DisplayWhole`). A block of a hidden sheet whose hidden column also carried `hidden` had the reason on a region only, and `DisplayWhole` and `DisplayedText` took the reason to cover that column alone: the rest of the hidden sheet was given as shown. `Part.Finish` now adds, where a span or region of a block carries a reason of the part, a span over the whole text or a region over the whole table with it, first in the list, and keeps the narrower ones, which the file declares (Andrew's decision: keep both and make the part's state whole). `DisplayWhole` counts a reason on a span over the whole text or a region over the whole table as the whole block's. The change to the model is additive: no field is added, and a consumer that takes the spans and regions out as before gets what is shown, as the covering span or region takes out everything. `TestFinishPartDisplayIsWhole`, `TestDisplayWholeByCover`.
- **`Document.Remarks` counts the warnings of the embedded documents** (CORE-R15; README, Commands). A child that failed has its warning (`child.failed`) on the child, and the remarks a command writes on standard error left it out. They now count the children's, at any depth up to the 64 levels the renderers write. `Remarks(warnings)`, for a command that writes a part at a time, counts the warnings it is given, and its doc says so. `TestRemarksCountsChildren`.
- **`child.not_extracted` for no child extractor is a warning, not info** (CORE-R16; README, Warnings). Content left out is never info. `TestChildNotExtractedIsAWarning`.
- **`Validate` checks a span's `Anchor`** as it checks `Href` (CORE-R17): valid UTF-8 and no control characters. `TestValidateSpanAnchor`.
- **`clean.Label` and `clean.Name` keep the white space a name states, whatever its characters** (CORE-R9). A name with a character outside printable ASCII had its runs of white space collapsed to one space and a no-break space made a space, where a name of printable ASCII kept them. Now a line end or tab is a space each and other white space is kept, for every name. `TestLabelKeepsStatedWhiteSpace`.
- **`opc.Package.HasContentType` is false for an override of a part the package does not hold** (CORE-R10). It went by the overrides, so a `[Content_Types].xml` naming a part that is not there made the package say it had that content type. It now asks `ContentType` of each part present. `TestHasContentTypeOfPresentPartsOnly`.
- Measured with each library's command (go-fast-email, html, msbin, odf, ooxml, pdf, rtf, xml at their main branches) built against go-fast-core's main branch and against the four branches of this round together, over the files of each command's formats in the shared corpus and the libraries' own corpora: 14,203 development files and 4,489 held-out files (by hash), none missing. JSON changes: go-fast-pdf 15 development and 7 held-out files (`child.not_extracted` a warning: the command passes no child extractor for embedded files), go-fast-msbin 11 and 1 (development: 4 hidden sheets given a region over the whole table, 7 chart titles, axis titles and table cells keeping the white space of a line break, `Times  ANDA` where it was `Times ANDA`), go-fast-ooxml 1 and 0 (a hidden sheet given a region over the whole table); messages and exit statuses unchanged (no file of these has a child that failed); Markdown changes only in the go-fast-msbin table cells above.
- **Documentation: a covered cell that holds content of its own keeps it in its own grid cell** (`Table`; README, "Tables are `[][]string`"). The doc said a merge left the other covered cells empty; OpenDocument writes content in covered cells (ODF 1.3 Part 3 §9.1.5) and spreadsheets keep the values of cells a merge covers, so a reader gives it where the file states it. `Validate` accepts it, as it did: `TestValidateCoveredCellWithContent`.
- **`blocktext.Lines` with `KeepEnds` keeps a cell's empty lines** (CORE-R4; README, Shared readers, `blocktext`). A line with neither label nor text was left out, so a cell whose paragraphs were `a`, an empty one and `b` gave `a\nb`, and one that began with an empty paragraph lost it: not what the cell holds, which `KeepEnds` is for. With `KeepEnds` an empty line is now a line of its own, at the ends and between two (`a\n\nb`, `\nx`); one hidden whole takes its line break, as any line does, so that taking the spans out gives the text shown. Without `KeepEnds` nothing changes. `TestLinesKeepEndsEmptyLines`.
- **`numbering`: `ordinal`, `cardinalText` and `ordinalText` in French** (CORE-R18; README, Shared readers, `numbering`). They were written in English whatever the document's language: `1st`, `One`, `First` in a French document. New `FormatNumberIn(v, format, lang)` writes them in the language a file tags (ECMA-376 Part 1, `ST_NumberFormat`: "of the run language"), and new `Lists.Language` gives it for the labels `Counter.Next` writes. French, any tag whose language subtag is `fr`: `1er`, `2e`, `21e`; `Un`, `Vingt-et-un`, `Soixante-et-onze`, `Quatre-vingts`, `Quatre-vingt-onze`; `Premier`, `Deuxième`, `Cinquième`, `Neuvième`, `Vingt-et-unième`, `Quatre-vingtième`, as LibreOffice writes them (its numbering text for French, `libnumbertext`'s `fr.sor`, in the masculine: a file does not say what a number agrees with), with France's forms for every French tag. Every other language, and none, is English, as before; the words are for 1 to 99, other values decimal, as before. `FormatNumber` is `FormatNumberIn` with no language, unchanged. Both additions are additive: a library that does not set `Lists.Language` writes what it wrote. `TestFormatNumberFrench`, `TestLabelsInLanguage`; `FuzzNumbering` writes the labels in French for half its inputs, and checks that every format but bullet and none writes something for any value, in French and in English.
- **`numfmt`: white space alone in a cell whose format hides text is kept and reported `Blank`** (CORE-R20, Andrew's decision; README, "Number formats"). `Text` and `TextKept` gave a cell holding `  ` under `;;;` as `""` and `Shown`, and under `0;0;0;" kg "` as `kg`: the cell's text lost and not reported, though a cell that holds a space is not empty (v0.7.2). It is now written as it is, with `Blank`, as other text the format hides is. A behaviour change: `TestTextKept` (777b4c4, v0.7.2) and `TestTextThroughAFormat` (since the package came from go-fast-ooxml) expected `""` or `kg` and `Shown`, and now expect `"  "` and `Blank`, with new cases for an empty cell, which gives the format's own text and `Shown`, as before.
- Measured with each library's command (go-fast-email, html, msbin, odf, ooxml, pdf, rtf, xml at their main branches) built against go-fast-core's main branch and against the four branches of this round together, over the files of each command's formats in the shared corpus and the libraries' own corpora: 14,203 development files and 4,489 held-out files (by hash), none missing: what they write is unchanged, in JSON and Markdown, messages and exit statuses (no library sets `Lists.Language` yet; go-fast-ooxml, go-fast-msbin and go-fast-rtf can, from the language the document's styles or runs tag).
- **Documentation: `numfmt`** (CORE-R19, CORE-R21; README, "Number formats", and the package doc). A character repeated to fill the cell (`*x`) is written as nothing, as LibreOffice's text has it (`"$"* #,##0.00` gives `$1,234.50`); the docs said one space. A zero the format shows as nothing gives `""` and `Shown`, not `Blank`, as hiding zeros is an everyday choice; the doc of `Blank` said any value the format shows nothing for. No code changes.
- **`xmlscan`: five defects of the review of 2026-12-11, each a test that failed before** (README, Shared readers, `xmlscan`: "What the bounds cut is reported" and "At the end of the input").
  - **A namespace declaration among the attributes `MaxAttrs` cuts is still bound** (CORE-R5). The attributes past the bound were passed over whole, so an `xmlns:p` after the 1,024th left the prefix unbound: an error without `Recover`, and with it the element and its attributes in no namespace. Declarations past the bound are now read and bound after the others; the other attributes past it are still cut and counted in `AttrsCut`. `TestDeclarationPastMaxAttrsIsBound`.
  - **The check for duplicate attributes takes time in proportion to their number** (CORE-R6). It sorted the attributes by their names' length and last byte and compared the names that matched, so 1,024 names of one length and last byte were 523,776 comparisons, for each such tag. It now sorts 64-bit hashes of the names (of the namespace and local name, for a prefixed name) and compares only the names whose hashes match: at most 4 pairs per attribute in the test, the same duplicates found. `TestDuplicateAttrsLinear`.
  - **`Skip` counts nothing of what it passes over** (CORE-R11). Passing over an element, it counted the elements nested past `MaxDepth` (`Flattened`, `DeepNamed`) and the tags cut at `MaxTokenBytes` (`TagsCut`) inside it, which made a reader report content cut that it had chosen not to read. All the counts are now what they were before `Skip`, as for the malformed input it passes over. `TestSkipCountsNoCut`; `TestFlattenDeepSkip`, `TestDeepNamesSkip` and `TestTokenCutSkip` expect 0 where they expected the counts.
  - **`Skip` and `AppendText` ask `Interrupt` every 1,024 constructs they read** (CORE-R12). They asked it only per buffer of input, so an element of many small tags in memory was passed over without asking: a cancelled reading went on to its end. `TestInterruptWhileSkipping`.
  - **A reference a reader's error cuts short is text as written, not counted in `Repairs`** (CORE-R23; the code now matches the README). `&am` cut by an error was counted as a repair, as at a clean end, though nothing was repaired: the input was cut. `TestReferenceCutByReaderError`.
- Measured with each library's command (go-fast-email, html, msbin, odf, ooxml, pdf, rtf, xml at their main branches) built against go-fast-core's main branch and against the four branches of this round together, over the files of each command's formats in the shared corpus and the libraries' own corpora: 14,203 development files and 4,489 held-out files (by hash), none missing. JSON changes: one go-fast-ooxml development file, Apache POI's `deep-table-cell.docx`, whose `limit.exceeded` counts 43,474 elements nested too deep where it counted 57,965, those of the elements the reader passes over with `Skip` no longer counted; nothing else, in JSON, Markdown, messages or exit statuses.
- **`ziprecover`: three defects of the review** (README, "Zip archives cut short").
  - **The end of a stored member whose sizes follow it is found checksumming each byte once** (CORE-R7). At each place that looks like its descriptor, the CRC-32 was computed again from the member's start, so a member with many such places took time growing with the square of its length; with no `MaxDecodedBytes`, 128 KiB of them read 537 MB. The CRC-32 now runs on from one place to the next, each byte read and charged once: 4 times the file's size at most in the test. `TestStoredEndChecksumsOnce`.
  - **A cut archive with a name `archive/zip` calls insecure is recovered** (CORE-R13). With `GODEBUG=zipinsecurepath=0`, `Open` read a sound such archive whole, the names being the caller's to clean, but recovery refused one cut short (`ErrNoMembers`). It is now recovered as any other, its names as they are. `TestRecoverInsecureName`.
  - **`Recovery.Message` says "1 member was found by its own header"**, not "1 members were found by their own headers" (CORE-R22). `TestMessageOneMember`; `TestMessage` expects the new wording.
- **`Markdown()` and `Text()` write nothing for a table whose cells hold no text** (README, "Tables are `[][]string`"). go-fast-msbin and go-fast-ooxml give a spreadsheet's cells that show nothing but hold a formula as tables of their own with `Options.Cells`, so that the formulas are in the JSON; Markdown and text wrote such a table as a grid of empty cells, which made them differ with `Cells` and without (go-fast-ooxml's `TestSoak`). A table whose every cell is `""` is now left out of Markdown and text, with no loc marker; JSON keeps the block with all its cells' details. A cell holding white space alone holds text, as before. `TestEmptyTableNotRendered`.
  - Measured with each library's command (go-fast-email, html, msbin, odf, ooxml, pdf, rtf, xml at their main branches) built against go-fast-core's main branch and against this change, over the files of each command's formats in the shared corpus and the libraries' own corpora, 14,203 development files and 4,489 held-out files (by hash), none missing, in JSON, Markdown with `-loc-markers` and text: JSON, messages and exit statuses unchanged; Markdown and text changed only by tables with no text left out: go-fast-ooxml 10 development files (16 tables) and 0 held-out, go-fast-msbin 3 (5 tables) and 2, go-fast-html 1 (2 tables) and 1, go-fast-email 1 (4 tables) and 0, go-fast-rtf 0 and 1; go-fast-odf, go-fast-pdf and go-fast-xml unchanged. With `-cells`: go-fast-msbin 23 development files (118 tables) and 6 held-out, go-fast-odf 1 (1 table) and 0, go-fast-ooxml unchanged.
- **`xmlscan`: an element `Skip` passes over that has elements nested deeper than `MaxDepth` inside no longer ends the scan, without `FlattenDeep` too** (README, Shared readers, `xmlscan`, "What the bounds cut is reported"; `Options.MaxDepth`, `ErrDepth`, `Skip`). It ended it with `ErrDepth`: a reader that chose not to read an element lost the rest of the document to what was in it. The deeper elements are now passed over with the rest, and counted nowhere, as nothing else `Skip` passes over is (CORE-R11): none of it is given, so nothing is cut. Outside `Skip` such an element is `ErrDepth` as before; what the libraries write is unchanged (the measurement above). `TestSkipPastMaxDepth` (in one go and token by token, with a resolver; the input in memory and from readers that give one byte and half of what is asked).
- **Documentation: with `ImagesNone`, an image's alternative text is kept as a note where the image stood** (README, The model, `note` types, `Options`, and rule 10 for readers; `ImagesNone`). The README said `ImagesNone` gives no image blocks "and so no alternative text"; the alternative text is text its author wrote, and the series now keeps it: a `note` with `type` `attribute` at the image's place, with the format's own name for the text in `attribute`, as every attribute note has it (PDF `Alt`, HTML `alt`, Word `descr`, OpenDocument `svg:desc` or `svg:title`). A rule for every library, which each follows in its own change; no code changes here.

- New exported API: `numbering.Lists.Language` and `numbering.FormatNumberIn` (French ordinals and number words). `gorelease` against v0.7.2 counts only compatible additions and suggests v0.8.0; the minor version also marks the changes to what `Markdown()` and `Text()` write and to `child.not_extracted`'s severity above.
- The schema stays 0.4: no field of the document is added or removed, and none changes meaning.

## v0.7.2 (schema 0.4)

- **New `numfmt.Format.TextKept`: a cell's text as the format shows it, the text kept as the cell holds it** (README, "Number formats" and "A spreadsheet cell's text is what the cell holds"). go-fast-msbin and go-fast-ooxml trimmed the white space at the ends of every text cell (D21: `"  au bord  "` gave `"au bord"`), and the readers must keep it, as the file states it. They trimmed what `Format.Text` gave, because a format's text section adds padding around the text: the accounting formats' `_(@_)` gives `" x "` for `x`. `TextKept` gives what the cell shows without that: the cell's text as it is, white space at its ends included, and the format's own white space before and after it (padding, a literal space) not written at the ends, as for a number. A format that shows no text (`;;;`, or a fourth section with no `@`) gives its own text, with no white space at its ends, or the text as it is (`Blank`), as `Text` does. For text with no white space at its ends, `TextKept` is `Text` trimmed. `Text` is unchanged. `TestTextKept`, `TestTextKeptIsTextTrimmed` (the built-in formats and those of `TestTextThroughAFormat`); `FuzzNumFmt` also checks that `TextKept` and `Text` give the same result, that `TextKept` is `Text` trimmed for text with no white space at its ends, and that the text shown is in what `TextKept` gives (a new seed: an accounting format of empty text, which an earlier version left with the format's space before the empty text).
- **New `blocktext.Builder.KeepStated` and `Lines.KeepEnds`: the white space a file states at the ends of a spreadsheet cell, kept** (README, Shared readers, `blocktext`). go-fast-odf trimmed a cell's text, built with blocktext as any paragraph: OpenDocument's `<text:s text:c="2"/>au bord<text:s text:c="2"/>` gave `"au bord"`. In OpenDocument the white space at a paragraph's ends is collapsed away, but `text:s`, `text:tab` and `text:line-break` state theirs. With `KeepStated`, `Finish` keeps at the end of the block the white space added in `Keep` mode or with `AppendClean`, and the line breaks (`LineBreak`, `Break`, a line end in `KeepLineEnds`); what `Collapse` or `KeepLineEnds` made after the last of them is not kept, and a space they made before one is, as it was written before what follows it. With `KeepIndent` it keeps what is stated at both ends, as collapsing makes no white space at the start of a block. Spans with a style or a link still cover no white space at their ends. `Lines.KeepEnds` keeps the ends of the text of lines built so (a cell of several paragraphs). Without the new fields nothing changes. The hot functions still inline (CI's check); `write` records nothing new but a count reset when it drops white space at the start of a block. `TestKeepStated`, `TestKeepStatedSpans`, `TestLinesKeepEnds`; `TestRandomPairs` and `TestShownText` (and `FuzzPairs` and `FuzzShown`) build one case in five with `KeepStated`, half of them with `KeepIndent`, drawn from the seed and not from the random source, so that the other seeds give the cases they gave: the two ways of appending give the same, the blocks are valid with no style or link over white space at an end, and taking the spans with display reasons out gives the text shown.

## v0.7.1 (schema 0.4)

- **New `xmlscan.Options.DeepNames`: elements nested deeper than `MaxDepth` given as tokens with their names, in memory that does not grow with their depth** (README, "The XML scanner's options"). With `FlattenDeep` such elements are read as part of their ancestor: their tags are passed over and their text kept, so a reader that takes text only inside elements of its own (a Word `w:t` in its run, in its paragraph, in a table cell) lost the text of everything nested past the bound. go-fast-ooxml lost 14,493 of the 15,000 words of Apache POI's `deep-table-cell.docx` (5,000 tables, each in a cell of the one before, nested 15,005 deep). With `DeepNames` each element past the bound is a Start and an End token with its name, attributes and text, at its depth: `Depth` counts it (the elements open past the bound are counted, not kept). Not kept on the scanner's stack, its end tag is counted, not matched: an end tag past the bound closes the innermost element open there whatever its name, and its End token has the name it writes. Prefixes past the bound are resolved with the namespace declarations in force at the bound; one not declared there is an error without `Recover`, as for any element, and a namespace not known with it. A namespace declaration past the bound is not read, as there is no room to keep it: it is counted in the new `Stats.DeepBindings`, and the element that makes it, and every element and prefixed attribute inside it, is in `SpaceUnknown` (its URI empty) until it ends. With `Recover`, an element left open past the bound at the end of the input is closed by an End token with no name. Each element past the bound is counted in the new `Stats.DeepNamed` (not `Flattened`); both new counts are cuts (`Cuts`, `AddCuts`, `MostCuts`, `CutMessage`: "N elements nested too deep read without their end tags matched to their start tags", "N namespace declarations of elements nested too deep not read"). `DeepNames` implies `FlattenDeep`; input nested no deeper than `MaxDepth` reads the same with it as without it, and a scanner without it reads as before. `Skip` and `AppendText` go by `Depth`, so they pass over an element past the bound, or one with such elements inside, to its end. The option is additive: nothing changes for a caller that does not set it.
  - Tests: `TestDeepNamesUnderLimit`, `TestDeepNamesAsUnbounded` (Word-like tables nested 40 deep, and other shapes, read with bounds of 2 to 50 give the tokens, names, namespaces, attributes and depths a scan with no bound gives, every way the input comes in, with spans and without), `TestDeepNamesSpans`, `TestDeepNamesReadsOn` (a paragraph in 600 elements), `TestDeepNamesEndNotMatched`, `TestDeepNamesNamespaces`, `TestDeepNamesCutOff`, `TestDeepNamesStillStrict`, `TestDeepNamesSkip`, `TestDeepNamesEmptyElement`, `TestDeepNamesTagsCut`, `TestDeepNamesBomb` (a million deep: every element a token, the stack no larger than the bound). New `FuzzDeepNames` (in CI and the nightly list): input no deeper than `MaxDepth` reads the same with it as without it, with and without `Recover`, and where it and a scan with no bound both end without error and no namespace is declared past the bound, they read the same tokens, names, namespaces, attributes and depths and count the same but for `DeepNamed`. `FuzzMalformed` also reads with `DeepNames` (small bounds with `Markup` and `Spans`, and with `Recover`) the same however the input comes in. `TestStatsCutCounts` takes in the two new counts.
  - Cost without the option, output the same: 0.10% more instructions in reading go-fast-ooxml's 3,356 Word development files (20.079 billion against 20.059 billion with v0.7.0), 0.15% in reading its 3,386 other development files, spreadsheets, presentations and drawings (82.379 billion against 82.259 billion); the least of five readings of each file, one thread, the collector off. It comes from `Depth`, which adds a count of the elements open past the bound, 0 without `DeepNames`, to the length of the stack. The code for elements past the bound is kept off the path every start tag and every End token takes (the first version of this change, with it on that path, cost 0.84%).

## v0.7.0 (schema 0.4)

- **`Location.Chars` and `CharsLength` are `uint32`, not `int64`, so that a `Block` is 248 bytes again on a 64-bit system, not 256** (README, The model, `Loc`, and JSON; `TestModelLayout`). Since Go 1.22 an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, and append asks for the elements and the header together before rounding up to a class. With 256-byte blocks, every array of a `[]Block` grown by append from 3 blocks up spilled into the next class: growing a slice to 8, 64 and 100 blocks one append at a time allocates 4,224, 37,632 and 78,600 bytes in all, where 248-byte blocks take 3,840, 32,512 and 65,280, 10 to 20 percent less (v0.6.4 had 248 bytes; v0.6.5's `PageLabel` made 264 and v0.6.6's order of the fields 256). A character position of a Word 97-2003 document, what the two fields hold, is 32 bits in the file (its piece table), so `uint32` holds every position a file can state; two of them take the word that eight bytes less needed. A `Location` is 144 bytes, not 152. `Validate` no longer checks them for a negative value, which they cannot hold (`TestValidateNewPlaces` keeps its other cases). The JSON is unchanged: the same keys with the same values, the schema stays 0.4. Only go-fast-msbin sets the fields: at re-pin it converts the positions it keeps as `int64` (13 places, all in its Word reader); no other library and not the umbrella command names them.
  - Measured with every library at its main branch in a workspace, against the same with v0.6.6 (go-fast-msbin with those conversions, against its main branch), reading each file through the umbrella's `Extractor` with one worker, the collector held off up to 3 GiB, the least of six readings: allocated over the shared development corpus (10,313 files) 1.25 percent less (XML 1.39, OpenDocument 2.19, Office 5.65, RTF 1.05, mail 0.68 percent less; HTML 0.21 and its 15 PDF files 0.87 percent more, where the files that changed most changed by a pooled buffer and one allocation), go-fast-msbin's development set (2,013) 0.44 percent less, go-fast-pdf's tune set (1,089) 1.08 percent less, go-fast-ooxml's corpus (788) 0.03 percent less; allocations the same to 0.08 percent; user-space instructions 0.002 to 0.075 percent fewer, within the spread between two rounds of the same build (up to 0.05 percent). go-fast-msbin's `TestAllocationBudgets` reading of `large.ppt` (1,500 slides) allocates 53,512,760 bytes where it allocated 55,240,760, as with v0.6.4 (53.53 MB), back under its budget of 52 MiB; its `large.doc` allocates 82,013,768 bytes where it allocated 76,083,272, still under its budget of 80 MiB: its body is one `[]Block` of 30,810 blocks, which with 248-byte blocks reaches a capacity of 29,894 and grows once more, to 37,590, where with 256-byte blocks it reached 31,456. Such a step falls on some counts either way: of the counts from 1,000 to 1,000,000, a slice grown one append at a time costs more with 248-byte blocks for a fifth to a quarter, and 2 to 3 percent less on average. go-fast-ooxml's `TestAllocationBudgets`: one more slide 7,440 bytes where it was 7,568, one more paragraph 747 where it was 763, the allocations the same.
  - What the commands write is unchanged: the umbrella command built so, against the same with v0.6.6, over the shared development corpus (10,313 files), go-fast-ooxml's corpus (788), go-fast-msbin's development set (2,013), go-fast-pdf's tune set (1,089) and its own corpus (the 33 files of 39 present), in JSON, JSON with `-spans`, and Markdown and text with `-loc-markers`: byte for byte the same, exit statuses and messages too (but for the time taken); the held-out files (3,414 of the shared corpus, 515 of go-fast-msbin, 561 of go-fast-pdf) by hash, all the same.
  - `TestModelLayout` now holds a `Block` to 248 bytes or less, with the reason in its comment, and `Location` to 144. New `TestCharsFull`: the largest position is written, read back and accepted by `Validate`. The tests' filler of the model fills a `uint32` from the same bytes as it filled an `int64`. `FuzzJSONMatchesEncodingJSON` and `FuzzDocumentJSON` run for 10 minutes each (4.1 and 76.4 million inputs) with nothing found.
  - This changes the type of two exported fields: code that sets them from an `int64` needs a conversion, so the API check counts it an incompatible change (`gorelease` against v0.6.6 suggests v0.7.0), for which the release that has it must raise the minor version.
- **New `Options.UnusedMasters` and flag `-unused-masters`: the masters, layouts and master pages of a presentation that no slide or page uses are read only when asked** (README, The model, "Data the file stores and never shows", and Commands; `AddUnusedMastersFlag`). v0.6.6 added the stored kind `master` for their content. No slide shows it, and reading it costs time: in go-fast-ooxml, 28 percent more instructions over the development .pptx files. go-fast-ooxml, go-fast-msbin and go-fast-odf read it under this one option, off by default, so that a .pptx, a .ppt and an .odp of the same presentation give the same output (Andrew's decision, 2026-12-11). The option is passed down to embedded documents, as `Spans` is. `AddUnusedMastersFlag` defines the flag the commands that read presentations share, as `AddKeyFlag` defines `-key`; its help says that Markdown and text show such content with `-stored` or `-stored=master`. The README's entry for `master` and its row for pptx, ppt and odp say that it is given only with the option. `TestUnusedMastersFlag`, `TestUnusedMastersOffByDefault`.
- The schema stays 0.4: no field of the document is added or removed, and none changes meaning; the JSON of a document is the same.

## v0.6.6 (schema 0.4)

- **New stored kind `master`: the content of a presentation's master, layout or master page that no slide or page uses** (README, The model, "Data the file stores and never shows"; `StoredMaster`). A template's masters and layouts, and those a presentation keeps that none of its slides uses, hold text, pictures and tables a person sees in the program's master view, and the libraries read them nowhere. They now go in the stored part, as a slide that used them would be given them, with the master's or layout's name in `name`; the actions of their shapes are there as `macro`. `StoredKindNames()` lists it, so `Validate` accepts it and `-stored=master` selects it. `TestStoredMaster`. Andrew's decision on A15 (2026-12-11).
- **Documentation: what a master puts on a slide is the slide's** (README, "How each format maps", the pptx, ppt and odp row; "What the file declares", `hidden`; the stored-data paragraph). One rule for go-fast-ooxml, go-fast-msbin and go-fast-odf (A15): a master's and layout's own text, pictures and tables, and the actions of those shapes, are given on every slide that uses them, each block with its box on the slide and its place in the master; what the slide switches off is given with `hidden`; a slide-number field shows the slide's number; an action is counted once; the notes master's content follows each notes page and the handout master's comes once after the first slide; placeholders' prompt text is not given; nothing of a master a slide uses is in the stored part.
- **Documentation.** README, "How each format maps": the epub and html rows name `Loc.PageLabel`, which go-fast-html fills from an EPUB's page list and the page-break markers of EPUB chapters and HTML pages (go-fast-html #112), and the pdf row names it too: go-fast-pdf gives a labelled page's label on every block, table row and attached file of the page, and still as the part's `Name` where the label is not the page's number (go-fast-pdf #182). The doc of `Location.PageLabel` and the README's `Loc` paragraph said that a format with a part per page gives the label as the part's `Name`, "not here" (v0.6.5); they now say it gives it on every place on a labelled page, and that the part's `Name` may give it too. No code changes.
- **`Block`, `Span` and `Part` take less memory: their fields are declared in the order that leaves the least padding** (README, JSON). On a 64-bit system a `Block` is 256 bytes, not 264 (and a block allocated alone takes the allocator's class of 256 bytes, not 288), a `Span` 56, not 64, and a `Part` 112, not 120. The fields of one or two bytes are now together: `Kind`, `Level`, `Origin`, `Display`, `Continued` and `Ordered` first in a block, `Kind` and `Display` first in a part, `Style` with `Display` last in a span. The other types of the model were already as small as their fields allow (`Location` 152 bytes, `Table` 152); `CellDetail`, `Warning`, `DisplayCells` and `Metadata` keep padding that no order removes. Fields are named as before, so code that names them is unchanged; a composite literal that does not name them no longer compiles (there is none in the series, nor in the umbrella command).
  - **The JSON is the same bytes.** `AppendJSON` and `JSONWriter`, and so the commands of the series, write the keys in the order of the schema, the order of the fields up to v0.6.5. `encoding/json` writes keys in the order of the fields: `json.Marshal` of a document now gives the keys of each part, block and span in another order, with the same values (`"kind":"paragraph","origin":"inferred","text":"..."` where `AppendJSON` writes `"kind":"paragraph","text":"...","origin":"inferred"`). A program that compares `json.Marshal`'s output with `AppendJSON`'s, or keeps digests of `json.Marshal`'s, sees the change; one that reads the JSON as JSON does not. The doc of `AppendJSON` and the README say so.
  - Measured with every library at its main branch and this change in a workspace, against the same with go-fast-core's main branch, reading each file with one worker in one process (the bytes and allocations of one reading, the least of three; the instructions of one reading, the least of five, with the collector off, the least of three rounds): go-fast-ooxml's `TestAllocationBudgets`, one more slide 7,567 to 7,570 bytes where it was 7,600 to 7,603 (five runs each, 77 allocations both), one more paragraph 763 bytes where it was 780; allocated over go-fast-pdf's tune set (every fourth file, 273) 0.03 percent less, the HTML, Markdown, JSON, YAML and EPUB files of the shared development corpus (279) 0.30 percent less, go-fast-msbin's development set (2,013 files) 0.30 percent less (9.9 MB of 3.34 GB), go-fast-ooxml's corpus (788) 0.19 percent less, a twentieth of the XML of the shared development corpus (467) 1.2 percent less; allocations the same to 0.001 percent; instructions 0.005 to 0.03 percent fewer on each, within noise.
  - What the commands write is unchanged: the umbrella command built with every library's main branch and this change, against the same with go-fast-core's main branch, over the shared development corpus (10,313 files), go-fast-ooxml's corpus (788), go-fast-msbin's development set (2,013) and go-fast-pdf's tune set (1,089) and its own corpus (the 33 files of 39 present), in JSON, JSON with `-spans`, Markdown and text: byte for byte the same, exit statuses and messages too; the held-out files (3,414 of the shared corpus, 515 of go-fast-msbin, 561 of go-fast-pdf) by hash, all the same. go-fast-ooxml's and go-fast-msbin's own commands, which write a part at a time, in JSON with and without `-spans` over their corpora: the same.
  - New `TestModelLayout`: each type of the model is as small as its fields allow, on every architecture (the size of its fields, rounded up to its alignment), and on 64-bit systems `Block`, `Span`, `Part` and `Location` have the sizes above. The tests that compare the writer with `encoding/json` (`TestJSONMatchesEncodingJSON`, `TestJSONEdgeCases`, `TestJSONDepth`, `FuzzJSONMatchesEncodingJSON` and the others) now compare it with `encoding/json`'s JSON of mirrors of `Document`, `Part`, `Block` and `Span` declared in the order of the schema; new `TestJSONMirror` holds each mirror to the fields, tags and types of the type it mirrors, and a copy through the mirrors and back to the value it was made from. The documents those tests make from bytes are filled in the order of the schema, so the same bytes make the same document as before. `FuzzJSONMatchesEncodingJSON` and `FuzzDocumentJSON` run for 10 minutes each (4.1 and 73.2 million inputs) with nothing found.
- The schema stays 0.4: no field is added or removed, and none changes meaning.

## v0.6.5 (schema 0.4)

- **`inflate.Decompressor`: a pooled buffer too small for a member is dropped, not given back to the pool in front of the larger ones.** It was given back before the larger buffer was made, so it was the one the pool gave next: once a small buffer was first in the pool (as after other files and a collection), every member larger than it had a buffer made for it, and the pool kept each of those, unused, until a collection. Reading go-fast-ooxml's generated `large.pptx` then made 3,010 more allocations and 2 MB more (a buffer for each of 3,010 parts), which put its `TestLargeFileBudgets` over its ceiling of 24 MB in 32 of 200 runs (23 MB in 122, 24 MB in 46). The buffer made for the member now takes the small one's place when the member is closed, so the pool holds as many buffers as members are open at once, each as large as the largest member it has served (at most 4 MiB, as before). With this change: 23 MB in all of 200 runs, and in 180 more with the collector at 25, 50 and 200 percent on 2, 4 and 1 processors; its `TestAllocationBudgets`, which also went over in 3 of 60 runs at the default setting, did not in 60. What is read is unchanged (go-fast-ooxml's JSON over its corpus and soak files and the shared development corpus's Office files, 7,709 files, and the 12 held-out Office files by hash: byte for byte the same, exit statuses too); instructions for one reading of `large.docx`, `large.xlsx` and `large.pptx` (one worker, no collection, least of 5 in each of 3 rounds): +0.03, -0.002 and -0.17 percent. `TestDecompressorBufferNotStuck` (a member of 256 KiB read 20 times after a small one: 5.4 MB allocated before, 276 KB now, the one buffer for it).
- **New `Location.PageLabel` (JSON `page_label`): the page the file says a block is on, by the label a reader cites it by** (README, The model, `Loc`). Books are cited by their printed page ("p. xii"), which `Page`, a count of the pages of the file's own last layout, cannot hold. An e-book states such pages with its page-break markers and page list; go-fast-html reads them into this field. It is given only where the file states it, as the file writes it, and never numbered by an extractor; a block may have `Page`, `PageLabel` or both. A format with a part per page still gives a page's label as the part's `Name` (go-fast-pdf's page labels), not on each block. The JSON writes `page_label` after `page`, left out when empty; `LocMarkers` writes it under that name in its place (`[loc chapter 2 page_label=xii offset=120 length=310]`, quoted where it has a space), and `-loc-markers`' help names it. `Validate` checks it as text to be read: valid UTF-8, no control character, no ligature. `TestPageLabel` (the JSON, a round trip, a control character in a block's and in a row's label refused), `TestLocMarkers` (a block with a page and a label, and a label with a space), `TestValidateLigaturesEverywhere` (a ligature in a label refused); `TestJSONMatchesEncodingJSON` fills the new field with the rest.
- The schema stays 0.4: a field is added, and none is removed or changes its meaning (README, Schema evolution).

## v0.6.4 (schema 0.4)

- **`opc`: a document type declaration in the table of content types or a relationships part is passed over, and the part is read on after it** (README, XML scanner, "A document type declaration that declares anything"). The package read its own parts without `Markup`, and the scanner stopped at a declaration with an internal subset, one inside the root element or a second one (`xmlscan.ErrDTD`): such a declaration in `[Content_Types].xml` stopped `Open` (`ErrDamaged`), so the file was not read at all (an archive recovered by `ziprecover` was opened with what the table said before it), and one in a relationships part stopped `Rels` and `RelsWith` (`ErrDamaged`, with the relationships before it). A part the scanner stops at so (now only at the first declaration, before the root element, with an internal subset: one out of place the scanner passes over itself, below) is now read again from its start with `Markup`, where the declaration is a token passed over as a comment is: nothing it declares is read or acted on, no entity is expanded but the five of XML and nothing is fetched. A reference to an entity it declares is kept as written (`&e;`) and counted as one to an entity not declared (`RuleEntity`), and one out of place as such (`RuleDoctype`), in `Package.Malformed`. The declarations with an internal subset are counted in the new `Package.Doctypes`, each part once however often it is read, and given part by part to a function set with the new `Package.SetDoctypesFunc`, as `SetMalformedFunc` gives what breaks a rule of XML; a reader reports a count that is not zero with `input.repaired` at severity `warning`, in the words of the new `xmlscan.InternalSubsetMessage` (`1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared`, the words go-fast-pdf uses for the metadata packet and XPS parts). What the reading that stopped was charged is given back to the decompression budget (`opc.Charged`, below).
  - Every other part is read as before, by the same reading: the package reads with `Markup` only a part the scanner stopped at without it. Read with `Markup` throughout (with the `xmlscan` change below), every part with no declaration reads the same, and so does every part whose declaration is written as XML requires; but a declaration that is not (`RuleDoctypeSyntax`) has its end found otherwise, by the grammar of declarations: of the readings of the seeds, the fuzz corpora and the packages of the shared development corpus and of go-fast-ooxml's corpus, whole and a byte at a time, 1,362 of the 3,592 of a part with a declaration the scanner read past would read otherwise, and 42 of them would stop a part that was read. The package therefore keeps reading twice, and the cost of a part without a declaration is unchanged.
  - New `xmlscan.InternalSubset`, which tells a declaration with an internal subset from the text of its `Doctype` token as the scanner tells one without `Markup`, and `xmlscan.InternalSubsetMessage`.
  - **New `opc.Charged(c io.Closer) int64`**: what a reading of a part has taken from its package's decompression budget so far, for a reader that `Open`, `OpenPart` or `Chunks` returned or a closer that `Scan`, `ScanPart` or `ScanChunks` returned (0 for anything else), counting in full a read or a chunk the budget had no room for all of, so that `Refund(Charged(c))` puts the budget back as it was before the reading. `Chunks` charges a chunk of 256 KiB when the scanner takes it, so a reader outside core could not know what a reading that stopped had been charged; go-fast-ooxml, reading its own parts again with `Markup` after `ErrDTD`, gives it back so. The package gives back its own parts the same way. `TestCharged`: every kind of reader and closer, ahead and not, a large part and a small one, read whole, stopped inside a chunk and stopped by the budget: `Charged` is what the budget lost, and `Refund` puts it back.
  - `TestDoctype` (a declaration with an internal subset before the root element of the table and of a relationships part, with an entity it declares used after it in an attribute that is read; the budget given back) and `TestDoctypeOutOfPlace` (inside the root element, with and without a subset, and a second one) fail before the change; `TestDoctypeDeclaringNothing`, `TestSetDoctypesFunc`. `TestOwnPartsReadAsBefore` holds that every part the scanner did not stop at is read as before, whole and a byte at a time: the defaults and overrides, the relationships, the error, every count of the scanner, what the package counts and the budget left; over the seeds and the fuzz corpora of `opc` and `xmlscan` (and those `GOFAST_FUZZ_CORPORA` names: over the 23,892 inputs of the fuzz corpora `go test -fuzz` keeps for `xmlscan` and `opc`, 21,555 read as before and 2,337 stopped at a declaration before), and `TestOwnPartsReadAsBeforeCorpus` over the zip archives of a corpus (`GOFAST_CORPUS`): the shared development corpus (29 archives, 588 parts, all read as before) and go-fast-ooxml's corpus (6,571 archives, 47,349 parts; 47,348 read as before, and the table of content types of one, a test file of Apache POI with a declaration of nested entities, stopped `Open` before and is read now, its entities not expanded). Read through the public API against v0.6.3, what the package reads of every file of the shared corpus is the same (10,313 development files, 185 packages; the 3,414 held-out files, 78 packages, by the hashes of what is read). New fuzz targets `FuzzOwnParts` (the same over what the fuzzer makes, and no declaration stops a part) and `FuzzOpen` (a package from any bytes, its relationships read twice, counted once), each run for 5.5 minutes (8.3 and 22.8 million inputs) with nothing found. Opening the 777 packages of go-fast-ooxml's corpus and reading the relationships of every part takes 0.07 to 0.11 percent more instructions than with v0.6.3 (the least of 15 rounds, three times each way).
- **`xmlscan`: with `Markup`, a quoted literal of a document type declaration that holds a `<` is read to its closing quote, as the grammar reads it** (README, XML scanner, "A document type declaration that declares anything"). Outside the internal subset, the scanner with `Markup` took a `<` in a system or public identifier for the sign of a quote left open (a repair kept from go-fast-xml, for `<!DOCTYPE r SYSTEM "a.dtd><r>`) and ended the declaration before it, or at a `>` in the literal before it: a declaration XML allows, `<!DOCTYPE x SYSTEM "a<b>">` or a public identifier followed by a system identifier with a `<`, was cut, counted as a repair, and the rest of it read as markup, which mostly stopped the part with an error. go-fast-pdf reads the metadata packet, XFA forms (#171) and every part of an XPS document (#173) with `Markup`, and reads such a declaration right once it pins this version. Such a literal is now read to its closing quote when what follows the quote is what the grammar allows after a literal: a `>`, a `[`, or white space and then one of those or another quote. Otherwise, or where the input ends inside it, the quote is taken to be left open as before, and what follows the declaration is read the same. What decides it must be in view; where the window is full at the token limit first (D7's cut), the literal is read to its closing quote, the same whole, through a reader or in pieces of any size.
  - Audited for the same mistake, every case of the declaration's grammar, with `Markup` and without, whole and in pieces, and with the token limit anywhere in the declaration: without `Markup` every literal was already read to its closing quote, and with it every literal in the internal subset (an entity's value or identifiers, an attribute's default, a notation's identifiers) and every comment and processing instruction there. A literal outside the subset continued past the window, where the declaration is cut at the token limit, was ended at its first `<`, and is now read to its quote.
  - `TestDoctypeLiterals`: 20 declarations whose system or public identifiers, whose internal subset's literals, comments and processing instructions hold `<`, `>`, `[`, `]` and the other quote, each read with `Markup` and (those that declare nothing) without, whole and through readers of 1, 2, 3, 7, 16, 64 and 4096 bytes, and with the token limit at every byte of the declaration, where the declaration is cut and what follows it read the same every way. The 12 with such a literal outside the internal subset fail on v0.6.3. `TestDoctypeQuoteLeftOpen` (the repair kept: five quotes left open, every way) and `TestDoctypeLiteralLongerThanTheLimit` (fails on v0.6.3); `opc`'s `TestDoctypeLiteralWithLessThan` now also reads such a declaration with an internal subset, which stopped `Open` before. The declarations are seeds of `FuzzMalformed` and `FuzzTokenCut`, run for 5.5 minutes each (4.4 and 34.7 million inputs) with nothing found.
  - Against v0.6.3, each input read under six sets of options (none, `Recover`, `Markup`, all three with `Spans`, `Markup` with a token limit of 64, and with `Recover` and a limit of 4096): of the 24,280 inputs of the fuzz corpora of `xmlscan` and `opc`, 844 hold a declaration with a literal outside its internal subset that holds a `<` or is not closed, 539 of them read otherwise, and no other input does; the 11,772 XML inputs of the shared development corpus, the 17,634 XML parts of go-fast-ooxml's corpus and the 3,664 of the held-out files (by the hashes of what is read) read the same.
- **`xmlscan`: without `Markup`, a document type declaration out of place is passed over and the scan reads on** (README, XML scanner, "A document type declaration that declares anything"). Up to v0.6.3, one inside or after the root element, or after another, stopped the scan (`ErrDTD`), and a reader that reads a part as a stream had to read it again with `Markup`. It is now read to its end by the grammar of declarations, as with `Markup` (and, longer than `MaxTokenBytes`, passed over to its end as with `Markup`, counted in `DoctypesCut`), counted in `Malformed` (`RuleDoctype`, with what else it breaks, as with `Markup`) and, when it has an internal subset, in the new `Stats.InternalSubsets`, which `InternalSubsetMessage` words; nothing it declares is read, and a reference to an entity it declares is kept as written and counted as one to an entity not declared (`RuleEntity`). The first declaration, before the root element, with an internal subset, is still `ErrDTD`: passing it over would be as simple, but every reader takes `ErrDTD` today as the sign to read again with `Markup` or to report the part, and one that did neither would then read on with references to entities the subset declares kept as written, its count in `InternalSubsets` the only sign; that change of meaning is left to a decision of its own. `ErrDTD`'s message now says only what it is (`xmlscan: a document type declaration with an internal subset is not accepted`). `opc` adds the scanner's count to `Package.Doctypes`, and reads a part with a declaration out of place once, without `Markup`; what it reads of such a part is the same as before (over the 25,029 inputs of the fuzz corpora and seeds, read whole and a byte at a time, the 25 that read otherwise from the change before this one are all declarations with a `<` in a literal, above).
  - `TestDoctypeOutOfPlaceWithoutMarkup`: 12 documents with declarations out of place (a second one in the prolog, inside and after the root element, with and without an internal subset whose literals, comments and processing instructions hold `]>`, a quote left open, two in one element, and two that run to the end of the input), each read without `Markup`, with and without `Recover`, whole and through readers of 1, 2, 3, 7, 16, 64 and 4096 bytes, and with the token limit at every byte of the document: the tokens, error and every count are those of a reading with `Markup` that passes over the `Doctype` tokens, but for `InternalSubsets`, which is as many as have a subset. All 12 fail on v0.6.3. `TestMalformed`'s three cases of a declaration out of place that was `ErrDTD` are now read on (there and in this test), and `TestTokenCut` has the new message. The documents are seeds of `FuzzMalformed` and `FuzzTokenCut` (whose seeds are now read with and without `Markup` and `Recover`), run for 5.5 minutes each with the change (3.8 and 30.5 million inputs), and `FuzzOwnParts` and `FuzzOpen` (7.2 and 19.7 million) with nothing found.
  - Against v0.6.3, with both `xmlscan` changes, each input read under the six sets of options above: of the 25,030 inputs of the fuzz corpora, 1,656 hold a declaration out of place or one with a `<` in a literal outside its internal subset, 1,233 of them read otherwise, and no other input does; of the 11,772 XML inputs of the shared development corpus, 20 read otherwise, each one with a declaration out of place that stopped the scan without `Markup` before and is read on now (with `Recover`, and in one without it too); of the 3,664 of the held-out files, 7 read otherwise, all of them holding such a declaration (by the hashes of what is read); the 17,634 XML parts of go-fast-ooxml's corpus read the same.
- The documents' JSON and schema (0.4) are unchanged.

## v0.6.3 (schema 0.4)

- **`xmlscan`: a construct longer than `MaxTokenBytes` is cut there, counted, and the scan reads on** (README, XML scanner, the options and "What the bounds cut is reported"). Andrew's decision D7 (2026-12-09). Up to v0.6.2 a start tag, an end tag, a processing instruction, a document type declaration read without `Markup`, or a character reference larger than the token limit (16 MiB by default) ended the scan with `ErrTokenTooLarge`, and all that followed it was lost: in a file with one attribute of 20 MiB (an SVG image whose `href` holds a `data:` address, a Word paragraph, a paragraph of a flat ODF text) the text after it was not read. Each is now cut at the limit, the same whichever way the input comes in, with nothing longer than the limit held in memory:
  - A start tag keeps its name and attributes as far as the limit holds them, white space between them taken as one byte; a value that does not fit, or is longer than `MaxValueBytes`, is cut where a character starts and not inside a reference (one without quotes, with `Recover`, cut to nothing is left out with its name); the attributes after it are kept as far as there is room, and the rest of the tag is passed over to its `>` by the grammar of tags, not read. The Start token spans the whole tag. Without `Recover`, an error in the syntax of the part passed over still ends the scan with `ErrSyntax`, as without the limit. With `Recover`, a value in quotes that a `<` ends ends at its first `>`, as without the limit, but the text between that `>` and the `<` is passed over with the tag. A tag longer than the limit only for its white space reads as it does when it fits, and is not counted.
  - An end tag whose name runs past the limit is matched to its start tag by its first `MaxNameKept` bytes and its length.
  - A processing instruction: its PI token (with `Markup`) holds what is in its first `MaxTokenBytes` bytes, to a character's start, and the rest is passed over to its `?>`.
  - A document type declaration without `Markup` is passed over to its end as one that fits is (an internal subset is still `ErrDTD`); with `Markup` it is cut as v0.6.2 cut it.
  - A character reference longer than the limit (written with that many digits), and, with a limit below `MaxEntityName`, an entity reference that does not fit, is kept as written, as text.
  - A tag that the end of the input cuts short is left out, counted as a cut and a repair.

  New counts `Stats.TagsCut`, `PIsCut` and `RefsCut`; `DoctypesCut` now counts declarations cut without `Markup` too. `Cuts` adds them up and `CutMessage` words them for `limit.exceeded` ("1 tag longer than the token limit cut", "1 processing instruction cut to the token limit", "1 reference longer than the token limit kept as written"). A value cut where its tag is longer than the limit is counted with the tag, not in `ValuesCut`. `ErrTokenTooLarge` and `ErrReferenceTooLarge` are no longer returned; they are kept so that code testing for them compiles. `MinTokenBytes` (16): a smaller `MaxTokenBytes` is taken as 16. Tests whose expectations follow the new rule: `TestReadTheSameEveryWay` (its cases "past the limit" read on, one cut counted, where they ended with `ErrTokenTooLarge`), `TestLimits` ("giant attribute"), `TestXMLTokenTooLarge`. New: `TestTokenCut` (each construct, with and without `Recover` and `Markup`, every way the input comes in; each case but the document type declaration with `Markup` ended the scan on v0.6.2), `TestTokenCutSpans`, `TestTokenCutSameAsWithout`, `TestTokenCutSkip`, `TestTokenCutReaderError`, `TestTokenCutFound`, `TestTokenCutMessage`, `TestTokenCutMemory` (a value of 200 MiB from a reader and from memory, with limits of 4 and 16 MiB, under `limittest`'s heap ceiling: the peak is at most three times the limit, 48 MiB for 16 MiB, whatever the value's length), and the fuzz target `FuzzTokenCut` (a small limit against none, from memory and from a reader), now in the nightly list. `FuzzMalformed` also reads with limits of 16, 20 and 27 bytes, so that constructs longer than the limit are met in most inputs.

  What has no construct longer than the limit reads as before, tokens and every count. Against v0.6.2, over the 14,027 inputs of the fuzz corpora and the 35,899 XML parts of the 13,543 corpus files that hold XML, each read under four sets of options (none, `Recover`, `Markup`, all three with `Spans`) eight ways (whole, through a reader, 3 bytes at a time into a small window, with limits of 64 and 16 bytes, and cut by a reader's error at a quarter, half and three quarters): every reading of a corpus part that v0.6.2 did not end with `ErrTokenTooLarge` is the same (867,434 readings); of the fuzz inputs, all but 454 readings of 138 inputs with bytes that continue no character in a comment, which the next entry explains (handed out in other pieces, the same text; or read further before a reader's error). Every reading that the limit changes without counting a cut (3,053 fuzz readings, 44 of corpus parts) reads as without the limit. The corpus parts reach the limit only in the readings with limits of 64 and 16 bytes. Cost, in instructions against v0.6.2 (GOMAXPROCS=2), reading go-fast-ooxml's large.docx, large.xlsx and large.pptx and a batch of 17,493 parts of corpus files (295 MB): +0.21, +0.06, +0.07 and −0.02 percent.
- **`xmlscan`: a comment or CDATA section with a run of bytes that continue no character is read** (with the above). Its content is handed out in pieces, each cut where a character starts: a piece went back from its end over any number of bytes that continue a character, and past the white space it had been cut after, so a run of such bytes as long as `MaxChunk`, or a window full of them after a line break, ended the scan with `ErrTokenTooLarge`. A piece now goes back only to the start of a character the cut would split, one that runs past the cut: a byte that continues no character, or starts none, splits nothing. In input that comes in pieces, such content may be handed out in other pieces than before, the same text, and what comes before a reader's error is read up to it, as v0.6.2 has it, where it stopped at the start of the run.
- **`xmlscan.Stats.AddCuts` and `MostCuts`.** A reader that gathers what the bounds of several scanners cut adds their counts (`AddCuts`), or keeps the larger of each for a stream read twice (`MostCuts`), so that a count added in a later version is gathered too. go-fast-ooxml (`internal/opc/replaced.go`), go-fast-odf (`odpkg.NoteCuts`, `Cuts`) and go-fast-pdf (XPS `addCuts`, the XMP bounds in `stored.go`) copy the counts one by one, and until they re-pin and use these, the new counts are not reported there. `TestStatsCutCounts` checks that `Cuts`, `AddCuts` and `MostCuts` take in every count of `Stats` that is a cut.

## v0.6.2 (schema 0.4)

- **`xmlscan.Stats.DoctypesCut`: a document type declaration cut at the token limit is a cut** (README, XML scanner, the options and "What the bounds cut is reported"). With `Markup`, a declaration that did not end in its first `MaxTokenBytes` bytes was ended there and counted in `Repairs`, and the rest of it was read as text: a false `RuleTextOutside`, its characters counted, and elements read from inside a literal or a comment of its internal subset; one with nothing open at the bound ended the scan with `ErrTokenTooLarge` instead. Each is now cut there: the Doctype token holds its first `MaxTokenBytes` bytes (to a character's start), the rest of the declaration is passed over to its end, found by the same grammar, and not read; the cut is counted in `Stats.DoctypesCut`, which `Cuts` and `CutMessage` report for `limit.exceeded` ("1 document type declaration cut to the token limit"), and what follows the declaration is read as it is without the limit. A declaration cut is not looked at for `RuleDoctypeSyntax`; the input ending inside its rest is a repair, as for a whole one. Without `Markup` a declaration larger than the limit is `ErrTokenTooLarge`, as before. `TestXMLDoctypeUnclosedCommentAtWindow` expected the old reading (the element inside the unclosed comment read, a repair counted) and now holds the new one, the same as without the limit but for the cut; `TestDoctypeCutAtTheTokenLimit`.
- **`xmlscan.RuleName` and `RuleQName`: end tags' names are counted** (README, "What breaks the rules of XML is reported"). A start tag's name that broke a rule of names (a character names may not hold) or of qualified names (two colons, a colon at an end, or a part after the colon that cannot start a name) was counted, its end tag's not. Every tag is a place where the file writes the name, so an end tag's name is now counted as a start tag's is, where end tags are matched to their element by name: the end tag of an element whose name breaks either rule, or is longer than `MaxNameKept`, is matched in `endTag`, as that of an element whose name is mended was, not compared in place, and its own name is counted there; so is that of any end tag not compared in place (white space after the name, closing nothing with `Recover`, inside an element read as part of its ancestor). The end tag of an element whose name breaks no rule, the usual case, is compared in place as before, with no test added to its path: the start tag's count marks its element for `endTag` on the path it takes already for a name beyond ASCII, and a long name where it is cut. Tests that expected one count for an element written with both tags now expect two, what the file has: the stated rule applied, not a test loosened. `TestMalformedCounted`'s case "names" counts its end tag `</a$b>` (`RuleName` 6, was 5); its cases "names with a colon out of place" (`RuleQName` 6, was 5), "element name ending with its colon" and "element name ending with its colon, declared" (2, was 1) count their end tags; `TestEndTagNames`, `TestEndTagQNames`.
- **`xmlscan`: what is read does not depend on how the input comes in** (README, XML scanner, the options). Found by `FuzzMalformed` once it compared every count and the error, with small windows, and by a differential of NewBytes against readers over the fuzz corpus:
  - Without `Recover`, a comment or a CDATA section not terminated ended the scan with `ErrSyntax` before its content was read when the content was in view whole, and after it when it came in pieces, so `RuleChar` and `InvalidUTF8` counted its characters or not, and the error gave another offset. It is now read to the end of the input every way, then `ErrSyntax` at the end.
  - `NewBytes` did not apply `MaxTokenBytes`: a tag, a processing instruction, a character reference or a document type declaration larger than it was read whole from memory, and was `ErrTokenTooLarge` from a reader. The window of input in memory is now at most `MaxTokenBytes` and slides over it as a reader's window is refilled, with nothing copied: input no larger than the limit (16 MiB by default) is in view whole as before. Input converted from another encoding has its window bounded too.
  - A construct that runs to the end of the input exactly where the window reaches `MaxTokenBytes` is read as at the end of the input, as it is from memory, not as `ErrTokenTooLarge` (the reader is asked once whether more follows).
  - Offsets of input converted from another encoding are counted from where its decoding starts, after a byte order mark: they were counted from 0, so that input all ASCII after a byte order mark of UTF-8 had offsets 3 bytes apart depending on whether it was all in view, which decides whether it is converted. The offsets of UTF-16 with a byte order mark move by its 2 bytes.

  `TestReadTheSameEveryWay`. `FuzzMalformed` now compares the tokens, the error and every count of `Stats` (not only `Malformed`, and also where the scan ends with an error) between the input read whole, through a reader, and a few bytes at a time into windows of as many bytes; with `Recover`, `Markup`, both with `Spans`, neither, and small bounds (`MaxTokenBytes`, `MaxAttrs`, `MaxValueBytes`, `MaxDepth` with `FlattenDeep`). It and `FuzzMalformedAtTheEnd` are now in the nightly list (`.github/fuzz-targets.txt`).
- **`xmlscan`: an odd last byte of UTF-16 is part of the end** (README, "At the end of the input"). At a clean end, the decoder read it as U+FFFD, a character that ended what came before it, so a reference, a comment's dashes or markup the end cut short were counted (`&#6` and a byte: `RuleCharRef`). It is now left out, and counted in `Repairs` when the scan reaches the end of the input (not where it is read, so that the count does not depend on how far ahead the input was read), and what comes before it is read as at the end, by the rule of what the end cuts short: the code unit could be any character, `;`, `-` or `>` among them. So is all the input there is when it is the start of a byte order mark or of UTF-16 without one (one byte, or `\xEF\xBB`), which was read as text. `TestMalformedCutAnywhere` now cuts its UTF-16 inputs at every byte to a clean end; `TestUTF16OddByteAtTheEnd`.
- **Tests: small windows are small.** `eachWay` and `FuzzMalformed` asked for windows of 1 to 64 bytes with `BufferSize`, and the scanner took a pooled window of 4 KiB however small the size asked for, so input shorter than that was never read in pieces. `newWindow` gives the scanner a window of the size asked for (grown to 8 bytes at most to tell the encoding), and both use it; `TestNewWindow` checks that the windows are that small and the text read in pieces.
- **`xmlscan.Stats.Malformed`: what the end of the input cuts short is not counted** (README, XML scanner, "What breaks the rules of XML is reported", "At the end of the input"). A place is counted only where the bytes read show a rule broken, whatever bytes would follow them. A character reference the end cut short (`&#23` at the end) was counted in `RuleCharRef`, a named one (`&amp`) in `RuleAmpersand`, the `-` a cut comment ends with in `RuleComment`, and a `<` or `<!-` kept as text in `RuleTextOutside`; none is now. Where a limit cut a part (go-fast-ooxml's budget reader, which ends it with `opc.ErrBudget`), well-formed XML gave a false `input.repaired` ("1 place breaks the rules of XML"), and the count depended on where the cut fell, so on the number of workers. `Repairs`, `ErrSyntax` at a clean end and `RuleNoRoot` (counted at a clean end only) are as before; the end of an entity's replacement text is not the end of the input, and what it cuts short is still counted. `TestMalformedCutAnywhere` (well-formed XML cut at every byte, whole and in pieces, to a clean end and to a reader's error, counts nothing), `TestMalformedAtTheEnd` (each rule cut at the end is not counted; the same construct complete is), `TestMalformedNoRoot`, `FuzzMalformedAtTheEnd`.
- **`xmlscan`: the bytes before a reader's error are read, however the reader divides them.** Where the error came on a read of its own, the bytes still in the window when it came were dropped, unread; they are now read to the error, as they were when the error came with them. A tag, a declaration, a comment or a CDATA section the error cuts short is not read or repaired as at a clean end (it was, where the error came with the last bytes, so what was read depended on how the reader divided its input), and a UTF-8 character the error cuts short in the middle of its bytes is left out, not read as U+FFFD and counted in `InvalidUTF8`. `TestReaderErrorAfterAFullWindow`.
- **`xmlscan`: the encoding of input of fewer than six bytes, or cut by a reader's error, is told from the bytes there are.** UTF-16 without a byte order mark is told from its first two or three bytes, so a short input is not read as UTF-8; a byte order mark or the start of a UTF-16 `<` a reader's error cuts short is not read as text.
- **`xmlscan.Stats.AttrsCut`: counted once for each attribute cut.** A start tag past `MaxAttrs`, read again from its start when the window was refilled, counted its cut attributes again (and a tag the end of the input cut short, kept as text, counted them too). It is now taken back with the tag's other counts. `TestMalformedAttrsCutOnce`.
- **`charset.Reader`: a character a reader's error cuts short is left out.** It was decoded as U+FFFD and counted in `Invalid`, as at the end of the input; after an error other than `io.EOF` the bytes of a character the error cut short are now dropped, and the error returned. `TestReaderCutByError`.
- The documents' JSON and schema (0.4) are unchanged.

## v0.6.1 (schema 0.4)

- The documents' JSON and schema (0.4) are unchanged: the new counts are said in warnings whose codes exist already (`input.active_content`, `input.external_reference`, `input.repaired`).
- **`fieldcode.Macro`: a `MACROBUTTON` field runs a macro.** A Word `MACROBUTTON` field runs the macro its instruction names when it is clicked, and `KindOf` and `KindOfNumber` gave it `Other`, so no library counted it. They now give `Macro`, a new kind, by the word or by the type number a .doc file stores (0x33, which go-fast-msbin's reading of three LibreOffice and POI test files confirms). It is not `Active`, which the libraries word as a DDE field: a library counts it in `input.active_content` as a field that runs a macro ("1 field that runs a macro; none of it is run"), the kind go-fast-odf counts a `text:execute-macro` field as, into which LibreOffice reads a `MACROBUTTON` field. Its instruction, which names the macro, is already the field's note. A library pinned to this version counts it once it handles `Macro`; until then it counts it as before, not at all. `GOTOBUTTON`, which only moves within the document, stays `Other`. `TestKindOf`, `TestKindOfNumber`, `TestKindString`.
- **`fieldcode`: DATABASE and RD fields refer outside the document.** A `DATABASE` field shows the result of a query of a database or another data source (`\d`, a file; `\c`, a connection), and an `RD` field names a file whose entries a table of contents or an index takes in. `KindOf` gave both `Other`; it now gives `External`, counted in `input.external_reference` as `INCLUDETEXT` is. `KnownNumber` lists no type number for either, so in a .doc file the first word decides, as for a field of unknown number. `TestKindOf`.
- **`fieldcode.Control`: a field that stands for an ActiveX control.** `CONTROL` and `HTMLCONTROL` fields, whose result is the control's object, were `Other`. `KindOf` and `KindOfNumber` (0x57, 0x5B) now give `Control`, which a library counts in `input.active_content` as an "ActiveX control", go-fast-rtf's kind for `\objocx`. `TestKindOf`, `TestKindOfNumber`, `TestKindString`.
- **`fieldcode.Print`: a PRINT field sends code to the printer.** A `PRINT` field sends its instruction's text to the printer when the document is printed: printer escape codes, or PostScript (`\p`), which the printer runs. `KindOf` and `KindOfNumber` (0x30) gave it `Other`; they now give `Print`, which a library counts in `input.active_content` as a "field that sends code to the printer". Its instruction, which holds the code, is already the field's note. Andrew's decision (2026-12-09). `TestKindOf`, `TestKindOfNumber`, `TestKindString`.
- **`fieldcode.Script`, `ScriptLink`, `ScriptAddress`: a HYPERLINK field whose address runs a script.** A Word `HYPERLINK` field whose address is `javascript:` or `vbscript:` runs the script when the link is followed, and was counted nowhere. `ScriptLink` reports such a field from its instruction: the address is its first argument that is not a switch or the argument of one (`\l`, `\o`, `\t`), so `HYPERLINK \l "javascript:x"`, a place in the document, is not one. `ScriptAddress` reads an address as browsers do (the WHATWG URL Standard): control characters and spaces before it passed over, tabs and line breaks in it ignored, the scheme in any case, only its start read. `Script` is the kind a library counts it as, in `input.active_content`, worded as go-fast-html words a link's `javascript:` address: "1 address that runs a script (javascript:, vbscript:)". `KindOf` and `KindOfNumber` read only the type and never give it. The address is the link's (`Span.Href`). `TestScriptAddress`, `TestScriptLink`; `FuzzType` also checks `ScriptLink`.
- **README, "Active content is `info`"**: why `input.active_content` is `info` although content left out is never `info`: what is meant to be run is read as text (the code of a macro or script into the stored part, or onto its page; a field's instruction into its note), and only running it is withheld, so nothing is left out. Code a library does not read as text (a compiled or encrypted macro, a binary OLE action, anything whose text is not given) is counted in `input.unread_content` as well, at `warning`. The `input.active_content` row now gives its severity, and the `input.unread_content` row names such code. The doc comments of `WarnInputActiveContent`, `WarnInputUnreadContent`, `Active` and `ActiveContentMessage` say the same; `Active.Stored` false no longer reads as "not read", since a field's instruction is given in its note. No code changed.
- **`xmlscan.Stats.Malformed`: XML that breaks a rule of XML the scanner reads past is counted, so that it can be reported** (README, XML scanner, "What breaks the rules of XML is reported"). Without `Recover` the scanner read past much that XML 1.0 and Namespaces in XML do not allow, keeping what is written, with no sign of it. Each such place is now counted by its rule (`Rule`, `Malformed`): an attribute value holding `<`; a character XML does not allow (a control character other than tab, line feed and carriage return, U+FFFE, U+FFFF) in text, a value, a comment, a processing instruction or a document type declaration; an attribute with no white space before it; a name holding a character names may not hold; an attribute given twice in one tag, by its name or by its namespace and local name; a name with a colon out of place (two colons, nothing before or after the colon, a local part that does not start as a name starts, a colon in a processing instruction's target or in the name of an entity or a notation); a prefix not declared, also of an attribute whose value is not read, and a namespace declaration Namespaces in XML does not allow (`xmlns:p=""`, declaring `xmlns`, binding `xml` to another namespace or another prefix to the namespace of `xml` or `xmlns`, a namespace name that is not a URI reference by RFC 3986); a comment holding `--`; `]]>` in text, however the text is cut into tokens; an end tag holding more than its name; text or a second element after the root element, and no element at all; an XML declaration not at the start, not written as one must be (version, encoding and standalone, in that order, each in quotes), or naming an encoding the input is not in, as its byte order mark or its bytes show; a document type declaration not written `<!DOCTYPE`, or not written as one must be (its syntax, not what its declarations mean). So are the references kept as written that `Stats.Repairs` counts (a `&` that starts no reference, a character reference cut short, an entity not declared), with or without `Recover`; what `Recover` repairs is counted in `Repairs`, as before, and not again here. The README's list of what is not counted now holds only what the scanner does not read (what `Skip` passes over, a value not read, a name past `MaxAttrs`), an encoding named that no mark or byte contradicts (and, with `Decoded`, any: the reader that decoded the input looks at it, as go-fast-xml does), a namespace name in `Options.Spaces`, and what is not a rule of well-formedness (what a document type declaration means, validity). `Malformed.Message()` words the counts for `input.repaired`, which a library raises at severity `warning`, once per document, the same in every library (README, Warnings); `Total`, `Add` (several streams) and `Most` (one stream read twice). `opc`: `Package.Malformed` gives what the table of content types and the relationships parts the package reads itself break, a part read twice counted once, and `Package.SetMalformedFunc` gives each part's count to a reader that opens one file as several packages. What is read does not change: the tokens, with their spans, offsets and depths, and every other count are those of main, over 2,602 inputs (the fuzz corpora and the cases of the new tests), each read whole and fed 3 and 64 bytes at a time under five sets of options, and over 19,637 parts of corpus files (428 MB) under two; but for one fix: an XML declaration longer than 1,024 bytes that names an encoding is now read to its end before the encoding is chosen, as it was when the input came whole, so that the encoding no longer depends on how the input comes in (found by `FuzzMalformed`). A usual XML declaration (`version="1.0" encoding="UTF-8" standalone="yes"` and a few more, in either quotes) is recognised whole, without being read a character at a time. Cost, against main, on a Ryzen 9 9900X with GOMAXPROCS=2, reading go-fast-ooxml's large.docx, large.xlsx and large.pptx and a batch of 19,637 parts of corpus files: in instructions +10.3, +2.4, +4.4 and +4.7 percent; in time (`BenchmarkScan`, `BenchmarkReal`, ten runs interleaved) +8.0, +6.2, +6.2 and +6.1 percent. By rule, in instructions, in the same order: an attribute given twice 0.7, 1.9, 1.3, 2.7 percent; control characters 4.6, 0, 0.3, 0; `]]>` in text 1.7, 0.6, 0.3, 0.4; a colon out of place 1.6, 0, 1.2, 0.5; the prefix of an attribute not read 0.8, 0, 0.2, 0.7; namespace declarations 0, 0, 0.1, 0.2; the XML declaration's syntax and encoding 0, 0, 0.3, 0; the document type declaration's syntax 0; the bookkeeping they share is the rest. Text is checked for UTF-8 and the characters XML does not allow in one pass, which reads most characters of three bytes without a call: with the other rules alone, the batch took 1.0 percent fewer instructions than main. No allocation per read. `TestMalformedCounted` (each rule; its tokens checked against main's, fed whole and in pieces), `TestMalformedOnce`, `TestMalformedReadOnly`, `TestMalformedUnreadPrefix`, `TestMalformedCDATAEndCut`, `TestMalformedMessage`, `TestValidChars` (the check of text says what `charset.ValidUTF8` and the rule of characters say of every sequence of up to three bytes), `TestURIRef`; `opc`: `TestMalformed`, `TestSetMalformedFunc`; `FuzzMalformed` holds that the tokens and the counts do not depend on how the input comes in.

## v0.6.0 (schema 0.4)

- **`PartWriter`: a document written a part at a time** (README, "Writing a document a part at a time"). `NewMarkdownRenderer` and `NewTextRenderer` give a `Renderer`, `NewJSONWriter` a `JSONWriter`, each opened on an `io.Writer` with the document's fields before its parts; then `WritePart` for each part, `WriteChildren`, `WriteWarnings` and `Close`. What is held is about one part, not the document: a program that reads a library's `File` a part at a time writes Markdown, text and JSON as it reads. The bytes are those of the whole document: `WriteMarkdown` and `WriteText` are now built on `Renderer` (footnotes held back across a page break, the kind of the last block and the columns of the last table, against which a continued block of the next part is joined, and the numbering of children are carried from one part to the next as before), and `JSONWriter` writes what `AppendJSON` writes, with a newline after it as a `json.Encoder` writes. go-fast-ooxml's and go-fast-msbin's commands each carry a JSON part writer of their own, which this one can replace, with Markdown and text a part at a time besides. Nothing is written before the first call; a call out of order, or after `Close`, is an error. `TestPartWriterEveryOption` (documents that carry something from part to part, under every combination of the render options and each JSON form), `TestPartWriterOrder`, `TestJSONWriterHoldsLittle`, `TestJSONWriterParts`, `TestPartWriterWriteError`; the render and JSON tests that compare every writer, and the fuzz targets, now also write each document a part at a time. Over the dev corpus (14,203 files of every format) the umbrella command's JSON, Markdown and text, with the default render options and with `-furniture -stored -part-markers -loc-markers`, are byte for byte those of v0.5.0, and so are the hashes of its output over the 4,490 held-out files.
- **README, "Reading a document a part at a time"**: the shape of a library's per-part `File` (go-fast-ooxml, go-fast-msbin): its methods, and what a caller can rely on (the parts are the document's, the stored part comes last and only with the whole document, warnings and children are complete once the parts are read); how go-fast-pdf's `File` differs (no `Part(n)`, `Source` or `Children`; `NumPages`; a limit is an error after the parts). The other libraries have none. "Deferred: Streaming" says what is now there and what is not.
- **`headercode`, new: one reader for the code of Excel's page headers and footers.** `Text` gives a header's or footer's text from its code, the same in a .xlsx sheet's `headerFooter` and a .xls sheet's Header and Footer records: the left, centre and right sections in that order with a tab between two, the fields as Excel's dialog names them (`&[Page]`, `&[Pages]`, `&[Date]` and the others), `&&` a single `&`, fonts, sizes, colours and styles left out. go-fast-ooxml and go-fast-msbin each had the same 56 lines; it is theirs, with one fix: a character beyond ASCII after `&`, or in the six bytes after `&K` (a colour), was cut, leaving bytes that are not UTF-8; it is now kept whole. Every other code reads as before (`TestTextAsReference` compares the two over the 624,805 sequences of up to four of 28 pieces that the old code read whole; `FuzzText`). `TestText`.
- **`xmlscan.Options.FlattenDeep`: XML nested too deep no longer ends the scan.** Without `Recover`, an element nested deeper than `MaxDepth` (512 by default) ended the scan with `ErrDepth`, so a reader lost everything after it: go-fast-odf gave `part.failed` and the rest of the part was lost. With `FlattenDeep` such elements are read as `Recover` reads them, as part of their ancestor (their tags passed over, their text kept), each counted in `Stats.Flattened`, which `Stats.Cuts` and `Stats.CutMessage` already report for `limit.exceeded`; the scan reads on. Nothing else of `Recover` comes with it: damaged markup still ends the scan with `ErrSyntax`, and input no deeper than `MaxDepth` is read the same, token for token, with the same counts. `TestFlattenDeepUnderLimit`, `TestFlattenDeepReadsOn` (a paragraph nested in 600 elements, and what follows it), `TestFlattenDeepAsRecover`, `TestFlattenDeepStillStrict`, `TestFlattenDeepSkip`, `TestFlattenDeepBomb` (a million deep); `FuzzFlattenDeep` holds that input no deeper than `MaxDepth` reads the same with it as without it, and that a scan with it that ends without error reads as `Recover`'s wherever `Recover` repairs nothing.
- The documents' JSON and schema (0.4) are unchanged.

## v0.5.0 (schema 0.4)

- **The module moved to `github.com/go-fast-docs/go-fast-core`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path; nothing else changed in the code. Versions up to v0.4.10 stay available under the old path, `github.com/AOShei/go-fast-core`, from the Go module proxy.
- `ReadByGofast`, the message for an embedded file the command reads, now names `github.com/go-fast-docs/go-fast`. It appears in documents' warnings, so their text changes by that path.
- The documents' JSON and schema (0.4) are unchanged.

## v0.4.10 (schema 0.4)

- **`Location.Element`**: the path of element names from the root of a markup source to the element a block was made from, as the file writes them, joined with `/` (`Publication/Texte/Paragraphe`). JSON `element`, after `anchor`; in the place lines of `-loc-markers` too. A citation of a block of XML read without a profile is its bytes (`Offset`/`Length`) and this path. go-fast-xml kept it in `Attrs["element"]`, a map for each block that cost more than the block: a 16 MiB file of 33-byte paragraphs (419,431 blocks) peaked at 356 MiB under go-fast-xml v0.14.1, and peaks at 232 MiB with the field. The field adds 16 bytes to every `Location`, in every library. Added, nothing changes meaning: the schema stays 0.4. Validation checks it as text.

## v0.4.9 (schema 0.4)

- **`limittest`, new: one rule for testing that limits hold memory**, for every library's tests (README, "Testing that limits hold memory"). `Check` reads an input that stands for at least 1,600 MiB (decompressed, repeated, expanded, declared) under a byte limit of 4 MiB and of 16 MiB, and fails if a run holds more heap than 16 times the limit and 32 MiB, returns an error or takes longer than its time; `Measure` reports a function's peak heap, allocations and time, and stops the test process past 4 GiB of heap; `Repeat` builds deflate, zlib and zip inputs of gigabytes without holding them. Each library's `TestAmplification` uses it, so that the rule is written once. `TestDeflate`, `TestZlib`, `TestZip` (the inputs decompress to what they stand for, checksums right), `TestMeasure`, `TestCheck`.

## v0.4.8 (schema 0.4)

- **An encoded word that never ends costs the way to the next space or tab, not the whole bound**: `rfc822.DecodeText` (and `Params`, through it) looked for each word's `?=` across up to `MaxWord` bytes before seeing the space or tab that already makes it no word. The search now stops at the first space or tab. The result is the same for every input (old and new compared on 2,000,000 random words, and `TestDecodeTextUnendedWords`). A header of 120,000 such words (`BenchmarkDecodeTextUnended`): 32 ms to 4.3 ms on amd64, 467 ms to 12.3 ms on 386, where `strings.Index` has no vector search; go-fast-email's `TestUnendedEncodedWords` went past its 1 s bound (1.05 s) on a slow 32-bit CI runner. Ordinary headers cost 2 to 3% more on amd64 and 4% on 386 (about 8 ns a header, the search for the space), about 0.1% of reading a message.

## v0.4.7 (schema 0.4)

- **`rfc822.Params` reads `start` past `MaxParams`**: multipart/related's `start` parameter, which names the root part (go-fast-email finds the root of a related body by it), is now in `rfc822.Used`, so it is read when it follows 64 other parameters, as `boundary` is. Before, a root named that late was not found. `TestParamsPastBound`.
- **`rfc822.ParamsRelaxed` reads on past `MaxParams`** as `Params` does, where it stopped: past 64 parameters it keeps those in `Used` (the first of a name, as before), so an MHTML file's `start` or `boundary` written that late is read (go-fast-html finds a saved page's root part by `start`). The first 64 are kept as before. `TestParamsRelaxedPastBound`.
- Documentation brought in line with the code: the README and `Block`'s table give `Marker` for paragraphs, quotes, captions, notes, headers, footers and formulas, and say where the renderers write it (a formula's number after it, since v0.4.4); `ChildPlace` says `AttrChild` is the child's number, not its path; the render flags are six; the stored part and stored blocks are rendered with `StoredKinds` too; go-fast-ooxml gives `choices` notes; `part.no_text` is info in every library; the `-loc-markers` example's `path` is one a block has; the PDF example of format-specific settings names go-fast-pdf's real ones; the doc comments of `rfc822`'s `NormalizeCharset`, `KnownCharset`, `DecodeCharset` and `DecodeCharsetDefault`, and of `charset.SniffHTML`, name their functions, and `SniffText`'s says what it recognises.

## v0.4.6 (schema 0.4)

- **`PathOK`**: whether a name taken from a file (a ZIP member, a storage or stream of a compound file, a package's part) can be given as a path (`Location.Path`, `Part.Path`, a child's `Source.Origin.Loc.Path`): valid UTF-8, not empty, with no control character. A file's names may hold anything, and `Validate` takes no control character but newline and tab in a string; libraries each checked names their own way, and some let C1 controls (U+0080 to U+009F) or U+0000 through, which fuzzing found in go-fast-msbin and go-fast-html. Each library now checks with this. `TestPathOK`; `FuzzPathOK` holds that every name it accepts is a path `Validate` takes, as a block's, a part's and a child's.
- **`Validate` checks `Part.Path` as it checks `Location.Path`**: as text, not as prose. A part's path is the file's name for its member, to be followed; a presentation-form ligature (U+FB00 to U+FB06) in it was refused as unexpanded, where expanding it would break the path (found by `FuzzPathOK`; its input is a seed). Only more documents pass.

## v0.4.5 (schema 0.4)

- **`clean.Append` copies a whole stretch of text it keeps at once**: printable ASCII as before, and now the characters of two and three bytes it leaves as they are, found together, where it copied each accented letter by itself and read each three-byte character through the general decoder. 24% faster on French (4.3 to 5.3 GB/s) and twice as fast on Japanese (0.63 to 1.24 GB/s), the same on plain English (`BenchmarkAppend`). In a whole extraction it is a small share: 0.4% less time on 5,670 French XML files of the shared corpus (go-fast-xml, one core), 0.1% on the 9,835 pages of go-fast-html's benchmark; the text byte for byte the same. Its output is the same as the character-by-character reference by construction (`TestAppendAsByRunes`, its random inputs now with every lead byte the new path checks) and by 52 million fuzz inputs (`FuzzAppendAsByRunes`, new).

## v0.4.4 (schema 0.4)

- **A formula's number is in the Markdown and text** (its `Block.Marker`, as v0.4.3 did for paragraphs): after the formula in text (`yij=xij+eij (1)`, as printed equations have it); in Markdown inside a LaTeX display as `\tag*{(1)}` (drawn at the right, as given), and for another notation, or a number holding `{`, `}` or `\`, on the line after the display. A continued piece has none of its own. **Changes Markdown and text output** where a library numbers formulas: over the shared corpus only go-fast-xml does, for 91 equations of scholarly articles (JATS). JSON unchanged. `TestFormulaMarker`.

## v0.4.3 (schema 0.4)

- **A paragraph's marker is written in front of it**, in Markdown and text, as `Block.Marker` has always said the renderers do ("It is kept out of Text, and the renderers put it back in front"): until now they did so only for headings, list items and footnotes. Any other block with text (paragraph, quote, caption, note, header, footer) now begins with its marker and a space; a block run on to the one before it has none of its own; in Markdown the line is escaped whole, so a marker such as `1.` does not make a list. Code, tables, images, formulas and breaks take none. **Changes Markdown and text output** where a library gives such markers: over the shared corpus only go-fast-xml does, in 3,273 files (dev and held-out), for the labels its profiles keep as markers: subsection numbers of legislation (`(1)`, `(a)`: 83,016 in the Canadian acts alone), patent paragraph numbers (`[0001]`), abstract section labels (`RESULTS`), speakers in plays (`HAMLET`), figure labels (`Figure 1.`), Service Public's boxes (`À savoir`, `Attention`). JSON is unchanged. Found by go-fast-xml's new benchmark. `TestParagraphMarker`.

## v0.4.2 (schema 0.4)

- **`Table.ColLocs`** (JSON `col_locs`; the source-traceability audit's fix 10): where each column's values came from, for a source that can say it, as `RowLocs` does for rows: empty, or one location per column. A chart's table gives the cells each series plots, and the categories' cells for its category columns. **`Loc.Range` may name its sheet** (`Sheet1!B2:B10`, `'Q1 data'!A2:A9`, as the file writes it) where the cells are not in the block's part. Schema-compatible: a new optional field. `TestTableColLocs` (both JSON writers, round trip, Validate).
- **Places in the Markdown and text output** (`RenderOptions.LocMarkers`, flag `-loc-markers` in `AddRenderFlags`; the source-traceability audit's fix 4). Many pipelines chunk the rendered text, not the JSON, and lost every place: now a line before each block that has a place gives its part (kind and number) and its `Loc`'s fields under their JSON names, in their JSON order: `<!-- loc page 3 bbox=72,90.5,540,130 -->` in Markdown, `[loc body 1 path=word/footnotes.xml offset=20 length=8]` in text. `offset` is written whenever `length` is (0 included), `chars` whenever `chars_length` is; a value with a space, quote, `=`, `]`, `--` or a control character is quoted as Go quotes strings. A block run on to the one before it gets no line (its text is in that block's); a held footnote keeps its own part's label. Off by default; nothing else changes. `TestLocMarkers`, `TestLocMarkersFootnote`; the render fuzz target renders with it (40 million inputs).

## v0.4.1 (schema 0.4)

- **A child written as a document of its own names itself.** `WriteMarkdown`, `WriteText`, `Markdown` and `Text` of a document whose `Source.Origin.Path` is set (`Document.Separate`) begin with the line the renderers write before a nested child, with the document it is in: `<!-- child 2.1: report.pdf in mail.eml -->`, `[child 2.1: report.pdf in mail.eml]`. So `-children=separate` in Markdown and text keeps each document's start and origin visible. A document an extractor made (no `Path`) renders as before. `TestSeparateRender`.
- **A separated child listed without content validates as it did nested**: a document with `Source.Origin` and no parts is valid when a warning says why (`Validate`, `TestSeparateListedChild`), as a child in `Children` is. Before, `-children=separate` gave such a child as a top-level document that `Validate` refused.
- **`AttrChild`'s value is the child's number among its own document's children** (from 1), not a path: that is what a block knows. Its path in a separated tree is its parent's path, a dot and the number. Documentation only; nothing set it before.

## v0.4.0 (schema 0.4)

Source traceability (the audit's fixes 2, 3, 6, 7 and 9). Fields and types added; nothing changes meaning, so the schema stays 0.4.

- **`Location.Path`**: the member of a package a block's `Offset`/`Length` are in, where it is not the part's `Path` (a footnote from `word/footnotes.xml` in the body of a `.docx`, whose part is `word/document.xml`). JSON `path`, after `page`.
- **`Location.Page`**: the page on which the program that saved a flowing document last laid the block out, where the file records it (Word's last rendered page breaks, LibreOffice's soft page breaks), from 1. Stated as that declared layout: another program or printer may break pages elsewhere. A format with a part per page keeps the page in the part. JSON `page`, after `range`.
- **`Location.Chars`/`CharsLength`**: a block's span in characters, for a format counted in characters with no byte span a reader opens (a Word 97-2003 document's character positions, UTF-16 code units as Word counts them). JSON `chars`, `chars_length`, after `length`.
- **An offset of 0**: JSON leaves it out (`omitempty`; the model has no `MarshalJSON`, by design), so a location with `length` and no `offset` begins at byte 0. Now said in the field's documentation and the README.
- **`Source.Origin` (`ChildPlace`)**: where an embedded document stands in its parent, set by the extractor that knows it: the parent's `Part` and `Loc` (a box on a page or slide, the byte span of an attachment, a package member in `Loc.Path`). **`AttrChild`** (`"child"`) on the parent's block that stands for it, its value the child's path.
- **`Document.Separate()`**: the document and each child at any depth as documents of their own, without `Children`, parent first and depth first, each child's `Origin` given its `Path` (`"3"`, `"3.1"`, as the renderers label children) and `Parent` (the parent's name). The tree is not changed.
- **`-children=separate`** (`RenderFlags.Separate`): `-children` now takes `true` (alone too), `false` or `separate`; with `separate`, a command writes each embedded document as a document of its own, after its parent, in JSON as in Markdown and text. `Apply` then leaves `RenderOptions.Children` off.
- **`opc.Part.InFile`/`Offset` and `Package.FileOffset`**: a part whose content is bytes of the file (the XML of a Flat OPC part, read where it stands) says where they begin, so that a reader gives a place in the part as a place in the file.
- Validation checks the new fields (text, not negative) and `Source.Origin`; row locations are checked as block locations are. Tests `TestSeparate`, `TestChildrenFlag`, `TestValidateNewPlaces`; the JSON writer is checked against encoding/json over every field by `FuzzJSONMatchesEncodingJSON`.

## v0.3.4 (schema 0.4)

- **`AddKeyFlag`, `KeyFlag`, `ReadKeyFile`, `MaxKeyFile`: the shared `-key` flag of the commands.** Each use reads the RSA private keys in a file for `Options.Keys`: PEM (any number of keys, PKCS #1 or #8, certificates and other blocks passed over) or one key in DER; at most 1 MiB; an encrypted key, a key that is not RSA, and a file with no key are refused, the error naming the file and never showing what it holds. Moved from `gofastooxml`'s command (where it was the only `-key`), so that the umbrella and every command that reads files encrypted for a certificate read keys the same way (audit U-5). `TestKeyFlag`.

## v0.3.3 (schema 0.4)

- **`Part.Path`: where a part stands in a file that is a package of members** (JSON `path`, optional; an addition, so the schema stays 0.4). An EPUB chapter's member path, so that a link a block makes to another part of the same document (`Span.Href`, `Image.Href`), written with that part's `Path`, `#` and the fragment, can be followed to the part and to the block whose `Loc.Anchor` is the fragment: a note reference to its endnote in another chapter, and back (go-fast-html). `AppendJSON` writes it after `name`; `Validate` checks it as it checks `name`.
- **`Span.Anchor`: an identifier the source gives a place inside a block** (JSON `anchor` on a span, optional, given with `Options.Spans` as links are): an HTML `id` on an element in a paragraph whose `Loc.Anchor` is another or none, such as a note reference that an endnote links back to. A link `Path#id` then lands on the block, or on the span, that has it. Spans with an anchor are kept, trimmed of white space and joined as spans with a link are (`blocktext`, `ExtendLastSpan`, the display-reason settling, `Validate`); spans with different anchors are never joined.

## v0.3.2 (schema 0.4)

- **Maps from decoded text back to the bytes it came from**, so that text a library decodes can be cited by the bytes of the file (go-fast-email gives its message bodies and headers byte offsets with them). Each steps through the input as its decoder does, remembers where the last call stopped (offsets asked for in increasing order cost one pass in all), and holds nothing in proportion to the input:
  - `clean.StringMap`: `String`, and a `Map` from offsets in the string back to the bytes (line breaks, removed control characters, ligatures, trimming). `Append`'s ligature letters come from the same helper.
  - `rfc822.NewTransferMap(encoding, body)`: for quoted-printable, stepped a line at a time as `QuotedPrintable` reads it (which now reads its lines with the same helper, `qpLineAt`; its output is the same as before, checked against the old code); for base64, counted six bits a character (`Source`, and `End` for where the text before an offset ends); nil, the identity, for any other encoding.
  - `rfc822.DecodeCharsetMap(label, def, b)`: `DecodeCharsetDefault`, and a `CharsetMap` back to the bytes on each of its paths (charset's `Map`, repaired UTF-8, a set not known); `DecodeCharset`, `DecodeCharsetDefault` and `DecodeUTF16` share its code and return what they did.
- **`rfc822.Field` has `Offset` and `Length`**: where the field stands in the message, from its name to the end of its last line, line break left out. **`rfc822.Multipart` has `Offsets`**: where each part begins in the body split.
- Property tests for each map over random input (splitting the input at a mapped offset gives the text before and after it; quoted-printable between line starts, base64 from a group's start, decode to exactly the text between); the header and multipart fuzz targets check the new offsets (6.5 and 3.3 million inputs).

## v0.3.1 (schema 0.4)

- **`OwnedBytes` and `BytesOf`: an embedded document already in memory is read without a second copy.** An extractor that hands a child bytes it gives up for good (a decoded attachment, an embedded object read out of its container) wraps them with `OwnedBytes(data)` instead of `bytes.NewReader(data)`; an extractor that reads its whole input into memory (go-fast-pdf) takes them with `BytesOf(r, size)` and reads them in place. Any other reader is read as before. Measured with a prototype in pdf, email and ooxml: over 1,089 emails each carrying one PDF of go-fast-pdf's tuning set as a base64 attachment, 15.0% fewer bytes allocated (1,287 to 1,094 MiB; 16.2% over the 561 held-out PDFs, run and counted only), time and instructions within 1%, output identical, also with email's released buffers overwritten.

## v0.3.0 (schema 0.4)

- **`Block.Language`: a code block's language is a field of the block, `"language"` in JSON, where it was `Attrs["language"]`** (schema 0.4). Six libraries set it (html, odf, msbin, ooxml, pdf, xml), and `Attrs` says to prefer a real field once two formats need a key. A block that has no other attribute now has no `attrs` map: on html's structured data (a JSON file of 20,000 members) building the map was about 5% of the time and two of the three allocations per block, and writing it another 5.5%. The renderers read the field. `Validate` rejects `Attrs["language"]`, so the old form cannot come back, and a language on any block other than code.
- **Breaking:** the constant `AttrLanguage` is removed; set `Block.Language`. Readers of the JSON read `language` on the block instead of `attrs.language`.

## v0.2.5 (schema 0.3)

- **`AppendJSONString(dst, s, opts)`: one string written as `AppendJSON` writes the strings of the model** (README, JSON): a byte that is not UTF-8 as U+FFFD, U+2028 and U+2029 escaped, HTML escaped where `opts.EscapeHTML` says, on every toolchain. A command that writes the cells of a table itself (ooxml, msbin) uses it so that a whole document is in one form, where `encoding/json` built by Go 1.26 would write `\ufffd` in a cell and U+FFFD everywhere else.

## v0.2.4 (schema 0.3)

The tag v0.2.4 was made before this heading: its own copy of this file calls these changes Unreleased.

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **`Document.AppendJSON`, `Part.AppendJSON`, `Block.AppendJSON` and
  `JSONOptions`: the document's JSON written by hand** (README, JSON).
  The bytes are those `encoding/json` writes for the same value and
  options, byte for byte (Go 1.27's `encoding/json`, on every toolchain:
  see the next entry): HTML escaping or not, indentation with any
  prefix and indent, omitempty and omitzero, map keys in order, numbers,
  times, U+2028 and U+2029, bytes that are not UTF-8, and the errors
  (nothing written) for documents `encoding/json` refuses. Nil options
  give what the series' commands write: a `json.Encoder` after
  `SetEscapeHTML(false)`. Nothing changes for a caller that keeps
  `encoding/json`; to get the speed, a command calls `AppendJSON` in
  place of `json.Encoder.Encode`. Measured with Go 1.27.3 (whose
  `encoding/json` is built on `encoding/json/v2`), in instructions, best
  of 12 passes, against `json.Encoder` with `SetEscapeHTML(false)` as
  the commands use it:
  - Encoding alone, on one line, documents extracted from the shared
    corpus and the bench sets: structured data (go-fast-html JSON, JSONL
    and YAML, 173 files) -52.8%; Word (283 docx) -70.3%; email (eml,
    mbox, msg, 155) -69.5%; HTML and Markdown (129) -74.3%; XML (1,242)
    -68.3%; PDF (324) -68.9%; Excel (167 xlsx) -69.9%; the corpus's
    other formats (836) -63.6%; all 3,309 documents -66.9%. Indented
    (`Indent: "  "`): -53.9% to -73.9% by batch, -63.6% in all.
    Allocations: from 5.4 million (1.24 GB) to 900 (0.5 MB) over the
    batches, when the caller reuses its buffer. Built without the
    `jsonv2` experiment (as Go 1.25 builds), against that
    `encoding/json`: -48.4% to -71.2%, -61.3% in all.
  - The whole command (`gofast -j 1` over each batch, every instruction
    of the process; its JSON written with `AppendJSON` into a buffer it
    keeps): structured data -16.0%, Word -10.2%, email -18.8%, HTML
    -25.8%, XML -33.9%, PDF -7.7%, Excel -15.1%, other formats -11.8%;
    -18.2% in all. Peak resident memory, least of three runs: from 3.9
    MiB more (Excel) to 9.4 MiB less (other formats), where one build's
    runs differ by up to 18 MiB. The buffer a command keeps is as large
    as the JSON of its largest document; whether to keep it, or take a
    new one for each document, is the command's choice.
- **One form whatever the toolchain.** The bytes are those
  `encoding/json` writes in Go 1.27 (built on `encoding/json/v2`), on
  every toolchain, so that a document's JSON does not depend on who
  built the program. Built with Go 1.27, `AppendJSON` writes exactly
  what `json.Encoder` writes. Built with Go 1.25 or 1.26 (or Go 1.27
  with `GOEXPERIMENT=nojsonv2`), whose `encoding/json` is the first
  implementation, a command that moves from `json.Encoder` to
  `AppendJSON` sees two changes, and only these: a byte that is not
  UTF-8 in a string is written as U+FFFD itself, in UTF-8 (the bytes
  `EF BF BD`), not as the six characters `\ufffd` (a JSON reader gets the same
  string from both); and a document nested deeper than 10,000 objects
  and arrays (a chain of about 5,000 children) is refused on one line
  too, as it is when indented. Everything else is the same bytes
  (README, JSON).
- **`AppendText` on `Kind`, `PartKind`, `Origin`, `Severity`, `Style`,
  `Display` and `CellType`** (`encoding.TextAppender`): what `MarshalText`
  returns, appended with no allocation. `encoding/json` built on
  `encoding/json/v2` (Go 1.27) calls it: a program that keeps
  `json.Encoder` for a document runs 0.3% to 2.5% fewer instructions by
  batch (1.4% in all) and allocates 25% fewer times (from 5.4 to 4.1
  million over the batches above; 98% fewer for Excel). The first
  implementation (Go 1.25) does not call it: no change there.
  `AppendJSON` uses it.
- **How the bytes were checked.** Tests compare `AppendJSON` with
  `encoding/json` on documents of every shape built from random bytes
  by reflection (every field of every type, nil and empty lists, enums
  out of range, numbers at the edges of their formats, strings with
  characters that are escaped or replaced), with five option sets, under
  both implementations of `encoding/json` (under the first, its output
  brought to the Go 1.27 form: each `\ufffd` escape, which it writes only
  for a byte that is not UTF-8, as U+FFFD); `FuzzJSONMatchesEncodingJSON`
  does the same from the fuzzer's input. `TestJSONInvalidUTF8` and
  `TestJSONDepth` check the two points where the implementations differ.
  Over real documents, the 14,485 that the batches above and the rest of
  the shared corpus's XML give were written by both, on one line and
  indented, with and without HTML escaping, under both implementations:
  the same bytes every time. (That was while the writer followed the
  implementation built in. Now, built with Go 1.25 or 1.26, a byte that
  is not UTF-8 is written as above; the depth does not come into it, as
  the Go 1.27 build wrote every one of them.)
- The model still has no `MarshalJSON`: `encoding/json` checks every
  byte a `MarshalJSON` returns again, and with one, `json.Encoder` ran
  70% to 85% more instructions than without (measured: structured data,
  Word, email), so `json.Marshal` stays as it was.
- **`inflate` builds its Huffman tables faster** (output unchanged). The
  first level of a table is filled as its codes get longer, doubling as
  a copy of itself on the way from one code length to the next, and it
  is cleared only as far as its shortest code; each code used to be
  written to every entry it fills, one by one, into a table cleared
  whole. The widths stay 10 bits (literals and lengths) and 7
  (distances), so a decoder takes no more memory. Measured in user-space
  instructions, the fewest of several runs, against v0.2.3:
  - inflate alone: the 30,261 zlib streams of 1,654 PDF files, 12,700
    to 12,197 million (−4.0%); the 147,917 deflated members of 6,902
    Office, OpenDocument, EPUB and XPS files, 22,711 to 20,889 million
    (−8.0%), and through a `Reader` 22,925 to 21,103 million (−7.9%).
  - through the libraries at their main, each file of the batch
    extracted on one thread: PDF (1,654 files) −0.96%, XPS (14)
    −0.16%, Word (3,350) −2.81%, Excel (1,944) −0.40%, PowerPoint
    (1,277) −3.90%, Visio (101) −2.14%, ODT (66) −2.34%, ODS (29)
    −0.76%, ODP (29) −1.07%, ODG (67) −2.47%, EPUB (25) −0.50%, flat
    OpenDocument (69) unchanged. Allocations within ±0.2% (±0.5% on
    the small flat files, which inflate nothing).

  A wider first level is a memory trade, for Andrew to decide, and not
  done. 11 bits for literals takes 4 KiB more per decoder (its tables
  8 to 12 KiB; decoders are pooled, for `Raw` and `Zlib`, and in the
  pooled `Reader`s that read zip members, each with a 96 KiB buffer),
  and 4 KiB more once for the fixed code. Against v0.2.3, in
  instructions: inflate alone −4.6% (PDF streams) and −7.9% (zip
  members); through the libraries PDF −1.04%, XPS −0.21%, Word −2.74%,
  Excel −0.42%, PowerPoint −3.78%, Visio −2.11%, ODT −2.38%, ODS
  −1.01%, ODP −1.11%, ODG −2.50%, EPUB −0.45%. 11 bits and 8 for
  distances (+4.5 KiB per decoder): inflate alone −4.6% and −7.7%; PDF
  −0.98%, XPS −0.17%, Word −2.66%, Excel −0.39%, PowerPoint −3.69%,
  Visio −2.02%, ODT −2.30%, ODS −1.02%, ODP −1.08%, ODG −2.42%, EPUB
  −0.14%. Wider still (12 bits, or 8 to 10 for distances with 10 or
  12) takes more instructions than these. Processor cycles, counted on a
  busy machine and so only a hint, favoured 11 and 8: inflate alone
  about −7%, against −3% to −5% for the doubling alone.

  New tests: `TestBuildAsOneByOne` and `FuzzBuild` compare every table
  with the one filled one by one, for codes of every shape and widths
  of 7 to 12 bits; `FuzzCompressed` compares with the standard library
  the streams compress/flate writes, at every level, of data the fuzzer
  chooses: whole, cut off, and through a `Reader`.
- **`xmlscan` reads attributes for less** (tokens, errors and recovery
  unchanged). `Attr` takes an attribute without a prefix as having no
  namespace without looking anything up, and walks the list from a
  variable of its own. The scanner keeps the bindings of the last
  prefixes it resolved, eight of up to 16 bytes each, in place of one:
  an OpenDocument cell's attributes (table:, office:) and its
  paragraphs (text:) each took a map lookup in turn. A `Scanner` grows
  by 256 bytes (1,024 to 1,280). Measured as above, against v0.2.3:
  - xmlscan alone: the 4,056 worksheets of the Excel batch, reading
    "r", "t", "s" and "val" on every tag as the readers do, 40,270 to
    38,803 million (−3.6%); the content of the 29 ODS files, every
    attribute read with `AttrAt` as go-fast-odf reads cells, 55.15 to
    53.11 million (−3.7%).
  - through the libraries, together with the change to `inflate` above
    (that change alone in brackets): Excel −2.53% (−0.40%), ODS −3.49%
    (−0.76%), ODP −2.54% (−1.07%), ODT −3.17% (−2.34%), ODG −3.09%
    (−2.47%), Visio −3.63% (−2.14%), flat OpenDocument −0.5% to −1.5%
    (0%), PowerPoint −4.47% (−3.90%), Word −2.90% (−2.81%), XPS
    −0.33% (−0.16%), PDF −0.96% (−0.96%), EPUB −0.45% (−0.50%).
    Allocations −0.2% to −1.5% where XML is read (the one prefix kept
    before was a copy). Bytes allocated: PowerPoint +3.2%, Word +1.2%;
    the others within the run-to-run spread.

  Tried and left out, as measured: knowing, while a value's end is
  looked for, that it needs no decoding (−0.75% on Excel's sheets, but
  +1% to +3% on Word, XPS and OpenDocument, whose values are longer and
  less often read); keeping the attribute list in a variable in the
  tag's loop (+0.4% to +1.4%); a cache of prefixes that allocated a
  copy of each (Word +1.3%).
- For every figure above, the output is the same byte for byte (the
  JSON of every document of the batches, held-out files of the shared
  corpus run and counted, not opened) from v0.2.3 and from these
  changes.
- **`rfc822.Base64Checked`: base64 decoded and checked for damage in
  one pass.** It returns what `rfc822.Base64` returns (the same bytes,
  with the same capacity) and what `rfc822.Base64Bad` says (anything but
  the alphabet, padding and whitespace, after the first "=" too), so
  that go-fast-email can drop its own copy of the two (`decodeBase64`)
  and a caller that wants both reads the input once. `Base64` now runs
  the same loop and gives the same bytes; `Base64Bad` is unchanged.
  Tests hold both to `Base64` as it was and to `Base64Bad`, on chosen,
  long and random inputs, and `FuzzBody` does the same on the fuzzer's.
  Measured with the processor's instruction counter, in-process, one
  thread, base and head in turns, best of four, on MIME base64 (76
  characters a line, CRLF): 20 bodies of 300 bytes to 2 MB, `Base64` and
  `Base64Bad` as two calls -29.1% as one `Base64Checked`; `Base64`
  alone -7.6%. On 2,000 short values (3 to 200 bytes before encoding):
  -25.2% and -6.3%.
- **`charset.PageDecoder.ASCII`: runs of ASCII with no call per byte.**
  `ASCII(cp)` reports whether a byte from 0x00 to 0x7F of code page
  `cp`, given to `Byte` now, would come back at once as itself and leave
  the decoder as it was: no character half read, and a code page that
  reads ASCII as ASCII whatever came before (all but UTF-16 and
  ISO-2022-JP). While it holds, a caller such as go-fast-rtf appends the
  bytes itself and calls `Byte` only for the others, with exactly the
  output `Byte` alone gives. Where `cp` is not the code page of the byte
  before, it changes to it as `Byte` would, unless a character is half
  read (`Byte` would emit that first: `ASCII` reports false and leaves
  it to `Byte`). `Byte` is unchanged. `TestPageDecoderASCII` and
  `FuzzPageDecoderASCII` hold a decoder that skips `Byte` where `ASCII`
  allows to one given every byte, over 17 code pages (single-byte,
  double-byte, UTF-8, UTF-16, ISO-2022-JP, Symbol, ones not decoded
  here), their changes, flushes and characters half read. Measured in a
  copy of go-fast-rtf whose text loop uses it (the change itself is
  go-fast-rtf's to make): the same JSON for each of the 1,250 RTF files
  of its bench set and the 70 of the corpus's dev set, and with the
  instruction counter, library only, one thread, base and head in turns,
  best of four: bench set -1.8%; dev set -1.4%.

## v0.2.3 (schema 0.3)

- **`Document.Remarks`, `Remarks` and `PointToGofast`, for the
  commands** (README, Commands). `Document.Remarks()` (and
  `Remarks(warnings)`, for warnings a command gathered while writing a
  document a part at a time) is the line every command wrote on
  standard error for a document with warnings of severity error
  (`warnings: child.failed, limit.exceeded (3)`), until now copied in each
  command. `PointToGofast(child)` wraps a command's `Options.Child` so
  that the message of an embedded file it refuses with `ErrUnsupported`
  ends with `ReadByGofast`, naming the umbrella command `gofast`, which
  reads every format of the series. Both are new API; nothing else
  changes.
- **README, Dependencies: hub and spoke** (Andrew, 2026-12-02). No two
  modules of the series may depend on each other, directly or through
  others. A library's command may import another extractor only lightly
  and one way; routing between formats belongs to `gofast`. Documentation
  only.

## v0.2.2 (schema 0.3)

- **`oleobject.Inspect`: a storage whose only stream that could hold the
  file is empty is the object itself** (`Storage`, handed on whole as
  application/x-ole-storage), no longer `Contents` (or `Native`,
  `Package`) of size 0: an empty CONTENTS beside another program's own
  streams (CorelDRAW's, WordPerfect's `\x03WP61` and `\x03META`) gave
  the child extractor nothing to read. go-fast-odf found 10 such objects
  in its bench set and keeps a fallback until it re-pins.
- **`xmlscan` reads as strictly as it says** (go-fast-ooxml reported
  both): by default, the reading of well-formed XML,
  - an end tag matches its start tag byte for byte: names with bytes
    that are not UTF-8 are mended to U+FFFD for the caller, and were
    matched mended, so `</\x89:f>` closed `<\x87:f>`. Now two such names
    are different names, an error (and with `Recover`, an end tag that
    closes nothing). The End token's name is mended as before.
  - a prefix that is not declared is an error (Namespaces in XML,
    Prefix Declared): an element's at its tag; an attribute's when the
    attribute is read (`Attr`, `AttrURI`, `AttrAny`, `AttrAt`,
    `AttrURIAt`), which ends the scan there (`Next` gives EOF, not even
    the End of an empty-element tag), and not for an attribute no
    caller reads (Andrew's choice: checking every attribute of every tag
    cost +8.7%). It was read as a namespace not known (`SpaceUnknown`),
    which `Recover` still does. `xml` needs no declaration, and `xmlns`
    declares; inside an element `Skip` passes over, whose declarations
    are not read, nothing is checked.

  The cost, in instructions, reading a 4 MB Word body (prefixed elements
  and attributes, as Office writes them) by default, against v0.2.1:
  150.0 to 152.8 million (+1.8%); read as a Word reader reads it (`w:val`
  on every tag, every attribute of each paragraph), 184.2 to 187.9
  million (+2.0%). With `Recover`, and in what `Skip` passes over,
  nothing is checked.
- **Corpora:** go-fast-ooxml, go-fast-odf and go-fast-xml at their main
  over 26,166 files (the ooxml bench and test corpora, the Visio,
  OpenDocument and XML sets of the shared corpus, dev and held-out,
  counted only, and the OpenDocument bench set), against v0.2.1: 1
  document differs, not held-out: a fuzzer's damaged .xlsx of
  LibreOffice's tests, whose sheets fail already, names the undeclared
  element prefix in a `part.failed` message instead of a later
  mismatched end tag. (With every attribute checked, a damaged .docx of
  Apache POI's tests also gained `input.stream_damaged` for an attribute
  no reader reads; with go-fast-odf's main of the day, two OpenDocument
  bench files changed the type of their embedded objects, which its
  current main gives as before.) `FuzzXML`, which compares the scanner
  with encoding/xml, compares a document with a prefix not declared
  through `Recover`, since encoding/xml does not check namespaces.

## v0.2.1 (schema 0.3)

- **Stored kind `element_data`** (Andrew, 2026-12-01): values an element
  carries for programs and does not show (a link's type, audience or
  language; a label a reading profile gives an element, such as which of
  two readings is the correction), the source in `name`. go-fast-xml put
  them under `custom_property`, which is for author-defined properties;
  making every one a visible `attribute` note would fill Markdown and text
  with codes. Text a reader is shown (a link's title) stays an `attribute`
  note.
- **Package `numbering`:** the labels of Word's numbered lists, once for
  the three libraries that had a copy of the engine (go-fast-ooxml's
  internal/wml/numbering.go, go-fast-msbin's and go-fast-rtf's copies of
  it). `Lists` holds a document's `Definitions` (nine `Level`s each:
  `Start`, `Format` by Word's numFmt names, `Text` such as "%1.%2.",
  `Restart`, `Legal`, `Style`, `Font`) and `Instances` (a definition and
  `Override`s of start or level); `Counter.Next(lists, numID, ilvl)`
  gives a paragraph's label and whether the list is ordered;
  `FormatNumber(v, format)` writes a number; `LevelOfStyle` and
  `LinkStyles` are go-fast-ooxml's. Every fix of the copies is kept: an
  override's level is kept only where the override gives one (rtf), a
  definition may defer to a numbering style (ooxml). Their tests are
  here as unit tests (ooxml's list labels and numbered headings, rtf's
  list numbers), with tests of every format; fuzzed (`FuzzNumbering`).
  The libraries switch in their own PRs.
- **`oleobject.Inspect` takes the stream that holds the object:** it
  took an empty CONTENTS stream beside a Workbook for the object, so
  Excel sheets embedded so were not unwrapped (go-fast-odf found 17 in
  its bench set). A stream that holds the file is taken only where it
  holds something; and where the storage's class names a Word, Excel or
  PowerPoint document whose streams are there, that document is the
  object, whatever stream is beside it.
- **`cfb`: names compared without a copy each.** The index of a compound
  file's entries lowered every name with a capital in it into a string
  of its own, and every lookup lowered the name looked up (go-fast-email
  found it on .msg files). The names are now lowered into one string for
  the file, and a name looked up is lowered on the stack, the same
  lowering as `strings.ToLower` (`FuzzAppendLower` compares them). On a
  message of 30 storages and 150 property streams, opened and every
  stream found: 1.05 to 0.95 million instructions (-10%), 816 to 504
  allocations, 79 to 77 KB.
- **README, "How each format maps":** the email row says every block of
  a message has `Loc.Anchor` = its Message-ID (a calendar's, the UID),
  as go-fast-email gives it since its #41.

## v0.2.0 (schema 0.3)

- **Schema 0.3** (Andrew, 2026-12-01). Core's rule: the schema version
  changes when a field is removed or its meaning changes. Since 0.2 the
  stored kind `generator` was removed (Validate rejects it), `Continued`
  narrowed (never within a part: go-fast is not a chunker) and
  `part.no_text` was fixed at info. A document written by an earlier
  version with `stored=generator` says 0.2 and is told apart.
- **Stored kind `building_block`** with `AttrGallery` (`gallery`): a
  reusable piece a document or template keeps for its author and does not
  show in its body (a Word glossary entry: AutoText, a cover page, a text
  box, the placeholder text of a content control), with its name in
  `name`. Andrew: such entries are content and are extracted into the
  stored part, not only counted in `input.unread_content`.
- **`Image.Href` is given whatever `Options.Spans` says** (Andrew,
  2026-12-01): it belongs to the image, as its ID does, not to the spans
  over text. go-fast-ooxml, go-fast-msbin and go-fast-rtf gave it so;
  go-fast-html and go-fast-odf gave it only with spans, and change.
  Documentation only.
- **go-fast is not a text splitter or chunker** (Andrew, 2026-12-01): a
  series convention in the README. No library splits text, a block or a
  table by size or count; blocks follow the document's structure and are
  citable to their place in the source. Chunking is the consumer's job,
  tuned to its embedding model. Contract rule 6 loses "a table too large
  for one block is split by rows"; `Continued` is for what the source
  continues over a part boundary and for pieces a caller asks for; the
  `Table` doc no longer asks extractors to split large sheets; the csv
  and json/yaml rows of "How each format maps" describe go-fast-html as
  it changes. `blocktext.Cut` and `CutPoint` were deprecated, and are now
  removed (below). Documentation and comments only.
- **`ExtractChild`: the depth limit raises `limit.exceeded`** (severity
  error), no longer `child.not_extracted` (warning): reaching
  `Limits.MaxDepth` is a cut like any other, as README "Bounded input"
  says. The stub keeps the name, media type and size. A caller that
  filtered on `child.not_extracted` for the depth limit filters on
  `limit.exceeded`. README "Embedded documents" says so. (CORE-1)
- **xmlscan: `Stats.Cuts()` and `Stats.CutMessage()`**: the sum of the
  cuts the scanner's bounds make (`AttrsCut`, `ValuesCut`, `NamesCut`,
  `BindingsCut`, `EntitiesCut`, `Flattened`) and one message naming each
  with its number. The README now says a reader reports any of them that
  is not zero with `limit.exceeded` (error): go-fast-odf read none of the
  counters and go-fast-ooxml only two, so attributes past the 1,024th on
  one tag were dropped without a warning. The libraries report them in
  their own PRs. (CORE-5)
- **One wording for budgets and active content** (T2):
  `TextLimitMessage(what)` and `DecodeLimitMessage(what)` word
  `limit.exceeded` for the text budget and the decode budget ("the limit
  on text (Limits.MaxTextBytes) was reached; the sheet is cut off
  there"), and `ActiveContentMessage(items []Active)`, with `Active{N
  int; One, Many string; Stored bool}`, words `input.active_content` as
  `UnreadContentMessage` words its code, saying which kinds were read as
  text into the stored part and ending "none of it is run". The
  libraries worded the budgets eight ways ("text limit reached", "the
  decompressed size limit was reached", "the text budget
  (Limits.MaxTextBytes) was spent", "the limit on text of N bytes") and
  active content as many; go-fast-pdf said scripts were "not read" when
  they are stored (CORE-4, PDF-12). The libraries switch in their own PRs.
- **Package `oleobject`** (T3): what an embedded OLE object holds,
  moved from go-fast-msbin's internal/embed, the only library that
  unwrapped objects. `Inspect` says what a storage (or a compound file at
  its root, as an oleObject*.bin part is) holds and how to name it;
  `Object.Read` gives the file: a packaged file with its own name
  (`Unpackage`), a `Package` or `CONTENTS` stream, or a compound document
  written out on its own (Word, Excel and PowerPoint documents named
  with their extension and media type). An `Equation Native` stream is
  an equation (`ErrEquation`), to count in `input.unread_content`, not a
  child; `EquationClass` names equation classes of OLE1 objects, which
  `OLE1` reads (RTF's `\objdata`). Fuzzed (`FuzzObject`). go-fast-ooxml,
  go-fast-odf and go-fast-rtf handed the compound file on, which no
  extractor reads: 73 objects in 5,682 bench documents came out
  `child.unsupported` (CORE-6). The libraries use it in their own PRs.
- **`KindOfStyle(name)`** (T4): one table of the paragraph style names
  that declare a kind, for go-fast-ooxml, go-fast-msbin, go-fast-odf and
  go-fast-rtf: Title (heading 1, `Attrs["style"]` `title`), Subtitle
  (heading 2, `subtitle`), Heading 1 to 10, Quote, Intense Quote,
  Quotations and Block Text (`quote`), Preformatted Text, HTML
  Preformatted, Plain Text, Source Code, Code and Macro Text (`code`),
  Horizontal Line (thematic break); LibreOffice's escaped names
  (`Preformatted_20_Text`) read the same. `AttrStyle`, `StyleTitle` and
  `StyleSubtitle` name the attribute go-fast-ooxml and go-fast-msbin
  already wrote. The table is theirs (`classify`), with LibreOffice's
  Heading 10 and Horizontal Line added; go-fast-odf and go-fast-rtf
  mapped none (rtf: Title in 408 of 1,246 Common Crawl files). README
  says so. The libraries switch in their own PRs.
- **Stored kinds** (T10): `custom_property`, with its name in
  `Attrs["name"]`, is how every library gives a property the author or
  a program defined (Office custom properties, OpenDocument user-defined
  metadata, RTF `\userprops`, a PDF's own document information keys):
  go-fast-pdf gave them as `document_variable` and go-fast-ooxml in
  `Metadata.Extra`. **`StoredGenerator` is removed**: the program that
  wrote the file is metadata (`Metadata.Application`) only, and
  `Validate` rejects `generator` as a stored kind; only go-fast-rtf wrote
  it (its `\generator`, also given as metadata), and it re-exports the
  constant, which go-fast-email's command test uses. New
  **`StoredStructuredData` (`structured_data`)**: data a page carries for
  programs and does not show, a JSON-LD script or microdata items, which
  go-fast-html stored as `macro`. README and constants.
- **`blocktext.Cut` and `CutPoint` are removed** (CORE-2), with the
  `Builder.cut` field, the path of `align` only they used, their tests
  and the wording of the README and comments: go-fast is not a text splitter,
  no block is cut by size, and no library calls them since go-fast-xml
  stopped (f6ee302). `FuzzPairs` now compares `Append` and `AppendClean`
  only (its arguments are the two seeds).
- **`Validate` rejects a `Continued` block that follows a block of its
  kind in its own part** (CORE-3): nothing is split by size, so a block
  only continues one of the part before. The audit's corpus run (17,308
  documents, every library) found none. The test of continued tables
  now puts each piece in a part of its own.
- **Unused exports removed** (CORE-10; Andrew, 2026-12-01), each
  checked with `git grep` over every repository's main, tests and
  commands included:
  - `AppendLigatures` (use `ExpandLigatures`), `label.Alpha`,
    `entity.Len`: removed.
  - `ExtendLastSpan` and `rfc822.DetectCharset`: unexported; `AppendSpan`
    and `rfc822.DecodeCharset` call them.
  - `inflate.Gzip`: removed; `NewGzipReader` reads `.gz` files. The
    tests keep it as their model of the reader (`gunzip`), still checked
    against compress/gzip by `FuzzGzip`.
  - Kept: `rfc822.KnownCharset` (go-fast-email's tests call it),
    `cfb.Write` (go-fast-pdf's XPS tests build files with it) and
    `charset.FromBOM`, which names one of the four values of
    `Result.From` (`FromTransport` and `FromMeta` are not called outside
    core either; removing one name of the set would leave a value
    without a name).
- **Package `hidden` is removed** (CORE-10): `blocktext` places display
  reasons itself (the code of `hidden.Settle`, now inside `blocktext`).
  Its one caller, go-fast-ooxml's flattened tables (`internal/wml/body.go`),
  builds each row with a `blocktext.Builder` in `Keep` mode instead: the
  cells appended with a tab between, a cell with display reasons inside
  a span opened with them, and `Finish`, which places the display
  reasons as `hidden.Settle` did.
- **README corrections** (CORE-7, K2): "Deferred: Streaming" no longer
  names module v0.1.0; the csv and tsv row says `Name` is the file name
  without its directory and extension, as go-fast-html gives it; no
  capital after a colon in "Images". The word-processing row said .docx
  gives the values of drop-down controls as a note; it states the rule
  instead (a `choices` note after the control's block, its name in
  `field`), and that go-fast-ooxml does not yet give them and is being
  changed to.
- **Tests** (CORE-9): `opc`'s read-ahead (`Spare`, `OpenPart`,
  `Chunks`, `ScanPart`, `ScanChunks`: the same bytes and tokens read
  ahead or not, the budget cutting at the same place, the goroutine gone
  after `Close`; CI runs them with `-race`), `Label` and `CutNames`,
  `CutTargets`, `Trailing`, `Recovered`, `Budget` and `Restore`; and
  `symbol`, which had none: every code of the five fonts a character or
  none, the number each font maps, the characters these fonts are known
  by (Symbol's alpha and square root, Wingdings' smiling face and check
  marks), `ByName`, `Code` and `Translate`.
- **Performance** (measured in user-space instructions per run, the
  base being the rules commits above, best of three rounds; the output
  of each workload is byte for byte the same):
  - `charset`: UTF-16 is decoded in a tight loop for the units of the
    Basic Multilingual Plane outside the surrogates, the general path
    kept for surrogates and an odd last byte (P-1). A 4 MB XPS page in
    UTF-16LE: `NewReader` 427 to 58 million instructions (-86.5%);
    scanning it with xmlscan, 481 to 112 million (-76.8%).
  - `xmlscan`: `Attr`, `AttrURI` and `AttrAny` compare a name's length
    and first byte, from the offsets the tag's parse kept, before the
    rest, so that most attributes are passed over without a call to
    compare the names (P-2). A 4 MB Excel sheet read with `Attr` for each
    cell's `r`, `s` and `t`: 311 to 299 million instructions (-4.0%). A
    reader that takes a tag's attributes in one pass over `AttrAt`, as
    the libraries can, does 6.3% fewer than three `Attr` calls.
  - `blocktext`: where a block ends, the white space the spans with
    display reasons cover is found from their ranges joined and sorted,
    walked once, instead of every span for every byte (P-3). A block
    ending in 4,000 short hidden passages: 569 to 50 million
    instructions (-91.2%); an ordinary block, unchanged (+0.0%).
  - `xmlscan`: `Skip` reads only the structure of the element it passes
    over (P-4): start and end tags as deep as they nest, and the
    comments, processing instructions and CDATA sections that could hide
    one; text and attributes inside are passed over without being
    decoded, so `Stats` counts nothing in them and an error in them is
    not found. With `Recover` or `Resolve`, where what is inside can
    change the structure, it reads token by token as before. A 4 MB
    body skipped whole: 145 to 113 million instructions (-21.6%); one
    three quarters skipped: 146 to 119 million (-18.2%). Internal
    only: no option lets a caller skip elements (Andrew: if one is ever
    offered, its documentation and defaults must be built with care,
    reading everything by default). Fuzzed against token-by-token reading
    (`FuzzSkip`, whole in memory and through a 16-byte window).
    **Fixed before release:** the first version followed every quote in
    a start tag, where the scanner reads a quote in an attribute's name
    as part of the name (`<x "y=''/>`), so `Skip` lost its place and
    read on to the end of the input; CI's fuzzing found it. The skipped
    tags are now passed over by the scanner's own grammar (name, `=`,
    quoted value), and a tag with an error is handed to the full reader,
    which reports it as before. (The gains above are measured with the
    fix; the first version's were -26.2% and -21.9%.)
  - `order.Sort` sorts with `slices.SortStableFunc`, the same algorithm
    as `sort.SliceStable` without reflection or allocation, in the same
    order (a test compares it with the old sort on random pages, ties and
    NaN included). 200 sets of 3 to 200 shapes: 41 to 18 million
    instructions (-55.9%), 6,555 allocations to none. go-fast-msbin's
    `large.ppt` regression came partly from these allocations.
- **README, Warnings:** a shared code is raised once per part or per
  document, with a count, one message naming every kind it counts
  (go-fast-xml raised `input.external_reference` once per kind); only
  `limit.exceeded` is raised once per bound reached (X2). `part.no_text`
  is info, as five of the eight libraries gave it (nothing is missing
  from the output); go-fast-html, go-fast-xml and go-fast-odf gave
  warning (E6). Content left out of the output is never `info` (E6).

## v0.1.34 (schema 0.2)

- **`UnreadContentMessage(items []Unread)`**, with `Unread{N int; One,
  Many string}`: the message of `input.unread_content`, worded the same
  in every library, as `ExternalReferenceMessage` words
  `input.external_reference`: each kind with how many there are, in the
  singular or the plural as the number asks, the most numerous first and
  kinds of one number in the order of their names ("2 text boxes drawn on
  a chart, 1 equation"); entries of one kind are added together. The
  libraries worded it each their own way: go-fast-msbin with singular and
  plural forms, go-fast-ooxml with the singular whatever the number,
  go-fast-odf one warning per kind ("2 embedded objects not read"),
  go-fast-rtf "content this version does not read: equation (2)",
  go-fast-xml its own sentences; both msbin and ooxml sorted "10 …" before
  "2 …". The libraries switch to it in their own PRs.
- **Package `order`:** the reading order of the shapes of a drawn page
  (a slide, a notes page, a Visio page): from the top down, left to right
  among shapes that start beside each other, what lies outside the page
  after what is on it, and shapes whose place is not known last
  (`Sort`, `Rank`, `Item`, and `Rect` for a shape's box). Moved from
  go-fast-ooxml's internal/order with its behaviour and tests unchanged;
  go-fast-msbin sorted its slides' shapes by top then left, so a
  presentation could read in one order as .pptx and in another as .ppt.
  The libraries switch to it in their own PRs.
- **`charset`: the DOS code pages 437 and 850** (`IBM437`, `IBM850`),
  by `CodePage(437)` and `CodePage(850)`, by a font's OEM character set
  (`ForCharset(254)`, `ForCharset(255)`, RTF's `\fcharset254` and 255)
  and by the labels `ibm437`, `cp437`, `437`, `csPC8CodePage437`,
  `ibm850`, `cp850`, `850`, `csPC850Multilingual` (IANA's names and
  aliases; the Encoding Standard has neither code page, so no label of
  its is taken, and like the other labels it does not list, such as
  `cp932`, they are honoured in an HTML `<meta>` too). go-fast-rtf could
  not read a file that declares `\ansicpg437` or `\ansicpg850`. The
  tables are generated (`gen/gen_oem.py`) from the Unicode Consortium's
  mapping files CP437.TXT and CP850.TXT, checked in under
  `testdata/mappings`; a test compares every byte of both with them.
  Code page 1361 (Johab) stays not decoded.
- **`charset`: GB18030's two-byte table is the Encoding Standard's
  `index-gb18030`** (of 2024-09-18, which follows GB18030-2022), made by
  `gen/gen_gb18030.py`; it was made from Python's gb18030 codec, which
  differs from the index at 20 pairs. Text in GB18030 now decodes as the
  standard's decoder does at 19 of them (the decoder already gave 0xA8BC
  as U+1E3F, a special case now gone):
  - 0xA3A0: U+3000 (ideographic space), was U+E5E5 (Private Use Area);
  - 0xA6D9 to 0xA6DF, 0xA6EC, 0xA6ED, 0xA6F3: the vertical forms U+FE10,
    U+FE12, U+FE11, U+FE13, U+FE14, U+FE15, U+FE16, U+FE17, U+FE18,
    U+FE19, were U+E78D to U+E796;
  - 0xFE59, 0xFE61, 0xFE66, 0xFE67, 0xFE6D, 0xFE7E, 0xFE90, 0xFEA0: the
    ideographs U+9FB4 to U+9FBB, were U+E81E, U+E826, U+E82B, U+E82C,
    U+E832, U+E843, U+E854, U+E864;
  - 0xA8BC: U+1E3F in the table too (it was U+E7C7).
  The four-byte ranges (`gb18030-4.txt`) agree with the standard's
  `index-gb18030-ranges` entry for entry (its last, pointer 189000, is in
  the code), so the four-byte forms of these characters still decode to
  them. GBK's table (code page 936) agrees with the index at every pair
  it has.

## v0.1.33 (schema 0.2)

- **`Image.Href`**: where an image links to when the image itself is a
  link (a picture inside a link, a picture with a link of its own).
  Validated as text; `Markdown()` writes `[![alt](id)](href)`. No
  library could give it before, having nowhere to put it. An addition:
  the schema stays 0.2. Agreed by Andrew (R3-10).
- **`ExternalReferenceMessage(n, detail)`**: the message of
  `input.external_reference`, worded the same in every library ("3
  references to files or addresses outside the document (linked
  pictures, a template); nothing was fetched"). The libraries worded it
  each their own way, ooxml differently by format. Agreed by Andrew
  (R3-3).
- **README, rule for authors 10:** where one frame or shape holds both a
  picture and text, the `image` block comes first and the text follows.
  go-fast-odf did so; go-fast-ooxml gave Word's text-box text first and
  changes. Agreed by Andrew (R3-6).
- **README and `HeaderRows`:** a table's header rows may be all its rows,
  where the file declares a table's only rows headers. `Validate`
  already allowed it; go-fast-odf required a row of body and changes.
  Agreed by Andrew (R3-7).

## v0.1.32 (schema 0.2)

- **Package `fieldcode`:** the type of a Word field from its instruction
  (`Type`), and whether the field refers outside the document or asks
  another program for data (`KindOf`; `KindOfNumber` for the type number
  a .doc file stores, which does not depend on the language of the
  instruction: a French Word's `INCLUREIMAGE` is stored as 0x43,
  INCLUDEPICTURE). go-fast-msbin, go-fast-ooxml and go-fast-rtf each
  read field instructions their own way and differed on a first word
  run into a quote and on nested fields; they read them here. Fuzzed
  (`FuzzType`).
- **README, `input.external_reference`:** the number in the message is
  of places that refer outside, the same address used twice counting
  twice. go-fast-msbin and go-fast-rtf counted so; go-fast-ooxml
  counted relationships, and changes. Agreed by Andrew. Documentation
  only.

- **Extractor rule 8 in the README:** the text of a block made of
  paragraphs (a note, a comment, a cell) is those paragraphs and their
  tables. Text a tracked change removed, field codes, comments, notes
  inside a note and pictures follow the block as blocks of their own.
  go-fast-msbin found it (`MSBIN_TO_CORE_HIDDEN_TABLE_ROWS.md`) and
  follows it; go-fast-odf and go-fast-ooxml already did. Agreed by
  Andrew for every library. Documentation only.
- **Extractor rule 9 in the README:** a footnote, an endnote or a comment
  that stands in a block follows that block as a block of its own,
  without cutting it, in the order the notes stand in it; one in a table
  cell follows the table. A note found by its place on the page (PDF)
  stays where it is printed. go-fast-xml asked for it
  (`XML_TO_CORE_RULE_8_DONE.md`). go-fast-ooxml, go-fast-msbin and
  go-fast-rtf follow it; go-fast-odf put endnotes at the end of the body
  and go-fast-xml cut a paragraph around some footnotes, and both change.
  Agreed by Andrew. Documentation only.
- **Rules 8 and 9, notes attached to objects** (go-fast-ooxml's
  questions, `OOXML_TO_CORE_RULE_9.md`): a note the file attaches to an
  object follows that object's blocks (a comment on a shape, its text; a
  comment on a sheet's cell, that cell, or its table). One attached only
  to a point of the page, or to the page, follows the page's content.
  Rule 8's "they follow the table" reaches what the file writes inside a
  cell, not a drawing a sheet anchors at a cell. Agreed by Andrew.
  Documentation only.

## v0.1.31 (schema 0.2)

A fix of v0.1.29's `Append`, reported by go-fast-msbin
(`MSBIN_TO_CORE_V0_1_29.md`). The output does not change.

- **The text given to `Append` and `AppendString` no longer escapes to
  the heap.** Since v0.1.29 it did, in every mode, so that a reader that
  builds a run's text in a buffer of its own and hands it over lost the
  stack for that buffer: go-fast-msbin counted 178,451 more allocations
  over its 510 presentations, 4.3 % of the batch's. v0.1.28 had none.
  Two things in v0.1.29's fix made it escape, each on its own: calling
  `clean.Append` through a package variable, so that a test could count
  what it is given, and `bytes.Split` in the fallback that reads a run
  again a word at a time, which keeps slices of the text in a slice on
  the heap. `cleanAppend` is now a function that calls `clean.Append`
  directly, counting only when a test sets a counter, and the fallback
  walks the words with `bytes.IndexByte`. `AppendClean` was not
  affected.
- **`TestAppendNoEscape`** hands `Append` and `AppendString` text built
  in a caller's own stack buffer, in every mode and each way through
  `Append` (plain text, text to clean, a run in which cleaning removes a
  character), and fails on any allocation. It fails on v0.1.30, one
  allocation a call. It holds the effect itself, on every system, Go
  version and 32-bit job of CI, where a check of the compiler's
  `-gcflags=-m` wording would pass unseen if that wording changed.
- **Measured.** Instructions per byte against v0.1.30: plain text the
  same (English 16.4 against 16.6 in `Collapse` mode, 8.6 against 8.7
  in `Keep`; French and Russian within 0.1); a run in which cleaning
  removes a character, 103 against 109, as the slice of words is no
  longer made, and still the same for 500 words and for 16,000.
  go-fast-html, -odf and -rtf give the same output on this as on their
  releases for every corpus file (10,313 dev, 3,414 held-out, spans
  on). Fuzzing found nothing: `FuzzShown` 91.8M inputs, `FuzzPairs`
  54.4M and `FuzzBuilder` 100.0M, 3 minutes each.
- **A statement of v0.1.30 corrected** (marked "Corrected" in its
  section): its line on go-fast-ooxml's `tableText`, which called a
  fault the empty line a Word row rightly leaves when only its cells'
  text is hidden. go-fast-ooxml corrected that; the gap is elsewhere: a
  row hidden by its own switch, `w:trPr/w:hidden` (ECMA-376 Part 1,
  17.4.20), is not read. `CORE_HIDDEN_TABLE_ROWS.md` asks go-fast-ooxml
  and go-fast-msbin to read it. Core's code does not change for it.

## v0.1.30 (schema 0.2)

Three things go-fast-ooxml asked (`OOXML_TO_CORE_V0_1_29.md`), with
Andrew's go-ahead.

- **`Lines.AddTable` writes a table among joined lines,** as the plain
  text renderer writes one: rows on lines, cells separated by tabs, a tab
  or line feed in a cell a space, so that a row is one line and the
  spans' offsets stay those of the cells. Its display regions become
  spans so that taking them out gives the table shown: a region of whole
  rows covers each row with the line break that sets it apart (before
  it, or after it for the first row), one of whole columns each cell
  with its tab (before it, or after it for the first column), and any
  other region its cells' text, as hidden cells still stand in the
  table. go-fast-odf's `tableLine` and go-fast-ooxml's `tableText` did
  this each their own way; both move to it, and go-fast-msbin uses it.
  (Corrected: this said ooxml's "left an empty line where a hidden row
  was". A Word row whose cells' text is hidden still stands, so its empty
  line is right. What ooxml's reader lacks is the row's own switch,
  `w:trPr/w:hidden`, which it does not read; once read, it is a region
  of a whole row, which `AddTable` takes out with its line break.)
- **`Append` in `Keep` mode writes plain text without copying it
  first:** text that cleaning leaves as it is (`clean.Plain`: printable
  ASCII, line feeds and tabs) goes to `AppendClean`'s writing directly,
  as go-fast-ooxml's Word reader did, so that it can call `Append`.
  `clean.Plain` finds printable ASCII eight bytes at a time, as
  `clean.Append` does, where it looked at each byte. Instructions per
  byte of prose in `Keep` mode, against v0.1.29: English 8.7 against
  10.5 (17 % fewer); French and Russian about 2 % more, the cost of a
  check that fails at their first letter beyond ASCII. The output does
  not change; `TestPlainByDefinition` holds `Plain` to its definition.
- **Two conventions in the README's rules for extractor authors**,
  agreed by Andrew with go-fast-ooxml and go-fast-msbin:
  - a table in a header or footer is one block, written as lines, its
    cells text (a cell with hidden text hidden whole, its formatting
    and links not kept);
  - a note is hidden only when the hidden switch covers the note's own
    content: not a footnote whose reference mark alone is hidden, nor a
    comment on hidden text; pictures and text boxes in a hidden run are.

  The README also says that paragraphs made into one block are joined by
  `Lines`.
- **Measured.** go-fast-html, go-fast-odf and go-fast-rtf give the same
  output on this as on their releases for every corpus file (10,313 dev,
  3,414 held-out, spans on), and go-fast-odf on `AddTable` too. Fuzzing
  found nothing: `FuzzShown` 60.7M inputs, `FuzzPairs` 25.6M,
  `FuzzBuilder` 51.9M, 3 minutes each.

## v0.1.29 (schema 0.2)

A fix of v0.1.28's `Append`, reported by go-fast-xml
(`XML_TO_CORE_V0_1_28.md`). Release on this, not on v0.1.28.

- **`Append` no longer takes the square of a run's length when cleaning
  removes a character from it.** v0.1.28 cleans a run of words at once;
  when that removes a character (a control character, such as the
  U+0080 a Windows-1252 euro sign becomes when written as `&#128;`), the
  spaces around it depend on what is left of each word, and v0.1.28 kept
  the first word and found the run again from the next, so a run of n
  words was cleaned about n times: one `&#128;` at the end of a 112 KB
  paragraph took 0.84 s. The run is now read a word at a time from
  there, in the same pass, so each byte is cleaned twice at most. In
  `Collapse` and `KeepLineEnds` mode only; `Keep` takes another way. The
  output is v0.1.28's. Instructions per byte for "arrêt " n times and
  "fin", with a U+0080 at the end: 109, the same for 500 and for 16,000
  words (v0.1.28: 10,082 for 500, 318,975 for 16,000; v0.1.27: about
  72); without it, 40, as on v0.1.28. Reading the words of such a run
  without cleaning it whole first was tried, by noting control
  characters as the run is found, but that slows every run (French 41 to
  48 instructions per byte) for the sake of a rare one.
- **`TestAppendLinear`** counts the bytes `Append` gives to
  `clean.Append` (through a package variable a test replaces) and fails
  if a run of 4,000 words is cleaned more than twice over, in every mode
  and with a control character at the end; on v0.1.28 it counts 56
  million bytes for 28,000.
- **Measured.** go-fast-html and go-fast-odf give the same output on
  this as on v0.1.28 for every corpus file (10,313 dev, 3,414 held-out,
  spans on). Fuzzing found nothing: `FuzzShown` 72.0M inputs,
  `FuzzPairs` 51.1M, `FuzzBuilder` 95.6M, 3 minutes each.

## v0.1.28 (schema 0.2)

Three things go-fast-ooxml reported (`OOXML_TO_CORE_V0_1_27.md`): a
hidden line break lost the white space shown before it; every library
joined a note's paragraphs with its own copy of the rule for hidden
lines; and `Append` was slower than cleaning first on text beyond ASCII.
With corrections of earlier statements and of stale documentation.

- **A line break inside a span with display reasons keeps the white
  space held before it,** and the line feed is the span's. `LineBreak`
  drops the spaces before a break, as a line end does; when the break is
  hidden, they are shown and it is not. Word's "four ", a hidden `w:br`
  and "five." gave "four\nfive." with no span, which showed a line break
  where Word shows "four five."; it is "four \nfive." with the line
  feed hidden. "one ", hidden `w:br` and "two", " three." gives "one
  \ntwo three.", "\ntwo" hidden, which shows "one  three." as Word
  does. `LineEnd` and `Break` do the same. The case v0.1.26 named as one
  ranges cannot give, a hidden line break that took the place of white
  space shown, is gone with it; a space shown that joins a line feed or
  tab the file hides is the one left.
- **`blocktext.Lines` joins lines into one block,** a line feed between
  two: the paragraphs of a note, comment, footnote, header or cell, a
  title of several paragraphs, a table written as lines. `Add(label,
  text, spans, whole)` takes a line, its label (a list marker), its spans
  in any order and overlapping (a ruby's base and guide), and the reasons
  that hold for all of it; `Finish` gives the text, trimmed, with spans
  placed by `hidden.Settle`. A line hidden whole covers the line break
  that sets it apart, the one before it or for the first line the one
  after it, so that taking the spans out leaves no empty line, where
  each library's own joining left one. go-fast-odf, go-fast-rtf and
  go-fast-ooxml each had a copy of this joining; they move to `Lines`.
- **`Append` cleans a run of words at once,** single spaces between
  them included, where it cleaned word by word; a run in which cleaning
  removes a character (a control character) is still read a word at a
  time, as the spaces around it depend on it. In `Keep` mode it is
  `clean.Append` and `AppendClean`, one pass over the text, which give
  the same text (`TestAppendKeep`). Instructions per byte of prose,
  against v0.1.27: in `Keep` mode 37 % fewer for English, 49 % for
  French and 32 % for Russian, the same as cleaning first and calling
  `AppendClean`; in `Collapse` mode 1 %, 27 % and 12 % fewer. The output
  does not change (`TestAppendRunAtOnce`, `TestAppendKeep`).
- **Measured.** go-fast-html, go-fast-odf and go-fast-rtf give the same
  output on this core as on their released pins for every corpus file
  (10,313 dev, 3,414 held-out, spans on): none has a hidden line break
  after white space shown. Their test suites pass, and so do those of
  go-fast-pdf, go-fast-ooxml, go-fast-msbin and go-fast-xml as their
  working trees stood on 2026-11-29. Fuzzing found nothing: `FuzzShown`
  159.1M inputs, `FuzzPairs` 96.4M and `FuzzBuilder` 176.9M, 5 minutes
  each.
- **Two statements of earlier releases corrected** (marked "Corrected"
  in their sections): v0.1.27's cost for a block with no display span,
  which go-fast-xml measured about 0.2 % above the white space rule's
  with spans off; v0.1.26's corpus line, which counted go-fast-email,
  whose command has no flag for spans, so that its part measured
  nothing.
- **`blocktext.Builder.Len`** says it is not a test for text: white
  space held back counts, and collapsed white space at the start of a
  block is not held at all; `Empty` is the test. Reported by go-fast-xml.
- **The README's table of shared readers** says what `hidden.Settle` and
  `blocktext.Finish` do with spans since v0.1.26.
- **`TestValidateSpanEnds`** states the rule as it is (styles and links)
  and checks that spans with display reasons alone may start or end with
  white space, or be white space only.

## v0.1.27 (schema 0.2)

Speed only: `blocktext` costs a block with no span with display reasons
about what the white space rule of v0.1.26 costs it. The output does not
change. (Corrected: this said "and nothing for the display spans it does
not have". That holds on go-fast-html's files; on go-fast-xml's, with
spans off, it is about 0.2 % more, as a reader's own calls of `Space`,
`LineBreak` and `Break` stay a call each, below.) Reported by
go-fast-xml (`XML_TO_CORE_BLOCKTEXT_SPEED.md`), and by go-fast-html's
worst-case test, which went over its limit on a slow runner.

- **v0.1.26 said a block with no display span costs nothing more. It
  was not so.** The code for display spans made `blocktext`'s small
  functions (`write`, `Open`, `hold`, `add`, `blank`, `Space`) too large
  for the compiler to inline, and `Finish` and `hidden.Settle` did work
  for every span that only spans with display reasons or white space at
  their ends need. go-fast-xml measured 0.4 % more instructions on its
  dev files; go-fast-html's case of 64 formatting elements reopened in
  every paragraph took 80 % more.
- **What changes, inside:**
  - a block that opens no span with display reasons makes one test per
    write for them; `Open` only counts such a span, and the text shown
    starts at the next write (the text is the same until then);
  - `write`, `Open` and `space` inline again: the white space held back
    at the start of a block is dropped by `write` itself, as spans
    opened there, and those with display reasons closed there, start
    and end at 0 (where `Pos` is). `Space`, `LineBreak` and `Break`
    called by a reader stay a call each, as they must give the text
    shown what they are given; the spaces `Append` collapses go through
    the inlined `space`;
  - a span is passed by pointer when it is recorded; trimming its ends
    looks at a table for ASCII and decodes only beyond it, and is not
    done for a span that starts and ends with a letter, in `blocktext`
    and in `hidden.Settle`; spans with display reasons are joined only
    in a block that had one;
  - `release`, which keeps spans with display reasons true as the white
    space held back changes, starts from the last such span recorded
    and stops at once in a block with none.
- **CI checks it:** a step builds `blocktext` with `-gcflags=-m` (Go
  1.25) and fails if `write`, `space`, `lastSpace`, `follow`, `Open`,
  `Pos`, `white` or `edgeSpace` no longer inlines.
- **Measured.** Instructions per input byte, through the hardware
  counter, go-fast-html over its 67 HTML and MHTML dev files, spans on:
  on the 53 files with no hidden content, 14.15 (v0.1.25: 14.08; the
  white space rule alone, #43: 14.15; v0.1.26: 14.20); on the 14 with
  hidden content, 25.86 (v0.1.25: 25.69; #43: 25.76; v0.1.26: 25.92);
  the 64 reopened formatting elements, 3,808 (v0.1.25: 3,450; #43:
  5,356; v0.1.26: 6,216). Under `-race`, go-fast-html's worst-case test
  of them takes what it took on v0.1.24 (7.7 to 7.9 s against 7.2 to
  7.7 s). The output of go-fast-html, go-fast-odf and go-fast-rtf is the
  same as on v0.1.26 for every corpus file (10,313 dev, 3,414
  held-out), and their test suites pass. Fuzzing found nothing:
  `FuzzShown` 157.2M inputs, `FuzzPairs` 95.2M and `FuzzBuilder` 179.0M,
  5 minutes each.

## v0.1.26 (schema 0.2)

One meaning of white space for a block and its spans, checked by
`Validate` in every library; text without the content a file hides that
is the text the file shows; and what a review of the tests against
`blocktext`'s documentation found. Reported by go-fast-xml: a span could
start or end with a no-break space, which French puts before `:` `;` `?`
`!`.

- **A style or link covers no white space at its ends, as
  `unicode.IsSpace` reads it, the no-break spaces included.** Block ends
  were already trimmed of `unicode.IsSpace`, and `Validate` already
  checked block text with it. Span ends were trimmed only of the space,
  tab and line feed the builder writes, so a no-break space (U+00A0), the
  narrow one (U+202F) or another Unicode space at a span's end stayed in
  the span.
  - `blocktext`: a span with no display reason skips any of them at its
    ends when it closes, in `Cut`, and for a span carried past a `Cut`; a
    span over them only is dropped; two spans with only such white space
    between them join; `OpenText` gives the text less white space at both
    its ends, as `Close` would give such a span.
  - What does not change: a no-break space is still text where white
    space is collapsed, held back or cut at. `CutPoint` never cuts at one,
    and `Space` does not take one for white space. The zero-width space
    (U+200B) is not white space to `unicode.IsSpace`, and stays a letter.
- **Display reasons cover what the file declares, white space included,
  and taking their ranges out of the text gives the text the file
  shows.** Before, a span with display reasons was trimmed like a style,
  and `DisplayedText` kept one space where taking a passage out left two.
  Neither is right for every format: where Word hides " hidden" in
  "Closing hidden.", the file shows "Closing.", and the text without it
  was "Closing ."; where Word shows "a " and " b" around a hidden "x", it
  shows two spaces, and the text without it had one; where HTML has the
  same, a browser shows one.
  - `blocktext`: a span with display reasons covers the white space
    written while it is open. For a block with such a span, the builder
    also builds the text as it would be without their content, given what
    it is given while none is open, and `Finish` and `Cut` compare the
    two: white space that collapsing joins or drops once the content is
    gone (the space either side of a passage in HTML, white space at the
    end of the block, a line end that acted on text hidden) goes to the
    spans, and white space shown that they held is taken off them, or a
    span is cut in two around it. Taking the ranges out then gives that
    text exactly, in every mode, but in one case the model cannot
    express: white space shown that joined white space of another kind
    in a hidden passage (a line feed or tab), or that a hidden line break
    took the place of, is shown as the text has it. A block with no span
    with display reasons costs nothing more.
  - `hidden.Settle` keeps the range of a span with display reasons, white
    space included, and a span over white space only. A style or link on
    the same span, when the range has white space at its ends, becomes a
    span of its own, trimmed. go-fast-ooxml and go-fast-msbin, which
    collect spans run by run and give them to `Settle`, get both rules
    without code of their own.
  - `DisplayedText` and the renderers only take the ranges out, and trim
    the text but for code; the rule that kept one space where two were
    left is gone.
- **`Validate` checks it:** a span with a style or link that starts or
  ends with white space (`unicode.IsSpace`), in any kind of block, code
  included, is an error. A span with display reasons only may start or
  end with white space, or be white space only. The rules are in
  `Span`'s documentation and the README's text conventions.
- **The Markdown renderer writes one link for one link's spans a space
  apart,** as it did for spans that touch: a link whose text changes style
  at a space ("the" plain, "[annual] report" bold) is two spans, and was
  two links.
- **`Close` of a span already closed, or forgotten by `Reset`, does
  nothing.** It meant to, but the first `Close` takes closed spans off the
  end of the list, and a second one indexed past it and panicked.
- **Documentation made exact:** in `KeepLineEnds` a form feed is
  collapsed like a space, not a line end (CSS collapses it), which the
  `Mode` documentation did not say; `Append`'s documentation said "line and
  page separators as line feeds", which holds only in `Keep`; `CutPoint`'s
  "white space" is a space, tab or line feed.
- **Tests check the rules by the model's definition, not the code's.**
  The span checks of the random tests used their own copy of the builder's
  three white space characters, so they agreed with the code by
  construction and could not see this. They now use `unicode.IsSpace`, as
  `Validate` does, and the random input has no-break, narrow no-break and
  ideographic spaces. With the old builder, `TestRandom`, `TestRandomPairs`
  and `FuzzBuilder` fail at once. `TestShownText` and `FuzzShown` build
  each random block twice, with its hidden content in spans and without
  it, in every mode, with cuts and with both reasons, and check that
  taking the ranges out of the one gives the other; in the case the model
  cannot express, that only white space differs. New tests besides:
  `TestShownCases` (the cases above), `TestSpanUnicodeSpace` (the cases
  go-fast-xml found), `TestValidateSpanEnds`, `TestLineEnds` (each line
  end in each mode), `TestResetEmpty`, `TestCloseTwice`,
  `TestCloseAfterReset`, `TestCutPointNoBreak`, and `Settle` cases.
- **Measured.** With go-fast-html, go-fast-odf and go-fast-rtf on this
  and on v0.1.25, with spans on: 4 of 681 dev files change, all in
  go-fast-html and in spans only. (Corrected: this counted go-fast-email
  too, "4 of 937", and "315" held-out files below; its command has no
  flag for spans, so its part measured nothing.) Each is a hidden passage
  at the end of a block (cookie notices, dropdown help) that now covers
  the line break before it, which the block drops once the passage is
  gone; the text without hidden content is the same. One of 235
  held-out files changes. The Russian Wikipedia page whose hidden spans
  over a lone no-break space the first version of this release dropped
  does not change: those spans are what the file hides. The test suites
  of go-fast-pdf, go-fast-xml, go-fast-email and the go-fast command pass
  on this core as their working trees stood on 2026-11-29; in
  go-fast-ooxml, go-fast-msbin, go-fast-html, go-fast-odf and go-fast-rtf,
  tests whose expected spans the rules change fail (2, 1, 2, 4 and 1).
  Time, by CPU in one process, five passes, against the first version
  of this release: go-fast-html's 14 dev files with hidden content take
  about 3% more (0.200 s against 0.194 s on average); all 67 of its HTML
  and MHTML dev files are within the noise (0.266 s against 0.258 s).

## v0.1.25 (schema 0.2)

- **`blocktext.Builder.Pos`: where the next letter written will start in
  `Text()`**, asked for by go-fast-xml. A reader that cuts a long text where a
  word starts needs to know where the word's first letter lands before it
  writes the word. That depends on whether the builder writes the white
  space it is holding or drops it at the start of the block, a rule the
  reader would otherwise have to repeat. `Pos` follows the builder's own
  rule: after the white space held back, or 0 at the start of a block
  (unless `KeepIndent`). Like any position in `Text()`, it stays true as
  text is added, until `Cut` moves it back.
  - `TestRandomPairs` checks it before every piece of text that starts
    with a letter.

## v0.1.24 (schema 0.2)

What go-fast-xml and go-fast-msbin asked for before moving onto
`blocktext`, the tab fix go-fast-ooxml reported, and two faults the new
random test found.

- **`blocktext.Cut` and `CutPoint`: a block too long cut in two, its spans
  kept,** for go-fast-xml, whose own builder does it (`SplitAt`,
  `SplitWord`, `cutSpans`).
  - `Cut(at)` gives the text before byte `at` as a block, as `Finish` gives
    one, and keeps the text from `at` on as the start of the next. White
    space at the cut is trimmed from both, but as `KeepTrailing` and
    `KeepIndent` say. A span across the cut is in both blocks; spans still
    open stay open. It returns `took`, how many bytes the block took: a
    position the reader holds in `Text()` moves back by that much.
  - `CutPoint(limit)` is where to cut so the block holds no more than
    `limit` bytes: at the last white space past the first half of `limit`,
    else at the last character boundary at or before it, as go-fast-xml's
    `SplitAt` cuts.
  - To cut where a word starts (go-fast-xml's `SplitWord`): when the
    text's last white space is at `pos-1`, `Cut(pos-1)` keeps the word for
    the next block, and `took` is `pos`.
- **`blocktext.AppendClean`: `Append` in `Keep` mode for text the reader
  has already cleaned,** for go-fast-msbin's Word reader, which cleans
  text in its own loop: `Append` read it again, and moving onto the
  builder cost its Word batch about 14%; with this append in a scratch
  copy of core, about 1 to 2%, with the same output (go-fast-msbin's
  figures). Only the ends of the text are looked at, for the white space
  held back.
  - The caller guarantees that the text is what `clean.Append` with the
    builder's flags gives back unchanged: valid UTF-8; no control
    character but line feed and tab (no carriage return, form feed, line
    tabulation or next line); no line or paragraph separator; and, with
    `clean.Ligatures`, no ligature. `Removed` is not changed.
  - Built with the tag `blocktextcheck`, `AppendClean` checks the text and
    panics if it is not clean. Core's CI runs the `blocktext` tests with
    it.
- **`hidden.Settle` takes spans in any order.** It read the spans that
  carry a reason in order, and two that overlapped, or came out of order,
  made it slice backwards and panic: two spans with the same reason, the
  inner closed first and starting where the outer does, as
  `blocktext.Builder` records them when they close. The spans of each
  reason are now sorted when they are not in order, and overlapping ones
  are read as one. Wherever the old code did not panic, the result is the
  same.
  - go-fast-html, go-fast-odf and go-fast-rtf do not reach it: each
    closes a span with a reason before it opens the next. A reader that
    nests such spans would have.
- **`blocktext`: with `KeepTrailing`, a span still open at `Finish` ends
  at its text.** `Finish` wrote the white space kept at the end before it
  closed the spans still open, so they covered it.
- **`Finish` says that its spans are a new slice, the caller's to keep**
  (go-fast-msbin asked).
- **Tests.** `TestRandomPairs` and `FuzzPairs` run random operations on
  two builders: one appends clean text with `Append`, the other with
  `AppendClean`, and they must give the same, byte for byte; or one is cut
  at random places, and each letter must then have the same spans, style
  and display reasons in both. Their spans carry styles and display
  reasons, which `TestRandom`'s did not: that is how the two faults above
  were found. Each block is checked as valid, trimmed but as the builder
  keeps its ends, and with no span that has white space at an end.
  `hidden` has its first tests.
- **`blocktext`: a span no longer starts with a tab.** A span opened
  before white space kept as written (`Keep`) skipped spaces and line
  feeds at its start but not a tab: bold "\tbold" after "a" covered
  "\tbold", and `OpenText` gave the same. Now every white space the
  builder writes (space, tab, line feed) is skipped, as the join of
  v0.1.23 already counted it. Found by go-fast-ooxml. Span ends were
  right: white space after a span's text is held back, not written.
  - The random test and `FuzzBuilder` now check that no span has white
    space at either end; before, they checked a span's letters "give or
    take white space", which let this through.
  - Over the corpus with spans on, go-fast-html v0.8.1, go-fast-odf
    v0.4.0 and go-fast-rtf v0.4.0 have no span that starts with a tab in
    any of the 10,313 dev files: nothing of theirs changes.

## v0.1.23 (schema 0.2)

Follows v0.1.22 (`label`).

- **`blocktext` joins spans over white space.** A span that says what the
  last span says (style, link, reasons), with nothing but white space
  between them, extends it over that white space. In v0.1.21 spans were
  joined only when they touched, and since a span covers no white space at
  its ends, a run read in pieces could come out as several spans: moving
  go-fast-odf onto the builder split a bold "0 - Aut - H" into four. Now
  it is one, as go-fast-odf gave it and as go-fast-pdf joins the words of
  a run.
  - With go-fast-html v0.8.0, on v0.1.21 and on this, over the corpus
    with spans on: the spans of 75 of 10,313 dev files change, and nothing
    else; in each block that changes, the spans cover the same text but
    its white space, in fewer spans. Two hidden runs with a space between
    are one span again, as html v0.7.5 had it.
- **`blocktext.AppendRune`** adds one character, for a reader that reads
  a character at a time (go-fast-rtf): a printable ASCII character is
  written without the work of a run. A carriage return and a line feed
  added one at a time are two line ends, not a pair.

## v0.1.22 (schema 0.2)

- **`label` for page labels,** asked for by go-fast-pdf
  (`PDF_TO_CORE_LABEL.md`), whose Roman numerals and letters move here:
  - `RomanN(v, thousands)` writes a number with an M for each thousand,
    at most `thousands` of them, and "" past that; `LettersN(v, repeats)`
    writes Office's repeated letters with at most `repeats` of them. A
    PDF's page labels have no bound of their own; go-fast-pdf uses 64.
    `Roman` and `Letters` are `RomanN(v, 3)` and `LettersN(v, 30)`, and
    write what they wrote.
  - `ParseRoman(s)` reads a Roman numeral in either case and says
    whether `s` is one: exactly what `RomanN` writes for its value, with
    at most 64 thousands (`MaxParseThousands`). "IIII", "VX" and "XLX"
    are not numerals.

## v0.1.21 (schema 0.2)

- **`blocktext`: the text of a block, built in one place.** A reader
  appends the pieces it finds (`Append`, `AppendString`) in a white-space
  mode (`Collapse`: HTML, OpenDocument, XML; `Keep`: Word, RTF, the binary
  formats, CSS `pre`, `xml:space="preserve"`; `KeepLineEnds`: CSS
  `pre-line`), adds breaks (`LineBreak`, `LineEnd`, `Break`, `Space`),
  opens a span when an element starts and closes it when it ends (`Open`,
  `Close`), and ends the block with `Finish`: the text trimmed, its spans,
  its display reasons placed by `hidden.Settle`.
  - **The reader never holds a position.** White space is held back until
    text follows it and taken off before a line break; the builder keeps
    an open span's start true through that. go-fast-xml and go-fast-html
    each had a bug here (a span's start counted white space a line break
    took).
  - **The rules, the same for every library that uses it:**
    - text is cleaned by `clean.Append` as it is added;
    - line tabulation, next line (U+0085) and the line and paragraph
      separators (U+2028, U+2029) are line ends, as `clean` reads them:
      collapsed with other white space, or kept as line feeds;
    - a span covers no white space at its start or its end;
    - a span next to the last with the same style, link and reasons
      extends it;
    - a block that ends inside a span gives it the text so far, and the
      span goes on from the start of the next block.
  - **Checked:** unit tests of each mode and break, and a random test
    (20,000 sequences, fuzzed in CI as `FuzzBuilder`). It holds that the
    block is valid, that collapsed text has no two spaces and no space by
    a line break, and that each span covers exactly the letters written
    while it was open.
  - **Speed,** measured with go-fast-html moved onto it, against html
    v0.7.5, in instructions, one thread: -0.7 % on its 129 HTML, MHTML
    and Markdown dev files; -0.3 % on its 404 dev files with JSON, YAML
    and subtitles. Cycles were the same within the noise of the machine. A run of printable ASCII, with the single spaces in it,
    is copied in one piece; only other runs go through `clean`.

## v0.1.20 (schema 0.2)

- **Span functions, in the root package.** A span is a byte range of
  `Block.Text`, so every change to the text moves its spans, and the
  libraries each wrote that arithmetic out for themselves. go-fast-xml
  found a bug in its copy (a span's start counted white space that a
  line break later took away); go-fast-html has the same one with CSS
  `white-space: pre`. Written once here:
  - `AppendSpan(spans, s)`: appends a span, or extends the last when `s`
    starts where it ends with the same style, link and reasons; and
    `ExtendLastSpan(spans, s)`, the test and extension alone, for a reader
    that does more for a new span (go-fast-odf, go-fast-ooxml's Word and
    DrawingML readers, which charge a new link to their budget).
  - `AppendSpansShifted(dst, spans, n)`: spans moved `n` bytes, for text
    joined after other text or put before them (go-fast-ooxml and
    go-fast-msbin's runs of code, joined titles and notes; go-fast-rtf,
    go-fast-odf).
  - `AppendSpansIn(dst, spans, from, to, piece)`: the parts of spans in
    `[from, to)`, moved to offsets in that piece of the text, on
    character boundaries (go-fast-pdf's cut of a marker, go-fast-xml's
    pieces of a long block, trims in go-fast-html, go-fast-rtf and
    go-fast-ooxml's Visio reader).
  - `(*Block).SetDisplayWhole(reasons)`: reasons declared for the whole
    block, taken off its spans and table regions (go-fast-odf `whole`,
    go-fast-ooxml `hideWhole`, go-fast-rtf `displayWhole`, go-fast-html
    `hideBlock`, which agree, except that go-fast-odf's leaves a block
    with no text and no table as it is).
  - `(*Block).MarkerInText()`: a block's marker made part of its text,
    and its spans moved after it (go-fast-odf, twice, and go-fast-rtf).
    With no text it is the marker alone, where the copies left a space
    after it.

## v0.1.19 (schema 0.2)

- **`xmlscan`: a Start token has the whole name of its element.** A name
  longer than `MaxNameKept` (1,024 bytes) was cut at its Start token too,
  although `Name` said it was the name as written. Only the End token and
  the matching of end tags need the kept part. Now `Name` and `Local` give
  the whole name at the Start token, in a copy of its own (made only for
  such a name, so that a reader holding it finds it unchanged), and the
  End token gives the kept part as before (counted in `Stats.NamesCut`).
  Names of 1,024 bytes or fewer are handed out as before. Found by
  go-fast-ooxml: an Office 2003 custom property is named by its element,
  and ooxml's own 4 KiB cut and warning could not be reached.
  - **Cost:** a flag tested at each start tag; the copy is made in a
    call of its own. Measured in instructions against v0.1.18, one
    thread: +0.15 % on go-fast-ooxml's 788 corpus files (44 million start
    tags), +0.05 % on go-fast-xml's 9,335 dev files.

## v0.1.18 (schema 0.2)

- **`xmlscan`: names are valid UTF-8 too:** an element's (`Name`,
  `Local`, at its Start and its End), an attribute's (`AttrNameAt`, and
  the local name `AttrAt` and `AttrURIAt` give) and a processing
  instruction's target. A byte that is not part of a character is U+FFFD,
  counted in `Stats.InvalidUTF8` once (an element's at its Start). An end
  tag matches its start tag by the name so mended; a prefix is bound by
  its bytes as written. With v0.1.17's text and attribute values, all the
  scanner hands out is valid UTF-8, and the libraries need no check of
  their own (go-fast-xml kept one on names, which its fuzzing showed was
  needed).
  - **Cost:** a start tag whose names are ASCII pays a test at the end of
    each name (bytes beyond ASCII are marked in the table the name loops
    look up, and noted), a flag cleared and tested; End tokens pay
    nothing. This release measured in instructions against v0.1.17, one
    thread: +0.87 % on go-fast-ooxml's 788 corpus files (many small
    tags), +0.19 % on go-fast-xml's 9,335 dev files.
- **`charset.CutUTF8(s, n)`** cuts a string or a byte slice to at most `n`
  bytes without splitting a UTF-8 character (moving back at most three
  bytes), and neither trims nor mends: the cut that `xmlscan`, `clean`,
  go-fast-html, go-fast-xml and go-fast-ooxml each wrote for themselves.
  `xmlscan`'s attribute values and `clean`'s bounded labels use it; the
  cut of an element name keeps a copy written out, since a call there
  costs every tag.

## v0.1.17 (schema 0.2)

- **`xmlscan`: text and attribute values are valid UTF-8,** whatever the
  input. A byte of UTF-8 input that is not part of a character is U+FFFD,
  counted in the new `Stats.InvalidUTF8`, so that the readers of the
  scanner need no checks of their own and can report it alike
  (`text.unmapped_glyphs`). Before, such bytes were handed on, and each
  library mended them its own way: some with U+FFFD, some by dropping
  them, none counting them. The check is folded into the scans the
  scanner already makes: a value of printable ASCII, and short ASCII
  text, are not looked at again.
- **`charset`: `ValidUTF8` and `UTF8Len`,** the one check of UTF-8 in
  core, by the ranges each byte may take (RFC 3629). `ValidUTF8` agrees
  with `utf8.Valid` and is faster on text that is not all ASCII: it goes
  back to eight bytes at a time after each character beyond ASCII, where
  `utf8.Valid` reads the rest a byte at a time.
- **`clean` checks characters by their bytes** (`charset.UTF8Len`), not
  by decoding each with `utf8.DecodeRune`, and copies a two-byte
  character that needs nothing done without a call. Its output is the
  same, byte for byte (a test holds it to the former code on 100,000
  random inputs).
- **Cost,** measured on go-fast-ooxml v0.7.0's library in instructions:
  +0.74 % over its 788 corpus files and +0.49 % over its three large
  files, against v0.1.15. ooxml's own checks, which it can now drop,
  cost nothing measurable: they are on a few fields, not on the text.

## v0.1.16 (schema 0.2)

- **`envelope`, a new shared package:** what protects an encrypted
  package in its compound-file envelope (`Detect`: rights management, a
  password or certificates, or not stated) and one wording for each
  (`Message`, with the subject the library names: "Office document",
  "package"). go-fast-ooxml, go-fast-pdf and go-fast-msbin each had
  this test. It knows the envelope the .NET packaging classes write
  around an XPS document under rights management (licences in streams
  named `EUL-...`), which go-fast-pdf found and go-fast-ooxml's test
  missed. The password case says "with a password or for the owners of
  certificates", since [MS-OFFCRYPTO] allows either.
- **`opc`: `Package.Refund`** gives bytes back to the decompression
  budget, for a reader that counts them against a budget of its own
  (go-fast-pdf counts each page of an XPS document in page order). It
  was done with a negative `Charge`, which worked by how `Charge` is
  written, not by what it says.
- `cfbtest`'s package comment named it `msbintest`.

## v0.1.15 (schema 0.2)

- **`vba.ReadBytes` reports a damaged file even when the project cannot
  be read.** When the compound file opens but `Read` fails (no project,
  or its `dir` stream cannot be read), the error now comes with a
  `Project` that holds only `FileDamaged`; it was nil. When the file does
  not open, the `Project` is still nil. go-fast-ooxml asked for it, so
  that `ReadBytes` can replace its `cfb.Open` and `vba.Read`.

## v0.1.14 (schema 0.2)

Additions to the shared readers that their users asked for; nothing
they did before changes.

- **`xmlscan`:** `Stats.CharRefsReplaced` counts character references to
  no character XML allows (`&#0;`, a surrogate, a number past U+10FFFF),
  each read as U+FFFD, so that a library can report the replacement
  character as such (`text.unmapped_glyphs`). They are still counted in
  `Repairs` too.
- **`opc`:** `Written` gives the name of a part made by `FromParts` as
  `Part.Name` gives it (forward slashes, no leading slash), with its own
  capitals, as it does for a zip member.
- **`cfb` and `vba`:** the limits are exported, `cfb.MaxEntries`
  (262,144 directory entries) and `vba.MaxStream` (256 MiB), so that a
  message or document that states them follows them.
- **`vba`:** `Project.FileDamaged` is the compound file's `Damaged`, so
  that a caller of `ReadBytes` learns that the file was read past damage.
- **`vba`: a project that names UTF-16 (code page 1200 or 1201) is not
  read in pairs.** Its source is bytes in a code page; it is read as
  both copies before v0.1.12 read it, the ASCII kept and the rest U+FFFD
  and counted in `Undecoded`. Since v0.1.12 `charset` decoded it as
  UTF-16. go-fast-msbin found it.
- **`xmlscan` is faster in its default reading** (no spans, no entity
  resolver), for go-fast-ooxml above all: a start tag is tested for
  first and its span is set by the caller only when spans are on, and
  text of no more than one piece takes a short path that leaves out the
  checks that do nothing there. go-fast-ooxml v0.7.0 on this core runs
  0.7 % fewer instructions over its 788 corpus files and 0.6 % fewer on
  its three large files, a quarter and a third of what it gained over
  v0.6.0's own scanner (+2.80 % and +1.90 %, now +2.10 % and +1.27 %).
  Nothing read changes.

## v0.1.13 (schema 0.2)

- **Two more shared readers** (README, "Shared readers"): `rfc822`, the
  reading of Internet messages and MIME that go-fast-email had and
  go-fast-html had a copy of for MHTML, with email's reading of character
  sets; and `entity`, the HTML character references go-fast-html and
  go-fast-xml each had.

## v0.1.12 (schema 0.2)

- **Shared readers.** Nine packages that libraries each kept a copy of
  are here once (README, "Shared readers"): `charset`, `xmlscan`, `opc`,
  `cfb` (with `cfbtest`), `clean`, `symbol`, `label`, `hidden` and `vba`
  (with `vbatest`). Each keeps every fix its copies had. The libraries
  move to them in their own releases; nothing in the root package
  changes.
- **New in them:** `charset` decodes ISO-2022-JP and gives GBK byte 0x80
  as the euro sign; `xmlscan` has go-fast-xml's features as options
  (`Recover`, `Markup`, `Spans`, entity expansion, attributes by URI)
  beside go-fast-ooxml's interface; `opc` reads interleaved parts, which
  XPS uses, and opens a zip without a content-types table for the caller
  to judge (`Typed`); `label` has `Alpha`.
- **CI:** `xmlscan`'s worst-case timing test is skipped under the race
  detector, where it took the macOS job past its ten minutes.

## v0.1.11 (schema 0.2)

- **A continued block is joined past footnotes.** `Block.Continued`
  says that a block continues the nearest block of its kind before it,
  and footnotes may stand between the two: the notes at the foot of a
  page where a paragraph is cut, as go-fast-pdf gives them. The
  renderers joined a continued block only to the block written just
  before it, so such a paragraph stayed in two pieces with the notes
  between. Now, when only footnotes stand between them, `Text`,
  `Markdown`, `WriteText` and `WriteMarkdown` write the continued block
  first, joined, and the footnotes after it. Only footnotes are passed:
  any other block written between, such as a note, a heading, a footer
  included by `Furniture` or a part marker, keeps the pieces apart, as
  before. A part rendered by itself is unchanged, and so is the JSON.
- **README: go-fast-xml's row** names its 26 built-in profiles (was 13)
  and the children its profiles hand over.

## v0.1.10 (schema 0.2)

- **Two stored kinds, for Visio drawings in go-fast-ooxml:** `shape_data`
  (`StoredShapeData`), the data a shape of a drawing carries and does not
  draw, as a table after the shape's own text in its page; and
  `linked_data` (`StoredLinkedData`), a copy the file keeps of data from
  an outside source it links to, as a table in the stored part.
  `StoredKindNames` lists them, `Validate` accepts them, and the
  renderers leave them out unless `RenderOptions.Stored` or
  `StoredKinds` asks for them, like every stored kind. An addition: the
  schema is unchanged.

## v0.1.9 (schema 0.2)

- **`Format.Number` writes a whole number faster** through a plain format: text, digit placeholders with or without thousands grouping, perhaps a decimal point and decimals, text (`#,##0`, `0.00`, `"$"#,##0_)`, and so on), with no percent sign, scaling comma, exponent or fraction. A whole number under 10^15 is written straight from its digits; anything else takes the general steps as before. The output is the same: `TestWholeIsNumber` and the fuzz target `FuzzWhole` (in CI) hold it to the general steps over the LibreOffice table's codes, the built-in formats and codes at the edges, and an independent review compared 21.6 million calls more. On go-fast-msbin's numbers that miss its cache, a whole number takes 28 ns instead of 44. Measured in the libraries, with one worker: go-fast-msbin's 890 dev workbooks 1.45% faster (2.5% fewer instructions), go-fast-ooxml's Common Crawl batch about 1% faster and its corpus unchanged; the document JSON of all 3,248 workbooks is byte-identical.
- **A `Cache` not made by `NewCache` remembers nothing**, as the nil `*Cache` does. The zero value (`new(numfmt.Cache)`, or a `sync.Pool`'s `New` written so) panicked on its first `Number`. go-fast-msbin and go-fast-ooxml make theirs with `NewCache` and were not affected. Found by the review.

## v0.1.8 (schema 0.2)

- **`numfmt.Cache`: what `Format.Number` made of recent values, for a sheet's repeated values.** `NewCache(entries)`, `Cache.Number(f, dst, v, date1904)` and `Cache.Reset()`. A direct-mapped table keyed by the `*Format`, the value's bits and the date system, which starts at 64 entries and doubles, keeping its entries, up to the size given; `Reset` empties all of it and keeps its memory. `Cache.Number` gives `Format.Number`'s bytes and `Result` always: a test over the LibreOffice table at sizes from 1 to 65,536, and the fuzz target `FuzzCache`, now in CI, hold it. The nil `*Cache` is `Format.Number`. Measured in the libraries before release, with their output unchanged: go-fast-msbin's batch of 1,111 workbooks 7.9% faster at 4,096 entries with all workers, go-fast-ooxml's Common Crawl batch 1.6% faster at 256 with one worker. Each library sets its own size. An addition, using the standard library only.
- **CI fuzzes every target**, 20 s each, in a job of its own, and fails if a `Fuzz` function is not in its list.

## v0.1.7 (schema 0.2)

- **Package `numfmt`: a cell's value through its number format**, the engine go-fast-ooxml wrote and go-fast-msbin copied, moved here unchanged so that both use one: `Parse`, `General`, `Builtin`, `AppendGeneral`, `Format.Number`, `Format.Text`, `Format.PlainText`, `Format.IsDate`, `Result`. Its tests come with it, with the table of 7,392 formats and values that LibreOffice showed. The code is go-fast-ooxml v0.5.0's byte for byte, but for one comment naming the table's new place. An addition, using the standard library only.

## v0.1.6 (schema 0.2)

- **Package `ziprecover`: one way to open a zip archive, also one cut short**, for every library: `Open` gives a `*zip.Reader` with `inflate.Decompressor` registered. For an archive whose directory is lost, it finds the members by their own headers, makes a directory for them and returns a `Recovery`; `Recovery.Message` words the `input.repaired` warning. It is go-fast-ooxml's recovery, which go-fast-odf had copied, with two changes. A file cut short just after a zip stored in it was read as that stored zip, whose directory archive/zip finds at the file's end; it is now recovered. A stored member whose sizes follow its data (an EPUB's `mimetype`, as Go's zip writer makes it) ended the recovery; it now ends at its descriptor, found by its sizes and CRC-32. On 12,103 real files cut at 13 places each, it gives what that code gave in every other case, and opening them takes 31% less CPU. An addition, using the standard library and `inflate` only.
- **`inflate.Reader.InputOffset`**: where the stream ended, once `Read` has returned `io.EOF`. Fuzzed against the bytes `compress/flate` reads.

## v0.1.5 (schema 0.2)

- **Package `inflate`: a shared decompressor**, about twice as fast as the standard library (3,770 MB/s against `compress/flate`'s 1,740 on the deflated members of 3,783 ODF files). go-fast-pdf's decompressor, moved here so that every library can use it: `Raw` for zip members, `Zlib` for PDF streams, `Gzip` for `.gz` files, each in one pass into a slice; `NewRawReader` and `NewGzipReader` for a member or file too large to hold whole (they hold 96 KiB); and `Decompressor`, to register on a `zip.Reader` for its deflated members. Each gives the standard library's bytes, also for a damaged stream, with errors that tell the kinds of damage apart, and bounds its output with a limit. An addition: nothing else in core changes, and it uses the standard library only.

## v0.1.4 (schema 0.2)

- **`Text` and `Markdown` allocate their result once.** They size it from the document's text before rendering, and write into it directly instead of through a 4 KiB `bufio.Writer` over a builder that doubled as it grew. `WriteText` and `WriteMarkdown` write a `strings.Builder` or `bytes.Buffer` directly too; other writers are still buffered. On a document of 800 paragraphs, `Text` allocates 90 KB in 2 allocations instead of 355 KB in 12, and takes 14 µs instead of 35 µs. The output is unchanged: a test and the fuzz target render every document through each kind of writer and compare.

## v0.1.3 (schema 0.2)

- **`Table.RowLocs`** (JSON `row_locs`): where each row of a table came from, for a source that can say it (a byte span, an anchor, a box). Empty, or one `Location` per row in the order of `Rows`; `Validate` checks the count and each location. An addition: tables without it are written as before, and the schema stays 0.2.

## v0.1.2 (schema 0.2)

- **Seven shared warning codes** for events that several libraries raised under codes of their own, or not at all. Each library now raises the shared code, at the severity given, and never one of its own for the same event:
  - `text.control_characters_removed` (info), replacing `ooxml.`, `odf.`, `rtf.` and `msbin.control_characters_removed`, and raised now by pdf, html and email, which removed them silently;
  - `text.encoding_detected` (warning), for input that declares no encoding and is read in one recognised from its bytes (go-fast-html's `html.charset_detected` before its release);
  - `input.unread_content` (warning), replacing the four `…unread_content`;
  - `input.stream_damaged` (warning), replacing `…part_damaged` and `…properties_damaged`: a stream of the file, not a `Part` of the document;
  - `input.decrypted` (info), replacing `ooxml.` and `msbin.decrypted`, and raised now by pdf and odf;
  - `table.region_split` (info) and `table.formula_no_value` (info), replacing the libraries' codes of those names.
  
  Additions only: nothing in core changes, and the schema stays 0.2. The README says the rule.

- **Documentation.** The "Bounded input" convention and `WarnLimitExceeded` now say what a fixed bound must report. It must report anything that would appear in the output, names and metadata included, and always under `limit.exceeded` at `error`. A bound on data used only inside a library needs no warning, and a bound that ordinary files reach is raised. No code changes.

## v0.1.1 (schema 0.2)

- **Warnings are bounded.** `Part.Warn` and `Document.Warn` keep at most `MaxWarnings` (1000) warnings on a part or a document. Past that, each further warning is counted in one last warning, `warnings.omitted` (`WarnWarningsOmitted`). Its severity is the highest of those it counts, and its message begins with their number. The count is read back from that warning, so it survives copies of a part and a round trip through JSON. It is added last; an extractor that appends to `Warnings` directly may put entries after it, and such appends are not bounded. The count stops at 999,999,999. Past the bound `Warn` adds no entry, so `Has` does not see a warning that was only counted. Before this, a file that raised a warning per code page or per charset label could give hundreds of thousands of them, and JSON many times its own size.
- **`limit.exceeded` covers a library's fixed bounds.** The code was defined for `Options.Limits`; it now also reports what a library's own fixed bounds cut or leave out, with the message saying which bound. The README's "Bounded input" convention says so.
- The schema stays 0.2. Parts and documents with fewer than 1000 warnings are as before.

## v0.1.0 (schema 0.2)

The first release: the shared document model and extractor interface used by go-fast-pdf, go-fast-ooxml, go-fast-odf, go-fast-html, go-fast-rtf and go-fast-email.

- **Model.** `Document`, `Part`, `Block`, `Table`, `Image`, `Warning`, with JSON that has `[]` and never `null` for the lists a consumer iterates. `Validate` checks a document against the extractor contract and the text conventions.
- **Extractor interface.** `Extractor`, `Options` (workers, images, spans, password and keys, cells, part range, limits, child dispatcher) and the shared errors. `Options.ExtractChild` always returns a document for an embedded file, with a `child.*` warning when it was not extracted.
- **Display.** What a file declares about showing its content: `hidden` and `no_ink`, on blocks, spans, table regions and parts. Nothing else about visibility is judged.
- **Stored data.** The stored part and `Attrs["stored"]`, with thirteen kinds; `StoredKindNames()` lists them.
- **Closed sets.** `Attrs["stored"]`, `Attrs["type"]` on a note and `Attrs["role"]` take only the package's `Stored*`, `Note*` and `Role*` values, and `Validate` rejects any other.
- **Rendering.** `Markdown()`, `Text()`, `WriteMarkdown` and `WriteText`, with `RenderOptions` for furniture, stored data, part markers, display exclusion and children. `AddRenderFlags` gives every command the same five flags.
- **Budgets.** `TextBudget` (`Limits.MaxTextBytes`, with `BlockCost` and `CellCost`) and `DecodeBudget` (`Limits.MaxDecodedBytes`), shared with embedded documents through the context. `TextBudget.Exhaust` and `DecodeBudget.Settle`.
- **Ligatures.** `Ligature`, `ExpandLigatures` and `AppendLigatures` for the seven presentation-form ligatures.

### Schema history

- **0.2 (2026-11-20).** `Hidden` became `Display`, with only the reasons a file declares (`hidden`, `no_ink`); `hidden_checked` and the `text.hidden` warning were removed. Later in 0.2, two rules narrowed what an extractor may write without changing the shape: a thematic break is always `native`, and the values of `stored`, a note's `type` and `role` are closed sets.
- **0.1 (2026-11-18).** Agreed with go-fast-pdf over two review rounds.
