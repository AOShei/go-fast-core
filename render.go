package gofastcore

import (
	"bufio"
	"bytes"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RenderOptions controls Markdown and plain-text output. The zero value
// is the default.
type RenderOptions struct {
	// Furniture includes running headers and footers, which are dropped
	// by default.
	Furniture bool
	// Stored includes stored data: the stored part (macro code, defined
	// names, document variables and other data the file shows nowhere),
	// and blocks of other parts whose Attrs[AttrStored] is set, such as
	// the scripts of a PDF page. Both are left out by default.
	Stored bool
	// StoredKinds includes only the stored data of the kinds named (values
	// of Attrs[AttrStored], such as StoredMarkupComment or
	// StoredFieldCode), wherever it is: in the stored part or in any other
	// part. A block of the stored part with no kind is included only by
	// Stored. Stored includes every kind, whatever StoredKinds says.
	StoredKinds []string
	// PartMarkers emits a line before each part so that positions survive
	// in the rendered text: "<!-- page 3 -->" in Markdown, "[page 3]" in
	// plain text.
	PartMarkers bool
	// LocMarkers emits a line before each block that has a place
	// (Block.Loc), so that a citation survives chunking of the rendered
	// text: the block's part, then its Loc's fields under their JSON
	// names, "<!-- loc page 3 bbox=72,90,540,130 -->" in Markdown (a
	// comment, not shown), "[loc body 1 offset=1234 length=310]" in plain
	// text. offset is written whenever length is, 0 included. A value
	// that is empty or holds a space, a quote, "=", "]", "--", a control
	// character (a tab or line end too) or bytes that are not UTF-8 is
	// written quoted, as Go quotes strings; in Markdown "--" in it is written "-\x2d", so that
	// the line stays one comment and strconv.Unquote gives the value
	// back. A block run on to the one before it (a continued
	// paragraph or table) is part of that block's text and gets no line
	// of its own. In Markdown the line ends a list or quote: the items
	// after it begin another.
	LocMarkers bool
	// ExcludeDisplay leaves out content the file declares with any of the
	// given reasons. The default is to include everything. Excluding
	// DisplayNoInk also leaves out the searchable text layer of scanned
	// PDF pages, which would then render empty.
	ExcludeDisplay Display
	// Children renders the documents in Document.Children after the
	// document's own parts, depth first, each after a line that names it:
	// "<!-- child 2: report.pdf -->" in Markdown, "[child 2: report.pdf]"
	// in plain text. A nested child is numbered by its path ("child 2.1").
	// A child that was listed but not extracted gives its line only. The
	// same options apply to every child. Children nested more than 64
	// deep are not rendered: no extractor nests them so deep, and the
	// bound stops a tree built by hand with a cycle in it.
	Children bool
}

// Markdown renders the document (not its children) as Markdown with
// default options.
func (d *Document) Markdown() string {
	var sb strings.Builder
	sb.Grow(d.sizeHint(true))
	d.WriteMarkdown(&sb, nil)
	return sb.String()
}

// Text renders the document (not its children) as plain text with default
// options, for consumers such as embedding pipelines that do not want
// Markdown syntax. Blocks are separated by blank lines, tables are
// tab-separated, and images contribute their alt text.
func (d *Document) Text() string {
	var sb strings.Builder
	sb.Grow(d.sizeHint(false))
	d.WriteText(&sb, nil)
	return sb.String()
}

// WriteMarkdown renders the document's parts to w as Markdown.
//
// Text that would be read as Markdown structure at the start of a line
// ("# ", "> ", "- ", "1. ", the start of an HTML block such as "<div" or
// "<!--", a link reference definition "[x]: ") is escaped, so a
// paragraph stays a paragraph. Inline characters are not escaped. Each
// list item is an item of its own: one whose marker Markdown does not
// read as a list marker ("a)", "4.2.1") is a bullet item that begins
// with its marker ("- a) text"). A footnote is a paragraph that begins
// with its mark, "\[^1]: text", not a footnote definition, which
// renderers leave out when no reference is written to it. Of Spans,
// links are rendered, as [text](<address>), and so are the links of table
// cells; formatting is not.
func (d *Document) WriteMarkdown(w io.Writer, opts *RenderOptions) error {
	return d.render(w, opts, true)
}

// WriteText renders the document's parts to w as plain text.
func (d *Document) WriteText(w io.Writer, opts *RenderOptions) error {
	return d.render(w, opts, false)
}

// Markdown renders a single part as Markdown with default options. Those
// leave out stored data and running headers and footers, so a stored part
// renders as "". To render one with other options, or parts one after
// another as one document, write them with a Renderer.
func (p *Part) Markdown() string { return p.render(true) }

// Text renders a single part as plain text with default options, as
// Markdown does.
func (p *Part) Text() string { return p.render(false) }

// render writes d as a Renderer opened on d writes it a part at a time.
func (d *Document) render(w io.Writer, opts *RenderOptions, md bool) error {
	r := newRenderer(w, md)
	r.open(d, opts)
	for i := range d.Parts {
		r.part(&d.Parts[i])
	}
	r.children(d.Children)
	return r.finish()
}

// maxRenderDepth bounds the recursion into Children, for a tree built by
// hand with a cycle in it; extractors' own depth limits are far lower.
const maxRenderDepth = 64

// doc writes the parts and the children of a document among children, at
// path ("2.") and depth.
func (r *Renderer) doc(d *Document, path string, depth int) {
	for i := range d.Parts {
		r.part(&d.Parts[i])
	}
	if !r.opts.Children || depth >= maxRenderDepth {
		return
	}
	for i, c := range d.Children {
		if c == nil {
			continue
		}
		n := path + strconv.Itoa(i+1)
		r.marker(childLabel(c, n, ""))
		r.doc(c, n+".", depth+1)
	}
}

// marker writes a line that says where the following text comes from.
func (r *Renderer) marker(label string) {
	r.flushHeld()
	if r.any {
		r.w.WriteString("\n\n")
	}
	if r.md {
		r.w.WriteString("<!-- " + strings.ReplaceAll(label, "--", "- -") + " -->")
	} else {
		r.w.WriteString("[" + label + "]")
	}
	r.any, r.prev = true, KindInvalid
}

func (p *Part) render(md bool) string {
	var sb strings.Builder
	sb.Grow(p.sizeHint(md))
	r := newRenderer(&sb, md)
	r.part(p)
	r.finish()
	return sb.String()
}

// sink is what the Renderer writes to.
type sink interface {
	io.Writer
	io.StringWriter
	io.ByteWriter
}

// newRenderer returns a Renderer that writes to w. A strings.Builder or a
// bytes.Buffer is written to directly, since a buffer in front of it would
// only copy the text once more; any other writer through a bufio.Writer.
// It has the default options and no document opened (open).
func newRenderer(w io.Writer, md bool) Renderer {
	switch s := w.(type) {
	case *strings.Builder:
		return Renderer{w: s, md: md}
	case *bytes.Buffer:
		return Renderer{w: s, md: md}
	}
	bw := bufio.NewWriter(w)
	return Renderer{w: bw, buf: bw, md: md}
}

// Renderer renders a document as Markdown or plain text a part at a time,
// as WriteMarkdown and WriteText render it whole. NewMarkdownRenderer and
// NewTextRenderer open it on a writer, with the options and the fields of
// the document before its parts (the zero Renderer is not ready for use);
// WritePart writes each part, WriteChildren the document's children and
// Close ends it. WriteMarkdown and WriteText are built on it, so the
// bytes are the same whether the parts are given one at a time or in a
// Document.
//
// What is carried from one part to the next is carried as in a Document:
// footnotes that follow a block, held back so that a block continued past
// them (on the next page) is joined to it before they are written; the
// kind of the block written last and the columns of the table written
// last, against which a continued block of the next part is joined. A
// Renderer keeps no reference to a part once WritePart returns, but
// through the footnotes it holds back: it copies their blocks, which
// share their text, spans, table and attributes with the part's, and
// those must not be changed before Close.
//
// A Renderer writes blocks without a trailing newline; the separator that
// belongs between two blocks is chosen when the second one is written.
type Renderer struct {
	w    sink
	buf  *bufio.Writer // the buffer in front of the writer, if any
	opts RenderOptions
	md   bool
	any  bool // something has been written
	prev Kind // kind of the last block written; KindInvalid after a marker
	cols int  // columns of the last table written
	// linked is the text of the block being written with its links as
	// Markdown links, or "" if it has none.
	linked string
	// held are footnotes not yet written, which followed the last block
	// written: a continued block that continues that block is written
	// before them, joined to it (see block). flushing is set while they
	// are written.
	held     []heldBlock
	flushing bool
	// inStored is set while the blocks of the stored part are written.
	inStored bool
	// cur is the part whose blocks are being written (LocMarkers).
	cur *Part
	// list are the list items open in the Markdown written, outermost
	// first, while list items are written one after another (listItem).
	list []listLevel

	// label is the line that names the document opened, a child written
	// as a document of its own, until it is written: before the first
	// thing written after it.
	label string
	// nchildren counts the children written by WriteChildren, which are
	// numbered on from those before them.
	nchildren int
	state     writerState
}

// open sets the options, and the line that names d first where d is a
// child written as a document of its own (Separate): as it would follow
// its parent's parts, with the parent it is in.
func (r *Renderer) open(d *Document, opts *RenderOptions) {
	if opts != nil {
		r.opts = *opts
	}
	if d == nil {
		return
	}
	if o := d.Source.Origin; o != nil && o.Path != "" {
		r.label = childLabel(d, o.Path, o.Parent)
	}
}

// begin writes the line that names the document, if it is due.
func (r *Renderer) begin() {
	if r.label != "" {
		label := r.label
		r.label = ""
		r.marker(label)
	}
}

// children writes the children of the document opened, numbered on from
// those written before them.
func (r *Renderer) children(cs []*Document) {
	r.begin()
	if !r.opts.Children {
		r.nchildren += len(cs)
		return
	}
	for _, c := range cs {
		r.nchildren++
		if c == nil {
			continue
		}
		n := strconv.Itoa(r.nchildren)
		r.marker(childLabel(c, n, ""))
		r.doc(c, n+".", 1)
	}
}

// storedWanted reports whether the options include stored data of the
// given kind ("" for a block of the stored part that names none).
func (r *Renderer) storedWanted(kind string) bool {
	return r.opts.Stored || kind != "" && slices.Contains(r.opts.StoredKinds, kind)
}

func (r *Renderer) finish() error {
	r.begin()
	r.flushHeld()
	if r.any {
		r.w.WriteByte('\n')
	}
	if r.buf == nil {
		return nil
	}
	return r.buf.Flush()
}

// sizeHint is about the length of the document's own parts rendered with
// default options, so that Text and Markdown can allocate their result
// once. Furniture and stored data, which the defaults leave out, are not
// counted; Markdown's syntax is allowed for roughly. A hint too small
// only costs the builder a reallocation.
func (d *Document) sizeHint(md bool) int {
	n := 0
	for i := range d.Parts {
		n += d.Parts[i].sizeHint(md)
	}
	return n
}

func (p *Part) sizeHint(md bool) int {
	if p.Kind == PartStored {
		return 0
	}
	n := 0
	for i := range p.Blocks {
		b := &p.Blocks[i]
		if b.Kind.Furniture() || b.Attrs[AttrStored] != "" {
			continue
		}
		n += len(b.Text) + len(b.Marker) + 2 // 2: the separator before it
		if md {
			n += 8 // a marker, a prefix or a fence, about
		}
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				n++
				for _, c := range row {
					n += len(c) + 1
					if md {
						n += 2
					}
				}
			}
		}
	}
	return n
}

