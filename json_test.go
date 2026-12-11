package gofastcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// The JSON the model writes by hand (json.go) is compared here with what
// encoding/json writes for it by reflection. AppendJSON writes what
// encoding/json built on encoding/json/v2 writes (Go 1.27), whatever the
// toolchain; built with the first implementation (Go 1.25 and 1.26, or
// GOEXPERIMENT=nojsonv2), the reference is first brought to that form
// (refV2Form), and the two points where the implementations differ have
// tests of their own: TestJSONInvalidUTF8 and TestJSONDepth.

// refV1 says whether encoding/json is its first implementation, which
// writes a byte that is not UTF-8 as the escape \ufffd.
var refV1 = func() bool {
	b, _ := json.Marshal("\xff")
	return string(b) == `"\ufffd"`
}()

// refV2Form gives what encoding/json wrote in the form AppendJSON writes:
// built with the first implementation, each escape \ufffd becomes U+FFFD
// in UTF-8. That implementation writes U+FFFD itself in UTF-8 and the
// escape only for a byte that is not UTF-8, so the escape stands for
// exactly such a byte. (Past 10,000 levels of nesting it writes what is
// refused here; the documents compared are never that deep.)
func refV2Form(b []byte) []byte {
	if !refV1 || !bytes.Contains(b, []byte(`\ufffd`)) {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] != '\\':
			out = append(out, b[i])
		case bytes.HasPrefix(b[i:], []byte(`\ufffd`)):
			out = append(out, "\xef\xbf\xbd"...)
			i += len(`\ufffd`) - 1
		default:
			// Another escape, kept whole: its second byte is never the
			// start of one.
			out = append(out, b[i], b[i+1])
			i++
		}
	}
	return out
}

// refMarshal is json.Marshal, in the form AppendJSON writes, of v in the
// order of the schema (inSchemaOrder).
func refMarshal(v any) ([]byte, error) {
	b, err := json.Marshal(inSchemaOrder(v))
	return refV2Form(b), err
}

// The fields of Block, Span and Part are declared in the order that makes
// them smallest (TestModelLayout), and encoding/json writes the keys in
// the order of the fields. AppendJSON writes them in the order of the
// schema, the order these types had before (v0.6.5), so that a document's
// JSON is the same bytes it was. The reference the tests compare with is
// encoding/json's JSON of a copy of the value made of the mirrors below:
// the same fields, with the same tags and types, declared in the order of
// the schema (TestJSONMirror holds them to that), and of mirrors of the
// types that hold them.

// jsonDocument is Document, holding the mirrors of Part.
type jsonDocument struct {
	SchemaVersion string          `json:"schema_version"`
	Source        Source          `json:"source"`
	Metadata      Metadata        `json:"metadata,omitzero"`
	Outline       []OutlineItem   `json:"outline,omitempty"`
	Parts         []jsonPart      `json:"parts"`
	Children      []*jsonDocument `json:"children,omitempty"`
	Warnings      []Warning       `json:"warnings,omitempty"`
}

// jsonPart is Part in the order of the schema.
type jsonPart struct {
	Kind     PartKind    `json:"kind"`
	Number   int         `json:"number"`
	Name     string      `json:"name,omitempty"`
	Path     string      `json:"path,omitempty"`
	Width    float64     `json:"width,omitempty"`
	Height   float64     `json:"height,omitempty"`
	Display  Display     `json:"display,omitempty"`
	Blocks   []jsonBlock `json:"blocks"`
	Warnings []Warning   `json:"warnings,omitempty"`
}

// jsonBlock is Block in the order of the schema.
type jsonBlock struct {
	Kind      Kind              `json:"kind"`
	Level     uint8             `json:"level,omitempty"`
	Text      string            `json:"text,omitempty"`
	Origin    Origin            `json:"origin,omitempty"`
	Display   Display           `json:"display,omitempty"`
	Continued bool              `json:"continued,omitempty"`
	Ordered   bool              `json:"ordered,omitempty"`
	Marker    string            `json:"marker,omitempty"`
	Language  string            `json:"language,omitempty"`
	Spans     []jsonSpan        `json:"spans,omitempty"`
	Table     *Table            `json:"table,omitempty"`
	Image     *Image            `json:"image,omitempty"`
	Loc       Location          `json:"loc,omitzero"`
	Attrs     map[string]string `json:"attrs,omitempty"`
}

// jsonSpan is Span in the order of the schema.
type jsonSpan struct {
	Start   int     `json:"start"`
	End     int     `json:"end"`
	Style   Style   `json:"style,omitempty"`
	Href    string  `json:"href,omitempty"`
	Anchor  string  `json:"anchor,omitempty"`
	Display Display `json:"display,omitempty"`
}

// mirrors gives each type its mirror.
var mirrors = map[reflect.Type]reflect.Type{
	reflect.TypeFor[Document](): reflect.TypeFor[jsonDocument](),
	reflect.TypeFor[Part]():     reflect.TypeFor[jsonPart](),
	reflect.TypeFor[Block]():    reflect.TypeFor[jsonBlock](),
	reflect.TypeFor[Span]():     reflect.TypeFor[jsonSpan](),
}

