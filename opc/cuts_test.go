package opc

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Label cuts a name put in the output to its bound and counts it, once
// however often it is used.
func TestLabelCutNames(t *testing.T) {
	p := open(t, zipOf(t, zm{name: "a.xml", body: "<a/>"}), noLimits)
	if got := p.Label("  media/image1.png "); got != "media/image1.png" {
		t.Errorf("Label: %q", got)
	}
	if n, b := p.CutNames(); n != 0 || b != 0 {
		t.Errorf("nothing cut: %d %d", n, b)
	}
	long := strings.Repeat("n", clean.MaxLabel+100)
	for range 3 {
		if got := p.Label(long); len(got) > clean.MaxLabel {
			t.Fatalf("Label kept %d bytes", len(got))
		}
	}
	if n, b := p.CutNames(); n != 1 || b != 100 {
		t.Errorf("CutNames = %d %d, want 1 100", n, b)
	}
}

// An external target longer than an address is kept to is cut and
// counted, once for its relationships part however often it is read.
func TestCutTargets(t *testing.T) {
	long := "https://example.org/" + strings.Repeat("a", 9000)
	r := `<Relationships xmlns="` + RelationshipsNS + `">` +
		`<Relationship Id="r1" Type="hyperlink" Target="` + long + `" TargetMode="External"/>` +
		`<Relationship Id="r2" Type="hyperlink" Target="https://example.org/short" TargetMode="External"/></Relationships>`
	p := open(t, zipOf(t, zm{name: "word/_rels/document.xml.rels", body: r}, zm{name: "word/document.xml", body: "<w/>"}), noLimits)
	for range 2 {
		rels, err := p.Rels("word/document.xml")
		if err != nil || len(rels) != 2 {
			t.Fatalf("%v %v", rels, err)
		}
		if len(rels[0].Target) >= len(long) || rels[1].Target != "https://example.org/short" {
			t.Errorf("targets: %d bytes, %q", len(rels[0].Target), rels[1].Target)
		}
	}
	if n := p.CutTargets(); n != 1 {
		t.Errorf("CutTargets = %d, want 1", n)
	}
}

// What follows the end of the archive is given back, and how much there
// is.
func TestTrailing(t *testing.T) {
	data := zipOf(t, zm{name: "a.xml", body: "<a/>"})
	if b, n := open(t, data, noLimits).Trailing(); b != nil || n != 0 {
		t.Errorf("sound archive: %q %d", b, n)
	}
	p := open(t, append(append([]byte(nil), data...), "appended data"...), noLimits)
	if b, n := p.Trailing(); string(b) != "appended data" || n != 13 {
		t.Errorf("Trailing = %q %d", b, n)
	}
}

// An archive whose directory is gone is read by its members' own
// headers, and Recovered says so; a sound one is not.
func TestRecovered(t *testing.T) {
	data := zipOf(t, zm{name: "a.xml", body: "<a>one</a>"}, zm{name: "b.xml", body: "<b>two</b>"})
	if open(t, data, noLimits).Recovered() != nil {
		t.Error("a sound archive was recovered")
	}
	dir := bytes.Index(data, []byte("PK\x01\x02"))
	if dir < 0 {
		t.Fatal("no directory")
	}
	p := open(t, data[:dir], noLimits)
	if p.Recovered() == nil {
		t.Fatal("not recovered")
	}
	if got := readPart(t, p, "b.xml"); got != "<b>two</b>" {
		t.Errorf("recovered part: %q", got)
	}
}