func (r *Renderer) part(p *Part) {
	r.begin()
	if p.Display&r.opts.ExcludeDisplay != 0 {
		return
	}
	if p.Kind == PartStored && !r.opts.Stored {
		// Only some kinds are wanted: the part is written, marker and
		// all, only if one of its blocks is.
		if !slices.ContainsFunc(p.Blocks, func(b Block) bool { return r.storedWanted(b.Attrs[AttrStored]) }) {
			return
		}
		r.inStored = true
		defer func() { r.inStored = false }()
	}
	r.cur = p
	if r.opts.PartMarkers {
		label := p.Kind.String() + " " + strconv.Itoa(p.Number)
		if p.Name != "" {
			label += ": " + oneLine(p.Name)
		}
		r.marker(label)
	}
	for i := range p.Blocks {
		r.block(&p.Blocks[i])
	}
	// Nothing refers to the part once its blocks are written: footnotes
	// held back have their own copy (block).
	r.cur = nil
}

func (r *Renderer) skip(b *Block) bool {
	switch {
	case (b.Attrs[AttrStored] != "" || r.inStored) && !r.storedWanted(b.Attrs[AttrStored]):
		return true
	case b.Kind.Furniture() && !r.opts.Furniture:
		return true
	case b.Kind == KindTable:
		// A table whose cells hold no text shows nothing: what it holds
		// (a formula, a value the cell does not show) is in its cells'
		// details, in JSON.
		return b.Table == nil || len(b.Table.Rows) == 0 || len(b.Table.Rows[0]) == 0 || b.Table.noText()
	case b.Kind == KindImage && !r.md:
		return b.Text == ""
	case b.Kind == KindThematicBreak && !r.md:
		// Plain text already separates blocks with a blank line.
		return true
	}
	return false
}