// mirrorType is t with each type of the model that has a mirror replaced
// by its mirror, through pointers and slices.
func mirrorType(t reflect.Type) reflect.Type {
	if m, ok := mirrors[t]; ok {
		return m
	}
	switch t.Kind() {
	case reflect.Pointer:
		if e := mirrorType(t.Elem()); e != t.Elem() {
			return reflect.PointerTo(e)
		}
	case reflect.Slice:
		if e := mirrorType(t.Elem()); e != t.Elem() {
			return reflect.SliceOf(e)
		}
	}
	return t
}

// inSchemaOrder returns v made of the mirrors: a copy where v holds a
// type that has one, else v itself.
func inSchemaOrder(v any) any {
	if v == nil {
		return nil
	}
	src := reflect.ValueOf(v)
	return convertModel(src, mirrorType(src.Type()), map[uintptr]reflect.Value{}).Interface()
}

// convertModel copies src into a new value of type to, field by field by
// name, where to is src's type with mirrors in it or the other way round.
// A value of the same type is shared, not copied. nil stays nil, and a
// document met again (a document among its own children) is the same
// copy, so that encoding/json refuses the copy as it refuses the
// original.
func convertModel(src reflect.Value, to reflect.Type, seen map[uintptr]reflect.Value) reflect.Value {
	if src.Type() == to {
		return src
	}
	switch to.Kind() {
	case reflect.Pointer:
		if src.IsNil() {
			return reflect.Zero(to)
		}
		if p, ok := seen[src.Pointer()]; ok {
			return p
		}
		p := reflect.New(to.Elem())
		seen[src.Pointer()] = p
		p.Elem().Set(convertModel(src.Elem(), to.Elem(), seen))
		return p
	case reflect.Slice:
		if src.IsNil() {
			return reflect.Zero(to)
		}
		s := reflect.MakeSlice(to, src.Len(), src.Len())
		for i := range src.Len() {
			s.Index(i).Set(convertModel(src.Index(i), to.Elem(), seen))
		}
		return s
	case reflect.Struct:
		d := reflect.New(to).Elem()
		for i := range to.NumField() {
			f := to.Field(i)
			d.Field(i).Set(convertModel(src.FieldByName(f.Name), f.Type, seen))
		}
		return d
	}
	panic("convertModel: no rule for " + src.Type().String() + " to " + to.String())
}

// TestJSONMirror: each mirror has the fields of the type it mirrors, no
// more and no fewer, with the same names, tags and types (a mirror where
// the type holds a type that has one), so that encoding/json writes for
// it what it writes for the type in all but the order of the keys.
func TestJSONMirror(t *testing.T) {
	for typ, m := range mirrors {
		if typ.NumField() != m.NumField() {
			t.Errorf("%v has %d fields, its mirror %v %d", typ, typ.NumField(), m, m.NumField())
		}
		for i := range m.NumField() {
			mf := m.Field(i)
			f, ok := typ.FieldByName(mf.Name)
			switch {
			case !ok || len(f.Index) != 1:
				t.Errorf("%v.%s: no such field in %v", m, mf.Name, typ)
			case f.Tag != mf.Tag:
				t.Errorf("%v.%s: tag %q, in %v %q", m, mf.Name, mf.Tag, typ, f.Tag)
			case mirrorType(f.Type) != mf.Type:
				t.Errorf("%v.%s: type %v, in %v %v", m, mf.Name, mf.Type, typ, f.Type)
			case !f.IsExported() || !mf.IsExported():
				t.Errorf("%v.%s: not exported", typ, mf.Name)
			}
		}
	}
	// A copy and a copy back give the value again.
	d := fillDocument([]byte("mirror: a document with something in every field"))
	back := convertModel(reflect.ValueOf(inSchemaOrder(d)), reflect.TypeOf(d), map[uintptr]reflect.Value{}).Interface()
	if !reflect.DeepEqual(back, d) {
		t.Errorf("a copy through the mirrors differs:\n%+v\n%+v", back, d)
	}
}

// TestModelLayout: each type of the model is as small as its fields
// allow, on every architecture: its size is the sum of theirs, rounded up
// to its alignment, which declaring the fields in order of alignment,
// largest first, gives. A field of one or two bytes put between two of
// eight makes a Block, held by the hundred thousand, take a word more.
//
// A Block must also stay at 248 bytes or less on a 64-bit system. Since
// Go 1.22 an object of more than 512 bytes that holds pointers carries an
// 8-byte header inside its size class, and append asks for the elements
// and the header together before rounding up to a class. The arrays of a
// []Block grown by append are such objects: with 248-byte blocks, n of
// them and the header fit the class that n alone would (8 blocks 1,984
// bytes in 2,048; 64 blocks 15,872 in 16,384), but from 256 bytes they
// spill into the next class (8 blocks 2,056 bytes in 2,304; 64 blocks
// 16,392 in 18,432). Growing a slice to 8, 64 and 100 blocks one append at
// a time allocates 3,840, 32,512 and 65,280 bytes in all with 248-byte
// blocks, 4,224, 37,632 and 78,600 with 256-byte ones: 10 to 20 percent
// more, on every part whose blocks are built by append. A field added to Block must
// leave it at 248 bytes or less.
func TestModelLayout(t *testing.T) {
	for _, v := range []any{Document{}, Part{}, Block{}, Source{}, ChildPlace{}, Metadata{}, OutlineItem{},
		Span{}, Table{}, CellDetail{}, Merge{}, Image{}, Location{}, Rect{}, Warning{}, DisplayCells{}} {
		typ := reflect.TypeOf(v)
		var sum uintptr
		for i := range typ.NumField() {
			sum += typ.Field(i).Type.Size()
		}
		least := (sum + uintptr(typ.Align()) - 1) / uintptr(typ.Align()) * uintptr(typ.Align())
		if typ.Size() != least {
			t.Errorf("%v is %d bytes; its fields need %d", typ, typ.Size(), least)
		}
	}
	if unsafe.Sizeof(uintptr(0)) == 8 {
		for _, c := range []struct {
			typ  reflect.Type
			size uintptr
		}{{reflect.TypeFor[Block](), 248}, {reflect.TypeFor[Span](), 56}, {reflect.TypeFor[Part](), 112}, {reflect.TypeFor[Location](), 144}} {
			if c.typ.Size() != c.size {
				t.Errorf("%v is %d bytes, not %d", c.typ, c.typ.Size(), c.size)
			}
		}
		if n := reflect.TypeFor[Block]().Size(); n > 248 {
			t.Errorf("Block is %d bytes: over 248, a []Block grown by append takes 10 to 20 percent more (the malloc header, above)", n)
		}
	}
}

