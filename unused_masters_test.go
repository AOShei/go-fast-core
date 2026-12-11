package gofastcore

import (
	"bytes"
	"context"
	"flag"
	"io"
	"strings"
	"testing"
)

// TestUnusedMastersFlag: -unused-masters is off unless given, and sets
// Options.UnusedMasters.
func TestUnusedMastersFlag(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-unused-masters"}, true},
		{[]string{"-unused-masters=true"}, true},
		{[]string{"-unused-masters=false"}, false},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		unused := AddUnusedMastersFlag(fs)
		if err := fs.Parse(c.args); err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		var o Options
		o.UnusedMasters = *unused
		if o.UnusedMasters != c.want {
			t.Errorf("%v: UnusedMasters %v, want %v", c.args, o.UnusedMasters, c.want)
		}
	}
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	AddUnusedMastersFlag(fs)
	f := fs.Lookup("unused-masters")
	if f == nil || f.DefValue != "false" || !strings.Contains(f.Usage, StoredMaster) {
		t.Errorf("flag: %+v", f)
	}
	if err := fs.Parse([]string{"-unused-masters=maybe"}); err == nil {
		t.Error("-unused-masters=maybe is accepted")
	}
}

// TestUnusedMastersOffByDefault: the zero Options leave unused masters
// unread, and an embedded document is read as its parent asked.
func TestUnusedMastersOffByDefault(t *testing.T) {
	if (Options{}).UnusedMasters {
		t.Fatal("on by default")
	}
	for _, want := range []bool{false, true} {
		var got []bool
		o := &Options{UnusedMasters: want, Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *Options) (*Document, error) {
			got = append(got, o.UnusedMasters)
			return New("pptx"), nil
		}}
		o.ExtractChild(context.Background(), "deck.pptx", "", bytes.NewReader([]byte("x")), 1)
		if len(got) != 1 || got[0] != want {
			t.Errorf("parent %v: child read with %v", want, got)
		}
	}
}
