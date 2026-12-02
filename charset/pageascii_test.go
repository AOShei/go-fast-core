package charset

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// pageCPs are the code pages the PageDecoder.ASCII tests switch among:
// single-byte, double-byte, UTF-8, UTF-16, ISO-2022-JP (which has state
// between characters), ones not decoded here and Symbol.
var pageCPs = []int{1252, 1251, 437, 10000, 932, 936, 949, 950, 54936, 51932, 50220, 1200, 1201, 65001, 1361, 0, Symbol}

// pageEvent is what emit was called with, or a mark where Flush was.
type pageEvent struct {
	r  rune
	ok bool
}

// pageASCIIAgree runs the steps data gives through two PageDecoders:
// one given every byte by Byte, the other skipping Byte for an ASCII
// byte while ASCII says it may and emitting the byte itself. Both must
// emit the same characters.
func pageASCIIAgree(t *testing.T, data []byte) {
	t.Helper()
	var ref, run PageDecoder
	var want, got []pageEvent
	emitRef := func(r rune, ok bool) { want = append(want, pageEvent{r, ok}) }
	emitRun := func(r rune, ok bool) { got = append(got, pageEvent{r, ok}) }
	cp := 1252
	skipped := 0
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == 0xFF && i+1 < len(data):
			// A change of code page.
			i++
			cp = pageCPs[int(data[i])%len(pageCPs)]
			continue
		case c == 0xFE:
			ref.Flush(emitRef)
			run.Flush(emitRun)
			want = append(want, pageEvent{-1, true})
			got = append(got, pageEvent{-1, true})
			continue
		}
		ref.Byte(cp, c, emitRef)
		if c < 0x80 && run.ASCII(cp) {
			emitRun(rune(c), true)
			skipped++
		} else {
			run.Byte(cp, c, emitRun)
		}
	}
	ref.Flush(emitRef)
	run.Flush(emitRun)
	if !slices.Equal(got, want) {
		t.Fatalf("%q: with ASCII %v, Byte alone %v", data, got, want)
	}
}

// TestPageDecoderASCII: a caller that appends ASCII itself while
// PageDecoder.ASCII says it may gets what Byte gives, whatever the code
// pages, their changes and the characters half read.
func TestPageDecoderASCII(t *testing.T) {
	// Chosen cases: a lead byte then ASCII (a trail byte in Shift_JIS),
	// a change of code page with a character half read, ISO-2022-JP's
	// escapes, UTF-16, Symbol.
	for _, s := range []string{
		"", "abc", "\xff\x04\x82a\x82\xa0b", "\xff\x04\x82\xff\x00a", "\xff\x0a\x1b$B$\"\x1b(Bz",
		"\xff\x0a\x1b$B\xff\x00a\xff\x0a$\"", "\xff\x0ba\x00b\x00", "\xff\x10a\xb7b", "\xff\x0d\xe2\x82a",
		"\xff\x0e\xa0a\xff\x0fb\xfe\x83a", "\xff\x08\x81\x30a\x81\x30\x81\x30",
	} {
		pageASCIIAgree(t, []byte(s))
	}
	// Every code page, every byte, after every lead.
	for i := range pageCPs {
		for lead := range 256 {
			if lead >= 0xFE {
				continue
			}
			for b := range 0x80 {
				pageASCIIAgree(t, []byte{0xFF, byte(i), byte(lead), byte(b), 'x'})
			}
		}
	}
	rng := rand.New(rand.NewPCG(5, 6))
	n := 20000
	if testing.Short() {
		n = 2000
	}
	for range n {
		data := make([]byte, rng.IntN(64))
		for i := range data {
			switch r := rng.IntN(100); {
			case r < 60:
				data[i] = byte(rng.IntN(0x80))
			case r < 66:
				data[i] = 0xFF
			case r < 68:
				data[i] = 0xFE
			default:
				data[i] = byte(rng.IntN(256))
			}
		}
		pageASCIIAgree(t, data)
	}
}

// FuzzPageDecoderASCII: as TestPageDecoderASCII, on the fuzzer's input
// (0xFF and the next byte change the code page, 0xFE flushes).
func FuzzPageDecoderASCII(f *testing.F) {
	for i := range pageCPs {
		f.Add([]byte(fmt.Sprintf("\xff%cab\x82\xa0c\x1b$B$\"\x1b(Bd\xfe\xe9", i)))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		pageASCIIAgree(t, data)
	})
}