// TestJSONNoMarshaler: encoding/json writes the model by reflection, as
// the tests here compare with. A MarshalJSON or MarshalText on these
// types would make json.Marshal slower (it checks again what they
// return) and these tests compare the writer with itself.
func TestJSONNoMarshaler(t *testing.T) {
	marshaler := reflect.TypeFor[json.Marshaler]()
	text := reflect.TypeFor[interface{ MarshalText() ([]byte, error) }]()
	for _, v := range []any{Document{}, Part{}, Block{}, Source{}, Metadata{}, OutlineItem{}, Span{},
		Table{}, CellDetail{}, Merge{}, Image{}, Location{}, Rect{}, Warning{}, DisplayCells{}} {
		typ := reflect.TypeOf(v)
		for _, t2 := range []reflect.Type{typ, reflect.PointerTo(typ)} {
			if t2.Implements(marshaler) || t2.Implements(text) {
				t.Errorf("%v has a MarshalJSON or MarshalText method", t2)
			}
		}
	}
}

// jsonCases are the ways the JSON is written: escaping HTML or not,
// indented or not.
var jsonCases = []JSONOptions{
	{},
	{EscapeHTML: true},
	{Indent: "  "},
	{EscapeHTML: true, Prefix: "\t>", Indent: "\t"},
	{Prefix: "    "},
}

