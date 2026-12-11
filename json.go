package gofastcore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
)

// The model's JSON is written by hand: the bytes are those encoding/json
// in Go 1.27 writes for the same value (built on encoding/json/v2), on
// every toolchain, with no reflection and no allocation per field, but
// for the order of the keys of a part, a block and a span, which follows
// the schema and not the fields (see AppendJSON).
// TestJSONMatchesEncodingJSON and FuzzJSONMatchesEncodingJSON compare the
// two on every type of the model, through mirrors of Part, Block and Span
// declared in the order of the schema (TestJSONMirror); built with the
// first implementation of encoding/json (Go 1.25 and 1.26), they set
// aside the two points where it differs (see AppendJSON), which
// TestJSONInvalidUTF8 and TestJSONDepth check.

// JSONOptions says how AppendJSON writes a value. The zero value, as a
// nil *JSONOptions, writes it on one line with HTML characters as they
// are: what a json.Encoder writes after SetEscapeHTML(false), as the
// commands of the series do, without the newline that Encode adds.
type JSONOptions struct {
	// EscapeHTML writes <, > and & inside strings as \u003c, \u003e and
	// \u0026, as json.Marshal does and as a json.Encoder does unless
	// SetEscapeHTML(false) is called.
	EscapeHTML bool
	// Prefix and Indent indent the output as a json.Encoder does after
	// SetIndent(Prefix, Indent): each element of an object or array on a
	// line of its own, which begins with Prefix and one Indent per level
	// of nesting; the first line has no prefix. Where both are empty the
	// output is on one line. (json.MarshalIndent with both empty still
	// breaks the lines; json.Encoder does not.)
	Prefix, Indent string
}

// AppendJSON appends the document's JSON to dst and returns the extended
// buffer: the bytes encoding/json writes for d with the same options
// (see JSONOptions), but for the order of some keys (below), in less time
// and with no allocation once dst has room. On error, which only a document encoding/json refuses gives (an
// unset kind or severity, a number that is not finite, a time outside
// the years 0 to 9999, a document among its own children, nesting
// deeper than 10,000 objects and arrays), dst is returned as it was.
//
// The bytes are the same whatever toolchain builds the program: those of
// encoding/json built on encoding/json/v2, as Go 1.27 builds it. The
// first implementation of encoding/json, which Go 1.25 and 1.26 build
// (and Go 1.27 with GOEXPERIMENT=nojsonv2), differs on two points only:
// it writes a byte that is not UTF-8 as the escape \ufffd where
// AppendJSON writes U+FFFD itself, in UTF-8; and it writes objects and
// arrays nested deeper than 10,000 levels on one line, which AppendJSON
// refuses, as both implementations do where they indent.
//
// The keys of a part, a block and a span are written in the order of the
// schema, the order the fields of Part, Block and Span were declared in
// up to v0.6.5. Their fields are now declared in the order that makes
// each as small as its fields allow, and encoding/json writes keys in the
// order of the fields: for a document with parts, json.Marshal gives the
// same keys and values in another order.
//
// The model has no MarshalJSON method: encoding/json checks again, byte
// by byte, whatever a MarshalJSON returns, which would make json.Marshal
// and json.Encoder slower than they are without it. A program that
// wants the speed calls AppendJSON.
func (d *Document) AppendJSON(dst []byte, opts *JSONOptions) ([]byte, error) {
	w := newJSONWriter(dst, opts)
	w.document(d)
	return w.result(dst)
}

// AppendJSON appends the part's JSON to dst, as Document.AppendJSON
// does for a document.
func (p *Part) AppendJSON(dst []byte, opts *JSONOptions) ([]byte, error) {
	w := newJSONWriter(dst, opts)
	if p == nil {
		w.b = append(w.b, "null"...)
	} else {
		w.part(p)
	}
	return w.result(dst)
}

// AppendJSON appends the block's JSON to dst, as Document.AppendJSON
// does for a document.
func (b *Block) AppendJSON(dst []byte, opts *JSONOptions) ([]byte, error) {
	w := newJSONWriter(dst, opts)
	if b == nil {
		w.b = append(w.b, "null"...)
	} else {
		w.block(b)
	}
	return w.result(dst)
}

