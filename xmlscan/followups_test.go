package xmlscan

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// TestDoctypeCutAtTheTokenLimit: with Markup, a document type declaration
// that does not end in its first MaxTokenBytes bytes is cut there, a
// bound's cut, counted in Stats.DoctypesCut (Cuts, limit.exceeded), not in
// Repairs: the Doctype token holds those bytes, and the rest of the
// declaration is passed over to its end, not read as text. What follows
// it is read as it is without the limit, every way the input comes in.
func TestDoctypeCutAtTheTokenLimit(t *testing.T) {
	subset := `<!ENTITY a "` + strings.Repeat("x", 300) + `"> <!-- a ]> b --> <?p ]> ?> <!ATTLIST r a CDATA '>'>`
	for _, c := range []struct{ name, in string }{
		{"literal", `<!DOCTYPE r [` + subset + `]>` + "\n<r>t</r>"},
		{"comment", `<!DOCTYPE r [<!-- ` + strings.Repeat("y", 300) + ` ]> -->]><r>t</r>`},
		{"processing instruction", `<!DOCTYPE r [<?p ` + strings.Repeat("y", 300) + ` ]> ?>]><r>t</r>`},
		{"external identifier", `<!DOCTYPE r SYSTEM "` + strings.Repeat("z", 300) + `"><r>t</r>`},
		{"character cut", `<!DOCTYPE r [<!ENTITY a "` + strings.Repeat("é", 200) + `">]><r>t</r>`},
	} {
		for _, opts := range []Options{{Markup: true}, {Markup: true, Recover: true}} {
			plain := NewBytes([]byte(c.in), &opts)
			_, err := dump(plain)
			if err != nil || plain.Stats.Cuts() != 0 || plain.Stats.Malformed.Total() != 0 {
				t.Fatalf("%s, no limit: %v %+v", c.name, err, plain.Stats)
			}
			opts.MaxTokenBytes = 128
			eachWay(t, []byte(c.in), &opts, func(way string, s *Scanner) {
				var doctype []byte
				var got strings.Builder
				for k := s.Next(); k != EOF; k = s.Next() {
					switch k {
					case Doctype:
						doctype = append(doctype, s.Text()...)
					case Start:
						fmt.Fprintf(&got, "<%s>", s.Name())
					case End:
						fmt.Fprintf(&got, "</%s>", s.Name())
					case Text:
						got.Write(s.Text())
					}
				}
				st := s.Stats
				if s.Err() != nil || got.String() != "\n<r>t</r>" && got.String() != "<r>t</r>" ||
					st.DoctypesCut != 1 || st.Cuts() != 1 || st.Repairs != 0 || st.InvalidUTF8 != 0 || st.Malformed.Total() != 0 {
					t.Errorf("%s, %+v, %s: %v %q %+v", c.name, opts.Recover, way, s.Err(), got.String(), st)
				}
				if n := len(c.in[len("<!DOCTYPE"):128]); len(doctype) < n-3 || len(doctype) > n || !strings.HasPrefix(c.in[len("<!DOCTYPE"):], string(doctype)) {
					t.Errorf("%s, %s: Doctype of %d bytes, want the first %d or up to 3 fewer", c.name, way, len(doctype), n)
				}
			})
		}
	}
	if m := (&Stats{DoctypesCut: 2}).CutMessage(); m != "bounds of the XML scanner reached: 2 document type declarations cut to the token limit" {
		t.Errorf("CutMessage: %q", m)
	}
}

