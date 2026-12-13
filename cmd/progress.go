package main

import (
	"fmt"
	"sync"

	"github.com/lsg551/matricula-online/internal/httpclient"
	"github.com/lsg551/matricula-online/internal/ui"
)

// progressSink forwards live status updates (e.g. retries) to the progress
// renderer of the register currently being processed.
type progressSink struct {
	mu sync.Mutex
	p  ui.Progress
}

func (s *progressSink) set(p ui.Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.p = p
}

func (s *progressSink) status(st httpclient.RetryStatus) {
	s.mu.Lock()
	p := s.p
	s.mu.Unlock()
	if p != nil {
		p.Status(retryStatusMessage(st))
	}
}

// retryStatusMessage renders a retry status as a single line, or "" when idle.
func retryStatusMessage(st httpclient.RetryStatus) string {
	switch st.Active {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("retrying (%s)", st.Reason)
	default:
		return fmt.Sprintf("retrying %d requests", st.Active)
	}
}
