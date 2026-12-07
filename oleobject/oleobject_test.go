package oleobject

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// packaged is the native data the object packager writes: the label, the
// path the file came from, and the file.
func packaged(label, path string, data []byte) []byte {
	le := binary.LittleEndian
	b := []byte{2, 0}
	b = append(append(b, label...), 0)
	b = append(append(b, path...), 0)
	b = append(b, 0, 0, 3, 0)
	b = le.AppendUint32(b, uint32(len(path)+1))
	b = append(append(b, path...), 0)
	b = le.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

// stream is an "\x01Ole10Native" stream: a length and the native data.
func stream(native []byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(native))), native...)
}

func open(t *testing.T, streams map[string][]byte) *cfb.File {
	t.Helper()
	data := cfbtest.Compound(streams)
	f, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The objects of go-fast-msbin's test of embedded objects, which this
// package came from, give what msbin gave them; and an equation is one.
func TestInspectAndRead(t *testing.T) {
	link := make([]byte, 20)
	binary.LittleEndian.PutUint32(link, 0x02000001)
	binary.LittleEndian.PutUint32(link[4:], 1)
	embedded := make([]byte, 20)
	binary.LittleEndian.PutUint32(embedded, 0x02000001)
	f := open(t, map[string][]byte{
		"ObjectPool/_1/\x01Ole10Native":          stream(packaged("notes.txt", `C:\Users\someone\notes.txt`, []byte("the text of the notes"))),
		"ObjectPool/_1/\x01CompObj":              {1, 2, 3},
		"ObjectPool/_2/Package":                  []byte("PK\x03\x04 a package"),
		"ObjectPool/_3/Workbook":                 []byte("a workbook"),
		"ObjectPool/_3/\x01Ole":                  embedded,
		"ObjectPool/_3/MBD00000001/WordDocument": []byte("a document"),
		"ObjectPool/_4/\x01Ole":                  link,
		"ObjectPool/_5/CONTENTS":                 []byte("%PDF-1.4 a document"),
		"ObjectPool/_6/\x01Ole10Native":          stream([]byte("raw!!")),
		"ObjectPool/_7/Equation Native":          {1, 2, 3, 4},
		"ObjectPool/_7/\x01Ole":                  embedded,
		"ObjectPool/_8/PowerPoint Document":      []byte("slides"),
		"ObjectPool/_9/Book":                     []byte("an Excel 5 book"),
		"ObjectPool/_10/Something":               []byte("another program's"),
		"ObjectPool/_11/\x01Ole10Native":         stream(packaged("", `C:\dir\sub\caf`+"\xe9"+`.txt`, []byte("x"))),
	})
	for _, c := range []struct {
		path               string
		kind               Kind
		link               bool
		name, mime         string
		readName, readData string
		err                error
	}{
		{"_1", Native, false, "_1", "", "notes.txt", "the text of the notes", nil},
		{"_2", Package, false, "_2", "", "_2", "PK\x03\x04 a package", nil},
		{"_3", Excel, false, "_3.xls", "application/vnd.ms-excel", "_3.xls", "", nil},
		{"_4", Storage, true, "_4", "application/x-ole-storage", "_4", "", nil},
		{"_5", Contents, false, "_5", "", "_5", "%PDF-1.4 a document", nil},
		{"_6", Native, false, "_6", "", "_6", "raw!!", nil},
		{"_7", Equation, false, "_7", "", "_7", "", ErrEquation},
		{"_8", PowerPoint, false, "_8.ppt", "application/vnd.ms-powerpoint", "_8.ppt", "", nil},
		{"_9", Excel, false, "_9.xls", "application/vnd.ms-excel", "_9.xls", "", nil},
		{"_10", Storage, false, "_10", "application/x-ole-storage", "_10", "", nil},
		{"_11", Native, false, "_11", "", "caf\u00e9.txt", "x", nil},
	} {
		o := Inspect(f, c.path, "ObjectPool", c.path)
		if o.Kind != c.kind || o.Link != c.link || o.Name != c.name || o.MIME != c.mime || strings.Join(o.Path, "/") != "ObjectPool/"+c.path {
			t.Errorf("%s: %+v", c.path, o)
			continue
		}
		name, data, cut, err := o.Read(f, 1<<20)
		if name != c.readName || cut || !errors.Is(err, c.err) || err == nil && c.err != nil {
			t.Errorf("%s: Read %q %v %v", c.path, name, cut, err)
			continue
		}
		switch {
		case c.readData != "":
			if string(data) != c.readData {
				t.Errorf("%s: %q", c.path, data)
			}
		case c.err == nil:
			// A compound document is written out as a compound file of
			// its own, with its streams.
			inner, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Errorf("%s: %v", c.path, err)
				continue
			}
			if c.kind == Excel && c.path == "_3" && (!inner.Has("Workbook") || !inner.Has("MBD00000001", "WordDocument")) {
				t.Errorf("%s: %v", c.path, inner.List())
			}
		}
	}
	if o := Inspect(f, "_5", "ObjectPool", "_5"); o.Size != int64(len("%PDF-1.4 a document")) {
		t.Errorf("size %d", o.Size)
	}

	// A stream over the limit is refused; so is a storage that holds
	// more than it.
	if _, _, _, err := Inspect(f, "_5", "ObjectPool", "_5").Read(f, 5); !errors.Is(err, cfb.ErrLimit) {
		t.Errorf("limit: %v", err)
	}
	if _, _, _, err := Inspect(f, "_3", "ObjectPool", "_3").Read(f, 5); !errors.Is(err, cfb.ErrLimit) {
		t.Errorf("limit: %v", err)
	}
}