// refEncode writes v in the order of the schema (inSchemaOrder) with a
// json.Encoder set as opts says, without the newline Encode adds, in the
// form AppendJSON writes (refV2Form).
func refEncode(v any, opts JSONOptions) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(opts.EscapeHTML)
	enc.SetIndent(opts.Prefix, opts.Indent)
	if err := enc.Encode(inSchemaOrder(v)); err != nil {
		return nil, err
	}
	return refV2Form(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

// refEncodeInto is refEncode for JSON too large to hold twice: it
// writes into dst's memory, from its start, and returns what it wrote.
// As a json.Encoder does, the value is written on one line, then
// indented by json.Indent ("as if indented by the package-level function
// Indent", SetIndent says); a json.Encoder indents into a buffer of its
// own and copies the result to its writer, which would hold the JSON
// twice more. On error dst is returned.
func refEncodeInto(dst []byte, v any, opts JSONOptions) ([]byte, error) {
	var line bytes.Buffer
	enc := json.NewEncoder(&line)
	enc.SetEscapeHTML(opts.EscapeHTML)
	if err := enc.Encode(inSchemaOrder(v)); err != nil {
		return dst, err
	}
	b := bytes.TrimSuffix(line.Bytes(), []byte("\n"))
	if opts.Prefix == "" && opts.Indent == "" {
		return refV2Form(append(dst[:0], b...)), nil
	}
	out := bytes.NewBuffer(dst[:0])
	if err := json.Indent(out, b, opts.Prefix, opts.Indent); err != nil {
		return dst, err
	}
	return refV2Form(out.Bytes()), nil
}

// checkJSON compares what AppendJSON writes for d, and for its parts
// and blocks, with what encoding/json writes for them; and what a
// JSONWriter writes for d a part at a time with what AppendJSON writes.
func checkJSON(t *testing.T, d *Document) {
	t.Helper()
	same := func(what string, o JSONOptions, got []byte, gotErr error, want []byte, wantErr error) {
		t.Helper()
		if (gotErr != nil) != (wantErr != nil) {
			t.Fatalf("%s %+v: error %v, encoding/json %v", what, o, gotErr, wantErr)
		}
		if wantErr == nil && !bytes.Equal(got, want) {
			i := 0
			for i < len(got) && i < len(want) && got[i] == want[i] {
				i++
			}
			t.Fatalf("%s %+v differs at byte %d:\n got  %q\n want %q", what, o, i, clip(got, i), clip(want, i))
		}
	}
	for _, o := range jsonCases {
		want, wantErr := refEncode(d, o)
		got, gotErr := d.AppendJSON([]byte("x"), &o)
		if gotErr == nil {
			if got[0] != 'x' {
				t.Fatal("AppendJSON lost what dst held")
			}
			got = got[1:]
		}
		same("Document", o, got, gotErr, want, wantErr)
	}
	for _, o := range jsonCases {
		checkJSONByParts(t, d, o)
	}
	want, wantErr := refMarshal(d)
	got, gotErr := d.AppendJSON(nil, &JSONOptions{EscapeHTML: true})
	same("json.Marshal", JSONOptions{EscapeHTML: true}, got, gotErr, want, wantErr)
	want, wantErr = refEncode(d, JSONOptions{})
	got, gotErr = d.AppendJSON(nil, nil)
	same("nil options", JSONOptions{}, got, gotErr, want, wantErr)

	for i := range d.Parts {
		p := &d.Parts[i]
		for _, o := range jsonCases[:4] {
			want, wantErr := refEncode(p, o)
			got, gotErr := p.AppendJSON(nil, &o)
			same("Part", o, got, gotErr, want, wantErr)
		}
		for j := range p.Blocks {
			b := &p.Blocks[j]
			for _, o := range jsonCases[:4] {
				want, wantErr := refEncode(b, o)
				got, gotErr := b.AppendJSON(nil, &o)
				same("Block", o, got, gotErr, want, wantErr)
			}
		}
	}
}

func clip(b []byte, i int) []byte {
	lo, hi := max(0, i-60), min(len(b), i+60)
	return b[lo:hi]
}

// filler fills a value of any type of the model from a stream of bytes,
// by reflection, so that a field added to the model is filled too. The
// values lean to those encoding/json treats with care: strings with
// characters it escapes or replaces, numbers at the edges of its
// formats, nil and empty lists, enums out of range.
type filler struct {
	data  []byte
	depth int
	bad   bool // whether to make values encoding/json refuses
}

func (f *filler) byte() byte {
	if len(f.data) == 0 {
		return 0
	}
	b := f.data[0]
	f.data = f.data[1:]
	return b
}

func (f *filler) uint64() uint64 {
	var b [8]byte
	n := copy(b[:], f.data)
	f.data = f.data[n:]
	return binary.LittleEndian.Uint64(b[:])
}

var fillStrings = []string{
	"", "a", "Hello, world", "<b>&amp;</b>", "x>y", "\u2028", "a\u2029b", "\"quoted\"", `back\slash`,
	"tab\tnew\nline\rcr", "\x00\x01\x1f\x7f", "\b\f", "caf\u00e9", "\u65e5\u672c\u8a9e", "\U0001F600",
	"\xff", "a\xc3", "\xed\xa0\x80", "\xe2\x80", "\ufffd", "\xef\xbb\xbf", "</script>", "&",
}

var fillFloats = []float64{
	0, math.Copysign(0, -1), 1, -1, 0.5, 1e-6, 1e-7, 9.999999e-7, 1e20, 1e21, 1e-300, 1e300,
	123456789.123, -2.5e-9, math.SmallestNonzeroFloat64, math.MaxFloat64, 595.28, 841.89,
	math.NaN(), math.Inf(1), math.Inf(-1),
}

func (f *filler) string() string {
	c := f.byte()
	if c < 200 {
		return fillStrings[int(c)%len(fillStrings)]
	}
	// Bytes as they come, up to 24 of them.
	n := min(int(c-200)%25, len(f.data))
	s := string(f.data[:n])
	f.data = f.data[n:]
	return s
}

func (f *filler) float() float64 {
	c := f.byte()
	if c < 236 || !f.bad && c < 240 {
		return fillFloats[int(c)%(len(fillFloats)-3)]
	}
	if c < 240 {
		return fillFloats[len(fillFloats)-3+int(c)%3]
	}
	x := math.Float64frombits(f.uint64())
	if !f.bad && (math.IsNaN(x) || math.IsInf(x, 0)) {
		return 1
	}
	return x
}

func (f *filler) time() time.Time {
	switch f.byte() % 8 {
	case 0, 1:
		return time.Time{}
	case 2:
		return time.Date(2024, 3, 1, 12, 30, 15, 0, time.UTC)
	case 3:
		return time.Date(1999, 12, 31, 23, 59, 59, 123456789, time.FixedZone("", -5*3600-30*60))
	case 4:
		if f.bad {
			return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) // marshalling fails
		}
		return time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	case 5:
		return time.Time{}.In(time.FixedZone("X", 3600)) // zero instant, not the zero struct
	case 6:
		return time.Unix(int64(f.uint64()%4e9), int64(f.byte())).UTC()
	}
	if f.bad {
		return time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC) // fails
	}
	return time.Date(0, 1, 1, 0, 0, 0, 0, time.FixedZone("", 23*3600+59*60))
}

var timeType, documentType = reflect.TypeFor[time.Time](), reflect.TypeFor[jsonDocument]()

