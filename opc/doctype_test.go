package opc

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// subset is a document type declaration with an internal subset that
// declares two entities.
const subset = `<!DOCTYPE x [<!ENTITY t "image/png"><!ENTITY e "/FixedDocSeq.fdseq">]>`

// TestDoctype: a document type declaration in the table of content types
// or a relationships part is passed over and the part is read on after
// it; nothing it declares is read, a reference to an entity it declares
// is kept as written and counted, and one with an internal subset is
// counted in Doctypes. Up to v0.6.3 the first stopped Open (ErrDamaged)
// and the second Rels.
func TestDoctype(t *testing.T) {
	typesWith := strings.Replace(types, `ContentType="application/xml"`, `ContentType="&t;"`, 1)
	relsWith := strings.Replace(rels, `Target="/FixedDocSeq.fdseq"`, `Target="&e;"`, 1)
	data := zipOf(t,
		zm{name: "[Content_Types].xml", body: `<?xml version="1.0"?>` + subset + typesWith},
		zm{name: "_rels/.rels", body: subset + relsWith},
	)
	const budget = 1 << 20
	p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: budget})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// The reading that stopped at the declaration is given back.
	if got, want := p.Remaining(), int64(budget-len(`<?xml version="1.0"?>`+subset+typesWith)); got != want {
		t.Errorf("budget left %d, want %d", got, want)
	}
	// The table is read whole: the default after the reference, and the
	// override after that.
	if got := p.ContentType("a.xml"); got != "&t;" {
		t.Errorf("content type with a declared entity: %q, want it as written", got)
	}
	if got := p.ContentType("Documents/1/Pages/1.fpage"); got != "application/vnd.ms-package.xps-fixedpage+xml" {
		t.Errorf("override after it: %q", got)
	}
	if got := p.Doctypes(); got != 1 {
		t.Errorf("content types: %d declarations counted, want 1", got)
	}
	if got := p.Malformed(); got != (xmlscan.Malformed{xmlscan.RuleEntity: 1}) {
		t.Errorf("content types: %s", got.Message())
	}
	got, err := p.Rels("")
	if err != nil {
		t.Fatalf("Rels: %v", err)
	}
	want := []Rel{
		{ID: "r1", Type: "http://schemas.microsoft.com/xps/2005/06/fixedrepresentation", Target: Resolve("", "&e;")},
		{ID: "r2", Type: "hyperlink", Target: "https://example.org/a b", External: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rels %+v, want %+v", got, want)
	}
	if got := p.Doctypes(); got != 2 {
		t.Errorf("and relationships: %d declarations counted, want 2", got)
	}
	if got := p.Malformed(); got != (xmlscan.Malformed{xmlscan.RuleEntity: 2}) {
		t.Errorf("and relationships: %s", got.Message())
	}
	// Read again, the part counts once.
	if _, err := p.Rels(""); err != nil {
		t.Fatal(err)
	}
	if got := p.Doctypes(); got != 2 {
		t.Errorf("read twice: %d declarations counted, want 2", got)
	}
	if got, want := xmlscan.InternalSubsetMessage(p.Doctypes()), "2 document type declarations with an internal subset passed over: nothing they declare is read, so a reference to an entity they declare is kept as written and counted as one to an entity not declared"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

// TestDoctypeOutOfPlace: a declaration inside the root element, and a
// second one, are counted as out of place (xmlscan.RuleDoctype), and
// what follows them is read.
func TestDoctypeOutOfPlace(t *testing.T) {
	for _, c := range []struct {
		name, rels string
		doctypes   int
		malformed  xmlscan.Malformed
	}{
		{"inside the root element", strings.Replace(rels, `<Relationship Id="r2"`, `<!DOCTYPE x><Relationship Id="r2"`, 1), 0, xmlscan.Malformed{xmlscan.RuleDoctype: 1}},
		{"with a subset inside the root element", strings.Replace(rels, `<Relationship Id="r2"`, subset+`<Relationship Id="r2"`, 1), 1, xmlscan.Malformed{xmlscan.RuleDoctype: 1}},
		{"a second one", `<!DOCTYPE x>` + subset + rels, 1, xmlscan.Malformed{xmlscan.RuleDoctype: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := open(t, zipOf(t, zm{name: "[Content_Types].xml", body: types}, zm{name: "_rels/.rels", body: c.rels}), noLimits)
			got, err := p.Rels("")
			if err != nil {
				t.Fatalf("Rels: %v", err)
			}
			if len(got) != 2 || got[1].ID != "r2" {
				t.Errorf("rels %+v, want both", got)
			}
			if n := p.Doctypes(); n != c.doctypes {
				t.Errorf("%d declarations with a subset counted, want %d", n, c.doctypes)
			}
			if m := p.Malformed(); m != c.malformed {
				t.Errorf("malformed: %s", m.Message())
			}
		})
	}
}

// TestDoctypeDeclaringNothing: a declaration that declares nothing, a
// comment and a processing instruction are passed over, as they were,
// with nothing counted.
func TestDoctypeDeclaringNothing(t *testing.T) {
	p := open(t, zipOf(t,
		zm{name: "[Content_Types].xml", body: `<!DOCTYPE Types SYSTEM "a[b].dtd"><!-- c -->` + types + `<?pi x?>`},
		zm{name: "_rels/.rels", body: `<!DOCTYPE Relationships>` + strings.Replace(rels, `<Relationship Id="r2"`, `<!-- c --><?pi?><Relationship Id="r2"`, 1)},
	), noLimits)
	got, err := p.Rels("")
	if err != nil || len(got) != 2 {
		t.Fatalf("Rels: %+v, %v", got, err)
	}
	if p.ContentType("a.xml") != "application/xml" {
		t.Errorf("content types not read")
	}
	if n, m := p.Doctypes(), p.Malformed(); n != 0 || m.Total() != 0 {
		t.Errorf("%d declarations, %s", n, m.Message())
	}

	p = open(t, zipOf(t,
		zm{name: "[Content_Types].xml", body: `<!DOCTYPE Types SYSTEM "a<b>" [<!ENTITY e "<]>">]>` + types},
		zm{name: "_rels/.rels", body: `<!DOCTYPE Relationships PUBLIC "-//a//b" 'c<d>' [<!-- <]> -->]>` + rels},
	), noLimits)
	got, err = p.Rels("")
	if err != nil || len(got) != 2 {
		t.Fatalf("Rels, with an internal subset: %+v, %v", got, err)
	}
	if p.ContentType("a.xml") != "application/xml" {
		t.Errorf("content types not read, with an internal subset")
	}
	if n, m := p.Doctypes(), p.Malformed(); n != 2 || m.Total() != 0 {
		t.Errorf("with an internal subset: %d declarations, %s", n, m.Message())
	}
}

// TestSetDoctypesFunc: the function is given what was counted so far at
// once, then each reading that counts any.
func TestSetDoctypesFunc(t *testing.T) {
	p := open(t, zipOf(t,
		zm{name: "[Content_Types].xml", body: subset + types},
		zm{name: "_rels/.rels", body: subset + rels},
		zm{name: "a/_rels/b.xml.rels", body: rels},
	), noLimits)
	var got []string
	p.SetDoctypesFunc(func(name string, n int) { got = append(got, name+": "+strconv.Itoa(n)) })
	for range 2 {
		for _, source := range []string{"", "a/b.xml"} {
			if _, err := p.Rels(source); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := []string{"[content_types].xml: 1", "_rels/.rels: 1", "_rels/.rels: 1"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// readOwnParts reads src as the table of content types and as two
// relationships parts (of the package and of a part in a folder), whole
// or a byte at a time, as the package reads them (again) or as it read
// them up to v0.6.3, and says what was read: the defaults and overrides,
// the relationships, the error and every count of the scanner, what the
// package counts and what is left of the budget.
func readOwnParts(src []byte, again, oneByte bool) string {
	part := func(name string) Part {
		return Part{Name: name, Size: int64(len(src)), Open: func() io.ReadCloser {
			var r io.Reader = bytes.NewReader(src)
			if oneByte {
				r = iotest.OneByteReader(r)
			}
			return io.NopCloser(r)
		}}
	}
	p := FromParts([]Part{part("[Content_Types].xml"), part("_rels/.rels"), part("a/_rels/b.xml.rels")}, Limits{MaxDecodedBytes: 1 << 30})
	var b strings.Builder
	var s xmlscan.Scanner
	err := p.readContentTypes(&s, again)
	for _, k := range slices.Sorted(maps.Keys(p.defaults)) {
		fmt.Fprintf(&b, "default %q %q\n", k, p.defaults[k])
	}
	for _, k := range slices.Sorted(maps.Keys(p.overrides)) {
		fmt.Fprintf(&b, "override %q %q\n", k, p.overrides[k])
	}
	fmt.Fprintf(&b, "types: %v\nstats %+v\n", err, s.Stats)
	for _, source := range []string{"", "a/b.xml"} {
		rels, err := p.relsWith(source, &s, again)
		fmt.Fprintf(&b, "rels of %q: %+v\n%v\nstats %+v\n", source, rels, err, s.Stats)
	}
	m := p.Malformed()
	fmt.Fprintf(&b, "malformed %v, cut %d, doctypes %d, budget %d", m, p.CutTargets(), p.Doctypes(), p.Remaining())
	return b.String()
}

// sameAsBefore checks that src is read as it was up to v0.6.3, whole
// and, if oneByte, a byte at a time, unless the scanner stopped at a
// document type declaration in it (xmlscan.ErrDTD), and that it does not
// stop so now. It reports whether it compared them.
func sameAsBefore(t testing.TB, src []byte, oneByte bool) bool {
	t.Helper()
	compared := false
	for _, one := range []bool{false, true} {
		if one && !oneByte {
			continue
		}
		before, now := readOwnParts(src, false, one), readOwnParts(src, true, one)
		if strings.Contains(now, xmlscan.ErrDTD.Error()) {
			t.Fatalf("%.200q: stopped at a document type declaration:\n%s", src, now)
		}
		if strings.Contains(before, xmlscan.ErrDTD.Error()) {
			continue // read on after it now
		}
		compared = true
		if before != now {
			t.Fatalf("a byte at a time %v: %.200q read differently:\n%s", one, src, firstDiff(before, now))
		}
	}
	return compared
}

// firstDiff gives the first line where a and b differ.
func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(al), len(bl)) {
		if al[i] != bl[i] {
			return "before " + al[i] + "\nnow    " + bl[i]
		}
	}
	return fmt.Sprintf("%d lines before, %d now", len(al), len(bl))
}

// ownSeeds are tables of content types and relationships parts, with
// comments, processing instructions and document type declarations
// around and inside their elements, and what breaks the rules of XML.
var ownSeeds = []string{
	types,
	rels,
	`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\r\n" + types,
	`<!-- c --><?pi before?>` + strings.Replace(types, `<Default Extension="XML"`, `<!-- c --><?p?><Default Extension="XML"`, 1) + `<!-- after --><?pi?>`,
	strings.Replace(rels, `<Relationship Id="r2"`, `<!-- -- --><!----><?xml version="1.0"?><Relationship Id="r2"`, 1),
	`<!DOCTYPE Relationships SYSTEM "r.dtd">` + rels,
	`<!DOCTYPE Types PUBLIC "-//x//y" 'a[b]'>` + types,
	subset + rels,
	strings.Replace(rels, `<Relationship Id="r2"`, subset+`<Relationship Id="r2"`, 1),
	`<!doctype Relationships>` + rels,
	`<!DOCTYPE Relationships SYSTEM "a<b>">` + rels,
	`<!DOCTYPE Types PUBLIC "a<" "b>">` + types,
	`<!DOCTYPE Types SYSTEM "a<b>" [<!ENTITY t "x">]>` + types,
	"<Types xmlns=\"" + ContentTypesNS + "\"><!--\x01\xff\xfe--><?p \x03\xc0?><Default Extension=\"a\xffb\" ContentType=\"x\"/></Types>",
	`<Relationships xmlns="` + RelationshipsNS + `"><Relationship Id="a" Target="x&e;y&amp;" Type="t"/><Relationship Id="a" Id="b"/>x]]></Relationships>`,
	`<Relationships xmlns="` + RelationshipsNS + `"><!-- a comment that does not end`,
	`<Relationships xmlns="` + RelationshipsNS + `"><?pi that does not end`,
	`<Types xmlns="` + ContentTypesNS + `"><! x><!-</Types>`,
	`<Types xmlns="` + ContentTypesNS + `"><Default Extension="png" ContentType="image/png"/><!--` + strings.Repeat("c", 9000) + `--><Override PartName="/a%41.xml" ContentType="b"/></Types>`,
	`<Relationships xmlns="` + RelationshipsNS + `"><Relationship Id="x" TargetMode="External" Target="` + strings.Repeat("h", 5000) + `"/></Relationships>`,
	"\xef\xbb\xbf" + rels,
	"\xff\xfe<\x00a\x00/\x00>\x00",
	``,
	`text`,
}

// fuzzStrings returns the inputs of the entries of the fuzz corpus in
// dir: each []byte or string argument of each entry.
func fuzzStrings(t testing.TB, dir string) [][]byte {
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	var out [][]byte
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			v, ok := strings.CutPrefix(line, "string(")
			if !ok {
				v, ok = strings.CutPrefix(line, "[]byte(")
			}
			if !ok {
				continue
			}
			s, err := strconv.Unquote(strings.TrimSuffix(v, ")"))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out = append(out, []byte(s))
		}
	}
	return out
}

// TestOwnPartsReadAsBefore: the package's own parts are read as they
// were up to v0.6.3 unless the scanner stopped at a document type
// declaration in them (sameAsBefore), over the seeds and the fuzz
// corpora of this package and of xmlscan, and of the directories that
// GOFAST_FUZZ_CORPORA names (separated by the list separator: for
// example the corpora `go test -fuzz` keeps in GOCACHE/fuzz).
func TestOwnPartsReadAsBefore(t *testing.T) {
	var inputs [][]byte
	for _, s := range ownSeeds {
		inputs = append(inputs, []byte(s))
	}
	dirs, _ := filepath.Glob(filepath.Join("testdata", "fuzz", "*"))
	more, _ := filepath.Glob(filepath.Join("..", "xmlscan", "testdata", "fuzz", "*"))
	dirs = append(dirs, more...)
	for _, root := range filepath.SplitList(os.Getenv("GOFAST_FUZZ_CORPORA")) {
		if sub, _ := filepath.Glob(filepath.Join(root, "Fuzz*")); len(sub) > 0 {
			dirs = append(dirs, sub...)
		} else {
			dirs = append(dirs, root)
		}
	}
	for _, dir := range dirs {
		inputs = append(inputs, fuzzStrings(t, dir)...)
	}
	compared := 0
	for _, src := range inputs {
		if sameAsBefore(t, src, len(src) < 1<<16) {
			compared++
		}
	}
	t.Logf("%d inputs, %d read as before, %d stopped at a document type declaration before and read on after it now", len(inputs), compared, len(inputs)-compared)
	if compared < len(ownSeeds)/2 {
		t.Fatalf("only %d inputs compared", compared)
	}
}

// TestOwnPartsReadAsBeforeCorpus: sameAsBefore over the table of content
// types and the relationships parts of every zip archive of the shared
// development corpus (GOFAST_CORPUS, by default the workspace's
// .testdata/corpus/dev).
func TestOwnPartsReadAsBeforeCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("reads the corpus")
	}
	root := os.Getenv("GOFAST_CORPUS")
	if root == "" {
		root = filepath.Join("..", "..", ".testdata", "corpus", "dev")
	}
	var files []string
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	if len(files) == 0 {
		t.Skipf("no corpus at %s", root)
	}
	packages, parts, compared := 0, 0, 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			continue
		}
		counted := false
		for _, m := range zr.File {
			lower := strings.ToLower(m.Name)
			if lower != "[content_types].xml" && !strings.HasSuffix(lower, ".rels") {
				continue
			}
			rc, err := m.Open()
			if err != nil {
				continue
			}
			src, err := io.ReadAll(io.LimitReader(rc, 64<<20))
			rc.Close()
			if err != nil || len(src) == 64<<20 {
				continue
			}
			if !counted {
				packages, counted = packages+1, true
			}
			parts++
			if sameAsBefore(t, src, len(src) < 1<<16) {
				compared++
			}
		}
	}
	t.Logf("%d files, %d zip archives with such parts, %d parts, %d read as before, %d stopped at a document type declaration before", len(files), packages, parts, compared, parts-compared)
	if parts == 0 {
		t.Fatal("no part read")
	}
}

// FuzzOwnParts: the package's own parts are read as they were up to
// v0.6.3 unless the scanner stopped at a document type declaration in
// them, and no declaration stops them now (sameAsBefore).
func FuzzOwnParts(f *testing.F) {
	for _, s := range ownSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) > 1<<16 {
			return
		}
		sameAsBefore(t, src, true)
	})
}

// FuzzOpen: a package opened from any bytes, and the relationships of
// each of its parts, are read without a panic, and no document type
// declaration stops them; what is counted is counted once however often
// a part is read.
func FuzzOpen(f *testing.F) {
	for i, s := range ownSeeds {
		f.Add(zipOf(f, zm{name: "[Content_Types].xml", body: s}, zm{name: "_rels/.rels", body: ownSeeds[(i+1)%len(ownSeeds)]}, zm{name: "a/_rels/b.xml.rels", body: s}))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 20, MaxMembers: 64})
		if errors.Is(err, xmlscan.ErrDTD) {
			t.Fatalf("Open: %v", err)
		}
		if err != nil {
			return
		}
		var s xmlscan.Scanner
		for range 2 {
			for _, name := range p.Names() {
				if _, err := p.RelsWith(name, &s); errors.Is(err, xmlscan.ErrDTD) {
					t.Fatalf("Rels of %q: %v", name, err)
				}
			}
			if _, err := p.Rels(""); errors.Is(err, xmlscan.ErrDTD) {
				t.Fatalf("Rels of the package: %v", err)
			}
		}
		n, m := p.Doctypes(), p.Malformed()
		for _, name := range p.Names() {
			p.RelsWith(name, &s)
		}
		if p.Doctypes() != n || p.Malformed() != m {
			t.Fatalf("counted again: %d %v, then %d %v", n, m, p.Doctypes(), p.Malformed())
		}
	})
}

// TestDoctypeLiteralWithLessThan: a declaration whose system identifier
// holds a '<', which XML allows, is read to its end: passed over as
// before when it declares nothing, and read with Markup when it has an
// internal subset, as the grammar reads it. Up to v0.6.3 the scanner
// with Markup ended it before the '<', taking it for the sign of a quote
// left open, and read the rest of it as markup.
func TestDoctypeLiteralWithLessThan(t *testing.T) {
	p := open(t, zipOf(t,
		zm{name: "[Content_Types].xml", body: `<!DOCTYPE Types SYSTEM "a<b>">` + types},
		zm{name: "_rels/.rels", body: `<!DOCTYPE Relationships SYSTEM "a<b>">` + rels},
	), noLimits)
	got, err := p.Rels("")
	if err != nil || len(got) != 2 {
		t.Fatalf("Rels: %+v, %v", got, err)
	}
	if p.ContentType("a.xml") != "application/xml" {
		t.Errorf("content types not read")
	}
	if n, m := p.Doctypes(), p.Malformed(); n != 0 || m.Total() != 0 {
		t.Errorf("%d declarations, %s", n, m.Message())
	}

	p = open(t, zipOf(t,
		zm{name: "[Content_Types].xml", body: `<!DOCTYPE Types SYSTEM "a<b>" [<!ENTITY e "<]>">]>` + types},
		zm{name: "_rels/.rels", body: `<!DOCTYPE Relationships PUBLIC "-//a//b" 'c<d>' [<!-- <]> -->]>` + rels},
	), noLimits)
	got, err = p.Rels("")
	if err != nil || len(got) != 2 {
		t.Fatalf("Rels, with an internal subset: %+v, %v", got, err)
	}
	if p.ContentType("a.xml") != "application/xml" {
		t.Errorf("content types not read, with an internal subset")
	}
	if n, m := p.Doctypes(), p.Malformed(); n != 2 || m.Total() != 0 {
		t.Errorf("with an internal subset: %d declarations, %s", n, m.Message())
	}
}