// TestEndTagNames: an end tag's name is counted in RuleName as a start
// tag's is, where it holds a character a name may not hold: the end tag
// of such an element (matched in endTag), one with white space after its
// name, one that closes nothing (Recover), one inside an element read as
// part of its ancestor (FlattenDeep), and one of a name longer than
// MaxNameKept, whose bytes past those kept are looked at.
func TestEndTagNames(t *testing.T) {
	long := strings.Repeat("n", MaxNameKept+10)
	for _, c := range []struct {
		name, in string
		opts     Options
		want     int
	}{
		{"fine", `<r><a-b.c></a-b.c><é/></r>`, Options{}, 0},
		{"compared in place", `<r><a$b></a$b></r>`, Options{}, 2},
		{"beyond ASCII", "<r><a\u00d7b></a\u00d7b></r>", Options{}, 2},
		{"white space after the name", `<r><a$b></a$b ></r>`, Options{}, 2},
		{"closes nothing", `<r></x$y></r>`, Options{Recover: true}, 1},
		{"read as part of its ancestor", `<r><a><b$></b$></a></r>`, Options{MaxDepth: 2, FlattenDeep: true}, 2},
		{"long name, fine", "<r><" + long + "></" + long + "></r>", Options{}, 0},
		{"long name, bad past the bytes kept", "<r><" + long + "$></" + long + "$></r>", Options{}, 2},
		{"long name, bad in the end tag only", "<r><" + long + "x></" + long + "$></r>", Options{Recover: true}, 1},
	} {
		eachWay(t, []byte(c.in), &c.opts, func(way string, s *Scanner) {
			_, err := dump(s)
			if err != nil || s.Stats.Malformed[RuleName] != c.want {
				t.Errorf("%s, %s: RuleName %d, want %d (%v)", c.name, way, s.Stats.Malformed[RuleName], c.want, err)
			}
		})
	}
}

// TestEndTagQNames: an end tag's name is counted in RuleQName as a start
// tag's is, where it is no qualified name: every tag is a place where the
// file writes the name. The end tag of such an element is matched in
// endTag, as for RuleName.
func TestEndTagQNames(t *testing.T) {
	long := strings.Repeat("n", MaxNameKept+10)
	for _, c := range []struct {
		name, in string
		opts     Options
		want     int
	}{
		{"fine", `<r xmlns:a="u"><a:b></a:b><a:c/></r>`, Options{}, 0},
		{"a second colon", `<r xmlns:a="u"><a:b:c></a:b:c></r>`, Options{}, 2},
		{"a colon at the end", `<r xmlns:a="u"><a:></a:></r>`, Options{}, 2},
		{"a colon at the start", `<r><:a></:a></r>`, Options{}, 2},
		{"a digit after the colon", `<r xmlns:a="u"><a:1></a:1></r>`, Options{}, 2},
		{"beyond ASCII after the colon", "<r xmlns:a=\"u\"><a:\u00b7></a:\u00b7></r>", Options{}, 2},
		{"white space after the name", `<r xmlns:a="u"><a:></a: ></r>`, Options{}, 2},
		{"closes nothing", `<r></a:></r>`, Options{Recover: true}, 1},
		{"read as part of its ancestor", `<r xmlns:a="u"><b><a:></a:></b></r>`, Options{MaxDepth: 2, FlattenDeep: true}, 2},
		{"long name", `<r xmlns:a="u"><a:` + long + `:></a:` + long + `:></r>`, Options{}, 2},
		{"empty-element tag", `<r xmlns:a="u"><a:/></r>`, Options{}, 1},
	} {
		eachWay(t, []byte(c.in), &c.opts, func(way string, s *Scanner) {
			_, err := dump(s)
			if err != nil || s.Stats.Malformed[RuleQName] != c.want {
				t.Errorf("%s, %s: RuleQName %d, want %d (%v)", c.name, way, s.Stats.Malformed[RuleQName], c.want, err)
			}
		})
	}
}

