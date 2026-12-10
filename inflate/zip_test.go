package inflate

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"testing"
)

// readZipMember reads the member's content through zr, as far as it goes,
// and the error that ended it.
func readZipMember(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("no member %s", name)
}

// TestDecompressorLikeCompressFlate: a member reads through Decompressor
// as through compress/flate, whole and damaged, but for archive/zip's
// one difference (see Decompressor): where they differ, both fail and the
// shorter is the start of the longer.
func TestDecompressorLikeCompressFlate(t *testing.T) {
	var text bytes.Buffer
	for i := range 4000 {
		fmt.Fprintf(&text, "<p class=\"c%d\">Paragraph %d of the member, long enough to need more than one piece.</p>\n", i%40, i)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("member.xml")
	w.Write(text.Bytes())
	w, _ = zw.Create("small.xml")
	w.Write([]byte("<small/>"))
	zw.Close()
	pkg := buf.Bytes()
	zr, _ := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	off, _ := zr.File[0].DataOffset()
	end := off + int64(zr.File[0].CompressedSize64)

	more, less := 0, 0
	check := func(data []byte, what string) {
		std, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		ours, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		ours.RegisterDecompressor(zip.Deflate, Decompressor)
		for _, name := range []string{"member.xml", "small.xml"} {
			want, wantErr := readZipMember(std, name)
			got, gotErr := readZipMember(ours, name)
			if bytes.Equal(got, want) && (gotErr == nil) == (wantErr == nil) {
				continue
			}
			short, long := got, want
			if len(short) > len(long) {
				short, long = long, short
			}
			if gotErr == nil || wantErr == nil || !bytes.HasPrefix(long, short) || len(want)-len(got) > maxRead {
				t.Fatalf("%s, %s: %d bytes (error %v), compress/flate %d (error %v)", what, name, len(got), gotErr, len(want), wantErr)
			}
			if len(got) > len(want) {
				more++
			} else {
				less++
			}
		}
	}
	check(pkg, "whole")
	for at := off; at < end; at += 1 + (end-off)/400 {
		bad := append([]byte(nil), pkg...)
		bad[at] ^= 0x5a
		check(bad, fmt.Sprintf("byte %d damaged", at))
	}
	for cut := off + 1; cut < end; cut += 1 + (end-off)/50 {
		short := append([]byte(nil), pkg...)
		copy(short[cut:end], make([]byte, end-cut))
		check(short, fmt.Sprintf("zeros from %d", cut))
	}
	t.Logf("damaged members that read differently: %d with more of their output, %d with less", more, less)
}

// Closing gives the Reader and the buffer back; a member closed reads no
// more, and closing twice is harmless.
func TestDecompressorClose(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	w.Write(bytes.Repeat([]byte("abc "), 10000))
	zw.Close()
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	zr.RegisterDecompressor(zip.Deflate, Decompressor)
	for range 50 {
		rc, err := zr.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		if err != nil || len(b) != 40000 {
			t.Fatalf("%d bytes, %v", len(b), err)
		}
		rc.Close()
		rc.Close()
		if n, err := rc.Read(make([]byte, 10)); n != 0 || err == nil {
			t.Fatalf("a read after Close: %d, %v", n, err)
		}
	}
}

// A pooled buffer too small for a member is not given back in front of
// the larger ones: once a small member has been read, the members larger
// than it are read in one buffer, made once, and not each in a buffer of
// its own. Up to v0.6.4 the small buffer was given back first, the pool
// gave it again for the next member, and every larger member after it
// had a new buffer, which the pool also kept: reading go-fast-ooxml's
// large.pptx cost 2 MB and 3,010 allocations more (a buffer for each of
// 3,010 parts) whenever a small buffer was first in the pool, as after
// other files and a collection.
func TestDecompressorBufferNotStuck(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector drops pooled items at random")
	}
	// No collection empties the pool, and one processor means one
	// private slot in it, the first a Get looks in.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	deflate := func(data []byte) []byte {
		var b bytes.Buffer
		w, _ := flate.NewWriter(&b, flate.BestSpeed)
		w.Write(data)
		w.Close()
		return b.Bytes()
	}
	noise := make([]byte, 256<<10)
	r := rand.NewChaCha8([32]byte{8})
	r.Read(noise)
	small, large := deflate([]byte("<small/>")), deflate(noise)
	out := make([]byte, 64<<10)
	read := func(member []byte) {
		rc := Decompressor(io.NewSectionReader(bytes.NewReader(member), 0, int64(len(member))))
		for {
			if _, err := rc.Read(out); err != nil {
				break
			}
		}
		rc.Close()
	}
	read(small)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	const n = 20
	for range n {
		read(large)
		read(small)
	}
	runtime.ReadMemStats(&after)
	// One buffer for the large member, and what each reading needs of its
	// own (the member, a Reader's state), far less than a buffer each.
	got := after.TotalAlloc - before.TotalAlloc
	t.Logf("%d bytes allocated reading a member of %d compressed bytes %d times, after a small one", got, len(large), n)
	if got > 2*uint64(len(large)) {
		t.Errorf("%d bytes allocated reading a member of %d compressed bytes %d times, after a small one: more than one buffer for it", got, len(large), n)
	}
}
