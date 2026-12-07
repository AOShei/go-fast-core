package limittest

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// read checks that r gives what rep stands for.
func read(r io.Reader, rep Repeat) error {
	at := func(i int64) byte {
		h, b := int64(len(rep.Head)), int64(len(rep.Body))*rep.Count
		switch {
		case i < h:
			return rep.Head[i]
		case i < h+b:
			return rep.Body[(i-h)%int64(len(rep.Body))]
		}
		return rep.Tail[i-h-b]
	}
	buf := make([]byte, 1<<16)
	var pos int64
	for {
		k, err := r.Read(buf)
		for _, c := range buf[:k] {
			if pos >= rep.Len() || c != at(pos) {
				return fmt.Errorf("byte %d differs", pos)
			}
			pos++
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if pos != rep.Len() {
		return fmt.Errorf("%d bytes, want %d", pos, rep.Len())
	}
	return nil
}

var repeats = []Repeat{
	Zeros(0), Zeros(1), Zeros(segment - 1), Zeros(segment), Zeros(3*segment + 12345),
	{Head: []byte("<doc>"), Body: []byte("<p>text</p>"), Tail: []byte("</doc>"), Count: 300000},
	{Head: []byte("head only")},
	{Body: []byte("x"), Count: 65521},
	{Body: bytes.Repeat([]byte("long body "), segment/5), Count: 3, Tail: []byte("end")},
}

func TestDeflate(t *testing.T) {
	for i, rep := range repeats {
		if err := read(flate.NewReader(bytes.NewReader(rep.Deflate())), rep); err != nil {
			t.Errorf("%d: %v", i, err)
		}
	}
	// What it stands for, some thousand times its size.
	big := Repeat{Head: []byte("<a>"), Body: []byte("<b>c</b>"), Tail: []byte("</a>"), Count: 200 << 20}
	if data := big.Deflate(); int64(len(data))*500 > big.Len() {
		t.Errorf("%d bytes for %d", len(data), big.Len())
	}
}

func TestZlib(t *testing.T) {
	for i, rep := range repeats {
		r, err := zlib.NewReader(bytes.NewReader(rep.Zlib()))
		if err != nil {
			t.Fatal(err)
		}
		// zlib checks the Adler-32 at the end.
		if err := read(r, rep); err != nil {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func TestZip(t *testing.T) {
	big := repeats[5]
	data := Zip(Member{Name: "a.txt", Data: []byte("hello")}, Member{Name: "big.xml", Big: &big}, Member{Name: "dir/b.xml", Data: []byte("<b/>")})
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		// archive/zip checks the CRC-32 and the size at the end.
		if f.Name == "big.xml" {
			if err := read(rc, big); err != nil {
				t.Errorf("big.xml: %v", err)
			}
		} else if b, err := io.ReadAll(rc); err != nil || len(b) == 0 {
			t.Errorf("%s: %q, %v", f.Name, b, err)
		}
		rc.Close()
	}
	if got := strings.Join(names, " "); got != "a.txt big.xml dir/b.xml" {
		t.Errorf("members %s", got)
	}
}

var sink [][]byte

func TestMeasure(t *testing.T) {
	u := Measure(func() {
		for range 64 {
			sink = append(sink, make([]byte, 1<<20))
		}
	})
	sink = nil
	if u.Peak < 60<<20 || u.Peak > 200<<20 || u.Allocated < 64<<20 {
		t.Errorf("64 MiB held: %v", u)
	}
	u = Measure(func() {})
	if u.Peak > 1<<20 {
		t.Errorf("nothing held: %v", u)
	}
}

// recorder is a testing.TB that keeps what a check reports.
type recorder struct {
	testing.TB
	errors []string
}

func (r *recorder) Helper()             {}
func (r *recorder) Logf(string, ...any) {}
func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestCheck(t *testing.T) {
	// A reader that keeps to its limit passes; one that holds what the
	// input stands for, one that errs and one too slow fail.
	bounded := Case{Name: "bounded", Stands: Ratio * High, Run: func(limit int64) error {
		sink = append(sink, make([]byte, limit))
		sink = nil
		return nil
	}}
	r := &recorder{TB: t}
	Check(r, bounded)
	if len(r.errors) != 0 {
		t.Errorf("bounded: %q", r.errors)
	}
	held := Case{Name: "held", Stands: Ratio * High, Run: func(limit int64) error {
		sink = append(sink, make([]byte, 2*Factor*limit+Base))
		sink = nil
		return nil
	}}
	r = &recorder{TB: t}
	Check(r, held)
	if len(r.errors) != 2 || !strings.Contains(r.errors[0], "more than") {
		t.Errorf("held: %q", r.errors)
	}
	failing := Case{Name: "failing", Stands: Ratio * High, Run: func(int64) error { return errors.New("wrong") }}
	r = &recorder{TB: t}
	Check(r, failing)
	if len(r.errors) != 2 {
		t.Errorf("failing: %q", r.errors)
	}
	slow := Case{Name: "slow", Stands: Ratio * High, Time: time.Millisecond, Run: func(int64) error {
		time.Sleep(50 * time.Millisecond)
		return nil
	}}
	r = &recorder{TB: t}
	Check(r, slow)
	if len(r.errors) != 2 || !strings.Contains(r.errors[0], "took") {
		t.Errorf("slow: %q", r.errors)
	}
	small := Case{Name: "small", Stands: High, Run: func(int64) error { return nil }}
	r = &recorder{TB: t}
	Check(r, small)
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "stands for") {
		t.Errorf("small: %q", r.errors)
	}
}