// joinable reports whether a continued block of kind k can be run on to
// the block before it.
func joinable(k Kind) bool {
	switch k {
	case KindParagraph, KindListItem, KindQuote, KindCaption, KindFootnote, KindNote:
		return true
	}
	return false
}

// block writes b, or holds it back if it is a footnote.
//
// A continued block continues the nearest block of its kind before it,
// and footnotes may stand between the two: those at the foot of the page
// where a paragraph is cut. So footnotes that follow a written block are
// held back until the next block that is written. If that block is
// joined to the block before the footnotes, it is written first, joined,
// and the footnotes are held on, until a block that is not joined, a
// marker or the end; otherwise the footnotes are written before it, as
// they stand. Only footnotes are held: any other block written between
// the two pieces, such as a footer included by Furniture, keeps them
// apart. Blocks left out (furniture, stored data, excluded content) are
// not written, so they stand between nothing.
func (r *Renderer) block(b *Block) {
	orig := b
	r.linked = ""
	if r.md && b.Kind != KindCode && b.Kind != KindFormula && b.Kind != KindImage && b.Kind != KindThematicBreak {
		// Links are written into the text before excluded passages are
		// taken out of it, since their places are in the text as it is.
		r.linked, _ = linkedText(b, r.opts.ExcludeDisplay)
	}
	if exclude := r.opts.ExcludeDisplay; b.Display&exclude != 0 {
		if b.DisplayWhole()&exclude != 0 {
			return
		}
		shown := *b
		if b.Table != nil {
			shown.Table = b.Table.displayed(exclude)
		} else if shown.Text = b.DisplayedText(exclude); shown.Text == "" && b.Kind != KindImage && b.Kind != KindThematicBreak {
			return
		}
		b = &shown
	}
	if r.skip(b) {
		return
	}
	if b.Kind == KindFootnote && !r.flushing && (len(r.held) > 0 || r.prev != KindInvalid && r.prev != KindFootnote) {
		// Held as the document gives it: written later through block
		// again, which takes the same steps to the same block. Its part
		// is copied without its blocks, so that the part, which
		// WritePart's caller may let go, need not be kept.
		h := heldBlock{b: *orig, part: *r.cur}
		h.part.Blocks, h.part.Warnings = nil, nil
		r.held = append(r.held, h)
		return
	}
	// A continued table is run on to the one before it if it has the
	// same columns: its rows follow as rows of that table.
	table := b.Kind == KindTable
	joined := b.Continued && b.Kind == r.prev && (joinable(b.Kind) || table && len(b.Table.Rows[0]) == r.cols)
	if !joined && len(r.held) > 0 {
		linked := r.linked
		r.flushHeld()
		r.linked = linked
	}
	if r.opts.LocMarkers && !joined && b.Loc != (Location{}) {
		r.marker(locLabel(r.cur, &b.Loc, r.md))
	}
	switch {
	case !r.any:
	case joined && !r.md && !table:
		r.w.WriteByte(' ')
	case joined, r.prev == KindListItem && b.Kind == KindListItem:
		// A single newline keeps a Markdown paragraph, quote or list going.
		r.w.WriteByte('\n')
	default:
		r.w.WriteString("\n\n")
	}
	if r.md {
		r.markdown(b, joined)
	} else {
		r.plain(b, joined)
	}
	r.any, r.prev = true, b.Kind
	if table {
		r.cols = len(b.Table.Rows[0])
	}
}

