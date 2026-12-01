package gofastcore

import "testing"

func TestUnreadContentMessage(t *testing.T) {
	box := Unread{One: "text box drawn on a chart", Many: "text boxes drawn on a chart"}
	eq := Unread{One: "equation", Many: "equations"}
	sound := Unread{One: "sound", Many: "sounds"}
	with := func(u Unread, n int) Unread { u.N = n; return u }
	for _, c := range []struct {
		name  string
		items []Unread
		want  string
	}{
		{"nothing", nil, ""},
		{"none counted", []Unread{with(eq, 0), with(sound, -1)}, ""},
		{"one", []Unread{with(eq, 1)}, "1 equation"},
		{"many", []Unread{with(eq, 3)}, "3 equations"},
		{"most numerous first", []Unread{with(eq, 1), with(box, 2)}, "2 text boxes drawn on a chart, 1 equation"},
		{"same number by name", []Unread{with(sound, 2), with(eq, 2), with(box, 2)}, "2 equations, 2 sounds, 2 text boxes drawn on a chart"},
		{"numbers compared as numbers", []Unread{with(eq, 2), with(sound, 10)}, "10 sounds, 2 equations"},
		{"same kind added", []Unread{with(eq, 1), with(sound, 1), with(eq, 1)}, "2 equations, 1 sound"},
		{"no plural given", []Unread{{N: 2, One: "MathML"}}, "2 MathML"},
		{"plural from a later entry", []Unread{{N: 1, One: "sound"}, with(sound, 1)}, "2 sounds"},
	} {
		in := append([]Unread(nil), c.items...)
		if got := UnreadContentMessage(c.items); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		for i := range in {
			if in[i] != c.items[i] {
				t.Errorf("%s: the items given were changed", c.name)
			}
		}
	}
	// The order the items come in does not matter.
	a := UnreadContentMessage([]Unread{with(sound, 1), with(eq, 1), with(box, 3)})
	b := UnreadContentMessage([]Unread{with(box, 3), with(eq, 1), with(sound, 1)})
	if a != b || a != "3 text boxes drawn on a chart, 1 equation, 1 sound" {
		t.Errorf("order: %q and %q", a, b)
	}
}
