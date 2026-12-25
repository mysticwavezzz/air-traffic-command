// Package util holds what several packages need and the library lacks.
package util

import (
	"cmp"
	"maps"
	"slices"
)

// Keys returns the keys of a map in order, so that going through them always
// gives the same result.
func Keys[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }
