package charset

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// mapping reads a Unicode Consortium mapping file of a single-byte code
// page: byte to code point, every byte.
func mapping(t *testing.T, name string) [256]rune {
	t.Helper()
	f, err := os.Open("testdata/mappings/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var m [256]rune
	var seen [256]bool
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		b, err1 := strconv.ParseUint(strings.TrimPrefix(fields[0], "0x"), 16, 8)
		r, err2 := strconv.ParseUint(strings.TrimPrefix(fields[1], "0x"), 16, 32)
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: %q", name, sc.Text())
		}
		m[b], seen[b] = rune(r), true
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	for b, ok := range seen {
		if !ok {
			t.Fatalf("%s: byte 0x%02X not mapped", name, b)
		}
	}
	return m
}

// Every byte of code pages 437 and 850 decodes as the mapping file says,
// by every way in: Decode, Decoder.Byte, PageDecoder and DecodeCodePage.
func TestOEMTablesAgainstMappingFiles(t *testing.T) {
	for _, c := range []struct {
		file string
		cp   int
		enc  Encoding
	}{{"CP437.TXT", 437, IBM437}, {"CP850.TXT", 850, IBM850}} {
		m := mapping(t, c.file)
		var all [256]byte
		for b := range all {
			all[b] = byte(b)
		}
		var want strings.Builder
		for _, r := range m {
			want.WriteRune(r)
		}
		got, invalid := decodeAll(t, all[:], c.enc)
		if got != want.String() || invalid != 0 {
			for b, r := range m {
				if s, _ := decodeAll(t, []byte{byte(b)}, c.enc); s != string(r) {
					t.Errorf("%s 0x%02X: %q, want %U", c.file, b, s, r)
				}
			}
			t.Fatalf("%s: %d invalid", c.file, invalid)
		}
		var d Decoder
		d.Reset(c.enc)
		var p PageDecoder
		for b, r := range m {
			d.Byte(byte(b), func(got rune, ok bool) {
				if got != r || !ok {
					t.Errorf("%s Decoder.Byte 0x%02X: %U, want %U", c.file, b, got, r)
				}
			})
			p.Byte(c.cp, byte(b), func(got rune, ok bool) {
				if got != r || !ok {
					t.Errorf("%s PageDecoder 0x%02X: %U, want %U", c.file, b, got, r)
				}
			})
		}
		if s, n := DecodeCodePage(c.cp, all[:]); s != want.String() || n != 0 {
			t.Errorf("DecodeCodePage(%d): %d undecoded, or not the mapping file", c.cp, n)
		}
	}
}

// The labels and numbers that name the two code pages. None is a label of
// the Encoding Standard, which does not have them.
func TestOEMLabels(t *testing.T) {
	for label, want := range map[string]Encoding{
		"ibm437": IBM437, "IBM437": IBM437, "cp437": IBM437, "437": IBM437, "csPC8CodePage437": IBM437,
		"ibm850": IBM850, "IBM850": IBM850, "cp850": IBM850, " 850 ": IBM850, "csPC850Multilingual": IBM850,
	} {
		if e, ok := Lookup(label); !ok || e != want {
			t.Errorf("Lookup(%q) = %v %v, want %v", label, e, ok, want)
		}
	}
	for cp, want := range map[int]Encoding{437: IBM437, 850: IBM850} {
		if e, ok := CodePage(cp); !ok || e != want {
			t.Errorf("CodePage(%d) = %v %v", cp, e, ok)
		}
		if got := want.CodePage(); got != cp {
			t.Errorf("%v.CodePage() = %d", want, got)
		}
	}
	// A font's OEM character set (RTF's \fcharset254 and 255) is decoded.
	for cs, want := range map[int]Encoding{254: IBM437, 255: IBM850} {
		if e, ok := CodePage(ForCharset(cs)); !ok || e != want {
			t.Errorf("charset %d: %v %v", cs, e, ok)
		}
	}
	if IBM437.String() != "ibm437" || IBM850.String() != "ibm850" {
		t.Errorf("names %q %q", IBM437, IBM850)
	}
}

// A French sentence in code page 850, as DOS wrote it, reads back; and
// written back with the table it gives the same bytes.
func TestFrenchIn850(t *testing.T) {
	const text = "Élève à l'école, garçon"
	src := []byte("\x90l\x8ave \x85 l'\x82cole, gar\x87on")
	for _, enc := range []Encoding{IBM850, IBM437} { // the two agree on these letters
		if got, invalid := decodeAll(t, src, enc); got != text || invalid != 0 {
			t.Errorf("%v: %q, %d invalid", enc, got, invalid)
		}
	}
	back := map[rune]byte{}
	for i, r := range cp850 {
		back[rune(r)] = byte(0x80 + i)
	}
	var enc []byte
	for _, r := range text {
		if r < 0x80 {
			enc = append(enc, byte(r))
			continue
		}
		b, ok := back[r]
		if !ok {
			t.Fatalf("%U is not in code page 850", r)
		}
		enc = append(enc, b)
	}
	if string(enc) != string(src) {
		t.Errorf("written back: %q, want %q", enc, src)
	}
	// Where the two code pages differ: 850 has Latin letters where 437
	// has box drawing and Greek.
	if got, _ := decodeAll(t, []byte("\x9b\xd5\xe7"), IBM850); got != "øıþ" {
		t.Errorf("850: %q", got)
	}
	if got, _ := decodeAll(t, []byte("\x9b\xd5\xe7"), IBM437); got != "¢╒τ" {
		t.Errorf("437: %q", got)
	}
}