// heldBlock is a footnote held back, and the part it stands in, without
// its blocks.
type heldBlock struct {
	b    Block
	part Part
}

// flushHeld writes the footnotes held back, in order.
func (r *Renderer) flushHeld() {
	if len(r.held) == 0 {
		return
	}
	held, inStored, cur := r.held, r.inStored, r.cur
	// Each footnote passed the checks of block where it stood; the stored
	// part may have begun since, which must not leave it out.
	r.held, r.inStored, r.flushing = nil, false, true
	for i := range held {
		h := &held[i]
		r.cur = &h.part // its place is in the part it stood in
		r.block(&h.b)
	}
	r.cur = cur
	r.inStored, r.flushing = inStored, false
	clear(held)
	r.held = held[:0]
}

func (r *Renderer) markdown(b *Block, joined bool) {
	w := r.w
	if r.linked != "" {
		// Its text with its links written as links.
		c := *b
		c.Text = r.linked
		b = &c
	}
	switch b.Kind {
	case KindHeading:
		w.WriteString(strings.Repeat("#", min(max(int(b.Level), 1), 6)))
		w.WriteByte(' ')
		if b.Marker != "" {
			// A numbered heading: "## 2.3 Scope".
			w.WriteString(oneLine(b.Marker))
			w.WriteByte(' ')
		}
		w.WriteString(oneLine(b.Text))

	case KindListItem:
		if joined && len(r.list) > 0 {
			// Its text goes on in the item it continues.
			top := &r.list[len(r.list)-1]
			top.text = top.text || strings.TrimSpace(b.Text) != ""
			rest := strings.Repeat(" ", top.col)
			r.lines(b.Text, rest, rest)
			break
		}
		marker, text, apart := r.listItem(b)
		if apart {
			w.WriteByte('\n')
		}
		indent := r.list[len(r.list)-1].col - len(marker) - 1
		rest := strings.Repeat(" ", indent+len(marker)+1)
		r.lines(text, strings.Repeat(" ", indent)+marker+" ", rest)

	case KindQuote:
		prefix := strings.Repeat("> ", max(int(b.Level), 1))
		r.lines(withMarker(b, joined), prefix, prefix)

	case KindCode:
		fence := "```"
		for strings.Contains(b.Text, fence) {
			fence += "`"
		}
		w.WriteString(fence)
		w.WriteString(b.Language)
		w.WriteByte('\n')
		w.WriteString(b.Text)
		if !strings.HasSuffix(b.Text, "\n") {
			w.WriteByte('\n')
		}
		w.WriteString(fence)

	case KindTable:
		r.markdownTable(b.Table, joined)

	case KindImage:
		href := ""
		if b.Image != nil {
			href = b.Image.Href
		}
		if href != "" {
			w.WriteByte('[')
		}
		w.WriteString("![")
		w.WriteString(strings.NewReplacer("[", "\\[", "]", "\\]").Replace(oneLine(b.Text)))
		w.WriteString("](")
		if b.Image != nil {
			w.WriteString(strings.NewReplacer(" ", "%20", ")", "%29").Replace(b.Image.ID))
		}
		w.WriteByte(')')
		if href != "" {
			w.WriteString("](" + linkDestination(href, false) + ")")
		}

	case KindFootnote:
		// A paragraph that begins with its mark: "\[^1]: text", escaped
		// so that no renderer takes it for a footnote's definition, which
		// a renderer leaves out when no reference to it is written, and
		// none is (the reference stands in a block's text, and the
		// libraries do not give where).
		first := ""
		if b.Marker != "" && !joined {
			first = `\[^` + oneLine(b.Marker) + "]: "
		}
		r.lines(b.Text, first, "")

	case KindThematicBreak:
		w.WriteString("---")

	case KindFormula:
		// Its marker is its number: inside the display as \tag* where
		// the formula is LaTeX (drawn at the right, as given), else on the
		// line after it.
		mark := ""
		if b.Marker != "" && !joined {
			mark = oneLine(b.Marker)
		}
		tag := mark != "" && b.Attrs[AttrNotation] == NotationLaTeX && !strings.ContainsAny(mark, "{}\\")
		w.WriteString("$$\n")
		w.WriteString(b.Text)
		if tag {
			w.WriteString(" \\tag*{" + mark + "}")
		}
		w.WriteString("\n$$")
		if mark != "" && !tag {
			w.WriteByte('\n')
			w.WriteString(escapeLine(mark))
		}

	default: // paragraph, caption, note, header, footer, unknown
		r.lines(withMarker(b, joined), "", "")
	}
}