// TestReadTheSameEveryWay: what is read and counted does not depend on how
// the input comes in (FuzzMalformed checks it on any input).
//   - Without Recover, an unterminated comment or CDATA section is read
//     to the end before ErrSyntax, as it is in pieces: v0.6.1 counted the
//     characters of one in view whole as not read.
//   - MaxTokenBytes bounds input in memory as it bounds a reader's: v0.6.1
//     read a tag of any size from NewBytes.
//   - A construct that ends the input exactly at the token limit is not
//     larger than the limit, however the input comes in.
//   - A construct longer than the limit is cut there, counted, and the
//     scan reads on, the same however the input comes in: v0.6.2 ended
//     the scan with ErrTokenTooLarge (the cases "past the limit").
//   - Input converted from another encoding has its window bounded too,
//     and offsets that start where its decoding starts, so that they do
//     not depend on whether ASCII input in view whole is converted.
func TestReadTheSameEveryWay(t *testing.T) {
	for _, c := range []struct {
		name, in string
		opts     Options
	}{
		{"comment not terminated", "<r/><!-- \x01 \xC3 " + strings.Repeat("x", 5000), Options{}},
		{"comment not terminated, Markup", "<r/><!-- \x01 \xC3 " + strings.Repeat("x", 5000), Options{Markup: true}},
		{"CDATA not terminated", "<r><![CDATA[ \x01 \xC3 " + strings.Repeat("x", 5000), Options{}},
		{"tag past the limit", `<r a="` + strings.Repeat("x", 300) + `"/>`, Options{MaxTokenBytes: 128}},
		{"processing instruction past the limit", `<r><?p ` + strings.Repeat("x", 300) + `?></r>`, Options{MaxTokenBytes: 128}},
		{"reference past the limit", `<r>&#` + strings.Repeat("0", 300) + `65;</r>`, Options{MaxTokenBytes: 128}},
		{"tag to the end at the limit", `<r a="1" b="` + strings.Repeat("x", 128-14), Options{MaxTokenBytes: 128}},
		{"converted declaration past the limit", "\xFF\xFE" + utf16le(`<?xml version='1.0' encoding='UTF-16' standalone='yes'?><a/>`), Options{MaxTokenBytes: 48}},
		{"converted after a byte order mark", "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a\x05>", Options{MaxTokenBytes: 48, Spans: true}},
	} {
		whole := NewBytes([]byte(c.in), &c.opts)
		want, wantErr := dump(whole)
		ways := 0
		eachWay(t, []byte(c.in), &c.opts, func(way string, s *Scanner) {
			ways++
			got, err := dump(s)
			if got != want || fmt.Sprint(err) != fmt.Sprint(wantErr) || s.Stats != whole.Stats {
				t.Errorf("%s, %s:\n%.200s %v %+v\nwhole:\n%.200s %v %+v", c.name, way, got, err, s.Stats, want, wantErr, whole.Stats)
			}
		})
		s := New(bytes.NewReader([]byte(c.in)), &c.opts)
		if got, err := dump(s); got != want || fmt.Sprint(err) != fmt.Sprint(wantErr) || s.Stats != whole.Stats {
			t.Errorf("%s, a reader: %v %+v, whole: %v %+v", c.name, err, s.Stats, wantErr, whole.Stats)
		}
		if strings.Contains(c.name, "past the limit") {
			st := whole.Stats
			if wantErr != nil || st.TagsCut+st.PIsCut+st.RefsCut != 1 || !strings.HasSuffix(want, "</r>") && !strings.HasSuffix(want, "</a>") {
				t.Errorf("%s: %v %+v, want one cut and the scan read to the end:\n%s", c.name, wantErr, st, want)
			}
		}
	}
}

// TestUTF16OddByteAtTheEnd: at a clean end, an odd last byte of UTF-16 is
// part of the end, which cuts its code unit short: it is left out,
// counted in Repairs, and what it cuts short is not counted as breaking a
// rule, since the byte that would complete it could make any character.
func TestUTF16OddByteAtTheEnd(t *testing.T) {
	for _, c := range []struct {
		name, in, text string
		repairs        int
	}{
		{"character reference", "<r>&#6", "&#6", 3}, // the reference, the open element, the byte
		{"entity name", "<r>&amp", "&amp", 3},
		{"markup", "<r/><!-", "<!-", 2},
		{"comment", "<r/><!-- a --", "", 2},
		{"text", "<r>ab", "ab", 2},
	} {
		in := "\xFF\xFE" + utf16le(c.in) + ";"
		eachWay(t, []byte(in), &Options{Recover: true, Markup: true}, func(way string, s *Scanner) {
			var text []byte
			for k := s.Next(); k != EOF; k = s.Next() {
				if k == Text {
					text = append(text, s.Text()...)
				}
			}
			if s.Err() != nil || string(text) != c.text || s.Stats.Repairs != c.repairs || s.Stats.Malformed.Total() != 0 {
				t.Errorf("%s, %s: %v %q %+v", c.name, way, s.Err(), text, s.Stats)
			}
		})
	}
}
