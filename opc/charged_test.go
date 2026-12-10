package opc

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// Charged is what the budget lost to a reading, for every kind of reader
// and closer that reads a part: read whole, stopped part of the way
// (inside a chunk) and stopped by the budget. Refund(Charged) puts the
// budget back as it was.
func TestCharged(t *testing.T) {
	big := bigPart()
	small := "<a>small part</a>"
	p := open(t, zipOf(t, zm{name: "big.xml", body: big}, zm{name: "small.xml", body: small}), noLimits)

	type opener struct {
		name string
		open func(part string) (io.Closer, io.Reader, *xmlscan.Scanner, error)
	}
	reader := func(f func(string) (io.ReadCloser, error)) func(string) (io.Closer, io.Reader, *xmlscan.Scanner, error) {
		return func(part string) (io.Closer, io.Reader, *xmlscan.Scanner, error) {
			rc, err := f(part)
			return rc, rc, nil, err
		}
	}
	scanner := func(f func(string, *xmlscan.Scanner) (io.Closer, error)) func(string) (io.Closer, io.Reader, *xmlscan.Scanner, error) {
		return func(part string) (io.Closer, io.Reader, *xmlscan.Scanner, error) {
			s := xmlscan.NewBytes(nil, nil)
			c, err := f(part, s)
			return c, nil, s, err
		}
	}
	var openers []opener
	openers = append(openers, opener{"Open", reader(p.Open)},
		opener{"Scan", scanner(func(n string, s *xmlscan.Scanner) (io.Closer, error) { return p.Scan(n, s, nil) })})
	for _, ahead := range []bool{false, true} {
		openers = append(openers,
			opener{fmt.Sprintf("OpenPart ahead=%v", ahead), reader(func(n string) (io.ReadCloser, error) { return p.OpenPart(n, ahead) })},
			opener{fmt.Sprintf("Chunks ahead=%v", ahead), reader(func(n string) (io.ReadCloser, error) { return p.Chunks(n, ahead) })},
			opener{fmt.Sprintf("ScanPart ahead=%v", ahead), scanner(func(n string, s *xmlscan.Scanner) (io.Closer, error) { return p.ScanPart(n, s, nil, ahead) })},
			opener{fmt.Sprintf("ScanChunks ahead=%v", ahead), scanner(func(n string, s *xmlscan.Scanner) (io.Closer, error) { return p.ScanChunks(n, s, nil, ahead) })})
	}

	const whole, stopped, overBudget = "whole", "stopped", "over the budget"
	for _, o := range openers {
		for _, part := range []string{"big.xml", "small.xml"} {
			for _, how := range []string{whole, stopped, overBudget} {
				budget := int64(1 << 40)
				if how == overBudget {
					budget = int64(len(big)) / 2
					if part == "small.xml" {
						budget = 5
					}
				}
				p.Restore(budget)
				c, r, s, err := o.open(part)
				if err != nil {
					t.Fatal(err)
				}
				var readErr error
				switch {
				case r != nil && how == stopped:
					_, readErr = io.ReadFull(r, make([]byte, 10))
				case r != nil:
					_, readErr = io.Copy(io.Discard, r)
				default:
					for n := 0; s.Next() != xmlscan.EOF && (how != stopped || n < 3); n++ {
					}
					readErr = s.Err()
				}
				if how == overBudget && !errors.Is(readErr, ErrBudget) {
					t.Errorf("%s %s %s: %v, want ErrBudget", o.name, part, how, readErr)
				} else if how != overBudget && readErr != nil {
					t.Errorf("%s %s %s: %v", o.name, part, how, readErr)
				}
				lost := budget - p.Budget()
				charged := Charged(c)
				if charged != lost || lost <= 0 {
					t.Errorf("%s %s %s: Charged %d, the budget lost %d", o.name, part, how, charged, lost)
				}
				if how == whole && charged != int64(len(big)) && charged != int64(len(small)) {
					t.Errorf("%s %s read whole: Charged %d", o.name, part, charged)
				}
				c.Close()
				if Charged(c) != charged {
					t.Errorf("%s %s %s: Charged after Close %d, before %d", o.name, part, how, Charged(c), charged)
				}
				p.Refund(charged)
				if p.Budget() != budget {
					t.Errorf("%s %s %s: refunded to %d, want %d", o.name, part, how, p.Budget(), budget)
				}
			}
		}
	}
	if n := Charged(io.NopCloser(nil)); n != 0 {
		t.Errorf("Charged of another closer: %d", n)
	}
}
