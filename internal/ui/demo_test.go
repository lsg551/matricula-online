//go:build demo

// Demo tests are excluded from normal runs. They render the real progress
// output to the terminal so it can be inspected by a human:
//
//	go test -count=1 -tags demo ./internal/ui -run TestDemoProgress -v

package ui

import (
	"os"
	"testing"
	"time"
)

// TestDemoProgress animates the interactive bar and shows how a retry status
// appears inline and is cleared again.
func TestDemoProgress(t *testing.T) {
	p := NewProgress(os.Stdout, ProgressOptions{
		Total:       24,
		Step:        1,
		Steps:       2,
		Label:       "/deutschland/dresden/chemnitz/02/",
		Enabled:     true,
		Interactive: true,
		Color:       true,
	})
	defer p.Close()

	step := func(n int, d time.Duration) {
		for range n {
			p.Add(1)
			time.Sleep(d)
		}
	}

	step(6, 120*time.Millisecond)

	// One request is being throttled by the server.
	p.Status("retrying (rate limited)")
	time.Sleep(2 * time.Second)

	step(4, 120*time.Millisecond)

	// Several requests are retrying at once.
	p.Status("retrying 3 requests")
	time.Sleep(1500 * time.Millisecond)

	// Everything recovered.
	p.Status("")
	step(14, 80*time.Millisecond)
}
