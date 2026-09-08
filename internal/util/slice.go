package util

// DerefSlice converts a slice of pointers into a slice of their referenced
// values, dropping any nil entries in the process. The order of the elements
// is preserved.
//
// Example:
//
//	DerefSlice([]*int{&int{1}, nil, &int{2}})
//	[]int{1, 2}
func DerefSlice[T any](in []*T) []T {
	out := make([]T, 0, len(in))
	for _, v := range in {
		if v != nil {
			out = append(out, *v)
		}
	}
	return out
}