func (f *filler) fill(v reflect.Value) {
	if v.Type() == timeType {
		v.Set(reflect.ValueOf(f.time()))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(f.string())
	case reflect.Bool:
		v.SetBool(f.byte()&1 != 0)
	case reflect.Int, reflect.Int64:
		switch c := f.byte(); {
		case c < 128:
			v.SetInt(int64(c % 8))
		case c < 160:
			v.SetInt(-int64(c))
		default:
			v.SetInt(int64(f.uint64()))
		}
	case reflect.Uint32:
		// As an int takes its bytes, so that the same bytes fill the
		// fields of a Location as before Chars was 32 bits.
		switch c := f.byte(); {
		case c < 128:
			v.SetUint(uint64(c % 8))
		case c < 160:
			v.SetUint(uint64(c))
		default:
			v.SetUint(uint64(uint32(f.uint64())))
		}
	case reflect.Uint8, reflect.Uint16:
		c := f.byte()
		switch {
		case c < 200 || !f.bad && v.Kind() == reflect.Uint8 && c < 240:
			v.SetUint(uint64(c % 6)) // the enums' common values
		case v.Kind() == reflect.Uint16:
			v.SetUint(uint64(c) << (c % 9))
		default:
			v.SetUint(uint64(c))
		}
	case reflect.Float64:
		v.SetFloat(f.float())
	case reflect.Pointer:
		if f.byte()%3 == 0 || f.depth > 3 {
			return
		}
		p := reflect.New(v.Type().Elem())
		f.depth++
		f.fill(p.Elem())
		f.depth--
		v.Set(p)
	case reflect.Slice:
		c := f.byte()
		if c%5 == 0 {
			return // nil
		}
		n := int(c/5) % 4
		if f.depth > 3 {
			n = 0
		}
		s := reflect.MakeSlice(v.Type(), n, n)
		f.depth++
		for i := range n {
			f.fill(s.Index(i))
		}
		f.depth--
		v.Set(s)
	case reflect.Map:
		c := f.byte()
		if c%4 == 0 {
			return // nil
		}
		m := reflect.MakeMapWithSize(v.Type(), 0)
		for range int(c/4) % 6 {
			k := reflect.New(v.Type().Key()).Elem()
			e := reflect.New(v.Type().Elem()).Elem()
			f.fill(k)
			f.fill(e)
			m.SetMapIndex(k, e)
		}
		v.Set(m)
	case reflect.Struct:
		// A struct left zero, or with all but one field zero, tests
		// omitzero.
		switch c := f.byte(); {
		case c%7 == 0 && v.Type() != documentType:
			return
		case c%7 == 1:
			i := int(c/7) % v.NumField()
			if v.Type().Field(i).IsExported() {
				f.fill(v.Field(i))
			}
			return
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				f.fill(v.Field(i))
			}
		}
	default:
		panic("filler: no rule for " + v.Type().String())
	}
}

// validish makes most generated documents encodable: an unset kind or
// severity makes encoding/json fail, and the tests would then compare
// only that both fail.
func validish(d *Document, keepBad bool) {
	if keepBad {
		return
	}
	for i := range d.Parts {
		p := &d.Parts[i]
		if p.Kind == PartInvalid || p.Kind >= partEnd {
			p.Kind = PartPage
		}
		for j := range p.Blocks {
			b := &p.Blocks[j]
			if b.Kind == KindInvalid || b.Kind >= kindEnd {
				b.Kind = KindParagraph
			}
			if b.Table != nil {
				for k := range b.Table.Cells {
					if b.Table.Cells[k].Type >= cellEnd {
						b.Table.Cells[k].Type = CellText
					}
				}
			}
		}
		for j := range p.Warnings {
			if p.Warnings[j].Severity == SeverityInvalid {
				p.Warnings[j].Severity = SeverityInfo
			}
		}
	}
	for j := range d.Warnings {
		if d.Warnings[j].Severity == SeverityInvalid {
			d.Warnings[j].Severity = SeverityError
		}
	}
	for _, c := range d.Children {
		if c != nil {
			validish(c, false)
		}
	}
}

func fillDocument(data []byte) *Document {
	f := &filler{data: data}
	f.bad = f.byte()%8 == 0
	// Filled in the order of the schema, as the fields were declared
	// before Block, Span and Part were laid out for size: the same bytes
	// give the same document as they did.
	m := new(jsonDocument)
	f.fill(reflect.ValueOf(m).Elem())
	d := convertModel(reflect.ValueOf(m), reflect.TypeFor[*Document](), map[uintptr]reflect.Value{}).Interface().(*Document)
	validish(d, f.bad)
	return d
}

func TestJSONMatchesEncodingJSON(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	n := 3000
	if testing.Short() {
		n = 300
	}
	data := make([]byte, 600)
	for range n {
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		checkJSON(t, fillDocument(data))
	}
}

