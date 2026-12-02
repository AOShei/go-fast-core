package gofastcore

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestPointToGofast(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
		hint bool
	}{
		{ErrUnsupported, WarnChildUnsupported, true},
		{ErrMalformed, WarnChildFailed, false},
		{ErrPasswordRequired, WarnChildEncrypted, false},
	} {
		o := &Options{Child: PointToGofast(func(context.Context, string, string, io.ReaderAt, int64, *Options) (*Document, error) {
			return nil, c.err
		})}
		doc := o.ExtractChild(context.Background(), "a.pdf", "application/pdf", strings.NewReader("x"), 1)
		if len(doc.Warnings) != 1 || doc.Warnings[0].Code != c.code || strings.HasSuffix(doc.Warnings[0].Message, "; "+ReadByGofast) != c.hint {
			t.Errorf("%v: %+v", c.err, doc.Warnings)
		}
	}
	o := &Options{Child: PointToGofast(func(context.Context, string, string, io.ReaderAt, int64, *Options) (*Document, error) {
		return New("txt"), nil
	})}
	if doc := o.ExtractChild(context.Background(), "a.txt", "", strings.NewReader("x"), 1); len(doc.Warnings) != 0 {
		t.Errorf("a document read: %+v", doc.Warnings)
	}
}

func TestRemarks(t *testing.T) {
	if got := Remarks(nil); got != "" {
		t.Errorf("none: %q", got)
	}
	ws := []Warning{
		{Severity: SeverityError, Code: "limit.exceeded"},
		{Severity: SeverityWarning, Code: "child.unsupported"},
		{Severity: SeverityError, Code: "child.failed"},
		{Severity: SeverityError, Code: "limit.exceeded"},
		{Severity: SeverityInfo, Code: "text.encoding_detected"},
		{Severity: SeverityError, Code: "limit.exceeded"},
	}
	if got, want := Remarks(ws), "warnings: child.failed, limit.exceeded (3)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Remarks(ws[1:2]); got != "" {
		t.Errorf("no error: %q", got)
	}
	d := New("txt")
	d.Warnings = ws[:2]
	d.Parts = []Part{{Warnings: ws[2:]}}
	if got, want := d.Remarks(), "warnings: child.failed, limit.exceeded (3)"; got != want {
		t.Errorf("Document.Remarks: got %q, want %q", got, want)
	}
}