// An object that is a compound file of its own, as an oleObject*.bin part
// is: at the root.
func TestRoot(t *testing.T) {
	f := open(t, map[string][]byte{"\x01Ole10Native": stream(packaged("a.txt", `C:\a.txt`, []byte("a")))})
	o := Inspect(f, "oleObject1.bin")
	if o.Kind != Native || len(o.Path) != 0 {
		t.Fatalf("%+v", o)
	}
	if name, data, _, err := o.Read(f, 100); name != "a.txt" || string(data) != "a" || err != nil {
		t.Errorf("%q %q %v", name, data, err)
	}
	f = open(t, map[string][]byte{"WordDocument": []byte("x"), "1Table": nil})
	o = Inspect(f, "oleObject2.bin")
	if o.Kind != Word || o.Name != "oleObject2.bin.doc" {
		t.Fatalf("%+v", o)
	}
	if _, _, _, err := o.Read(f, 100); !errors.Is(err, ErrWhole) {
		t.Errorf("root document: %v", err)
	}
	f = open(t, map[string][]byte{"Equation Native": {1}})
	if o := Inspect(f, "oleObject3.bin"); o.Kind != Equation {
		t.Errorf("%+v", o)
	}
}

func TestUnpackage(t *testing.T) {
	if name, file, cut, ok := Unpackage(packaged("report.pdf", `C:\x\report.pdf`, []byte("%PDF"))); !ok || cut || name != "report.pdf" || string(file) != "%PDF" {
		t.Errorf("%q %q %v %v", name, file, cut, ok)
	}
	long := strings.Repeat("n", clean.MaxLabel+10)
	if name, _, cut, ok := Unpackage(packaged(long, `C:\x\y.txt`, []byte("y"))); !ok || !cut || len(name) > clean.MaxLabel {
		t.Errorf("long label: %d %v %v", len(name), cut, ok)
	}
	for _, bad := range [][]byte{nil, {2}, {3, 0, 'a', 0}, {2, 0, 'a', 0, 'b', 0, 0, 0, 1, 0, 0, 0, 0, 0}, packaged("a", "b", []byte("c"))[:20]} {
		if _, _, _, ok := Unpackage(bad); ok {
			t.Errorf("% x read as packaged", bad)
		}
	}
}

func TestOLE1(t *testing.T) {
	le := binary.LittleEndian
	obj := func(format uint32, class string, native []byte) []byte {
		b := le.AppendUint32(nil, 0x0501)
		b = le.AppendUint32(b, format)
		for _, s := range []string{class + "\x00", "", ""} {
			b = le.AppendUint32(b, uint32(len(s)))
			b = append(b, s...)
		}
		b = le.AppendUint32(b, uint32(len(native)))
		return append(b, native...)
	}
	native := packaged("a.txt", `C:\a.txt`, []byte("text"))
	class, got, ok := OLE1(obj(2, "Package", native))
	if !ok || class != "Package" || !bytes.Equal(got, native) {
		t.Fatalf("%q %v", class, ok)
	}
	if name, file, _, ok := Unpackage(got); !ok || name != "a.txt" || string(file) != "text" {
		t.Errorf("%q %q", name, file)
	}
	if _, _, ok := OLE1(obj(1, "Package", native)); ok {
		t.Error("a linked object read as embedded")
	}
	if _, _, ok := OLE1(obj(2, "Package", native)[:30]); ok {
		t.Error("a cut object read")
	}
	for class, want := range map[string]bool{"Equation.3": true, "equation.DSMT4": true, "Equation.": false, "Package": false, "Excel.Sheet.12": false} {
		if EquationClass(class) != want {
			t.Errorf("EquationClass(%q)", class)
		}
	}
}

// Any bytes as a stream, and as OLE1 data: no panic, and what is read
// lies within what was given.
func FuzzObject(f *testing.F) {
	f.Add(stream(packaged("notes.txt", `C:\notes.txt`, []byte("notes"))))
	f.Add([]byte{2, 0, 0, 0, 0, 0, 3, 0, 0xff, 0xff, 0xff, 0xff})
	f.Fuzz(func(t *testing.T, b []byte) {
		if name, file, _, ok := Unpackage(b); ok && (len(file) > len(b) || len(name) > clean.MaxLabel) {
			t.Fatal("out of bounds")
		}
		if _, native, ok := OLE1(b); ok && len(native) > len(b) {
			t.Fatal("out of bounds")
		}
		cf := open(t, map[string][]byte{"o/\x01Ole10Native": b, "o/\x01Ole": b})
		o := Inspect(cf, "o", "o")
		// A file in a stream is no more than the stream; an empty stream
		// holds none, and the storage is the object.
		if (o.Kind == Storage) != (len(b) == 0) {
			t.Fatalf("kind %d for a stream of %d bytes", o.Kind, len(b))
		}
		if _, data, _, err := o.Read(cf, 1<<20); err == nil && o.Kind != Storage && len(data) > len(b) {
			t.Fatal("more than the stream")
		}
	})
}