func TestJSONEdgeCases(t *testing.T) {
	big := strings.Repeat("<a href=\"x\">\u00e9\u2028</a>\t", 2000)
	table := &Table{HeaderRows: 1, Rows: [][]string{{"a", "<b>"}, nil, {}, {"\xff", "\u2029"}},
		Merges: []Merge{{0, 0, 1, 2}}, Display: []DisplayCells{{Row: 1, RowSpan: 1, ColSpan: 1}},
		Cells:   []CellDetail{{Row: 1, Col: 1, Href: "#x", Formula: "SUM(A1:A2)", Type: CellNumber, Value: "3.0"}},
		RowLocs: []Location{{}, {BBox: Rect{1, 2, 3, 4}}, {Offset: 9, Length: 2}, {Anchor: "r3"}}}
	docs := []*Document{
		New("txt"),
		{},
		{Parts: []Part{{Kind: PartBody, Number: 1}}},
		{SchemaVersion: SchemaVersion, Metadata: Metadata{Authors: []string{}}, Parts: []Part{}},
		{Metadata: Metadata{Extra: map[string]string{}}},
		{Metadata: Metadata{Created: time.Time{}.In(time.FixedZone("X", 60))}},
		{Metadata: Metadata{Title: big, Extra: map[string]string{"b": "2", "a": "1", "<": "&", "\xff": "x", "": ""},
			Created: time.Date(2020, 1, 2, 3, 4, 5, 6, time.FixedZone("", 3600)), Encrypted: true}},
		{Parts: []Part{{Kind: PartPage, Number: 1, Width: 612, Height: math.Copysign(0, -1), Display: DisplayHidden | 0x100,
			Blocks: []Block{
				{Kind: KindHeading, Level: 2, Text: big, Origin: OriginInferred, Marker: "1.",
					Spans: []Span{{Start: 0, End: 3, Style: StyleBold | StyleSuper, Href: "<x>"}, {Start: 1, End: 2, Style: 0x80, Display: DisplayNoInk}},
					Loc:   Location{BBox: Rect{X0: 1e-7, Y0: 1e21, X1: -0.000001, Y1: 123.456}}},
				{Kind: KindTable, Table: table, Loc: Location{BBox: Rect{X0: math.Copysign(0, -1)}}},
				{Kind: KindImage, Image: &Image{ID: "i1", MIME: "image/png", Width: 3, Height: 4, Data: []byte{0, 1, 2, 250}, Href: "a&b"}},
				{Kind: KindImage, Image: &Image{}},
				{Kind: KindThematicBreak, Origin: 7, Continued: true},
				{Kind: KindUnknown, Attrs: map[string]string{"z": "", "a\u2028": "<"}},
			},
			Warnings: []Warning{{Code: "x", Severity: SeverityUnknown}, {Code: "y", Severity: 9, Message: "m"}}}},
			Children: []*Document{nil, New("eml"), {Parts: nil}},
			Outline:  []OutlineItem{{Title: "t", Level: 1, Part: 2, Y: 0.1}, {}},
			Warnings: []Warning{{Code: WarnPartFailed, Severity: SeverityError}}},
	}
	for _, d := range docs {
		checkJSON(t, d)
	}
	// Documents encoding/json refuses: the same errors here.
	bad := []*Document{
		{Parts: []Part{{}}},
		{Parts: []Part{{Kind: PartBody, Blocks: []Block{{}}}}},
		{Parts: []Part{{Kind: PartBody, Blocks: []Block{{Kind: kindEnd}}}}},
		{Parts: []Part{{Kind: partEnd}}},
		{Warnings: []Warning{{Code: "x"}}},
		{Parts: []Part{{Kind: PartBody, Width: math.NaN()}}},
		{Outline: []OutlineItem{{Y: math.Inf(-1)}}},
		{Parts: []Part{{Kind: PartBody, Blocks: []Block{{Kind: KindTable, Table: &Table{Cells: []CellDetail{{Type: cellEnd}}}}}}}},
		{Parts: []Part{{Kind: PartBody, Blocks: []Block{{Kind: KindParagraph, Loc: Location{BBox: Rect{Y1: math.NaN()}}}}}}},
		{Metadata: Metadata{Modified: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}},
		{Children: []*Document{{Parts: []Part{{}}}}},
	}
	for i, d := range bad {
		if _, err := json.Marshal(d); err == nil {
			t.Fatalf("bad document %d: encoding/json writes it", i)
		}
		checkJSON(t, d)
		if out, err := d.AppendJSON([]byte("keep"), nil); err == nil || string(out) != "keep" {
			t.Errorf("bad document %d: AppendJSON gives %q, %v", i, out, err)
		}
	}
}

// TestJSONCycle: a document among its own children is refused, as
// encoding/json refuses it, rather than written until the stack runs
// out.
func TestJSONCycle(t *testing.T) {
	d := New("eml")
	d.Children = []*Document{d}
	if _, err := json.Marshal(d); err == nil {
		t.Fatal("encoding/json wrote a cycle")
	}
	if _, err := d.AppendJSON(nil, nil); err == nil {
		t.Fatal("a cycle was written")
	}
	// Deep but with no cycle: written whole.
	top := New("eml")
	at := top
	for range jsonCycleDepth + 50 {
		c := New("eml")
		at.Children = []*Document{c}
		at = c
	}
	got, err := top.AppendJSON(nil, nil)
	want, werr := refMarshal(top)
	if err != nil || werr != nil || !bytes.Equal(got, want) {
		t.Fatalf("deep document: %v, %v", err, werr)
	}
}

// chain is a document with a chain of n children, one inside the other:
// 2n+1 levels of objects and arrays.
func chain(n int) *Document {
	top := New("eml")
	at := top
	for range n {
		c := New("eml")
		at.Children = []*Document{c}
		at = c
	}
	return top
}