// AppendJSONString appends s to dst as a JSON string, as AppendJSON
// writes each string of the model with the same options: a byte that is
// not UTF-8 becomes U+FFFD, U+2028 and U+2029 are escaped, and <, > and
// & are escaped where opts.EscapeHTML is set (Prefix and Indent do not
// apply to a string). A program that writes part of a document itself,
// such as a command that writes a table a row at a time, writes its
// strings with it in the form of the rest, whatever the toolchain.
func AppendJSONString(dst []byte, s string, opts *JSONOptions) []byte {
	if opts != nil && opts.EscapeHTML {
		return appendJSONString(dst, s, &jsonHTMLSafe)
	}
	return appendJSONString(dst, s, &jsonSafe)
}

// jsonWriter appends JSON to b.
type jsonWriter struct {
	b      []byte
	safe   *[utf8.RuneSelf]bool // the ASCII bytes a string holds as they are
	indent bool
	prefix string
	unit   string
	depth  int // of objects and arrays, for the indentation
	err    error

	// nest is how many documents deep the writer is among children, and
	// seen the documents it is inside once that is deep enough for a
	// cycle to be likely (encoding/json reports one rather than recur
	// until the stack runs out).
	nest int
	seen map[*Document]bool

	// out, if set, is where JSONWriter passes the JSON on: b is written
	// to it and emptied at the start of an element of an array once it
	// holds jsonFlushAt bytes, so that what is held is about one element.
	out io.Writer
}

// jsonFlushAt is how many bytes JSONWriter holds before it passes them on.
const jsonFlushAt = 32 << 10

// jsonCycleDepth is how deep among children the writer starts to look
// for a cycle, as encoding/json does from a thousand levels of pointers.
const jsonCycleDepth = 1000

func newJSONWriter(dst []byte, opts *JSONOptions) jsonWriter {
	w := jsonWriter{b: dst, safe: &jsonSafe}
	if opts != nil {
		if opts.EscapeHTML {
			w.safe = &jsonHTMLSafe
		}
		if opts.Prefix != "" || opts.Indent != "" {
			w.indent, w.prefix, w.unit = true, opts.Prefix, opts.Indent
		}
	}
	return w
}

func (w *jsonWriter) result(dst []byte) ([]byte, error) {
	if w.err != nil {
		return dst, w.err
	}
	return w.b, nil
}

// jsonSafe and jsonHTMLSafe say which ASCII bytes stand in a JSON string
// as they are: all but the control characters, the quote and the
// backslash; and in jsonHTMLSafe not <, > and & either.
var jsonSafe, jsonHTMLSafe = func() (safe, html [utf8.RuneSelf]bool) {
	for c := 0x20; c < utf8.RuneSelf; c++ {
		safe[c] = c != '"' && c != '\\'
		html[c] = safe[c] && c != '<' && c != '>' && c != '&'
	}
	return
}()

const hexDigits = "0123456789abcdef"

// jsonInvalid is what a byte that is not UTF-8 becomes in a string:
// U+FFFD itself, in UTF-8, as encoding/json built on encoding/json/v2
// writes it. The first implementation writes the escape \ufffd.
const jsonInvalid = "\xef\xbf\xbd"

// fail records the first error.
func (w *jsonWriter) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

// newline starts a line at the current depth, where the output is
// indented.
func (w *jsonWriter) newline() {
	if w.indent {
		w.b = append(w.b, '\n')
		w.b = append(w.b, w.prefix...)
		for range w.depth {
			w.b = append(w.b, w.unit...)
		}
	}
}

// open starts an object or an array.
func (w *jsonWriter) open(c byte) {
	w.b = append(w.b, c)
	w.depth++
	if w.depth > jsonMaxDepth {
		w.fail(errJSONMaxDepth)
	}
}

// jsonMaxDepth is how deeply encoding/json nests objects and arrays
// before it fails ("exceeded max depth"): a document about 5,000 levels
// down among children. Built on encoding/json/v2 it always fails there;
// the first implementation fails only where it indents.
const jsonMaxDepth = 10000

