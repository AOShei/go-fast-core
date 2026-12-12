package ziprecover

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"sync/atomic"
	"testing"
)

// countingReader counts the bytes read through it.
type countingReader struct {
	r *bytes.Reader
	n atomic.Int64
}

func (c *countingReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(p, off)
	c.n.Add(int64(n))
	return n, err
}

// fakeDescriptors is a cut archive of one stored member whose sizes follow
// its data, whose data holds m places that look like its descriptor, each
// followed by a header's signature, none with the right CRC-32.
func fakeDescriptors(m int) []byte {
	var b bytes.Buffer
	var hdr [30]byte
	binary.LittleEndian.PutUint32(hdr[0:], sigLocal)
	binary.LittleEndian.PutUint16(hdr[4:], 20)
	binary.LittleEndian.PutUint16(hdr[6:], flagDescriptor)
	binary.LittleEndian.PutUint16(hdr[26:], 1)
	b.Write(hdr[:])
	b.WriteByte('a')
	for j := range m {
		var c [16]byte
		k := uint32(16 * j)
		binary.LittleEndian.PutUint32(c[0:], 0xDEADBEEF) // not the CRC-32
		binary.LittleEndian.PutUint32(c[4:], k)
		binary.LittleEndian.PutUint32(c[8:], k)
		binary.LittleEndian.PutUint32(c[12:], sigLocal)
		b.Write(c[:])
	}
	return b.Bytes()
}

// The end of a stored member whose sizes follow it is found checksumming
// each byte once, however many places look like its descriptor: it was
// checksummed again from the start for each, the time growing with the
// square of the file's size where no budget bounds it (CORE-R7).
func TestStoredEndChecksumsOnce(t *testing.T) {
	data := fakeDescriptors(1 << 13) // 128 KiB
	r := &countingReader{r: bytes.NewReader(data)}
	zr, rec, err := Open(r, int64(len(data)), Limits{})
	if err != nil || rec == nil || rec.Members != 1 || len(zr.File) != 1 {
		t.Fatalf("%+v %v", rec, err)
	}
	if n := r.n.Load(); n > 8*int64(len(data)) {
		t.Errorf("%d bytes read for a file of %d", n, len(data))
	}
	// The same with the budget: what is checksummed is charged once.
	if _, rec, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: int64(len(data))}); err != nil || rec.Members != 1 {
		t.Errorf("within a budget of the file's size: %+v, %v", rec, err)
	}
}

// A cut archive with a name archive/zip calls insecure is recovered, as a
// sound one is read whole: the names are the caller's to clean (CORE-R13).
func TestRecoverInsecureName(t *testing.T) {
	t.Setenv("GODEBUG", "zipinsecurepath=0")
	data := archive(t, func(w *zip.Writer) {
		raw(t, w, "content.xml", zip.Store, []byte("<a>hello</a>"))
		raw(t, w, "../outside.txt", zip.Store, []byte("x"))
	})
	cut := data[:directoryAt(t, data)]
	zr, rec, err := Open(bytes.NewReader(cut), int64(len(cut)), Limits{})
	if err != nil || rec == nil || rec.Members != 2 || len(zr.File) != 2 || zr.File[1].Name != "../outside.txt" {
		t.Errorf("not recovered: %+v, %v", rec, err)
	}
}

// One member is worded so (CORE-R22).
func TestMessageOneMember(t *testing.T) {
	if got, want := (&Recovery{Members: 1}).Message(nil), "the archive's directory cannot be read: the file is cut short or damaged. 1 member was found by its own header; any that followed are lost"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
