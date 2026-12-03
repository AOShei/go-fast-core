package gofastcore

import (
	"bytes"
	"io"
	"testing"
)

func TestOwnedBytes(t *testing.T) {
	b := []byte("%PDF-1.7 owned")
	r := OwnedBytes(b)
	got, ok := BytesOf(r, int64(len(b)))
	if !ok || len(got) != len(b) || &got[0] != &b[0] {
		t.Fatalf("BytesOf(OwnedBytes(b)) = %q, %v: not b itself", got, ok)
	}
	p := make([]byte, 5)
	if n, err := r.ReadAt(p, 9); n != 5 || err != nil || string(p) != "owned" {
		t.Errorf("ReadAt: %d %v %q", n, err, p)
	}
	if n, err := r.ReadAt(p, int64(len(b))); n != 0 || err != io.EOF {
		t.Errorf("ReadAt past the end: %d %v", n, err)
	}
	if _, ok := BytesOf(r, int64(len(b))-1); ok {
		t.Error("BytesOf with another size")
	}
	if _, ok := BytesOf(bytes.NewReader(b), int64(len(b))); ok {
		t.Error("BytesOf of a bytes.Reader")
	}
	if _, ok := BytesOf(nil, 0); ok {
		t.Error("BytesOf of nil")
	}
	if got, ok := BytesOf(OwnedBytes(nil), 0); !ok || len(got) != 0 {
		t.Error("BytesOf of empty owned bytes")
	}
}