var errJSONMaxDepth = errors.New("exceeded max depth")

// close ends an object or an array; some says whether it has members,
// for an empty one stays on its line.
func (w *jsonWriter) close(c byte, some bool) {
	w.depth--
	if some {
		w.newline()
	}
	w.b = append(w.b, c)
}

// key starts a member of an object: name is its name quoted, with the
// colon. first says whether it is the object's first member.
func (w *jsonWriter) key(name string, first bool) {
	if !first {
		w.b = append(w.b, ',')
	}
	w.newline()
	w.b = append(w.b, name...)
	if w.indent {
		w.b = append(w.b, ' ')
	}
}

// item starts the element of an array at index i.
func (w *jsonWriter) item(i int) {
	if w.out != nil && len(w.b) >= jsonFlushAt {
		w.flush()
	}
	if i > 0 {
		w.b = append(w.b, ',')
	}
	w.newline()
}

// flush passes what b holds on to out, and empties b. After an error
// nothing more is passed on.
func (w *jsonWriter) flush() {
	if w.err == nil && len(w.b) > 0 {
		if _, err := w.out.Write(w.b); err != nil {
			w.fail(err)
		}
	}
	w.b = w.b[:0]
}

// str writes s as a JSON string. Bytes that are not UTF-8 become
// U+FFFD (jsonInvalid), and U+2028 and U+2029 are escaped, as
// encoding/json does.
func (w *jsonWriter) str(s string) {
	w.b = appendJSONString(w.b, s, w.safe)
}

// appendJSONString appends s to b as a JSON string, with the ASCII bytes
// safe says stand as they are (jsonSafe or jsonHTMLSafe).
func appendJSONString(b []byte, s string, safe *[utf8.RuneSelf]bool) []byte {
	b = append(b, '"')
	html := safe == &jsonHTMLSafe
	start := 0
	for i := 0; i < len(s); {
		// Eight bytes at a time while none of them needs a look; where
		// one does, those eight are looked at one by one.
		end := len(s)
		if i+8 <= len(s) {
			if !jsonLook(jsonLoad(s, i), html) {
				i += 8
				continue
			}
			end = i + 8
		}
		for i < end {
			c := s[i]
			if c < utf8.RuneSelf {
				if safe[c] {
					i++
					continue
				}
				b = append(b, s[start:i]...)
				switch c {
				case '"', '\\':
					b = append(b, '\\', c)
				case '\b':
					b = append(b, '\\', 'b')
				case '\f':
					b = append(b, '\\', 'f')
				case '\n':
					b = append(b, '\\', 'n')
				case '\r':
					b = append(b, '\\', 'r')
				case '\t':
					b = append(b, '\\', 't')
				default:
					b = append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF])
				}
				i++
				start = i
				continue
			}
			// Two bytes from C2 to DF and from 80 to BF are a character
			// (U+0080 to U+07FF: the accented letters of Latin scripts).
			if c >= 0xC2 && c <= 0xDF && i+1 < len(s) && s[i+1]&0xC0 == 0x80 {
				i += 2
				continue
			}
			r, size := utf8.DecodeRuneInString(s[i:])
			switch {
			case r == utf8.RuneError && size == 1:
				b = append(b, s[start:i]...)
				b = append(b, jsonInvalid...)
			case r == 0x2028 || r == 0x2029:
				b = append(b, s[start:i]...)
				b = append(b, '\\', 'u', '2', '0', '2', hexDigits[r&0xF])
			default:
				i += size
				continue
			}
			i += size
			start = i
		}
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}

const (
	lsb8 = 0x0101010101010101
	msb8 = 0x8080808080808080
)

