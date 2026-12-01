// Package order puts the shapes of a drawn page (a slide, a notes page, a
// Visio page) into the order a reader takes them in: from the top down,
// and from left to right among those that start beside each other.
//
// The same presentation saved as .ppt and as .pptx is read in the same
// order when go-fast-msbin and go-fast-ooxml both sort its shapes here.
//
// Moved from go-fast-ooxml's internal/order (commit bf374dc), with a
// rectangle of its own in place of go-fast-ooxml's dml.Rect; its
// behaviour is unchanged.
package order

import "slices"

// Rect is a shape's upright bounding box on the page: X0, Y0 its top left
// corner and X1, Y1 its bottom right, y growing downward, in any unit the
// page's size is given in.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Item is something to be put in reading order: a shape, or a top-level
// shape or group with everything in it.
type Item struct {
	Box        Rect
	Rank       uint8 // On, Off or Unplaced
	First, End int   // what it stands for: shapes of a unit, or blocks of a shape
}

// The ranks of an item: where it is, as far as order goes.
const (
	On       uint8 = iota // on the page
	Off                   // wholly outside the page
	Unplaced              // where it is is not known
)

// Rank says which of the three an item in the given box is, on a page of
// the given size (zero if not known). boxed says the box is known.
func Rank(box Rect, boxed bool, w, h float64) uint8 {
	switch {
	case !boxed:
		return Unplaced
	case w > 0 && h > 0 && (box.X1 <= 0 || box.Y1 <= 0 || box.X0 >= w || box.Y0 >= h):
		return Off
	}
	return On
}

// Sort sorts items into reading order: from the top down, and from left
// to right among those that start beside each other, which are those
// that start above the middle of the first of them. What lies outside the
// page comes after what is on it. Items whose place is not known come
// last, in the order they are stored.
func Sort(items []Item) {
	// slices.SortStableFunc sorts as sort.SliceStable did, with the same
	// algorithm, without reflection or an allocation. A comparison is
	// below zero exactly where the less function it replaced was true.
	slices.SortStableFunc(items, func(a, b Item) int {
		if a.Rank != b.Rank {
			return int(a.Rank) - int(b.Rank)
		}
		if a.Rank == Unplaced {
			return 0
		}
		if a.Box.Y0 != b.Box.Y0 {
			return before(a.Box.Y0, b.Box.Y0)
		}
		return before(a.Box.X0, b.Box.X0)
	})
	for i := 0; i < len(items) && items[i].Rank != Unplaced; {
		middle := (items[i].Box.Y0 + items[i].Box.Y1) / 2
		j := i + 1
		for j < len(items) && items[j].Rank == items[i].Rank && items[j].Box.Y0 < middle {
			j++
		}
		if j-i > 1 {
			slices.SortStableFunc(items[i:j], func(a, b Item) int { return before(a.Box.X0, b.Box.X0) })
		}
		i = j
	}
}

// before compares two coordinates as a < b did in the less functions:
// -1 when a < b, 1 when b < a, and 0 otherwise, a NaN included.
func before(a, b float64) int {
	switch {
	case a < b:
		return -1
	case b < a:
		return 1
	}
	return 0
}