// TestJSONDepth: nesting deeper than 10,000 objects and arrays is
// refused, indented or not, on every toolchain, as encoding/json built on
// encoding/json/v2 refuses it: a chain of 4,999 children is written, one
// of 5,000 is not. The first implementation of encoding/json refuses it
// only where it indents.
//
// Indented, the JSON of so deep a chain is almost all indentation: some
// 225 MB with one space a level (450 MB with two). One space checks what
// more would: the indentation at each depth, byte for byte (other
// widths are checked on smaller documents by TestJSONMatchesEncodingJSON),
// and the refusal, which does not depend on it. The JSON is held once:
// AppendJSON and encoding/json (refEncodeInto) write it in turn into the
// same buffer, and what AppendJSON wrote is kept as its length and its
// SHA-256 while encoding/json writes. The collector runs more often
// meanwhile, so that a copy no longer used is freed before the next is
// made.
func TestJSONDepth(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	opts := []JSONOptions{{}, {Indent: " "}}
	if testing.Short() {
		// Indented, the JSON and encoding/json's copies of it take some
		// 600 MB: more than a 32-bit test run (GOARCH=386, short) has
		// room for beside the other tests.
		opts = opts[:1]
	}
	// refEncodeInto, which the chains are compared with, writes what
	// refEncode writes.
	for _, o := range append(opts, jsonCases...) {
		want, werr := refEncode(chain(3), o)
		got, err := refEncodeInto(nil, chain(3), o)
		if err != nil || werr != nil || !bytes.Equal(got, want) {
			t.Fatalf("%+v: refEncodeInto gives %q, %v; refEncode %q, %v", o, got, err, want, werr)
		}
	}
	var buf []byte // the buffer both write into, the largest yet
	keep := func(b []byte) {
		if cap(b) > cap(buf) {
			buf = b[:0]
		}
	}
	for _, n := range []int{4999, 5000} {
		top := chain(n)
		for _, o := range opts {
			got, err := top.AppendJSON(append(buf[:0], "keep"...), &o)
			if n == 5000 {
				if err == nil || string(got) != "keep" {
					t.Fatalf("%d deep, %+v: written (%d bytes), error %v", n, o, len(got), err)
				}
			} else if err != nil {
				t.Fatalf("%d deep, %+v: %v", n, o, err)
			}
			got = got[len("keep"):]
			gotLen, gotSum := len(got), sha256.Sum256(got)
			keep(got)
			want, werr := refEncodeInto(buf, top, o)
			keep(want)
			switch {
			case refV1 && n == 5000 && o.Indent == "":
				// The one difference: the first implementation writes it.
				if werr != nil {
					t.Fatalf("%d deep: the first encoding/json refuses it on one line: %v", n, werr)
				}
			case (err != nil) != (werr != nil):
				t.Fatalf("%d deep, %+v: error %v, encoding/json %v", n, o, err, werr)
			case err == nil && (len(want) != gotLen || sha256.Sum256(want) != gotSum):
				t.Fatalf("%d deep, %+v: not what encoding/json writes (%d bytes, encoding/json %d)", n, o, gotLen, len(want))
			}
		}
	}
}

// TestJSONInvalidUTF8: a byte that is not UTF-8 is written as U+FFFD
// itself, in UTF-8, on every toolchain, as encoding/json built on
// encoding/json/v2 writes it; the first implementation of encoding/json
// writes the escape \ufffd. A U+FFFD that is in the text is written as
// it is by both.
func TestJSONInvalidUTF8(t *testing.T) {
	b := &Block{Kind: KindParagraph, Text: "a\xffb\xc3 \ufffd\xed\xa0\x80", Attrs: map[string]string{"k\xfe": "\xe2\x80"}}
	// Each byte that is not UTF-8 is one U+FFFD: eight of them, and the
	// U+FFFD of the text.
	const want = "{\"kind\":\"paragraph\",\"text\":\"a\ufffdb\ufffd \ufffd\ufffd\ufffd\ufffd\",\"attrs\":{\"k\ufffd\":\"\ufffd\ufffd\"}}"
	for _, o := range []*JSONOptions{nil, {EscapeHTML: true}} {
		got, err := b.AppendJSON(nil, o)
		if err != nil || string(got) != want {
			t.Fatalf("%+v: %q, %v\nwant %q", o, got, err, want)
		}
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if escaped := bytes.Count(raw, []byte(`\ufffd`)); refV1 != (escaped == 8) || !refV1 && escaped != 0 {
		t.Fatalf("encoding/json (first implementation %v) wrote %d escapes: %s", refV1, escaped, raw)
	}
	if string(refV2Form(raw)) != want {
		t.Fatalf("encoding/json: %q", raw)
	}
}

// TestJSONError: an error names what encoding/json would name.
func TestJSONError(t *testing.T) {
	d := &Document{Parts: []Part{{Kind: PartBody, Blocks: []Block{{}}}}}
	_, err := d.AppendJSON(nil, nil)
	var me *json.MarshalerError
	if err == nil || !strings.Contains(err.Error(), "cannot marshal block kind 0") || !errorsAs(err, &me) {
		t.Fatalf("error %v", err)
	}
}

func errorsAs(err error, target **json.MarshalerError) bool {
	e, ok := err.(*json.MarshalerError)
	if ok {
		*target = e
	}
	return ok
}

// FuzzJSONMatchesEncodingJSON builds a document of any shape from the
// input and compares what is written for it with what encoding/json
// writes.
func FuzzJSONMatchesEncodingJSON(f *testing.F) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 20 {
		data := make([]byte, 400)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkJSON(t, fillDocument(data))
	})
}

