package blocktext

import (
	"bytes"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
)

// Lines joins lines into the text of one block, a line feed between two:
// the paragraphs of a note, a comment, a footnote, a header or a table
// cell, a title of several paragraphs, a table written as lines
// (AddTable). Each line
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
	// KeepEnds keeps the text as the lines have it: the white space at
	// its ends, and the empty lines, each a line of its own, at the ends
	// and between two lines (a cell's paragraphs "a", "" and "b" are
	// "a\n\nb"): for the lines of a spreadsheet cell, built with
	// Builder.KeepStated, whose text is what the cell holds. Without it,
	// both ends are trimmed and a line with neither label nor text is
	// left out.
	KeepEnds bool

	n     int // lines added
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
// out, but with KeepEnds.
func (l *Lines) Add(label, text string, spans []gofastcore.Span, whole gofastcore.Display) {
	if label == "" && text == "" && !l.KeepEnds {
		return
	}
	sep := l.n > 0
	l.n++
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

// AddTable appends a table as lines, as the plain text renderer writes
// one: rows on lines, cells separated by tabs, and in a cell a tab or a
// line feed written as a space, so that a row is one line. whole is the
// reasons that hold for all of the table (Block.DisplayWhole); its
// display regions (Table.Display) become spans, so that taking them out
// gives the table shown: a region of whole rows covers each row with the
// line break that sets it apart (the one before it, or after it for the
// first row), one of whole columns each cell with its tab (before it, or
// after it for the first column), and any other region its cells' text,
// as hidden cells still stand in the table. A table of white space only
// is left out.
func (l *Lines) AddTable(t *gofastcore.Table, whole gofastcore.Display) {
	var buf []byte
	at := make([][][2]int, len(t.Rows)) // each cell's text in buf
	cols := 0
	for i, row := range t.Rows {
		if i > 0 {
			buf = append(buf, '\n')
		}
		cols = max(cols, len(row))
		at[i] = make([][2]int, len(row))
		for j, cell := range row {
			if j > 0 {
				buf = append(buf, '\t')
			}
			at[i][j][0] = len(buf)
			for k := 0; k < len(cell); k++ {
				c := cell[k]
				if c == '\t' || c == '\n' || c == '\r' {
					c = ' '
				}
				buf = append(buf, c)
			}
			at[i][j][1] = len(buf)
		}
	}
	if blank(buf) {
		return
	}
	var spans []gofastcore.Span
	add := func(start, end int, d gofastcore.Display) {
		start, end = max(start, 0), min(end, len(buf))
		if start < end {
			spans = append(spans, gofastcore.Span{Start: start, End: end, Display: d})
		}
	}
	for _, d := range t.Display {
		r1, c1 := min(d.Row+max(d.RowSpan, 1), len(at)), d.Col+max(d.ColSpan, 1)
		wholeRows := d.Col == 0 && c1 >= cols
		wholeCols := d.Row == 0 && r1 >= len(at)
		for i := d.Row; i < r1; i++ {
			row := at[i]
			if len(row) == 0 {
				continue
			}
			if wholeRows {
				start, end := row[0][0], row[len(row)-1][1]
				if i > 0 {
					start-- // the line break before the row
				} else if i+1 < len(at) {
					end++ // the one after it
				}
				add(start, end, d.Display)
				continue
			}
			for j := d.Col; j < c1 && j < len(row); j++ {
				start, end := row[j][0], row[j][1]
				switch {
				case !wholeCols:
				case j > 0:
					start-- // the tab before the cell
				case j+1 < len(row):
					end++ // the one after it
				}
				add(start, end, d.Display)
			}
		}
	}
	l.Add("", string(buf), spans, whole)
}

// breakTo gives the line break at p to the span of reasons d that the
// first line has, which ends there.
func (l *Lines) breakTo(p int, d gofastcore.Display) {
	for k := range l.spans {
		if sp := &l.spans[k]; sp.End == p && sp.Display == d && sp.Style == 0 && sp.Href == "" && sp.Anchor == "" {
			sp.End = p + 1
			return
		}
	}
	l.spans = append(l.spans, gofastcore.Span{Start: p, End: p + 1, Display: d})
}

// Finish returns the text, trimmed of white space at its ends (but with
// KeepEnds), its spans
// and its display reasons, placed as settle places them: styles
// and links trimmed of white space at their ends, display reasons as
// declared, and a reason that covers all of the text the block's. The
// spans are a new slice, the caller's to keep. It empties l.
func (l *Lines) Finish() (text string, spans []gofastcore.Span, display gofastcore.Display) {
	from, to := 0, len(l.buf)
	if !l.KeepEnds {
		from = len(l.buf) - len(bytes.TrimLeftFunc(l.buf, unicode.IsSpace))
		to = len(bytes.TrimRightFunc(l.buf, unicode.IsSpace))
	}
	if from < to {
		text = string(l.buf[from:to])
		spans, display = settle(l.spans, from, to, l.buf)
	}
	l.buf, l.spans, l.first, l.n = l.buf[:0], l.spans[:0], 0, 0
	return text, spans, display
}
