package opc

import (
	"archive/zip"
	"bytes"
	"testing"
)

// An Override for a part the package does not hold declares no part: a
// .docm made a .docx by deleting its VBA project keeps the Override, and
// go-fast-ooxml reported a VBA project from it (CORE-R10). A part whose
// Override gives it another type is not counted by its extension's
// default.
func TestHasContentTypeOfPresentPartsOnly(t *testing.T) {
	ct := `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="bin" ContentType="application/x-bin"/>` +
		`<Override PartName="/word/vbaProject.bin" ContentType="application/vnd.ms-office.vbaProject"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/other.bin" ContentType="application/x-other"/></Types>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"[Content_Types].xml": ct, "word/document.xml": `<w:document xmlns:w="urn:w"/>`, "word/other.bin": "x"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	data := buf.Bytes()
	p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	for ct, want := range map[string]bool{
		"application/vnd.ms-office.vbaProject":                                             false, // its part is absent
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml": true,
		"application/x-other": true,
		"application/x-bin":   false, // the one .bin part has an Override of its own
		"application/xml":     true,  // [Content_Types].xml
	} {
		if got := p.HasContentType(ct); got != want {
			t.Errorf("HasContentType(%q) = %v, want %v", ct, got, want)
		}
	}
}