// listLevel is a list item open in the Markdown written: its level and
// the column at which its text begins.
type listLevel struct {
	level, col int
	text       bool // it has text (a paragraph, in Markdown)
}

// listItem opens b, a list item that does not continue the one before
// it, among the items open (r.list), and returns the marker and the text
// to write for it.
//
// An item is written at the column where the text of the nearest item
// open before it at a lower level begins, so that Markdown reads it as
// that item's child, and at column 0 where there is none: a level the
// source skips is no deeper in Markdown, and a list that resumes after
// another block begins at the margin, never indented as code. So every
// item is an item of its own in a CommonMark or GFM renderer, never run
// into the text of the one before it.
//
// An ordered item's marker is its own where Markdown reads it as one (1
// to 9 digits and "." or ")"); any other marker ("a)", "(i)", "4.2.1",
// "Article 1") is the start of the text of a bullet item ("- a) text"),
// kept as the text it is.
//
// apart is set where the item must be set apart from the one before it by
// a blank line: the first item under another, right after that item's
// text, which it would otherwise interrupt, and which CommonMark lets an
// item do only if it has text and, if ordered, begins at 1. Else its line
// would be read as more of that text, or an empty bullet as the line under
// a heading.
func (r *Renderer) listItem(b *Block) (marker, text string, apart bool) {
	if r.prev != KindListItem {
		r.list = r.list[:0]
	}
	level := max(int(b.Level), 1)
	n := len(r.list)
	for len(r.list) > 0 && r.list[len(r.list)-1].level >= level {
		r.list = r.list[:len(r.list)-1]
	}
	indent := 0
	// Right after its parent's text, if it has any.
	under := len(r.list) > 0 && len(r.list) == n && r.list[n-1].text
	if n := len(r.list); n > 0 {
		indent = r.list[n-1].col
	}
	marker, text = "-", b.Text
	if b.Ordered {
		switch m := oneLine(b.Marker); {
		case m == "":
			marker = "1."
		case orderedMarker(m):
			marker = m
		case text == "":
			text = m
		default:
			text = m + " " + text
		}
	}
	first, _, _ := strings.Cut(text, "\n")
	apart = under && (strings.TrimLeft(first, " \t") == "" || marker != "-" && !startsAtOne(marker))
	r.list = append(r.list, listLevel{level, indent + len(marker) + 1, strings.TrimSpace(text) != ""})
	return marker, text, apart
}

