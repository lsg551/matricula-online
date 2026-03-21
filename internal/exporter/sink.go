package exporter

import (
	"fmt"
	"io"
	"sync"
)

type Sink interface {
	io.WriteCloser
	Export(any) error

	// Exporter gives access to the internal [Exporter].
	Exporter() Exporter
}

type sink struct {
	w   io.WriteCloser
	exp Exporter
	mu  sync.Mutex
}

func NewSink(w io.WriteCloser, e Exporter) (*sink, error) {
	if w == nil {
		return nil, fmt.Errorf("nil writer")
	}
	if e == nil {
		return nil, fmt.Errorf("nil exporter")
	}
	return &sink{w: w, exp: e}, nil
}

func (s *sink) Export(data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exp.Export(s.w, data)
}

func (s *sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func (s *sink) Close() error { return s.w.Close() }

func (s *sink) Exporter() Exporter { return s.exp }
