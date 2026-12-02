package inflate

import (
	"bytes"
	"compress/flate"
	"math/bits"
	"math/rand"
	"slices"
	"testing"
)

// buildOneByOne is build as it was before its first level was filled by
// doubling: the whole first level cleared, and each code of up to first
// bits written to every entry whose low bits are it, one by one. build
// must give the same table.
func buildOneByOne(t []uint32, lens []uint8, first uint, use int) (table []uint32, shortest uint, ok bool) {
	var count [maxCodeLen + 1]int
	for _, n := range lens {
		count[n&15]++
	}
	count[0] = 0
	longest := uint(0)
	for n := uint(1); n <= maxCodeLen; n++ {
		if count[n] > 0 {
			if shortest == 0 {
				shortest = n
			}
			longest = n
		}
	}
	t = t[:1<<first]
	clear(t)
	if longest == 0 {
		return t, 0, true
	}
	left := 1
	for n := uint(1); n <= longest; n++ {
		left = left<<1 - count[n]
		if left < 0 {
			return t, 0, false
		}
	}
	if left > 0 {
		if longest != 1 || count[1] != 1 {
			return t, 0, false
		}
	}
	var next [maxCodeLen + 2]uint32
	var start [maxCodeLen + 2]int
	code, at := uint32(0), 0
	for n := uint(1); n <= longest; n++ {
		code <<= 1
		next[n] = code
		code += uint32(count[n])
		start[n] = at
		at += count[n]
	}
	var sorted [numLit + 2 + numDist + 2]uint16
	for sym, n := range lens {
		if n != 0 {
			sorted[start[n]] = uint16(sym)
			start[n]++
		}
	}
	sub := uint(0)
	if longest > first {
		sub = longest - first
	}
	i := 0
	for n := uint(1); n <= longest; n++ {
		for c := count[n]; c > 0; c-- {
			sym := int(sorted[i])
			i++
			rev := uint32(bits.Reverse16(uint16(next[n]))) >> (16 - n)
			next[n]++
			e := entryFor(use, sym, uint32(n))
			if n <= first {
				for j := rev; j < 1<<first; j += 1 << n {
					t[j] = e
				}
				continue
			}
			head := rev & (1<<first - 1)
			link := t[head]
			if link&kindMask != kindLink {
				link = uint32(len(t))<<16 | uint32(sub)<<8 | kindLink
				t[head] = link
				t = append(t, make([]uint32, 1<<sub)...)
			}
			second := t[link>>16:]
			for j := rev >> first; j < 1<<sub; j += 1 << (n - first) {
				second[j] = e
			}
		}
	}
	return t, shortest, true
}

// codeLengths makes the lengths of a complete code of leaves symbols out
// of n, none longer than longest, by splitting leaves of a code tree as
// pick says: a code of every shape that the lengths allow can come out.
func codeLengths(n, leaves int, longest uint8, pick func(int) int) []uint8 {
	depths := []uint8{0}
	for len(depths) < leaves {
		var open []int
		for i, d := range depths {
			if d < longest {
				open = append(open, i)
			}
		}
		if len(open) == 0 {
			break
		}
		i := open[pick(len(open))]
		depths[i]++
		depths = append(depths, depths[i])
	}
	lens := make([]uint8, n)
	syms := make([]int, n)
	for i := range syms {
		syms[i] = i
	}
	for i := range syms {
		j := i + pick(n-i)
		syms[i], syms[j] = syms[j], syms[i]
	}
	for i, d := range depths {
		lens[syms[i]] = d
	}
	return lens
}

// sameTable builds the table of lens both ways, into tables that hold
// what the last build left (as a decoder's do), and compares them.
func sameTable(t *testing.T, lens []uint8, first uint, use int, old, now []uint32) ([]uint32, []uint32) {
	t.Helper()
	// Room for the first level, as a decoder has; what is in it stays.
	if cap(old) < 1<<first {
		old = make([]uint32, 0, 1<<first)
	}
	if cap(now) < 1<<first {
		now = make([]uint32, 0, 1<<first)
	}
	old, wantShortest, wantOK := buildOneByOne(old, lens, first, use)
	now, shortest, ok := build(now, lens, first, use)
	if ok != wantOK || shortest != wantShortest {
		t.Fatalf("lengths %v, first %d: ok %v shortest %d, one by one: ok %v shortest %d", lens, first, ok, shortest, wantOK, wantShortest)
	}
	if ok && !slices.Equal(now, old) {
		t.Fatalf("lengths %v, first %d: the tables differ", lens, first)
	}
	return old, now
}

