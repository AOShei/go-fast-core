package gofastcore

import "unicode/utf8"

// What readers share in keeping spans true while they assemble, cut, join
// and label the text of blocks. Each of these was written out in two or
// more of the go-fast libraries; a span is a byte range of Block.Text, so
// every change to the text moves its spans, and doing that in one place
// keeps the offsets right in all of them.

// AppendSpan appends s to spans, or extends the last span to s.End when s
// starts where that span ends and carries the same style, link and
// display reasons: a run of text read in pieces with the same properties
// is one span. An empty s (Start >= End) is not appended.
func AppendSpan(spans []Span, s Span) []Span {
	if s.Start >= s.End || extendLastSpan(spans, s) {
		return spans
	}
	return append(spans, s)
}

// extendLastSpan extends the last of spans to s.End, and reports true,
// when s starts where it ends and carries the same style, link and
// display reasons. A reader that does more for a new span than append it
// (charge its link to a budget) calls it first; spans may be the spans of
// one paragraph, a part of a longer slice.
func extendLastSpan(spans []Span, s Span) bool {
	if n := len(spans); n > 0 {
		if last := &spans[n-1]; last.End == s.Start && last.Style == s.Style && last.Href == s.Href && last.Anchor == s.Anchor && last.Display == s.Display {
			last.End = max(last.End, s.End)
			return true
		}
	}
	return false
}

// AppendSpansShifted appends to dst the spans moved n bytes: n is where
// their text now starts in the text they were joined to (a block appended
// after another and a separator), or the length of text put before them,
// or minus the length of text taken from before them. dst may be
// spans[:0], to move them in place.
func AppendSpansShifted(dst, spans []Span, n int) []Span {
	for _, s := range spans {
		s.Start += n
		s.End += n
		dst = append(dst, s)
	}
	return dst
}

// AppendSpansIn appends to dst the parts of spans that lie in [from, to)
// of a text, moved to offsets in piece, which is that part of the text
// (text[from:to]) once it stands alone: the text left after a trim, or
// after a marker was cut from its start. A
// start that falls inside a character of piece moves forward to the next
// character, an end back to the start of its character, and a span left
// empty is dropped. dst may be spans[:0], to work in place.
func AppendSpansIn(dst, spans []Span, from, to int, piece string) []Span {
	for _, s := range spans {
		s.Start, s.End = max(s.Start, from)-from, min(s.End, to, from+len(piece))-from
		for s.Start < s.End && !utf8.RuneStart(piece[s.Start]) {
			s.Start++
		}
		for s.End > s.Start && s.End < len(piece) && !utf8.RuneStart(piece[s.End]) {
			s.End--
		}
		if s.Start < s.End {
			dst = append(dst, s)
		}
	}
	return dst
}

// SetDisplayWhole declares reasons for the whole block. They join
// b.Display and are taken off the spans and the table's display regions,
// where they would say they apply to part of it only (see DisplayWhole);
// a span then left with no style, link or reason, and a region left with
// no reason, are dropped. Spans or regions left empty are nil.
func (b *Block) SetDisplayWhole(reasons Display) {
	if reasons == 0 {
		return
	}
	b.Display |= reasons
	if len(b.Spans) > 0 {
		kept := b.Spans[:0]
		for _, s := range b.Spans {
			s.Display &^= reasons
			if s.Display != 0 || s.Style != 0 || s.Href != "" || s.Anchor != "" {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			kept = nil
		}
		b.Spans = kept
	}
	if t := b.Table; t != nil && len(t.Display) > 0 {
		kept := t.Display[:0]
		for _, r := range t.Display {
			if r.Display &^= reasons; r.Display != 0 {
				kept = append(kept, r)
			}
		}
		if len(kept) == 0 {
			kept = nil
		}
		t.Display = kept
	}
}

// MarkerInText makes the block's marker part of its text, for a block
// that becomes one with no marker of its own (a header, a footer, a line
// of a note): the text is the marker, a space and the text, or the marker
// alone when there is no text, and the spans move after it. Marker is
// then empty.
func (b *Block) MarkerInText() {
	if b.Marker == "" {
		return
	}
	if b.Text == "" {
		b.Text = b.Marker
	} else {
		n := len(b.Marker) + 1
		b.Text = b.Marker + " " + b.Text
		b.Spans = AppendSpansShifted(b.Spans[:0], b.Spans, n)
	}
	b.Marker = ""
}