// jsonLoad reads the eight bytes of s from i, the first lowest.
func jsonLoad(s string, i int) uint64 {
	s = s[i : i+8]
	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

// jsonLook reports whether one of the eight bytes in x may not stand in
// a string as it is: a control character, a quote, a backslash, a byte
// from 80 up, and with html <, > or &. It may say yes where none does,
// not the reverse.
func jsonLook(x uint64, html bool) bool {
	t := (x - lsb8*0x20) | jsonZero(x^(lsb8*'"')) | jsonZero(x^(lsb8*'\\')) | x
	if html {
		t |= jsonZero(x^(lsb8*'<')) | jsonZero(x^(lsb8*'>')) | jsonZero(x^(lsb8*'&'))
	}
	return t&msb8 != 0
}

// jsonZero has the top bit of a byte set where that byte of x is zero
// (and maybe of bytes above it).
func jsonZero(x uint64) uint64 { return x - lsb8 }

func (w *jsonWriter) int(n int64) { w.b = strconv.AppendInt(w.b, n, 10) }

func (w *jsonWriter) bool(v bool) { w.b = strconv.AppendBool(w.b, v) }

// float writes f as encoding/json does: as ECMAScript writes a number.
func (w *jsonWriter) float(f float64) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		w.fail(&json.UnsupportedValueError{Value: reflect.ValueOf(f), Str: strconv.FormatFloat(f, 'g', -1, 64)})
		w.b = append(w.b, '0')
		return
	}
	format := byte('f')
	if a := math.Abs(f); a != 0 && (a < 1e-6 || a >= 1e21) {
		format = 'e'
	}
	b := strconv.AppendFloat(w.b, f, format, -1, 64)
	if format == 'e' {
		// e-07 becomes e-7.
		if n := len(b); n >= 4 && b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	w.b = b
}

func (w *jsonWriter) time(t time.Time) {
	w.b = append(w.b, '"')
	b, err := t.AppendText(w.b)
	if err != nil {
		// The error time.Time.MarshalJSON gives, as encoding/json reports
		// it.
		_, err = t.MarshalJSON()
		w.fail(&json.MarshalerError{Type: reflect.TypeFor[time.Time](), Err: err})
		w.b = append(w.b, '"')
		return
	}
	w.b = append(b, '"')
}

// strings writes a list of strings; nil is null.
func (w *jsonWriter) strings(list []string) {
	if list == nil {
		w.b = append(w.b, "null"...)
		return
	}
	w.open('[')
	for i, s := range list {
		w.item(i)
		w.str(s)
	}
	w.close(']', len(list) > 0)
}

// strMap writes a map with its keys in order, as encoding/json does.
func (w *jsonWriter) strMap(m map[string]string) {
	if m == nil {
		w.b = append(w.b, "null"...)
		return
	}
	var room [16]string
	keys := room[:0]
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	w.open('{')
	for i, k := range keys {
		w.item(i)
		w.str(k)
		w.b = append(w.b, ':')
		if w.indent {
			w.b = append(w.b, ' ')
		}
		w.str(m[k])
	}
	w.close('}', len(keys) > 0)
}

// The enums are written by their AppendText methods, which fail where
// MarshalText does; encoding/json reports such an error as a
// MarshalerError of the enum's type.

func (w *jsonWriter) kind(k Kind) {
	w.b = append(w.b, '"')
	b, err := k.AppendText(w.b)
	w.quoted(b, err, reflect.TypeFor[Kind])
}

func (w *jsonWriter) partKind(k PartKind) {
	w.b = append(w.b, '"')
	b, err := k.AppendText(w.b)
	w.quoted(b, err, reflect.TypeFor[PartKind])
}

func (w *jsonWriter) severity(s Severity) {
	w.b = append(w.b, '"')
	b, err := s.AppendText(w.b)
	w.quoted(b, err, reflect.TypeFor[Severity])
}

func (w *jsonWriter) cellType(t CellType) {
	w.b = append(w.b, '"')
	b, err := t.AppendText(w.b)
	w.quoted(b, err, reflect.TypeFor[CellType])
}

func (w *jsonWriter) style(s Style) {
	w.b = append(w.b, '"')
	b, _ := s.AppendText(w.b)
	w.b = append(b, '"')
}

func (w *jsonWriter) display(d Display) {
	w.b = append(w.b, '"')
	b, _ := d.AppendText(w.b)
	w.b = append(b, '"')
}

