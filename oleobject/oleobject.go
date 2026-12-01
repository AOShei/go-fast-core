// Package oleobject reads what an embedded OLE object holds, so that the
// file in it can be handed to a child extractor.
//
// An object embedded in an Office file (in a storage of a .doc or .xls
// file, in an oleObject*.bin part of a .docx, .xlsx or .pptx file, in an
// "Object N" member of an OpenDocument file, or in an RTF file's \objdata
// once OLE1 has unwrapped it) is a storage of a compound file. What the
// storage holds is one of:
//
//   - a file in a stream: "\x01Ole10Native" (a file of any kind, wrapped
//     by the object packager, or the native data of the program that
//     made the object), "Package" (an Office Open XML file) or
//     "CONTENTS" (what the embedding program wrote, a PDF for one);
//   - an equation of Equation Editor or MathType ("Equation Native"),
//     which no extractor reads: it is counted as an equation in
//     input.unread_content, not handed on;
//   - a compound document: the streams of a Word, Excel or PowerPoint
//     file, or of any other program that stores in compound files, which
//     is handed on as a compound file of its own.
//
// An object may also be a link to a file outside, by the flag of its
// "\x01Ole" stream: it is counted (input.external_reference), not
// followed.
//
// Moved from go-fast-msbin's internal/embed, which only msbin had: the
// other libraries handed the whole compound file on, which no extractor
// reads.
package oleobject

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"

	"github.com/AOShei/go-fast-core/cfb"
	"github.com/AOShei/go-fast-core/charset"
	"github.com/AOShei/go-fast-core/clean"
)

// Kind is what an object's storage holds.
type Kind uint8

const (
	// Storage: a compound document of a program other than Word, Excel
	// or PowerPoint, handed on as a compound file of its own.
	Storage Kind = iota
	// Native: a "\x01Ole10Native" stream: a file the object packager
	// wrapped, or the native data of the program that made the object.
	Native
	// Package: a "Package" stream, an Office Open XML file.
	Package
	// Contents: a "CONTENTS" stream, what the embedding program wrote.
	Contents
	// Word, Excel, PowerPoint: a Word, Excel or PowerPoint 97-2003
	// document in the storage's streams.
	Word
	Excel
	PowerPoint
	// Equation: an "Equation Native" stream, an equation of Equation
	// Editor or MathType. It is not a file to hand on: it is counted as
	// an equation in input.unread_content.
	Equation
)

// Streams of an object's storage.
const (
	oleStream      = "\x01Ole"
	nativeStream   = "\x01Ole10Native"
	packageStream  = "Package"
	contentStream  = "CONTENTS"
	equationStream = "Equation Native"
)

// Object is what Inspect finds in an object's storage.
type Object struct {
	// Path is the storage's path from the root of the compound file;
	// empty for the root itself (an oleObject*.bin part, an "Object N"
	// member: a compound file that is one object).
	Path []string
	Kind Kind
	// Link says the object is a link to a file outside, by the flag of
	// its "\x01Ole" stream ([MS-OLEDS] 2.3.3).
	Link bool
	// Name is what to call the file: the label Inspect was given, with
	// the extension of the format for a Word, Excel or PowerPoint
	// document. Read gives the name a packaged file has.
	Name string
	// MIME is the media type of a Word, Excel or PowerPoint document,
	// application/x-ole-storage for another compound document, and empty
	// for a file in a stream, whose type its bytes say.
	MIME string
	// Size is the size of the stream that holds the file; zero for a
	// compound document, whose size is known once Read has written it.
	Size int64
}

// Errors of Read.
var (
	// ErrEquation: the object is an equation, not a file.
	ErrEquation = errors.New("oleobject: an equation, not a file")
	// ErrWhole: the object is a compound document at the root of the
	// compound file Inspect was given: the file is that compound file,
	// which the caller has.
	ErrWhole = errors.New("oleobject: the object is the whole compound file")
)

