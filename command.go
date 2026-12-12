package gofastcore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// ReadByGofast ends the message of an embedded file a library's command
// does not read: the umbrella command reads every format of the series.
// A library's command reads its own formats, and those of the extractors
// it imports one way; routing between formats is gofast's (README,
// Dependencies).
const ReadByGofast = "the command gofast of github.com/go-fast-docs/go-fast reads embedded files of every go-fast format"

// PointToGofast returns child with the message of every embedded file it
// refuses with ErrUnsupported (listed with WarnChildUnsupported by
// ExtractChild) ending "; " and ReadByGofast. Other errors and documents
// are returned as child gives them. A command sets its Options.Child to
// PointToGofast of its own dispatcher.
func PointToGofast(child ChildFunc) ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *Options) (*Document, error) {
		doc, err := child(ctx, name, mime, r, size, opts)
		if errors.Is(err, ErrUnsupported) {
			err = fmt.Errorf("%w; %s", err, ReadByGofast)
		}
		return doc, err
	}
}

// Remarks sums up what the document's warnings, its own, its parts' and
// those of its children at any depth (ExtractChild gives a child that
// failed a warning of its own: child.failed, child.encrypted), say that a
// person running a command would want to know without reading the JSON:
// the codes of the warnings of severity error, sorted, each followed by
// its count when it occurs more than once: "warnings: child.failed,
// limit.exceeded (3)". It is empty when there are none. A command writes
// it on standard error after the file's name. Children nested more than
// 64 deep are not counted, as the renderers do not write them.
func (d *Document) Remarks() string {
	counts := map[string]int{}
	d.countErrors(counts, 0)
	return remarks(counts)
}

// countErrors counts the codes of the warnings of severity error of d and
// of its children, at depth.
func (d *Document) countErrors(counts map[string]int, depth int) {
	for _, w := range d.AllWarnings() {
		if w.Severity == SeverityError {
			counts[w.Code]++
		}
	}
	if depth >= maxRenderDepth {
		return
	}
	for _, c := range d.Children {
		if c != nil {
			c.countErrors(counts, depth+1)
		}
	}
}

// Remarks is Document.Remarks for warnings a command gathered itself, as
// one that writes a document a part at a time does. It counts the
// warnings given and no others: such a command adds those of the
// children it writes, at any depth, as Document.Remarks counts them.
func Remarks(warnings []Warning) string {
	counts := map[string]int{}
	for _, w := range warnings {
		if w.Severity == SeverityError {
			counts[w.Code]++
		}
	}
	return remarks(counts)
}

// remarks writes the counts of the codes as Remarks says.
func remarks(counts map[string]int) string {
	if len(counts) == 0 {
		return ""
	}
	codes := make([]string, 0, len(counts))
	for code := range counts {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for i, code := range codes {
		if n := counts[code]; n > 1 {
			codes[i] = fmt.Sprintf("%s (%d)", code, n)
		}
	}
	return "warnings: " + strings.Join(codes, ", ")
}