// quoted ends what an enum's AppendText gave, or records its error.
func (w *jsonWriter) quoted(b []byte, err error, typ func() reflect.Type) {
	if err != nil {
		w.fail(&json.MarshalerError{Type: typ(), Err: err})
		return
	}
	w.b = append(b, '"')
}

// The types of the model follow, each field in the order it is declared,
// with its name and its omitempty or omitzero as its tag says.

func (w *jsonWriter) document(d *Document) {
	if d == nil {
		w.b = append(w.b, "null"...)
		return
	}
	if w.err != nil {
		return
	}
	w.nest++
	defer func() { w.nest-- }()
	if w.nest > jsonCycleDepth {
		if w.seen[d] {
			w.fail(&json.UnsupportedValueError{Value: reflect.ValueOf(d), Str: "encountered a cycle via *gofastcore.Document"})
			return
		}
		if w.seen == nil {
			w.seen = make(map[*Document]bool)
		}
		w.seen[d] = true
		defer delete(w.seen, d)
	}
	w.documentHead(d)
	if d.Parts == nil {
		w.b = append(w.b, "null"...)
	} else {
		w.open('[')
		for i := range d.Parts {
			w.item(i)
			w.part(&d.Parts[i])
		}
		w.close(']', len(d.Parts) > 0)
	}
	if len(d.Children) > 0 {
		w.key(`"children":`, false)
		w.open('[')
		for i, c := range d.Children {
			w.item(i)
			w.document(c)
		}
		w.close(']', true)
	}
	if len(d.Warnings) > 0 {
		w.key(`"warnings":`, false)
		w.warnings(d.Warnings)
	}
	w.close('}', true)
}

// documentHead writes a document's fields up to its parts: everything
// before the value of "parts". JSONWriter writes the rest a piece at a
// time, as document does.
func (w *jsonWriter) documentHead(d *Document) {
	w.open('{')
	w.key(`"schema_version":`, true)
	w.str(d.SchemaVersion)
	w.key(`"source":`, false)
	w.source(&d.Source)
	if !d.Metadata.zero() {
		w.key(`"metadata":`, false)
		w.metadata(&d.Metadata)
	}
	if len(d.Outline) > 0 {
		w.key(`"outline":`, false)
		w.open('[')
		for i := range d.Outline {
			w.item(i)
			w.outlineItem(&d.Outline[i])
		}
		w.close(']', true)
	}
	w.key(`"parts":`, false)
}

func (w *jsonWriter) source(s *Source) {
	w.open('{')
	n := 0
	if s.Format != "" {
		w.key(`"format":`, n == 0)
		w.str(s.Format)
		n++
	}
	if s.Name != "" {
		w.key(`"name":`, n == 0)
		w.str(s.Name)
		n++
	}
	if s.MIME != "" {
		w.key(`"mime":`, n == 0)
		w.str(s.MIME)
		n++
	}
	if s.Size != 0 {
		w.key(`"size":`, n == 0)
		w.int(s.Size)
		n++
	}
	if o := s.Origin; o != nil {
		w.key(`"origin":`, n == 0)
		w.open('{')
		m := 0
		if o.Path != "" {
			w.key(`"path":`, true)
			w.str(o.Path)
			m++
		}
		if o.Parent != "" {
			w.key(`"parent":`, m == 0)
			w.str(o.Parent)
			m++
		}
		if o.Part != 0 {
			w.key(`"part":`, m == 0)
			w.int(int64(o.Part))
			m++
		}
		if o.Loc != (Location{}) {
			w.key(`"loc":`, m == 0)
			w.location(&o.Loc)
			m++
		}
		w.close('}', m > 0)
		n++
	}
	w.close('}', n > 0)
}

// zero reports what reflect.Value.IsZero does, which omitzero goes by:
// a list or map is zero only when nil, and a time only when every field
// of its struct is, whatever its IsZero method says.
func (m *Metadata) zero() bool {
	return m.Title == "" && m.Authors == nil && m.Subject == "" && m.Keywords == nil &&
		m.Language == "" && m.Created == (time.Time{}) && m.Modified == (time.Time{}) &&
		m.Application == "" && !m.Encrypted && m.Extra == nil
}