// startsAtOne reports whether the ordered list marker m numbers its item
// 1 ("1.", "01)").
func startsAtOne(m string) bool {
	return strings.TrimLeft(m[:len(m)-1], "0") == "1"
}

// orderedMarker reports whether m is the marker of an ordered list item
// in CommonMark: 1 to 9 digits followed by "." or ")".
func orderedMarker(m string) bool {
	n := 0
	for n < len(m) && m[n] >= '0' && m[n] <= '9' {
		n++
	}
	return n >= 1 && n <= 9 && n+1 == len(m) && (m[n] == '.' || m[n] == ')')
}

// withMarker is the text of a block whose kind has no place of its own
// for a marker (a paragraph, quote, caption, note, header or footer), with
// its marker, if it has one, in front of the first line: the label a
// reader sees there ("À savoir", "Article 3"). A block run on to the one
// before it has none of its own. In Markdown the line is escaped whole,
// so a marker such as "1." does not make the paragraph a list.
func withMarker(b *Block, joined bool) string {
	if b.Marker == "" || joined {
		return b.Text
	}
	if b.Text == "" {
		return oneLine(b.Marker)
	}
	return oneLine(b.Marker) + " " + b.Text
}

// lines writes text with first before its first line and rest before
// every following line, escaping each line's leading Markdown marker.
func (r *Renderer) lines(text, first, rest string) {
	prefix := first
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			r.w.WriteByte('\n')
		}
		r.w.WriteString(prefix)
		r.w.WriteString(escapeLine(line))
		prefix = rest
	}
}

