package xmlscan

import "testing"

// Attr, AttrURI and AttrAny compare the length and the first byte of a
// name before the rest: names that share a first byte, or a length, or
// are prefixes of one another, are still told apart.
func TestAttrLookupNames(t *testing.T) {
	s := NewBytes([]byte(`<a x="1" xy="2" xmlns:p="urn:p" p:x="3" yx="4" xz="5" p:y="6"/>`), nil)
	if s.Next() != Start {
		t.Fatal(s.Err())
	}
	p := s.spaceOf(s.resolveBind([]byte("p"), false))
	for _, c := range []struct {
		space Space
		local string
		want  string
		ok    bool
	}{
		{NoSpace, "x", "1", true}, {NoSpace, "xy", "2", true}, {NoSpace, "xz", "5", true},
		{NoSpace, "yx", "4", true}, {NoSpace, "y", "", false}, {NoSpace, "xyz", "", false},
		{NoSpace, "", "", false}, {p, "x", "3", true}, {p, "y", "6", true}, {p, "xy", "", false},
	} {
		v, ok := s.Attr(c.space, c.local)
		if ok != c.ok || string(v) != c.want {
			t.Errorf("Attr(%d, %q) = %q %v, want %q %v", c.space, c.local, v, ok, c.want, c.ok)
		}
	}
	if v, ok := s.AttrURI("urn:p", "x"); !ok || string(v) != "3" {
		t.Errorf("AttrURI: %q %v", v, ok)
	}
	if v, ok := s.AttrAny("y"); !ok || string(v) != "6" {
		t.Errorf("AttrAny: %q %v", v, ok)
	}
	if v, ok := s.AttrAny("x"); !ok || string(v) != "1" {
		t.Errorf("AttrAny first: %q %v", v, ok)
	}
}
