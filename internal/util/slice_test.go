package util

import "testing"

// TestDerefSlice tests the [DerefSlice] function.
func TestDerefSlice(t *testing.T) {
	t.Parallel()

	t.Run("empty input", func(t *testing.T) {
		t.Parallel()

		got := DerefSlice([]*int{})
		if len(got) != 0 {
			t.Fatalf("DerefSlice() got %v, want empty", got)
		}
	})

	t.Run("no nil entries", func(t *testing.T) {
		t.Parallel()

		a, b, c := 1, 2, 3
		got := DerefSlice([]*int{&a, &b, &c})
		if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
			t.Fatalf("DerefSlice() got %v, want [1, 2, 3]", got)
		}
	})

	t.Run("drops nil entries preserving order", func(t *testing.T) {
		t.Parallel()

		a, b, c := 1, 2, 3
		got := DerefSlice([]*int{&a, nil, &b, nil, &c})
		if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
			t.Fatalf("DerefSlice() got %v, want [1, 2, 3]", got)
		}
	})

	t.Run("all nil entries", func(t *testing.T) {
		t.Parallel()

		got := DerefSlice([]*int{nil, nil})
		if len(got) != 0 {
			t.Fatalf("DerefSlice() got %v, want empty", got)
		}
	})
}
