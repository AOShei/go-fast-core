//go:build blocktextcheck

package blocktext

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Under blocktextcheck, AppendClean refuses text that is not clean.
func TestAppendCleanChecks(t *testing.T) {
	for _, s := range []string{"a\rb", "a\x01", "\xff", "a" + string(rune(0x2028))} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("AppendClean(%q) did not panic", s)
				}
			}()
			var b Builder
			b.AppendClean([]byte(s))
		}()
	}
	b := Builder{Flags: clean.Ligatures}
	defer func() {
		if recover() == nil {
			t.Error("AppendClean of a ligature with clean.Ligatures did not panic")
		}
	}()
	b.AppendClean([]byte(string(rune(0xFB01))))
}
