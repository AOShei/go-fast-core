package cfb

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// appendLower lowers as strings.ToLower does, capitals beyond ASCII and
// bytes that are not UTF-8 included.
func TestAppendLower(t *testing.T) {
	for _, s := range []string{"", "WordDocument", "__substg1.0_0037001F", "\x01CompObj", "already lower",
		string([]rune{0xC9, 'C', 'O', 'L', 0x130, 0x212A, 0x3A3, 0x1E9E}), "bad \xff\xfe byte", strings.Repeat("ABC", 100)} {
		if got := string(appendLower(nil, s)); got != strings.ToLower(s) {
			t.Errorf("%q: %q, want %q", s, got, strings.ToLower(s))
		}
	}
}

func FuzzAppendLower(f *testing.F) {
	f.Add("WordDocument")
	f.Add("\xc3\x89t\xff")
	f.Fuzz(func(t *testing.T, s string) {
		if got := string(appendLower([]byte("x"), s)); got != "x"+strings.ToLower(s) {
			t.Fatalf("%q: %q", s, got)
		}
	})
}

// Opening a file and finding its streams by name, in any case, makes no
// copy of each name: the index keys share one string, and a name looked
// up is lowered on the stack.
func TestFindAllocations(t *testing.T) {
	streams := map[string][]byte{}
	for i := range 200 {
		streams["__substg1.0_"+strings.ToUpper(string(rune('A'+i%26)))+"Stream"+strings.Repeat("X", i%5)+string(rune('0'+i%10))] = []byte("x")
	}
	streams["Storage/WordDocument"] = []byte("w")
	data := cfbtest.Compound(streams)
	f, err := Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !f.Has("storage", "WORDDOCUMENT") || !f.Has("Storage", "WordDocument") || f.Has("Storage", "Word") {
		t.Fatal("lookup by name in any case")
	}
	if n := testing.AllocsPerRun(50, func() { f.Has("STORAGE", "worddocument") }); n != 0 {
		t.Errorf("a lookup allocates %v times", n)
	}
}
