package order

import "testing"

// Reading order: from the top down, left to right among shapes that
// start beside each other, what is off the page after what is on it.
func TestSort(t *testing.T) {
	at := func(x0, y0, x1, y1 float64, rank uint8, n int) Item {
		return Item{Box: Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}, Rank: rank, First: n}
	}
	items := []Item{
		at(400, 300, 600, 340, On, 6),
		at(0, 0, 0, 0, Unplaced, 8),
		at(400, 100, 600, 280, On, 3), // a tall right column beside two boxes on the left
		at(50, 110, 250, 150, On, 2),
		at(50, 200, 250, 240, On, 4),
		at(-300, 50, -100, 90, Off, 7),
		at(50, 10, 650, 60, On, 1),
		at(50, 305, 250, 345, On, 5),
		at(0, 0, 0, 0, Unplaced, 9),
	}
	Sort(items)
	for i, it := range items {
		if it.First != i+1 {
			var got []int
			for _, it := range items {
				got = append(got, it.First)
			}
			t.Fatalf("order: %v", got)
		}
	}
}

// Rank: a box not known is unplaced; one wholly outside a page of known
// size is off it, touching an edge from outside included; on a page of
// unknown size every known box is on it.
func TestRank(t *testing.T) {
	box := func(x0, y0, x1, y1 float64) Rect { return Rect{X0: x0, Y0: y0, X1: x1, Y1: y1} }
	for _, c := range []struct {
		box   Rect
		boxed bool
		w, h  float64
		want  uint8
	}{
		{box(10, 10, 20, 20), false, 100, 100, Unplaced},
		{box(10, 10, 20, 20), true, 100, 100, On},
		{box(-10, 10, 5, 20), true, 100, 100, On}, // partly on the page
		{box(-10, 10, 0, 20), true, 100, 100, Off},
		{box(10, -10, 20, 0), true, 100, 100, Off},
		{box(100, 10, 120, 20), true, 100, 100, Off},
		{box(10, 100, 20, 120), true, 100, 100, Off},
		{box(-10, -10, -5, -5), true, 0, 0, On}, // the page's size is not known
		{box(-10, -10, -5, -5), true, 100, 0, On},
	} {
		if got := Rank(c.box, c.boxed, c.w, c.h); got != c.want {
			t.Errorf("Rank(%+v, %v, %v, %v) = %d, want %d", c.box, c.boxed, c.w, c.h, got, c.want)
		}
	}
}

// Items whose place is not known keep the order they are stored in, and
// so do items of the same place.
func TestSortStable(t *testing.T) {
	items := []Item{
		{Rank: Unplaced, First: 3},
		{Box: Rect{0, 0, 10, 10}, Rank: On, First: 1},
		{Rank: Unplaced, First: 4},
		{Box: Rect{0, 0, 10, 10}, Rank: On, First: 2},
	}
	Sort(items)
	for i, it := range items {
		if it.First != i+1 {
			t.Fatalf("order: %+v", items)
		}
	}
}
