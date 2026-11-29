package blocktext

import (
	"bytes"
	"unicode"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/hidden"
)

// Lines joins lines into the text of one block, a line feed between two:
// the paragraphs of a note, a comment, a footnote, a header or a table
// cell, a title of several paragraphs, a table written as lines. Each line
// comes with its spans and the display reasons that hold for all of it,
// as the block it was built as has them (Block.Spans, and
// Block.DisplayWhole). Its zero value is ready to use; after Finish it is
// ready for the next block.
//
// The rule it keeps for the spans with display reasons is the model's:
// taking their ranges out of the text gives the text the file shows. A
// line whose reasons hold for all of it is not in that text, and nor is
// the line break that sets it apart: its span covers the line break
// before it, or for the first line the one after it, so that taking the
// spans out leaves no empty line.
type Lines struct {
	buf   []byte
	spans []gofastcore.Span
	// first holds the reasons of the first line, when they cover it whole,
	// until the next line gives it the line break after it.
	first gofastcore.Display
}

// Add appends a line. label, when not empty, is written before the text
// with a space after it, as a list marker is, and belongs to the line.
// spans are the line's spans, as offsets in text (not label); they may
// come in any order and overlap, as a span over a ruby's base and guide
// and one over the guide do. whole is the reasons that hold for all of
// the line, label included. A line with neither label nor text is left
// out.
func (l *Lines) Add(label, text string, spans []gofastcore.Span, whole gofastcore.Display) {
	if label == "" && text == "" {
		return
	}
	sep := len(l.buf) > 0
	if sep {
		l.buf = append(l.buf, '\n')
		if l.first != 0 && whole != l.first {
			l.breakTo(len(l.buf)-1, l.first)
		}
		l.first = 0
	} else {
		l.first = whole
	}
	start := len(l.buf)
	if label != "" {
		l.buf = append(l.buf, label...)
		l.buf = append(l.buf, ' ')
	}
	at := len(l.buf)
	l.buf = append(l.buf, text...)
	if whole != 0 {
		if sep {
			start-- // the line break before it
		}
		l.spans = append(l.spans, gofastcore.Span{Start: start, End: len(l.buf), Display: whole})
	}
	for _, sp := range spans {
		sp.Start += at
		sp.End += at
		l.spans = append(l.spans, sp)
	}
}

// breakTo gives the line break at p to the span of reasons d that the
// first line has, which ends there.
func (l *Lines) breakTo(p int, d gofastcore.Display) {
	for k := range l.spans {
		if sp := &l.spans[k]; sp.End == p && sp.Display == d && sp.Style == 0 && sp.Href == "" {
			sp.End = p + 1
			return
		}
	}
	l.spans = append(l.spans, gofastcore.Span{Start: p, End: p + 1, Display: d})
}

// Finish returns the text, trimmed of white space at its ends, its spans
// and its display reasons, placed as hidden.Settle places them: styles
// and links trimmed of white space at their ends, display reasons as
// declared, and a reason that covers all of the text the block's. The
// spans are a new slice, the caller's to keep. It empties l.
func (l *Lines) Finish() (text string, spans []gofastcore.Span, display gofastcore.Display) {
	from := len(l.buf) - len(bytes.TrimLeftFunc(l.buf, unicode.IsSpace))
	to := len(bytes.TrimRightFunc(l.buf, unicode.IsSpace))
	if from < to {
		text = string(l.buf[from:to])
		spans, display = hidden.Settle(l.spans, from, to, l.buf)
	}
	l.buf, l.spans, l.first = l.buf[:0], l.spans[:0], 0
	return text, spans, display
}