// TestBuildAsOneByOne: build gives the table that filling it one entry
// at a time gives, for codes of every length, for every width of the
// first level from the narrowest to wider than the one used, and for
// lengths that are no code.
func TestBuildAsOneByOne(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	uses := []struct {
		use, n  int
		longest uint8
	}{
		{forLiterals, numLit, maxCodeLen},
		{forLiterals, 288, maxCodeLen},
		{forDistances, numDist, maxCodeLen},
		{forDistances, 32, maxCodeLen},
		{forLengths, 19, 7},
	}
	var old, now []uint32
	for first := uint(7); first <= 12; first++ {
		for _, u := range uses {
			// No code, one code of one bit, and two of one bit.
			for _, lens := range [][]uint8{make([]uint8, u.n), append([]uint8{1}, make([]uint8, u.n-1)...), append([]uint8{1, 1}, make([]uint8, u.n-2)...)} {
				old, now = sameTable(t, lens, first, u.use, old, now)
			}
			for range 300 {
				lens := codeLengths(u.n, 2+rng.Intn(u.n-1), u.longest, rng.Intn)
				old, now = sameTable(t, lens, first, u.use, old, now)
				// Too few codes and too many.
				i := rng.Intn(u.n)
				broken := slices.Clone(lens)
				broken[i] = (broken[i] + 1 + uint8(rng.Intn(int(u.longest)))) % (u.longest + 1)
				old, now = sameTable(t, broken, first, u.use, old, now)
			}
		}
	}
}

// FuzzBuild: build gives the table that filling it one entry at a time
// gives, for codes the fuzzer shapes and for lengths as they come.
func FuzzBuild(f *testing.F) {
	f.Add([]byte{0, 3, 1, 4, 1, 5, 9, 2, 6}, uint8(0), uint8(10))
	f.Add([]byte{8, 8, 8, 8, 9, 9, 7, 7}, uint8(1), uint8(7))
	f.Add(bytes.Repeat([]byte{5}, 32), uint8(1), uint8(7))
	f.Fuzz(func(t *testing.T, in []byte, use, first uint8) {
		u := int(use) % 3
		w := 7 + uint(first)%6
		n, longest := numLit, uint8(maxCodeLen)
		switch u {
		case forDistances:
			n = numDist
		case forLengths:
			n, longest = 19, 7
		}
		// The bytes as they come, as lengths.
		lens := make([]uint8, n)
		for i := range min(len(in), n) {
			lens[i] = in[i] & 15
			if u == forLengths {
				lens[i] &= 7
			}
		}
		sameTable(t, lens, w, u, nil, nil)
		// And as the choices that shape a complete code.
		at := 0
		pick := func(k int) int {
			if at >= len(in) {
				return 0
			}
			at++
			return int(in[at-1]) % k
		}
		leaves := 2
		if len(in) > 0 {
			leaves += int(in[0]) % (n - 1)
		}
		sameTable(t, codeLengths(n, leaves, longest, pick), w, u, nil, nil)
	})
}

// FuzzCompressed: streams that compress/flate writes, at every level,
// of data that the fuzzer chooses, so that the blocks bring codes of all
// shapes and lengths. Each gives what the standard library gives, raw
// and in zlib's wrapping, whole and cut off, and through a Reader.
func FuzzCompressed(f *testing.F) {
	for _, data := range samples() {
		if len(data) > 4000 {
			data = data[:4000]
		}
		f.Add(data, int8(6), uint16(0))
		f.Add(data, int8(9), uint16(100))
	}
	f.Fuzz(func(t *testing.T, data []byte, level int8, cut uint16) {
		l := (int(level)%12+12)%12 - 2 // HuffmanOnly (-2) to BestCompression (9)
		var raw bytes.Buffer
		w, err := flate.NewWriter(&raw, l)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
		w.Close()
		src := raw.Bytes()
		got, err := Raw(nil, src, 1<<30)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("level %d: %d bytes of %d, %v", l, len(got), len(data), err)
		}
		same(t, rawFormat, src, 1<<30, nil)
		same(t, zlibFormat, compressed(t, zlibFormat, data, l), 1<<30, nil)
		if c := int(cut); c < len(src) {
			same(t, rawFormat, src[:c], 1<<30, nil)
		}
		sameAsRaw(t, nil, src, 1<<30, []int{4096})
	})
}
