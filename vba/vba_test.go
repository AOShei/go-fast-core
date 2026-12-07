package vba_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/vba"
	"github.com/go-fast-docs/go-fast-core/vba/vbatest"
)

// The example of [MS-OVBA] 3.2.1: a chunk with nothing to compress.
func TestDecompressExample(t *testing.T) {
	in := []byte{0x01, 0x19, 0xB0, 0x00, 0x61, 0x62, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x00, 0x69, 0x6A, 0x6B, 0x6C,
		0x6D, 0x6E, 0x6F, 0x70, 0x00, 0x71, 0x72, 0x73, 0x74, 0x75, 0x76, 0x2E}
	out, err := vba.Decompress(in, 1<<20)
	if err != nil || string(out) != "abcdefghijklmnopqrstuv." {
		t.Fatalf("got %q, %v", out, err)
	}
	if got := vbatest.VBACompress([]byte("abcdefghijklmnopqrstuv.")); !bytes.Equal(got, in) {
		t.Errorf("the test compressor gives % x", got)
	}
}

func TestDecompressRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	inputs := [][]byte{
		[]byte("#aaabcdefaaaaghijaaaabcdefaaaaghijaaaa"),
		bytes.Repeat([]byte("a"), 10000),
		[]byte(strings.Repeat("Sub Hello()\r\n    MsgBox \"Hello\"\r\nEnd Sub\r\n", 300)),
	}
	random := make([]byte, 9000) // does not compress: chunks stored as they are
	for i := range random {
		random[i] = byte(r.Uint32())
	}
	inputs = append(inputs, random)
	for _, in := range inputs {
		packed := vbatest.VBACompress(in)
		out, err := vba.Decompress(packed, 1<<20)
		if err != nil || !bytes.Equal(out, in) {
			t.Errorf("%d bytes: round trip gives %d bytes, %v", len(in), len(out), err)
		}
		// A limit cuts it short, and says so.
		if len(in) <= 100 {
			continue
		}
		out, err = vba.Decompress(packed, 100)
		if len(out) != 100 || err == nil || !bytes.Equal(out, in[:100]) {
			t.Errorf("%d bytes, limit 100: %d bytes, %v", len(in), len(out), err)
		}
	}
}

func TestDecompressDamage(t *testing.T) {
	good := vbatest.VBACompress([]byte(strings.Repeat("abcabcabc", 50)))
	for i := 0; i < len(good); i++ {
		for _, b := range []byte{0, 0xFF, good[i] ^ 0x10} {
			bad := append([]byte(nil), good...)
			bad[i] = b
			out, _ := vba.Decompress(bad, 1<<20)
			if len(out) > 4096*2 {
				t.Fatalf("byte %d: %d bytes from one chunk", i, len(out))
			}
		}
	}
	if _, err := vba.Decompress([]byte{2, 0, 0}, 100); err == nil {
		t.Error("a container that does not start with 1 is read")
	}
	// A copy token at the start of a chunk has nothing to copy.
	if _, err := vba.Decompress([]byte{1, 0x03, 0xB0, 0x01, 0x00, 0x00}, 100); err == nil {
		t.Error("a copy token with nothing before it is read")
	}
}

// read reads the project at the root of a compound file.
// read is ReadBytes: the project's storage at the root of the file.
func read(data []byte, limit int64) (*vba.Project, error) { return vba.ReadBytes(data, limit) }

func TestFileDamaged(t *testing.T) {
	data := vbatest.VBAProject(1252, vbatest.VBAModule{Name: "Module1", Code: "Sub A()\r\nEnd Sub\r\n"})
	p, err := read(data, 1<<20)
	if err != nil || p.FileDamaged != "" {
		t.Fatalf("whole file: %v, %q", err, p.FileDamaged)
	}
	data[28] = 0 // the byte order mark: the file is read, and its damage noted
	p, err = read(data, 1<<20)
	if err != nil || p.FileDamaged == "" || len(p.Modules) != 1 || p.Modules[0].Code != "Sub A()\nEnd Sub\n" {
		t.Fatalf("damaged file: %v, %+v", err, p)
	}
}

