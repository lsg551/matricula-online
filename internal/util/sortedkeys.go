package util

import "sort"

// SortedKeys returns the sorted integer keys of the given map for
// deterministic iteration.
func SortedKeys[T any](m map[int]T) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
