// Package hidden has what readers share in placing what the file declares
// about the display of text (hidden, no ink) on blocks and spans. Moved
// here from go-fast-ooxml and go-fast-msbin (internal/hidden, the same in
// both).
package hidden

import (
	"bytes"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/AOShei/go-fast-core"
)

// Settle turns the spans collected while a paragraph was read into the
// spans and display reasons of its block. The spans are moved to the
// trimmed text, raw[from:to], and cut to it. Then, as the model asks of
// a span:
//   - a span with no display reason covers no white space at its ends
//     (unicode.IsSpace): it is trimmed of it, and dropped if nothing is
//     left;
//   - a span with display reasons keeps its range, white space included:
//     it covers what the file declared, so that removing it gives the
//     text the file shows;
//   - a span with display reasons and a style or link whose range has
//     white space at its ends is two: the reasons on the range, and the
//     style and link on the range trimmed (dropped if nothing is left).
//
// A reason that covers all of the text becomes a reason of the whole
// block, which is how the model says it; one that covers part stays on
// its spans.
func Settle(collected []gofastcore.Span, from, to int, raw []byte) ([]gofastcore.Span, gofastcore.Display) {
	if len(collected) == 0 {
		return nil, 0
	}
	var all gofastcore.Display
	text := raw[from:to]
	spans := make([]gofastcore.Span, 0, len(collected))
	for _, sp := range collected {
		start, end := max(sp.Start, from)-from, min(sp.End, to)-from
		if start >= end {
			continue
		}
		in, out := start, end
		if c, d := text[start], text[end-1]; c >= utf8.RuneSelf || asciiSpace[c] || d >= utf8.RuneSelf || asciiSpace[d] {
			in, out = edges(text, start, end)
		}
		switch {
		case sp.Display == 0:
			start, end = in, out
		case sp.Style == 0 && sp.Href == "" || in == start && out == end:
		default:
			spans = append(spans, gofastcore.Span{Start: start, End: end, Display: sp.Display})
			all |= sp.Display
			sp.Display = 0
			start, end = in, out
		}
		if start < end {
			sp.Start, sp.End = start, end
			spans = append(spans, sp)
			all |= sp.Display
		}
	}
	whole := all
	for bit := gofastcore.Display(1); bit != 0 && bit <= all; bit <<= 1 {
		if all&bit != 0 && !covers(spans, bit, text) {
			whole &^= bit
		}
	}
	kept := spans[:0]
	for _, sp := range spans {
		sp.Display &^= whole
		if sp.Display != 0 || sp.Style != 0 || sp.Href != "" {
			kept = append(kept, sp)
		}
	}
	if len(kept) == 0 {
		kept = nil
	}
	return kept, all
}

// edges returns start and end moved in past white space at their ends.
func edges(t []byte, start, end int) (int, int) {
	for start < end {
		c := t[start]
		if c < utf8.RuneSelf {
			if !asciiSpace[c] {
				break
			}
			start++
			continue
		}
		r, n := utf8.DecodeRune(t[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		c := t[end-1]
		if c < utf8.RuneSelf {
			if !asciiSpace[c] {
				break
			}
			end--
			continue
		}
		r, n := utf8.DecodeLastRune(t[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return start, end
}

// asciiSpace marks the ASCII characters unicode.IsSpace reports.
var asciiSpace = [utf8.RuneSelf]bool{'\t': true, '\n': true, '\v': true, '\f': true, '\r': true, ' ': true}

// covers reports whether the spans that carry bit cover text, but for
// white space. The spans may come in any order and overlap, as a builder
// records them when they close.
func covers(spans []gofastcore.Span, bit gofastcore.Display, text []byte) bool {
	sorted, last := true, 0
	for _, sp := range spans {
		if sp.Display&bit != 0 {
			if sp.Start < last {
				sorted = false
				break
			}
			last = sp.Start
		}
	}
	var in []gofastcore.Span
	if sorted {
		in = spans
	} else {
		for _, sp := range spans {
			if sp.Display&bit != 0 {
				in = append(in, sp)
			}
		}
		slices.SortFunc(in, func(a, b gofastcore.Span) int { return a.Start - b.Start })
	}
	at := 0
	for _, sp := range in {
		if sp.Display&bit == 0 {
			continue
		}
		if sp.Start > at && len(bytes.TrimSpace(text[at:sp.Start])) > 0 {
			return false
		}
		at = max(at, sp.End)
	}
	return len(bytes.TrimSpace(text[at:])) == 0
}
