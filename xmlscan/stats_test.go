package xmlscan

import (
	"reflect"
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

// TestStatsCutCounts: Cuts, AddCuts and MostCuts take in every count of
// Stats that is a cut, and no other: each int field named ...Cut or
// Flattened, DeepNamed or DeepBindings. A count added later and left out
// of them fails here.
func TestStatsCutCounts(t *testing.T) {
	var st Stats
	v := reflect.ValueOf(&st).Elem()
	cut := 0
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Type.Kind() != reflect.Int {
			continue
		}
		v.Field(i).SetInt(1)
		isCut := strings.HasSuffix(f.Name, "Cut") || f.Name == "Flattened" || f.Name == "DeepNamed" || f.Name == "DeepBindings"
		if isCut {
			cut++
		}
		if got := st.Cuts(); got != cut {
			t.Errorf("%s: Cuts = %d, want %d", f.Name, got, cut)
			cut = got
		}
	}
	if cut != len(st.cutCounts()) {
		t.Errorf("%d cut counts, cutCounts lists %d", cut, len(st.cutCounts()))
	}

	a := Stats{AttrsCut: 1, TagsCut: 4, RefsCut: 2, Repairs: 7}
	b := Stats{AttrsCut: 3, TagsCut: 1, PIsCut: 5, Repairs: 9, CharRefsReplaced: 1}
	sum, most := a, a
	sum.AddCuts(&b)
	most.MostCuts(&b)
	if want := (Stats{AttrsCut: 4, TagsCut: 5, PIsCut: 5, RefsCut: 2, Repairs: 7}); sum != want {
		t.Errorf("AddCuts: %+v, want %+v", sum, want)
	}
	if want := (Stats{AttrsCut: 3, TagsCut: 4, PIsCut: 5, RefsCut: 2, Repairs: 7}); most != want {
		t.Errorf("MostCuts: %+v, want %+v", most, want)
	}
}
