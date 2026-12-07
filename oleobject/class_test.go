package oleobject

import (
	"bytes"
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb"
)

// An empty stream beside a document is not the object: Excel writes an
// empty CONTENTS beside the Workbook of a sheet it embeds (go-fast-odf
// found 17 such objects in its bench set). And where the storage's class
// names a document whose streams it holds, that document is the object.
func TestStreamThatHoldsData(t *testing.T) {
	excel := officeClass(0x00020820)
	word := officeClass(0x00020906)
	ppt := [16]byte{0x10, 0x8D, 0x81, 0x64, 0x9B, 0x4F, 0xCF, 0x11, 0x86, 0xEA, 0x00, 0xAA, 0x00, 0xB9, 0x29, 0xE8}
	stream := func(name string, data string) *cfb.Node { return &cfb.Node{Name: name, Data: []byte(data)} }
	obj := func(name string, class [16]byte, streams ...*cfb.Node) *cfb.Node {
		return &cfb.Node{Name: name, Storage: true, CLSID: class, Children: streams}
	}
	root := &cfb.Node{Storage: true, Children: []*cfb.Node{
		obj("empty-contents", [16]byte{}, stream("CONTENTS", ""), stream("Workbook", "a workbook")),
		obj("lower-contents", [16]byte{}, stream("contents", ""), stream("Workbook", "a workbook")),
		obj("class-excel", excel, stream("CONTENTS", "something"), stream("Workbook", "a workbook")),
		obj("no-class", [16]byte{}, stream("CONTENTS", "%PDF"), stream("Workbook", "a workbook")),
		obj("only-empty", [16]byte{}, stream("CONTENTS", "")),
		// Another program's streams beside an empty CONTENTS: the
		// storage is the object, handed on whole (go-fast-odf found 10).
		obj("wordperfect", [16]byte{}, stream("contents", ""), stream("\x03WP61", "WordPerfect data"), stream("\x03META", "meta")),
		obj("empty-native-alone", [16]byte{}, stream("\x01Ole10Native", ""), stream("\x01Ole", "x")),
		obj("empty-native", [16]byte{}, stream("\x01Ole10Native", ""), stream("WordDocument", "a document")),
		obj("class-word", word, stream("\x01Ole10Native", "\x05\x00\x00\x00raw!!"), stream("WordDocument", "a document")),
		obj("class-ppt", ppt, stream("Package", "PK"), stream("PowerPoint Document", "slides")),
		obj("class-other", excel, stream("Package", "PK")), // a class whose streams are not here
	}}
	data := cfb.Write(root)
	f, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Kind{
		"empty-contents": Excel, "lower-contents": Excel, "class-excel": Excel, "no-class": Contents,
		"only-empty": Storage, "wordperfect": Storage, "empty-native-alone": Storage, "empty-native": Word, "class-word": Word, "class-ppt": PowerPoint, "class-other": Package,
	} {
		if o := Inspect(f, name, name); o.Kind != want {
			t.Errorf("%s: kind %d, want %d", name, o.Kind, want)
		}
	}
	o := Inspect(f, "empty-contents", "empty-contents")
	if o.Name != "empty-contents.xls" || o.MIME != "application/vnd.ms-excel" {
		t.Errorf("%+v", o)
	}
	_, got, _, err := o.Read(f, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	inner, err := cfb.Open(bytes.NewReader(got), int64(len(got)))
	if err != nil || !inner.Has("Workbook") {
		t.Errorf("the workbook written out: %v", err)
	}
	if o := Inspect(f, "wordperfect", "wordperfect"); o.MIME != "application/x-ole-storage" || o.Size != 0 || o.Name != "wordperfect" {
		t.Errorf("wordperfect: %+v", o)
	}
	if _, got, _, err := Inspect(f, "wordperfect", "wordperfect").Read(f, 1<<20); err != nil {
		t.Errorf("wordperfect: %v", err)
	} else if inner, err := cfb.Open(bytes.NewReader(got), int64(len(got))); err != nil || !inner.Has("\x03WP61") || !inner.Has("contents") {
		t.Errorf("wordperfect written out whole: %v", err)
	}
	if k := classKind([16]byte{}); k != Storage {
		t.Errorf("no class: %d", k)
	}
}
