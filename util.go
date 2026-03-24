package matricula

import (
	"io"
	"sync"
)

// releasingReadCloser wraps an [io.ReadCloser] and takes a release function that
// will be invoked after it has been closed by [releasingReadCloser.Close]. The
// function is ensured to be called exactly once.
type releasingReadCloser struct {
	body    io.ReadCloser
	release func()
	once    sync.Once
}

// newReleasingReadCloser creates a new [releasingReadCloser].
func newReleasingReadCloser(r io.ReadCloser, releaseFn func()) *releasingReadCloser {
	return &releasingReadCloser{
		body:    r,
		release: releaseFn,
	}
}

func (r *releasingReadCloser) Read(p []byte) (n int, err error) {
	return r.body.Read(p)
}

func (r *releasingReadCloser) Close() error {
	err := r.body.Close()
	r.once.Do(r.release)
	return err
}

// NOTE: Forward this method so that any [io.Copy] can make advantage of this.
// For example, on Linux it uses zero-copy techniques such as sendfile.
// See io.copyBuffer for details.

func (r *releasingReadCloser) WriteTo(w io.Writer) (n int64, err error) {
	if wt, ok := r.body.(io.WriterTo); ok {
		return wt.WriteTo(w)
	}
	return io.Copy(w, r.body)
}
