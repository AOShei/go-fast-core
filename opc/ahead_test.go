package opc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// bigPart is XML of more than AheadAt bytes: a part ScanPart and
// OpenPart read in chunks.
func bigPart() string {
	var b strings.Builder
	b.WriteString(`<sheet>`)
	for i := 0; b.Len() < 3*AheadAt+12345; i++ {
		fmt.Fprintf(&b, `<row r="%d"><c t="s">cell %d of a sheet</c></row>`, i, i)
	}
	b.WriteString(`</sheet>`)
	return b.String()
}

func TestSpare(t *testing.T) {
	if Spare(1) || !Spare(2) || Spare(0) != (runtime.GOMAXPROCS(0) > 1) {
		t.Errorf("Spare: 1 %v, 2 %v, 0 %v", Spare(1), Spare(2), Spare(0))
	}
}

// A large part reads the same whether read ahead or not, through Open,
// OpenPart and Chunks, and a small one through OpenPart is Open.
func TestChunksReadTheSame(t *testing.T) {
	big := bigPart()
	data := zipOf(t, zm{name: "big.xml", body: big}, zm{name: "small.xml", body: "<a>small</a>"})
	p := open(t, data, noLimits)
	if got := readPart(t, p, "big.xml"); got != big {
		t.Fatalf("Open: %d bytes, want %d", len(got), len(big))
	}
	for _, ahead := range []bool{false, true} {
		for name, open := range map[string]func(string, bool) (io.ReadCloser, error){"OpenPart": p.OpenPart, "Chunks": p.Chunks} {
			rc, err := open("big.xml", ahead)
			if err != nil {
				t.Fatal(err)
			}
			// Reads of odd sizes, across the chunks.
			var got bytes.Buffer
			buf := make([]byte, 7777)
			for {
				n, err := rc.Read(buf)
				got.Write(buf[:n])
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s ahead=%v: %v", name, ahead, err)
				}
			}
			if err := rc.Close(); err != nil {
				t.Fatal(err)
			}
			if got.String() != big {
				t.Errorf("%s ahead=%v: %d bytes, want %d", name, ahead, got.Len(), len(big))
			}
		}
		rc, err := p.OpenPart("small.xml", ahead)
		if err != nil {
			t.Fatal(err)
		}
		if _, isChunks := rc.(*chunks); isChunks {
			t.Error("a small part read in chunks")
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if string(b) != "<a>small</a>" {
			t.Errorf("small: %q", b)
		}
	}
}

// scanAll reads a part with ScanPart or ScanChunks and returns what the
// scanner gave: the text of each token, and the error.
func scanAll(t *testing.T, p *Package, chunked, ahead bool) (string, error) {
	t.Helper()
	var s xmlscan.Scanner
	var c io.Closer
	var err error
	if chunked {
		c, err = p.ScanChunks("big.xml", &s, nil, ahead)
	} else {
		c, err = p.ScanPart("big.xml", &s, nil, ahead)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var b strings.Builder
	for {
		switch s.Next() {
		case xmlscan.Start:
			b.WriteString("<")
			b.Write(s.Name())
		case xmlscan.Text:
			b.Write(s.Text())
		case xmlscan.EOF:
			return b.String(), s.Err()
		}
	}
}

// The scanner is given the same whether a part is read ahead or not, and
// the budget cuts it at the same place either way.
func TestScanAhead(t *testing.T) {
	data := zipOf(t, zm{name: "big.xml", body: bigPart()})
	want, err := scanAll(t, open(t, data, noLimits), false, false)
	if err != nil || !strings.Contains(want, "cell 0 of a sheet") {
		t.Fatalf("%v %.40q", err, want)
	}
	for _, chunked := range []bool{false, true} {
		for _, ahead := range []bool{false, true} {
			if got, err := scanAll(t, open(t, data, noLimits), chunked, ahead); got != want || err != nil {
				t.Errorf("chunked=%v ahead=%v: %d bytes of tokens, %v", chunked, ahead, len(got), err)
			}
		}
	}
	// A budget that runs out in the second chunk.
	lim := Limits{MaxDecodedBytes: chunkSize + chunkSize/3}
	var cut [2]string
	for i, ahead := range []bool{false, true} {
		p := open(t, data, lim)
		got, err := scanAll(t, p, true, ahead)
		if !errors.Is(err, ErrBudget) {
			t.Errorf("ahead=%v: %v", ahead, err)
		}
		if p.Remaining() != 0 {
			t.Errorf("ahead=%v: %d left", ahead, p.Remaining())
		}
		cut[i] = got
	}
	if cut[0] != cut[1] || len(cut[0]) == 0 || len(cut[0]) >= len(want) {
		t.Errorf("cut by the budget: %d and %d bytes of tokens, of %d", len(cut[0]), len(cut[1]), len(want))
	}
}

// Closing a part read ahead before its end stops the goroutine: Close
// returns once it has ended (its done channel is closed). The race
// detector watches the channels (CI runs the tests with -race). The
// number of goroutines is not compared: a goroutine that has ended may be
// counted a moment longer, and other tests' may come and go.
func TestCloseAhead(t *testing.T) {
	data := zipOf(t, zm{name: "big.xml", body: bigPart()})
	p := open(t, data, noLimits)
	ended := func(rc io.ReadCloser) bool {
		select {
		case <-rc.(*chunks).done:
			return true
		default:
			return false
		}
	}
	for i := range 21 {
		rc, err := p.Chunks("big.xml", true)
		if err != nil {
			t.Fatal(err)
		}
		if i < 20 { // the last is closed without a read at all
			buf := make([]byte, 100)
			if _, err := rc.Read(buf); err != nil {
				t.Fatal(err)
			}
		}
		if err := rc.Close(); err != nil {
			t.Fatal(err)
		}
		if !ended(rc) {
			t.Fatalf("%d: the read-ahead goes on after Close", i)
		}
	}
	if _, err := p.Chunks("missing.xml", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing part: %v", err)
	}
}

// Budget and Restore: a stretch read again finds the limit where it found
// it the first time.
func TestBudgetRestore(t *testing.T) {
	data := zipOf(t, zm{name: "a.xml", body: strings.Repeat("x", 1000)})
	p := open(t, data, Limits{MaxDecodedBytes: 1500})
	mark := p.Budget()
	readPart(t, p, "a.xml")
	if p.Budget() != mark-1000 {
		t.Fatalf("budget %d after 1000 of %d", p.Budget(), mark)
	}
	p.Restore(mark)
	if p.Budget() != mark {
		t.Errorf("restored to %d, want %d", p.Budget(), mark)
	}
	readPart(t, p, "a.xml") // fits again
}
