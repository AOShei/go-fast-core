package limittest

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash"
	"hash/adler32"
	"hash/crc32"
)

// Repeat is an input that stands for much more than it is: Head, then
// Body Count times, then Tail. Deflate, Zlib and Zip compress it without
// holding what it stands for, so that an input of a few megabytes
// decompresses to gigabytes: a reader's limit, not the machine's memory,
// must stop it.
type Repeat struct {
	Head, Body, Tail []byte
	Count            int64
}

// Zeros is n zero bytes.
func Zeros(n int64) Repeat { return Repeat{Body: []byte{0}, Count: n} }

// Len returns how many bytes r stands for.
func (r Repeat) Len() int64 {
	return int64(len(r.Head)) + int64(len(r.Body))*r.Count + int64(len(r.Tail))
}

// segment is about how many bytes one compressed segment holds: whole
// copies of Body, so that repeating the segment repeats Body.
const segment = 1 << 20

// copies returns how many copies of Body one segment holds.
func (r Repeat) copies() int64 { return max(1, segment/int64(max(1, len(r.Body)))) }

// Deflate returns r as a raw deflate stream (RFC 1951): about a
// thousandth of what r stands for when Body is zeros, about 1/290th when
// it is 70 to 90 bytes. Each piece
// (Head, a segment of copies of Body, what remains of them, Tail) is
// compressed alone and ended by a sync flush, so that the next begins on
// a byte; the segment is compressed once and repeated; a final empty
// block ends the stream.
func (r Repeat) Deflate() []byte {
	var out bytes.Buffer
	out.Write(flushed(r.Head))
	if len(r.Body) > 0 && r.Count > 0 {
		k := r.copies()
		seg := flushed(bytes.Repeat(r.Body, int(min(k, r.Count))))
		n := r.Count
		for ; n >= k; n -= k {
			out.Write(seg)
		}
		out.Write(flushed(bytes.Repeat(r.Body, int(n))))
	}
	out.Write(flushed(r.Tail))
	w, _ := flate.NewWriter(&out, flate.BestCompression)
	w.Close() // a final empty block
	return out.Bytes()
}

// flushed returns b deflated in blocks that are not final, ending on a
// byte boundary; nothing for no bytes.
func flushed(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.BestCompression)
	w.Write(b)
	w.Flush()
	return out.Bytes()
}

// sum feeds what r stands for to h, a segment at a time.
func (r Repeat) sum(h hash.Hash) {
	h.Write(r.Head)
	if len(r.Body) > 0 && r.Count > 0 {
		k := r.copies()
		seg := bytes.Repeat(r.Body, int(min(k, r.Count)))
		n := r.Count
		for ; n >= k; n -= k {
			h.Write(seg)
		}
		h.Write(seg[:n*int64(len(r.Body))])
	}
	h.Write(r.Tail)
}

// Zlib returns r as a zlib stream (RFC 1950), its checksum right.
func (r Repeat) Zlib() []byte {
	out := append([]byte{0x78, 0xDA}, r.Deflate()...)
	h := adler32.New()
	r.sum(h)
	return h.Sum(out)
}

// CRC32 returns the CRC-32 (IEEE) of what r stands for.
func (r Repeat) CRC32() uint32 {
	h := crc32.NewIEEE()
	r.sum(h)
	return h.Sum32()
}

// A Member is a member of an archive Zip builds: Data stored as it is,
// or, when Big is set, Big deflated.
type Member struct {
	Name string
	Data []byte
	Big  *Repeat
}

// Zip returns a zip archive of the members, in the order given, each
// with its size and CRC-32 right.
func Zip(members ...Member) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		if m.Big == nil {
			f, err := w.CreateHeader(&zip.FileHeader{Name: m.Name, Method: zip.Store})
			if err != nil {
				panic(err)
			}
			f.Write(m.Data)
			continue
		}
		data := m.Big.Deflate()
		f, err := w.CreateRaw(&zip.FileHeader{
			Name: m.Name, Method: zip.Deflate, CRC32: m.Big.CRC32(),
			CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(m.Big.Len()),
		})
		if err != nil {
			panic(err)
		}
		f.Write(data)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}
