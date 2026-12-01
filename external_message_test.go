package gofastcore

import "testing"

func TestExternalReferenceMessage(t *testing.T) {
	for _, c := range []struct {
		n      int
		detail string
		want   string
	}{
		{1, "", "1 reference to a file or address outside the document; nothing was fetched"},
		{3, "", "3 references to files or addresses outside the document; nothing was fetched"},
		{2, "linked pictures, a template", "2 references to files or addresses outside the document (linked pictures, a template); nothing was fetched"},
		{1, "an attachment's path: C:\\a.doc", "1 reference to a file or address outside the document (an attachment's path: C:\\a.doc); nothing was fetched"},
	} {
		if got := ExternalReferenceMessage(c.n, c.detail); got != c.want {
			t.Errorf("ExternalReferenceMessage(%d, %q) = %q, want %q", c.n, c.detail, got, c.want)
		}
	}
}

func TestImageHref(t *testing.T) {
	doc := &Document{SchemaVersion: SchemaVersion, Source: Source{Format: "html"}, Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{
		{Kind: KindImage, Text: "Logo", Image: &Image{ID: "media/logo.png", Href: "https://example.org/a b"}},
		{Kind: KindImage, Image: &Image{ID: "media/plain.png"}},
	}}}}
	for i := range doc.Parts {
		doc.Parts[i].Finish()
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	md := doc.Markdown()
	want := "[![Logo](media/logo.png)](<https://example.org/a b>)\n\n![](media/plain.png)\n"
	if md != want {
		t.Errorf("Markdown:\n%q\nwant\n%q", md, want)
	}
	doc.Parts[0].Blocks[0].Image.Href = "\xff"
	if doc.Validate() == nil {
		t.Error("an image href that is not UTF-8 passed Validate")
	}
}
