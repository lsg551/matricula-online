package matricula

import (
	"net/url"
	"testing"
)

// mustParseURL is a helper fixture that parses a URL string
// and panics if it fails.
func mustParseURL(t *testing.T, s string) URL {
	t.Helper()
	u, err := NewURL(s)
	if err != nil {
		panic(err)
	}
	return u
}

// eqParams checks whether two url.Values are equal.
func eqParams(t *testing.T, a, b url.Values) bool {
	t.Helper()

	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		if len(va) != len(vb) {
			return false
		}
		for i := range va {
			if va[i] != vb[i] {
				return false
			}
		}
	}
	return true
}