// A project that names UTF-16 as its code page is not read in pairs:
// its source is bytes, the ASCII kept and the rest U+FFFD and counted.
func TestUTF16CodePageIsNotDecoded(t *testing.T) {
	for _, cp := range []int{1200, 1201} {
		data := vbatest.VBAProject(cp, vbatest.VBAModule{Name: "M", Code: "Sub A()\r\n' \xe9\r\nEnd Sub\r\n"})
		p, err := read(data, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		if p.CodePage != cp || p.Undecoded != 1 || len(p.Modules) != 1 || p.Modules[0].Code != "Sub A()\n' \uFFFD\nEnd Sub\n" {
			t.Errorf("%d: %+v", cp, p)
		}
	}
}

// ReadBytes says the file was damaged even when its project cannot be
// read: the error comes with a Project holding FileDamaged.
func TestFileDamagedWithError(t *testing.T) {
	data := cfbtest.Compound(map[string][]byte{"x": []byte("y")})
	p, err := read(data, 100)
	if !errors.Is(err, vba.ErrNotProject) || p == nil || p.FileDamaged != "" {
		t.Fatalf("whole file: %v, %+v", err, p)
	}
	data[28] = 0 // the byte order mark: the file is read, and its damage noted
	p, err = read(data, 100)
	if !errors.Is(err, vba.ErrNotProject) || p == nil || p.FileDamaged == "" || len(p.Modules) != 0 {
		t.Fatalf("damaged file: %v, %+v", err, p)
	}
	if p, err := read([]byte("not a compound file"), 100); err == nil || p != nil {
		t.Errorf("not a compound file: %v, %+v", err, p)
	}
}

func TestProject(t *testing.T) {
	data := vbatest.VBAProject(1252,
		vbatest.VBAModule{Name: "Module1", Code: "Attribute VB_Name = \"Module1\"\r\nSub Hello()\r\n    MsgBox \"Caf\xe9 \x80\"\r\nEnd Sub\r\n"},
		vbatest.VBAModule{Name: "ThisWorkbook", Code: strings.Repeat("' a comment that repeats\r\n", 400)},
	)
	p, err := read(data, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if p.CodePage != 1252 || p.Damaged || p.Cut || p.Undecoded != 0 || len(p.Modules) != 2 {
		t.Fatalf("%+v", p)
	}
	if m := p.Modules[0]; m.Name != "Module1" || m.Code != "Attribute VB_Name = \"Module1\"\nSub Hello()\n    MsgBox \"Café €\"\nEnd Sub\n" {
		t.Errorf("%+v", m)
	}
	if m := p.Modules[1]; m.Name != "ThisWorkbook" || m.Code != strings.Repeat("' a comment that repeats\n", 400) {
		t.Errorf("%s: %d bytes", m.Name, len(m.Code))
	}
	// The limit is on all modules together.
	p, err = read(data, 200)
	if err != nil || !p.Cut || len(p.Modules) != 2 || len(p.Modules[0].Code)+len(p.Modules[1].Code) > 200 {
		t.Errorf("limit 200: %+v, %v", p, err)
	}
	// Other code pages: Cyrillic, and Chinese in two bytes a character.
	p, err = read(vbatest.VBAProject(1251, vbatest.VBAModule{Name: "M", Code: "' \xcf\xf0\xe8\xe2\xe5\xf2\r\n"}), 1<<20)
	if err != nil || p.Undecoded != 0 || p.Modules[0].Code != "' Привет\n" {
		t.Errorf("1251: %+v, %v", p, err)
	}
	p, err = read(vbatest.VBAProject(936, vbatest.VBAModule{Name: "M", Code: "' \xc4\xe3\xba\xc3\r\n"}), 1<<20)
	if err != nil || p.Undecoded != 0 || p.Modules[0].Code != "' 你好\n" {
		t.Errorf("936: %+v, %v", p, err)
	}
	// A code page with no table: what is not ASCII is U+FFFD.
	p, err = read(vbatest.VBAProject(1361, vbatest.VBAModule{Name: "M", Code: "' \xcf\xf0\r\n"}), 1<<20)
	if err != nil || p.Undecoded != 2 || p.Modules[0].Code != "' \uFFFD\uFFFD\n" {
		t.Errorf("1361: %+v, %v", p, err)
	}
	if _, err := read(cfbtest.Compound(map[string][]byte{"x": []byte("y")}), 100); !errors.Is(err, vba.ErrNotProject) {
		t.Errorf("no project: %v", err)
	}
}

func FuzzProject(f *testing.F) {
	f.Add(vbatest.VBAProject(1252, vbatest.VBAModule{Name: "Module1", Code: "Sub A()\r\nEnd Sub\r\n"}))
	f.Add(vbatest.VBACompress([]byte("#aaabcdefaaaaghijaaaabcdefaaaaghijaaaa")))
	f.Fuzz(func(t *testing.T, data []byte) {
		if p, err := read(data, 1<<16); err == nil {
			n := 0
			for _, m := range p.Modules {
				n += len(m.Code)
			}
			// Decoding can make bytes longer: U+FFFD is three.
			if n > 3*(1<<16) {
				t.Fatalf("%d bytes of code from a limit of %d", n, 1<<16)
			}
		}
		vba.Decompress(data, 1<<16)
	})
}