func (w *jsonWriter) metadata(m *Metadata) {
	w.open('{')
	n := 0
	if m.Title != "" {
		w.key(`"title":`, n == 0)
		w.str(m.Title)
		n++
	}
	if len(m.Authors) > 0 {
		w.key(`"authors":`, n == 0)
		w.strings(m.Authors)
		n++
	}
	if m.Subject != "" {
		w.key(`"subject":`, n == 0)
		w.str(m.Subject)
		n++
	}
	if len(m.Keywords) > 0 {
		w.key(`"keywords":`, n == 0)
		w.strings(m.Keywords)
		n++
	}
	if m.Language != "" {
		w.key(`"language":`, n == 0)
		w.str(m.Language)
		n++
	}
	// omitzero on a time.Time goes by its IsZero method.
	if !m.Created.IsZero() {
		w.key(`"created":`, n == 0)
		w.time(m.Created)
		n++
	}
	if !m.Modified.IsZero() {
		w.key(`"modified":`, n == 0)
		w.time(m.Modified)
		n++
	}
	if m.Application != "" {
		w.key(`"application":`, n == 0)
		w.str(m.Application)
		n++
	}
	if m.Encrypted {
		w.key(`"encrypted":`, n == 0)
		w.bool(true)
		n++
	}
	if len(m.Extra) > 0 {
		w.key(`"extra":`, n == 0)
		w.strMap(m.Extra)
		n++
	}
	w.close('}', n > 0)
}

func (w *jsonWriter) outlineItem(o *OutlineItem) {
	w.open('{')
	w.key(`"title":`, true)
	w.str(o.Title)
	w.key(`"level":`, false)
	w.int(int64(o.Level))
	if o.Part != 0 {
		w.key(`"part":`, false)
		w.int(int64(o.Part))
	}
	if o.Y != 0 {
		w.key(`"y":`, false)
		w.float(o.Y)
	}
	w.close('}', true)
}

func (w *jsonWriter) part(p *Part) {
	w.open('{')
	w.key(`"kind":`, true)
	w.partKind(p.Kind)
	w.key(`"number":`, false)
	w.int(int64(p.Number))
	if p.Name != "" {
		w.key(`"name":`, false)
		w.str(p.Name)
	}
	if p.Path != "" {
		w.key(`"path":`, false)
		w.str(p.Path)
	}
	if p.Width != 0 {
		w.key(`"width":`, false)
		w.float(p.Width)
	}
	if p.Height != 0 {
		w.key(`"height":`, false)
		w.float(p.Height)
	}
	if p.Display != 0 {
		w.key(`"display":`, false)
		w.display(p.Display)
	}
	w.key(`"blocks":`, false)
	if p.Blocks == nil {
		w.b = append(w.b, "null"...)
	} else {
		w.open('[')
		for i := range p.Blocks {
			w.item(i)
			w.block(&p.Blocks[i])
		}
		w.close(']', len(p.Blocks) > 0)
	}
	if len(p.Warnings) > 0 {
		w.key(`"warnings":`, false)
		w.warnings(p.Warnings)
	}
	w.close('}', true)
}

func (w *jsonWriter) warnings(ws []Warning) {
	w.open('[')
	for i := range ws {
		w.item(i)
		w.warning(&ws[i])
	}
	w.close(']', len(ws) > 0)
}

func (w *jsonWriter) warning(x *Warning) {
	w.open('{')
	w.key(`"code":`, true)
	w.str(x.Code)
	w.key(`"severity":`, false)
	w.severity(x.Severity)
	if x.Message != "" {
		w.key(`"message":`, false)
		w.str(x.Message)
	}
	w.close('}', true)
}