// Inspect says what the storage at path holds (the root for no path).
// label names the object: the storage's name, or the name of the part or
// member that holds it. It reads only the "\x01Ole" stream's flags and
// the size of the stream that holds the file.
func Inspect(f *cfb.File, label string, path ...string) Object {
	in := func(name string) []string {
		return append(append(make([]string, 0, len(path)+1), path...), name)
	}
	stream := func(name string) bool {
		p := in(name)
		return f.Has(p...) && !f.IsStorage(p...)
	}
	o := Object{Path: append([]string(nil), path...), Name: label}
	if s, err := f.Open(in(oleStream)...); err == nil {
		var head [8]byte
		if n, _ := s.ReadAt(head[:], 0); n == 8 {
			o.Link = binary.LittleEndian.Uint32(head[4:])&1 != 0
		}
	}
	size := func(name string) int64 {
		if s, err := f.Open(in(name)...); err == nil {
			return s.Size()
		}
		return 0
	}
	switch {
	case stream(equationStream):
		o.Kind = Equation
	case stream(nativeStream):
		o.Kind, o.Size = Native, size(nativeStream)
	case stream(packageStream):
		o.Kind, o.Size = Package, size(packageStream)
	case stream(contentStream):
		o.Kind, o.Size = Contents, size(contentStream)
	case f.Has(in("WordDocument")...):
		o.Kind, o.Name, o.MIME = Word, label+".doc", "application/msword"
	case f.Has(in("Workbook")...), f.Has(in("Book")...):
		o.Kind, o.Name, o.MIME = Excel, label+".xls", "application/vnd.ms-excel"
	case f.Has(in("PowerPoint Document")...):
		o.Kind, o.Name, o.MIME = PowerPoint, label+".ppt", "application/vnd.ms-powerpoint"
	default:
		o.Kind, o.MIME = Storage, "application/x-ole-storage"
	}
	return o
}

// Read returns the file the object holds and its name. limit bounds the
// bytes read: a stream longer than limit, or a storage that holds more,
// is refused with an error that wraps cfb.ErrLimit (and cfb.ErrDeep for
// storages nested too deep). A stream that cannot be read to its end
// gives what was read before the damage, with the error. A packaged file
// is taken out of the packager's wrapping with the name it was given
// (nameCut says that name was cut to clean.MaxLabel); a compound document
// is written out as a compound file of its own (cfb's Export). An
// equation is ErrEquation, and a compound document at the root ErrWhole.
func (o Object) Read(f *cfb.File, limit int64) (name string, data []byte, nameCut bool, err error) {
	name = o.Name
	var stream string
	switch o.Kind {
	case Equation:
		return name, nil, false, ErrEquation
	case Native:
		stream = nativeStream
	case Package:
		stream = packageStream
	case Contents:
		stream = contentStream
	default:
		if len(o.Path) == 0 {
			return name, nil, false, ErrWhole
		}
		data, _, err = f.Export(limit, o.Path...)
		return name, data, false, err
	}
	s, err := f.Open(append(append(make([]string, 0, len(o.Path)+1), o.Path...), stream)...)
	if err != nil {
		return name, nil, false, err
	}
	if s.Size() > limit {
		return name, nil, false, cfb.ErrLimit
	}
	data = make([]byte, s.Size())
	n, err := s.ReadAt(data, 0)
	if err == io.EOF && int64(n) == s.Size() {
		err = nil
	}
	data = data[:n]
	if o.Kind == Native {
		body := data
		if len(body) >= 4 {
			body = data[4:]
			if l := int64(binary.LittleEndian.Uint32(data)); l < int64(len(body)) {
				body = body[:l]
			}
		}
		if pname, file, cut, ok := Unpackage(body); ok {
			return pname, file, cut, err
		}
		return name, body, false, err
	}
	return name, data, false, err
}