// escapeLine backslash-escapes whatever at the start of line would make
// Markdown read it as structure: a heading, quote, list item, rule, setext
// underline, code fence, indented code, an HTML block or a link reference
// definition.
func escapeLine(line string) string {
	s := strings.TrimLeft(line, " \t")
	if s == "" {
		return s
	}
	follows := func(i int) bool { return i == len(s) || s[i] == ' ' || s[i] == '\t' }
	switch c := s[0]; {
	case c == '#':
		n := 0
		for n < len(s) && s[n] == '#' {
			n++
		}
		if n <= 6 && follows(n) {
			return `\` + s
		}
	case c == '>':
		return `\` + s
	case c == '-' || c == '+' || c == '*' || c == '_' || c == '=':
		// "- item", or a line made only of the marker: "---", "* * *", "===".
		if (c != '_' && c != '=' && follows(1)) || strings.Trim(s, string(c)+" \t") == "" {
			return `\` + s
		}
	case c == '`' || c == '~':
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			return `\` + s
		}
	case c == '<':
		// Every start of a CommonMark HTML block (its kinds 1 to 7: a
		// tag, a closing tag, "<!--", "<?", "<!" and "<![CDATA[") is "<"
		// followed by a letter, "/", "!" or "?". The block would take the
		// line, and up to its end the lines after it, as HTML. Some such
		// lines start none: "<https://x>", an autolink, is then shown as
		// the text it is, its brackets included, not as a link.
		if len(s) > 1 && (isASCIILetter(s[1]) || s[1] == '/' || s[1] == '!' || s[1] == '?') {
			return `\` + s
		}
	case c == '[':
		// "[label]: destination" defines a link and is not shown. A
		// label may go on over the next lines, so a "[" with no "]" after
		// it on the line is escaped too. A link the renderer writes,
		// "[text](<address>)", has "(" after its "]".
		if end := closingBracket(s); end < 0 || end+1 < len(s) && s[end+1] == ':' {
			return `\` + s
		}
	case c >= '0' && c <= '9':
		n := 0
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n <= 9 && n < len(s) && (s[n] == '.' || s[n] == ')') && follows(n+1) {
			return s[:n] + `\` + s[n:]
		}
	}
	return s
}

func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// closingBracket returns the place in s of the first "]" not escaped by a
// backslash, or -1.
func closingBracket(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case ']':
			return i
		}
	}
	return -1
}

func (r *Renderer) markdownTable(t *Table, joined bool) {
	w := r.w
	cols := len(t.Rows[0])
	var links map[[2]int]string
	for _, c := range t.Cells {
		if c.Href != "" {
			if links == nil {
				links = map[[2]int]string{}
			}
			links[[2]int{c.Row, c.Col}] = c.Href
		}
	}
	// row is the place of the row in t.Rows; -1 for an empty header.
	writeRow := func(row int) {
		w.WriteByte('|')
		for c := range cols {
			w.WriteByte(' ')
			if row >= 0 && c < len(t.Rows[row]) {
				text := t.Rows[row][c]
				if href, ok := links[[2]int{row, c}]; ok && text != "" {
					w.WriteByte('[')
					w.WriteString(markdownCell(linkTextEscaper.Replace(text)))
					w.WriteString("](")
					w.WriteString(linkDestination(href, true))
					w.WriteByte(')')
				} else {
					w.WriteString(markdownCell(text))
				}
			}
			w.WriteString(" |")
		}
	}
	// The rows of a continued table carry on the table before it.
	if joined {
		for i := range t.Rows {
			if i > 0 {
				w.WriteByte('\n')
			}
			writeRow(i)
		}
		return
	}
	// Markdown tables need exactly one header row. With no declared
	// header an empty one is emitted so that data is not mislabeled; with
	// several, the extra header rows follow as ordinary rows.
	first := 0
	if t.HeaderRows > 0 {
		writeRow(0)
		first = 1
	} else {
		writeRow(-1)
	}
	w.WriteString("\n|")
	for range cols {
		w.WriteString(" --- |")
	}
	for i := first; i < len(t.Rows); i++ {
		w.WriteByte('\n')
		writeRow(i)
	}
}

var markdownCellEscaper = strings.NewReplacer("|", "\\|", "\r\n", "<br>", "\n", "<br>", "\r", "<br>")

func markdownCell(s string) string {
	if !strings.ContainsAny(s, "|\r\n") {
		return s
	}
	return markdownCellEscaper.Replace(s)
}

func (r *Renderer) plain(b *Block, joined bool) {
	w := r.w
	switch b.Kind {
	case KindHeading:
		if b.Marker != "" {
			w.WriteString(oneLine(b.Marker))
			w.WriteByte(' ')
		}
		w.WriteString(oneLine(b.Text))

	case KindListItem:
		if !joined {
			w.WriteString(strings.Repeat("  ", max(int(b.Level), 1)-1))
			if b.Marker != "" {
				w.WriteString(b.Marker)
			} else {
				w.WriteByte('-')
			}
			w.WriteByte(' ')
		}
		w.WriteString(b.Text)

	case KindFootnote:
		if b.Marker != "" && !joined {
			w.WriteString(b.Marker)
			w.WriteByte(' ')
		}
		w.WriteString(b.Text)

	case KindCode:
		w.WriteString(strings.TrimRight(b.Text, "\n"))

	case KindTable:
		for i, row := range b.Table.Rows {
			if i > 0 {
				w.WriteByte('\n')
			}
			for c, cell := range row {
				if c > 0 {
					w.WriteByte('\t')
				}
				w.WriteString(plainCell(cell))
			}
		}

	case KindFormula:
		// Its marker is its number, after it, as printed equations have it.
		w.WriteString(b.Text)
		if b.Marker != "" && !joined {
			w.WriteByte(' ')
			w.WriteString(oneLine(b.Marker))
		}

	case KindImage, KindThematicBreak:
		w.WriteString(b.Text)

	default: // paragraph, quote, caption, note, header, footer, unknown
		w.WriteString(withMarker(b, joined))
	}
}

var plainCellEscaper = strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ")

func plainCell(s string) string {
	if !strings.ContainsAny(s, "\t\r\n") {
		return s
	}
	return plainCellEscaper.Replace(s)
}

func oneLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

// linkTextEscaper escapes what would end the text of a Markdown link early.
var linkTextEscaper = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)

// linkDestination writes an address as the destination of a Markdown
// link, in angle brackets so that spaces and parentheses in it survive.
// In a table, a bar would end the cell, and is written as %7C.
func linkDestination(href string, inTable bool) string {
	var sb strings.Builder
	sb.WriteByte('<')
	for _, c := range href {
		switch {
		case c == '<':
			sb.WriteString("%3C")
		case c == '>':
			sb.WriteString("%3E")
		case c == '\\':
			sb.WriteString(`\\`)
		case c == '|' && inTable:
			sb.WriteString("%7C")
		case c == '\n' || c == '\r':
			sb.WriteString("%0A")
		default:
			sb.WriteRune(c)
		}
	}
	sb.WriteByte('>')
	return sb.String()
}

// linkedText returns the text of b with its links written as Markdown
// links and the passages declared with a reason in exclude left out, as
// DisplayedText leaves them out. It returns "" and false if b has no link.
func linkedText(b *Block, exclude Display) (string, bool) {
	type link struct {
		from, to int
		href     string
	}
	var links []link
	for _, s := range b.Spans {
		if s.Href == "" || s.Start < 0 || s.Start >= s.End || s.End > len(b.Text) {
			continue
		}
		// One link, in several spans: touching, or with only white space
		// between them, which a span does not cover at its ends.
		if n := len(links); n > 0 && links[n-1].href == s.Href && (s.Start <= links[n-1].to || strings.TrimSpace(b.Text[links[n-1].to:s.Start]) == "") {
			links[n-1].to = max(links[n-1].to, s.End)
			continue
		}
		links = append(links, link{s.Start, s.End, s.Href})
	}
	if len(links) == 0 {
		return "", false
	}
	slices.SortStableFunc(links, func(a, c link) int { return a.from - c.from })
	var cuts [][2]int
	if b.Display&exclude != 0 {
		if b.DisplayWhole()&exclude != 0 {
			return "", false
		}
		for _, s := range b.Spans {
			if s.Display&exclude != 0 && s.Start >= 0 && s.Start < s.End && s.End <= len(b.Text) {
				cuts = append(cuts, [2]int{s.Start, s.End})
			}
		}
	}
	excluded := func(at int) bool {
		for _, c := range cuts {
			if at >= c[0] && at < c[1] {
				return true
			}
		}
		return false
	}
	var sb strings.Builder
	open, li := false, 0
	keep := func(piece string, inLink bool) {
		if inLink {
			piece = linkTextEscaper.Replace(strings.ReplaceAll(piece, "\n", " "))
		}
		sb.WriteString(piece)
	}
	// The text is walked from one boundary of a link or an excluded passage
	// to the next.
	bounds := []int{0, len(b.Text)}
	for _, l := range links {
		bounds = append(bounds, l.from, l.to)
	}
	for _, c := range cuts {
		bounds = append(bounds, c[0], c[1])
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	for i := 0; i+1 < len(bounds); i++ {
		from, to := bounds[i], bounds[i+1]
		for li < len(links) && links[li].to <= from {
			if open {
				sb.WriteString("](" + linkDestination(links[li].href, false) + ")")
				open = false
			}
			li++
		}
		inLink := li < len(links) && links[li].from <= from && from < links[li].to
		if excluded(from) {
			continue
		}
		if inLink && !open {
			sb.WriteByte('[')
			open = true
		}
		keep(b.Text[from:to], inLink)
	}
	if open {
		sb.WriteString("](" + linkDestination(links[li].href, false) + ")")
	}
	return strings.TrimSpace(sb.String()), true
}

// childLabel is the line that names a child, at path among the children:
// "child 2.1: report.pdf", and " in mail.eml" after it where parent, the
// name of the document it is in, is given.
func childLabel(c *Document, path, parent string) string {
	label := "child " + path
	switch {
	case c.Source.Name != "":
		label += ": " + oneLine(c.Source.Name)
	case c.Source.Format != "":
		label += ": " + c.Source.Format
	}
	if parent != "" {
		label += " in " + oneLine(parent)
	}
	return label
}

// locLabel is the label of a block's place for LocMarkers: "loc", the
// part's kind and number, and the fields of l under their JSON names, in
// their JSON order. In Markdown (md) the line is a comment, which "--"
// would end (marker): a quoted value writes it "-\x2d", which
// strconv.Unquote reads as "--".
func locLabel(p *Part, l *Location, md bool) string {
	var b strings.Builder
	b.WriteString("loc")
	if p != nil {
		b.WriteString(" " + p.Kind.String() + " " + strconv.Itoa(p.Number))
	}
	num := func(key string, v int64) {
		b.WriteString(" " + key + "=" + strconv.FormatInt(v, 10))
	}
	str := func(key, v string) {
		if v == "" || strings.ContainsAny(v, " \t\n\r\"=]") || strings.Contains(v, "--") || !utf8.ValidString(v) ||
			strings.IndexFunc(v, func(c rune) bool { return c < 0x20 || c == 0x7F }) >= 0 {
			v = strconv.Quote(v)
			if md {
				v = strings.ReplaceAll(v, "--", `-\x2d`)
			}
		}
		b.WriteString(" " + key + "=" + v)
	}
	if l.BBox != (Rect{}) {
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
		b.WriteString(" bbox=" + f(l.BBox.X0) + "," + f(l.BBox.Y0) + "," + f(l.BBox.X1) + "," + f(l.BBox.Y1))
	}
	if l.Range != "" {
		str("range", l.Range)
	}
	if l.Page != 0 {
		num("page", int64(l.Page))
	}
	if l.PageLabel != "" {
		str("page_label", l.PageLabel)
	}
	if l.Path != "" {
		str("path", l.Path)
	}
	if l.Offset != 0 || l.Length != 0 {
		num("offset", l.Offset)
	}
	if l.Length != 0 {
		num("length", l.Length)
	}
	if l.Chars != 0 || l.CharsLength != 0 {
		num("chars", int64(l.Chars))
	}
	if l.CharsLength != 0 {
		num("chars_length", int64(l.CharsLength))
	}
	if l.Anchor != "" {
		str("anchor", l.Anchor)
	}
	if l.Element != "" {
		str("element", l.Element)
	}
	return b.String()
}

// noText reports whether no cell of t holds text.
func (t *Table) noText() bool {
	for _, row := range t.Rows {
		for _, cell := range row {
			if cell != "" {
				return false
			}
		}
	}
	return true
}