func (w *jsonWriter) block(b *Block) {
	w.open('{')
	w.key(`"kind":`, true)
	w.kind(b.Kind)
	if b.Level != 0 {
		w.key(`"level":`, false)
		w.b = strconv.AppendUint(w.b, uint64(b.Level), 10)
	}
	if b.Text != "" {
		w.key(`"text":`, false)
		w.str(b.Text)
	}
	if b.Origin != 0 {
		w.key(`"origin":`, false)
		w.b = append(w.b, '"')
		w.b, _ = b.Origin.AppendText(w.b)
		w.b = append(w.b, '"')
	}
	if b.Display != 0 {
		w.key(`"display":`, false)
		w.display(b.Display)
	}
	if b.Continued {
		w.key(`"continued":`, false)
		w.bool(true)
	}
	if b.Ordered {
		w.key(`"ordered":`, false)
		w.bool(true)
	}
	if b.Marker != "" {
		w.key(`"marker":`, false)
		w.str(b.Marker)
	}
	if b.Language != "" {
		w.key(`"language":`, false)
		w.str(b.Language)
	}
	if len(b.Spans) > 0 {
		w.key(`"spans":`, false)
		w.open('[')
		for i := range b.Spans {
			w.item(i)
			w.span(&b.Spans[i])
		}
		w.close(']', true)
	}
	if b.Table != nil {
		w.key(`"table":`, false)
		w.table(b.Table)
	}
	if b.Image != nil {
		w.key(`"image":`, false)
		w.image(b.Image)
	}
	if b.Loc != (Location{}) {
		w.key(`"loc":`, false)
		w.location(&b.Loc)
	}
	if len(b.Attrs) > 0 {
		w.key(`"attrs":`, false)
		w.strMap(b.Attrs)
	}
	w.close('}', true)
}

func (w *jsonWriter) span(s *Span) {
	w.open('{')
	w.key(`"start":`, true)
	w.int(int64(s.Start))
	w.key(`"end":`, false)
	w.int(int64(s.End))
	if s.Style != 0 {
		w.key(`"style":`, false)
		w.style(s.Style)
	}
	if s.Href != "" {
		w.key(`"href":`, false)
		w.str(s.Href)
	}
	if s.Anchor != "" {
		w.key(`"anchor":`, false)
		w.str(s.Anchor)
	}
	if s.Display != 0 {
		w.key(`"display":`, false)
		w.display(s.Display)
	}
	w.close('}', true)
}

func (w *jsonWriter) table(t *Table) {
	w.open('{')
	first := true
	if t.HeaderRows != 0 {
		w.key(`"header_rows":`, true)
		w.int(int64(t.HeaderRows))
		first = false
	}
	w.key(`"rows":`, first)
	if t.Rows == nil {
		w.b = append(w.b, "null"...)
	} else {
		w.open('[')
		for i, row := range t.Rows {
			w.item(i)
			w.strings(row)
		}
		w.close(']', len(t.Rows) > 0)
	}
	if len(t.Merges) > 0 {
		w.key(`"merges":`, false)
		w.open('[')
		for i := range t.Merges {
			m := &t.Merges[i]
			w.item(i)
			w.open('{')
			w.key(`"row":`, true)
			w.int(int64(m.Row))
			w.key(`"col":`, false)
			w.int(int64(m.Col))
			w.key(`"row_span":`, false)
			w.int(int64(m.RowSpan))
			w.key(`"col_span":`, false)
			w.int(int64(m.ColSpan))
			w.close('}', true)
		}
		w.close(']', true)
	}
	if len(t.Display) > 0 {
		w.key(`"display":`, false)
		w.open('[')
		for i := range t.Display {
			c := &t.Display[i]
			w.item(i)
			w.open('{')
			w.key(`"row":`, true)
			w.int(int64(c.Row))
			w.key(`"col":`, false)
			w.int(int64(c.Col))
			w.key(`"row_span":`, false)
			w.int(int64(c.RowSpan))
			w.key(`"col_span":`, false)
			w.int(int64(c.ColSpan))
			w.key(`"display":`, false)
			w.display(c.Display)
			w.close('}', true)
		}
		w.close(']', true)
	}
	if len(t.Cells) > 0 {
		w.key(`"cells":`, false)
		w.open('[')
		for i := range t.Cells {
			w.item(i)
			w.cell(&t.Cells[i])
		}
		w.close(']', true)
	}
	if len(t.RowLocs) > 0 {
		w.key(`"row_locs":`, false)
		w.open('[')
		for i := range t.RowLocs {
			w.item(i)
			w.location(&t.RowLocs[i])
		}
		w.close(']', true)
	}
	if len(t.ColLocs) > 0 {
		w.key(`"col_locs":`, false)
		w.open('[')
		for i := range t.ColLocs {
			w.item(i)
			w.location(&t.ColLocs[i])
		}
		w.close(']', true)
	}
	w.close('}', true)
}

