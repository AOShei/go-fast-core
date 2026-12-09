package gofastcore

import (
	"errors"
	"io"
)

// PartWriter writes a document a part at a time, as a library's per-part
// reader gives it (a File's Parts), so that what is held is about one
// part and not the whole document. The calls follow the order of the
// document's fields: WritePart for each part, in order; then
// WriteChildren and WriteWarnings, each any number of times, with the
// document's children and warnings, which are known once the parts have
// been read; then Close. A call out of that order, or after Close,
// returns an error and writes nothing.
//
// Nothing is written to the writer before the first call: a caller that
// fails to read the first part leaves the output as it was. What a call
// gives is passed on to the writer before it returns, except what a
// Renderer holds back to join to what follows (see Renderer). An error
// after something has been written leaves the output cut short.
//
// Renderer (Markdown and plain text) and JSONWriter are PartWriters.
type PartWriter interface {
	WritePart(p *Part) error
	WriteChildren(children []*Document) error
	WriteWarnings(warnings []Warning) error
	Close() error
}

var (
	errWriterOrder  = errors.New("gofastcore: a document is written parts first, then its children, then its warnings")
	errWriterClosed = errors.New("gofastcore: the document has been closed")
)

// writerState is where a PartWriter is in the document: the list it
// writes, or closed.
type writerState uint8

const (
	inParts writerState = iota
	inChildren
	inWarnings
	closed
)

// enter checks that the list to is written now, not too late.
func (s writerState) enter(to writerState) error {
	switch {
	case s == closed:
		return errWriterClosed
	case to < s:
		return errWriterOrder
	}
	return nil
}

// NewMarkdownRenderer returns a Renderer that writes a document to w as
// Markdown, as WriteMarkdown writes it, with the given options (nil: the
// defaults). Of head it takes Source only: a child written as a document
// of its own (Source.Origin.Path set, as Separate gives it) begins with
// the line that names it. head may be nil.
func NewMarkdownRenderer(w io.Writer, head *Document, opts *RenderOptions) *Renderer {
	r := newRenderer(w, true)
	r.open(head, opts)
	return &r
}

// NewTextRenderer returns a Renderer that writes a document to w as plain
// text, as WriteText writes it; as NewMarkdownRenderer.
func NewTextRenderer(w io.Writer, head *Document, opts *RenderOptions) *Renderer {
	r := newRenderer(w, false)
	r.open(head, opts)
	return &r
}

// WritePart writes the next part of the document.
func (r *Renderer) WritePart(p *Part) error {
	if err := r.state.enter(inParts); err != nil {
		return err
	}
	r.part(p)
	return r.flush()
}

// WriteChildren writes children of the document, after its parts, where
// RenderOptions.Children asks for them: each after the line that names
// it, numbered on from the children written before (child 3 is the
// third child given, nil ones included), depth first.
func (r *Renderer) WriteChildren(children []*Document) error {
	if err := r.state.enter(inChildren); err != nil {
		return err
	}
	r.state = inChildren
	r.children(children)
	return r.flush()
}

// WriteWarnings writes nothing: Markdown and text have no warnings. It is
// there for PartWriter, and keeps the order of the calls.
func (r *Renderer) WriteWarnings(warnings []Warning) error {
	if err := r.state.enter(inWarnings); err != nil {
		return err
	}
	r.state = inWarnings
	return nil
}

// Close ends the document: it writes the footnotes still held back and
// the newline that ends the text (if any text was written), and flushes
// the buffer it writes w through. It does not close w.
func (r *Renderer) Close() error {
	if err := r.state.enter(closed); err != nil {
		return err
	}
	r.state = closed
	return r.finish()
}

// flush passes what the buffer in front of the writer holds on to it.
func (r *Renderer) flush() error {
	if r.buf == nil {
		return nil
	}
	return r.buf.Flush()
}

// JSONWriter writes a document's JSON a part at a time: the bytes
// Document.AppendJSON writes for the document with its parts, children
// and warnings, followed by a newline, as a json.Encoder ends a value.
// A document written with no part has "parts": [], never null.
//
// What it holds is about one element of a list: the JSON is passed on to
// the writer at the start of an element of any array (a part, a block, a
// row of a table, a cell) once 32 KiB are waiting, and at the end of
// each call. It keeps no reference to what it is given. NewJSONWriter
// makes one; the zero JSONWriter is not ready for use.
type JSONWriter struct {
	j     jsonWriter
	state writerState
	n     int // the elements of the current list written
}

// NewJSONWriter returns a JSONWriter that writes a document to w with the
// given options (nil: one line, HTML characters as they are), as
// AppendJSON does. Of head it takes the fields before the parts:
// SchemaVersion, Source, Metadata and Outline; its Parts, Children and
// Warnings are not written. They are encoded now and passed on with the
// first part, or at Close: an error in them is returned by the first
// call.
func NewJSONWriter(w io.Writer, head *Document, opts *JSONOptions) *JSONWriter {
	if head == nil {
		head = &Document{}
	}
	jw := &JSONWriter{j: newJSONWriter(nil, opts)}
	// The document is the outermost, as in AppendJSON: its children are
	// one document deep.
	jw.j.nest = 1
	jw.j.documentHead(head)
	jw.j.open('[')
	jw.j.out = w
	return jw
}

// WritePart writes the next part of the document.
func (jw *JSONWriter) WritePart(p *Part) error {
	if err := jw.enter(inParts); err != nil {
		return err
	}
	jw.j.item(jw.n)
	jw.n++
	jw.j.part(p)
	return jw.flush()
}

// WriteChildren writes children of the document, after those written
// before.
func (jw *JSONWriter) WriteChildren(children []*Document) error {
	if err := jw.enter(inChildren); err != nil {
		return err
	}
	for _, c := range children {
		if jw.n == 0 {
			jw.j.key(`"children":`, false)
			jw.j.open('[')
		}
		jw.j.item(jw.n)
		jw.n++
		jw.j.document(c)
	}
	return jw.flush()
}

// WriteWarnings writes warnings about the document as a whole
// (Document.Warnings), after those written before.
func (jw *JSONWriter) WriteWarnings(warnings []Warning) error {
	if err := jw.enter(inWarnings); err != nil {
		return err
	}
	for i := range warnings {
		if jw.n == 0 {
			jw.j.key(`"warnings":`, false)
			jw.j.open('[')
		}
		jw.j.item(jw.n)
		jw.n++
		jw.j.warning(&warnings[i])
	}
	return jw.flush()
}

// Close ends the document and passes the rest on to the writer. It does
// not close the writer.
func (jw *JSONWriter) Close() error {
	if err := jw.enter(closed); err != nil {
		return err
	}
	jw.j.close('}', true)
	jw.j.b = append(jw.j.b, '\n')
	return jw.flush()
}

// enter ends the lists before to, as the document closes them, and makes
// to the list being written.
func (jw *JSONWriter) enter(to writerState) error {
	if err := jw.state.enter(to); err != nil {
		return err
	}
	for jw.state < to {
		switch {
		case jw.state == inParts:
			jw.j.close(']', jw.n > 0)
		case jw.n > 0:
			jw.j.close(']', true)
		}
		jw.state++
		jw.n = 0
	}
	return nil
}

// flush passes what is waiting on to the writer, and returns the first
// error in encoding or writing.
func (jw *JSONWriter) flush() error {
	jw.j.flush()
	return jw.j.err
}
