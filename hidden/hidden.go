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
// trimmed text, raw[from:to], less white space at their ends
// (unicode.IsSpace, as the model asks of a span), and a span that covers
// white space only is dropped, its reasons with it. A reason that covers all of the text becomes
// a reason of the whole block, which is how the model says it; one that
// covers part stays on its spans.
func Settle(collected []gofastcore.Span, from, to int, raw []byte) ([]gofastcore.Span, gofastcore.Display) {
	if len(collected) == 0 {
		return nil, 0
	}
	var all gofastcore.Display
	text := raw[from:to]
	spans := make([]gofastcore.Span, 0, len(collected))
	for _, sp := range collected {
		sp.Start, sp.End = edges(text, max(sp.Start, from)-from, min(sp.End, to)-from)
		if sp.Start < sp.End {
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
func edges(text []byte, start, end int) (int, int) {
	for start < end {
		r, n := utf8.DecodeRune(text[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		r, n := utf8.DecodeLastRune(text[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return start, end
}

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