func (w *jsonWriter) cell(c *CellDetail) {
	w.open('{')
	w.key(`"row":`, true)
	w.int(int64(c.Row))
	w.key(`"col":`, false)
	w.int(int64(c.Col))
	if c.Href != "" {
		w.key(`"href":`, false)
		w.str(c.Href)
	}
	if c.Formula != "" {
		w.key(`"formula":`, false)
		w.str(c.Formula)
	}
	if c.Type != 0 {
		w.key(`"type":`, false)
		w.cellType(c.Type)
	}
	if c.Value != "" {
		w.key(`"value":`, false)
		w.str(c.Value)
	}
	w.close('}', true)
}

func (w *jsonWriter) image(im *Image) {
	w.open('{')
	n := 0
	if im.ID != "" {
		w.key(`"id":`, n == 0)
		w.str(im.ID)
		n++
	}
	if im.MIME != "" {
		w.key(`"mime":`, n == 0)
		w.str(im.MIME)
		n++
	}
	if im.Width != 0 {
		w.key(`"width":`, n == 0)
		w.int(int64(im.Width))
		n++
	}
	if im.Height != 0 {
		w.key(`"height":`, n == 0)
		w.int(int64(im.Height))
		n++
	}
	if len(im.Data) > 0 {
		w.key(`"data":`, n == 0)
		w.b = append(w.b, '"')
		w.b = base64.StdEncoding.AppendEncode(w.b, im.Data)
		w.b = append(w.b, '"')
		n++
	}
	if im.Href != "" {
		w.key(`"href":`, n == 0)
		w.str(im.Href)
		n++
	}
	w.close('}', n > 0)
}

func (w *jsonWriter) location(l *Location) {
	w.open('{')
	n := 0
	// omitzero on a struct of numbers goes by ==, for which -0 is zero.
	if l.BBox != (Rect{}) {
		w.key(`"bbox":`, true)
		w.open('{')
		w.key(`"x0":`, true)
		w.float(l.BBox.X0)
		w.key(`"y0":`, false)
		w.float(l.BBox.Y0)
		w.key(`"x1":`, false)
		w.float(l.BBox.X1)
		w.key(`"y1":`, false)
		w.float(l.BBox.Y1)
		w.close('}', true)
		n++
	}
	if l.Range != "" {
		w.key(`"range":`, n == 0)
		w.str(l.Range)
		n++
	}
	if l.Page != 0 {
		w.key(`"page":`, n == 0)
		w.int(int64(l.Page))
		n++
	}
	if l.PageLabel != "" {
		w.key(`"page_label":`, n == 0)
		w.str(l.PageLabel)
		n++
	}
	if l.Path != "" {
		w.key(`"path":`, n == 0)
		w.str(l.Path)
		n++
	}
	if l.Offset != 0 {
		w.key(`"offset":`, n == 0)
		w.int(l.Offset)
		n++
	}
	if l.Length != 0 {
		w.key(`"length":`, n == 0)
		w.int(l.Length)
		n++
	}
	if l.Chars != 0 {
		w.key(`"chars":`, n == 0)
		w.int(int64(l.Chars))
		n++
	}
	if l.CharsLength != 0 {
		w.key(`"chars_length":`, n == 0)
		w.int(int64(l.CharsLength))
		n++
	}
	if l.Anchor != "" {
		w.key(`"anchor":`, n == 0)
		w.str(l.Anchor)
		n++
	}
	if l.Element != "" {
		w.key(`"element":`, n == 0)
		w.str(l.Element)
		n++
	}
	w.close('}', n > 0)
}
