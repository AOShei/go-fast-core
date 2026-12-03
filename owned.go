package gofastcore

import (
	"bytes"
	"io"
)

// OwnedBytes returns a reader over b for handing an embedded document to
// ExtractChild when the caller gives b up: nothing writes into b again
// for as long as the child's document is used. An extractor that reads
// its whole input into memory then takes b with BytesOf and reads it in
// place, without a copy, and its document may share b's memory. A
// buffer the caller writes into again, as one it gives back to a pool,
// or a slice of one, is handed over with bytes.NewReader instead.
func OwnedBytes(b []byte) io.ReaderAt {
	o := &ownedBytes{b: b}
	o.r.Reset(b)
	return o
}

// BytesOf returns the bytes behind r when r is from OwnedBytes and holds
// size bytes, and false for any other reader. The extractor reads them in
// place and never writes into them.
func BytesOf(r io.ReaderAt, size int64) ([]byte, bool) {
	o, ok := r.(*ownedBytes)
	if !ok || o == nil || int64(len(o.b)) != size {
		return nil, false
	}
	return o.b, true
}

type ownedBytes struct {
	r bytes.Reader
	b []byte
}

func (o *ownedBytes) ReadAt(p []byte, off int64) (int, error) { return o.r.ReadAt(p, off) }