// Unpackage takes the file out of what the object packager writes (the
// native data of an "\x01Ole10Native" stream after its length, or of an
// OLE1 object of the class Package, [MS-OLEDS] 2.3.6): a label, the path
// the file came from, and the file. The name is the label, or the last
// element of the path when the label is empty; both are in a code page
// the data does not name, so bytes above 0x7F are read as windows-1252.
// The name is cleaned and bounded as a label; cut says the bound cut it.
// ok is false for data that is not in the packager's form.
func Unpackage(native []byte) (name string, file []byte, cut, ok bool) {
	le := binary.LittleEndian
	if len(native) < 2 || le.Uint16(native) != 2 {
		return "", nil, false, false
	}
	cstring := func(at int) (s []byte, next int, ok bool) {
		if at > len(native) {
			return nil, 0, false
		}
		i := bytes.IndexByte(native[at:], 0)
		if i < 0 {
			return nil, 0, false
		}
		return native[at : at+i], at + i + 1, true
	}
	shown, at, ok := cstring(2)
	if !ok {
		return "", nil, false, false
	}
	path, at, ok := cstring(at)
	// A word of flags, then 3 for a file embedded (1 for one linked).
	if !ok || at+8 > len(native) || le.Uint16(native[at+2:]) != 3 {
		return "", nil, false, false
	}
	tmp := int64(le.Uint32(native[at+4:]))
	at += 8
	if tmp > int64(len(native)-at) || int64(at)+tmp+4 > int64(len(native)) {
		return "", nil, false, false
	}
	at += int(tmp)
	size := int64(le.Uint32(native[at:]))
	at += 4
	if size > int64(len(native)-at) {
		return "", nil, false, false
	}
	for i, raw := range [][]byte{shown, path} {
		s, _ := charset.DecodeCodePage(1252, raw)
		if i == 1 {
			if j := strings.LastIndexAny(s, `\/`); j >= 0 {
				s = s[j+1:]
			}
		}
		if s, cut = clean.LabelCut(s); s != "" {
			name = s
			break
		}
		cut = false
	}
	return name, native[at : at+int(size)], cut, true
}

// OLE1 reads an object in the form of OLE 1.0 ([MS-OLEDS] 2.2.4, an
// ObjectHeader and its native data), as RTF's \objdata holds it: the
// object's class ("Package", "Excel.Sheet.12", "Equation.3") and its
// native data. ok is false when b is not an embedded object of that form
// (a linked or static one, or one cut short). For the class Package the
// native data is what Unpackage reads; for an OLE2 object it is a
// compound file, whose root Inspect reads.
func OLE1(b []byte) (class string, native []byte, ok bool) {
	le := binary.LittleEndian
	at := 0
	u32 := func() (uint32, bool) {
		if at+4 > len(b) {
			return 0, false
		}
		v := le.Uint32(b[at:])
		at += 4
		return v, true
	}
	str := func() (string, bool) {
		n, ok := u32()
		if !ok || int64(n) > int64(len(b)-at) {
			return "", false
		}
		s := string(b[at : at+int(n)])
		at += int(n)
		return strings.TrimRight(s, "\x00"), true
	}
	if _, ok := u32(); !ok { // OLEVersion
		return "", nil, false
	}
	if format, ok := u32(); !ok || format != 2 { // FormatID: 2 is embedded
		return "", nil, false
	}
	class, ok1 := str()
	_, ok2 := str() // topic
	_, ok3 := str() // item
	size, ok4 := u32()
	if !ok1 || !ok2 || !ok3 || !ok4 || int64(size) > int64(len(b)-at) {
		return "", nil, false
	}
	return class, b[at : at+int(size)], true
}

// EquationClass reports whether an OLE class names an equation: those of
// Equation Editor (Equation.2, Equation.3) and MathType (Equation.DSMT4
// and the like).
func EquationClass(class string) bool {
	return len(class) > len("Equation.") && strings.EqualFold(class[:len("Equation.")], "Equation.")
}
