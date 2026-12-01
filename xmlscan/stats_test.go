package xmlscan

import (
	"strings"
	"testing"
)

func TestStatsCuts(t *testing.T) {
	var none Stats
	none.Repairs, none.CharRefsReplaced, none.InvalidUTF8, none.Expanded = 3, 2, 1, 100
	if none.Cuts() != 0 || none.CutMessage() != "" {
		t.Errorf("repairs counted as cuts: %d %q", none.Cuts(), none.CutMessage())
	}
	st := Stats{AttrsCut: 3, ValuesCut: 1, NamesCut: 2, BindingsCut: 1, EntitiesCut: 4, Flattened: 1}
	if st.Cuts() != 12 {
		t.Errorf("Cuts = %d", st.Cuts())
	}
	want := "bounds of the XML scanner reached: 3 attributes past the most kept of one tag not read, 1 attribute value cut, " +
		"2 element names kept in part for their end tags, 1 namespace declaration not read, " +
		"4 entity references kept as written, not expanded, 1 element nested too deep read as part of its ancestor"
	if got := st.CutMessage(); got != want {
		t.Errorf("CutMessage:\n%s\nwant\n%s", got, want)
	}

	// A scan that passes MaxAttrs counts the cut, and the helper reports it.
	s := NewBytes([]byte(`<a x="1" y="2" z="3"/>`), &Options{MaxAttrs: 1})
	for s.Next() != EOF {
	}
	if s.Stats.AttrsCut != 2 || s.Stats.Cuts() != 2 || !strings.HasPrefix(s.Stats.CutMessage(), "bounds of the XML scanner reached: 2 attributes") {
		t.Errorf("MaxAttrs: %+v %q", s.Stats, s.Stats.CutMessage())
	}
}