// TestJSONAllocations: writing a document into a buffer large enough
// allocates nothing.
func TestJSONAllocations(t *testing.T) {
	d := New("pdf")
	d.Metadata = Metadata{Title: "T", Extra: map[string]string{"producer": "p", "creator": "c"},
		Created: time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)}
	d.Parts = []Part{{Kind: PartPage, Number: 1, Width: 612, Height: 792, Blocks: []Block{
		{Kind: KindParagraph, Text: "caf\u00e9 <b>", Loc: Location{BBox: Rect{1.5, 2, 3, 4}},
			Spans: []Span{{Start: 0, End: 3, Style: StyleBold}}, Attrs: map[string]string{"a": "b"}},
		{Kind: KindTable, Table: &Table{Rows: [][]string{{"a", "b"}}}},
	}}}
	buf := make([]byte, 0, 4096)
	for _, o := range jsonCases {
		if n := testing.AllocsPerRun(100, func() { d.AppendJSON(buf[:0], &o) }); n != 0 {
			t.Errorf("%+v: %v allocations", o, n)
		}
	}
}

// TestJSONStringBytes: every byte value, at every place in the eight
// bytes the writer looks at together, alone and next to others, is
// written as encoding/json writes it.
func TestJSONStringBytes(t *testing.T) {
	var texts []string
	for c := range 256 {
		for at := range 17 {
			s := []byte("abcdefghijklmnopq")
			s[at] = byte(c)
			texts = append(texts, string(s), string(s[:at+1]))
			if at+2 <= len(s) {
				// A character of two and of three bytes that the window cuts.
				s2 := append([]byte(nil), s...)
				s2[at], s2[at+1] = 0xc3, 0xa9
				texts = append(texts, string(s2))
				if at+3 <= len(s) {
					s2[at], s2[at+1], s2[at+2] = 0xe2, 0x80, byte(0xa8+c%2)
					texts = append(texts, string(s2))
				}
			}
		}
	}
	for _, html := range []bool{false, true} {
		o := &JSONOptions{EscapeHTML: html}
		for _, s := range texts {
			b := &Block{Kind: KindParagraph, Text: s}
			got, err := b.AppendJSON(nil, o)
			want, werr := refEncode(b, *o)
			if err != nil || werr != nil || !bytes.Equal(got, want) {
				t.Fatalf("%q (html %v): got %q, want %q", s, html, got, want)
			}
		}
	}
}

// TestAppendJSONString: a string is written as encoding/json writes it
// (in the form AppendJSON writes), with each set of options, and
// appended to what dst holds, without allocating.
func TestAppendJSONString(t *testing.T) {
	texts := append([]string(nil), fillStrings...)
	for c := range 256 {
		texts = append(texts, string([]byte{byte(c)}), "abcdefgh"+string([]byte{byte(c)})+"ijklmnopq")
	}
	for _, o := range jsonCases {
		for _, s := range texts {
			want, err := refEncode(s, o)
			if err != nil {
				t.Fatal(err)
			}
			if got := AppendJSONString([]byte("x"), s, &o); string(got) != "x"+string(want) {
				t.Fatalf("%q (%+v): got %q, want x%q", s, o, got, want)
			}
		}
	}
	for _, s := range texts {
		want, _ := refEncode(s, JSONOptions{})
		if got := AppendJSONString(nil, s, nil); string(got) != string(want) {
			t.Fatalf("%q (nil options): got %q, want %q", s, got, want)
		}
	}
	buf := make([]byte, 0, 64)
	if n := testing.AllocsPerRun(100, func() { AppendJSONString(buf[:0], "caf\u00e9 \xff", nil) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// TestAppendText: each enum's AppendText appends what its MarshalText
// returns, and fails where it fails.
func TestAppendText(t *testing.T) {
	type appender interface {
		MarshalText() ([]byte, error)
		AppendText([]byte) ([]byte, error)
	}
	var values []appender
	for i := range 256 {
		values = append(values, Kind(i), PartKind(i), Origin(i), Severity(i), Style(i), CellType(i))
	}
	for i := range 1 << 16 {
		values = append(values, Display(i))
	}
	for _, v := range values {
		want, werr := v.MarshalText()
		got, err := v.AppendText([]byte("x"))
		if (err != nil) != (werr != nil) {
			t.Fatalf("%T %v: error %v, MarshalText %v", v, v, err, werr)
		}
		if err != nil {
			if string(got) != "x" {
				t.Fatalf("%T %v: %q on error", v, v, got)
			}
			continue
		}
		if string(got) != "x"+string(want) {
			t.Fatalf("%T %v: %q, MarshalText %q", v, v, got, want)
		}
	}
}

// TestCharsFull: a character position of every value 32 bits hold is
// written as it is and read back.
func TestCharsFull(t *testing.T) {
	d := New("doc")
	d.Parts = []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "x", Loc: Location{Chars: math.MaxUint32, CharsLength: math.MaxUint32}}}}}
	b, err := d.AppendJSON(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"loc":{"chars":4294967295,"chars_length":4294967295}`)) {
		t.Errorf("JSON is %s", b)
	}
	var back Document
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if l := back.Parts[0].Blocks[0].Loc; l.Chars != math.MaxUint32 || l.CharsLength != math.MaxUint32 {
		t.Errorf("read back as %+v", l)
	}
	if err := d.Validate(); err != nil {
		t.Error(err)
	}
}
