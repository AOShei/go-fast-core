//go:build !race

package limittest

// Race reports whether the race detector is on: runs take longer under it.
const Race = false
