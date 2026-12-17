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

// TableExporter is implemented by exporters that write a header row followed
// by one row per value. ExportTable writes data as rows; header controls
// whether the header row is emitted, so a [Sink] can call it once per exported
// value and write the header only on the first call.
type TableExporter interface {
	ExportTable(w io.Writer, data any, header bool) error
}

type sink struct {
	w     io.WriteCloser
	exp   Exporter
	mu    sync.Mutex
	begun bool // whether the exporter has already written to w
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
	if te, ok := s.exp.(TableExporter); ok {
		if err := te.ExportTable(s.w, data, !s.begun); err != nil {
			return err
		}
		s.begun = true
		return nil
	}
	if err := s.exp.Export(s.w, data); err != nil {
		return err
	}
	s.begun = true
	return nil
}

func (s *sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.w.Write(p)
	if n > 0 {
		s.begun = true
	}
	return n, err
}

func (s *sink) Close() error { return s.w.Close() }

func (s *sink) Exporter() Exporter { return s.exp }
