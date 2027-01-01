package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsg551/matricula-online/internal/httpclient"
)

// recordingProgress records the status updates a renderer receives. Add,
// Active and Close are irrelevant for the retry reporting tests.
type recordingProgress struct {
	mu       sync.Mutex
	statuses []string
}

func (r *recordingProgress) Add(int) {}

func (r *recordingProgress) SetTotal(int) {}

func (r *recordingProgress) Status(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses = append(r.statuses, msg)
}

func (r *recordingProgress) Active() bool { return true }

func (r *recordingProgress) Close() {}

func (r *recordingProgress) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.statuses...)
}

// Test_progressSink checks that status updates reach the active progress
// renderer and are dropped after the sink was cleared.
func Test_progressSink(t *testing.T) {
	t.Parallel()

	rec := &recordingProgress{}
	sink := &progressSink{}
	sink.set(rec)

	sink.status(httpclient.RetryStatus{Active: 1, Reason: httpclient.RetryReasonRateLimited})
	if got := rec.snapshot(); len(got) != 1 || got[0] != "retrying (rate limited)" {
		t.Fatalf("status = %v, want one 'retrying (rate limited)' update", got)
	}

	// after clearing, updates are dropped instead of reaching the old renderer
	sink.set(nil)
	sink.status(httpclient.RetryStatus{Active: 2, Reason: httpclient.RetryReasonServerError})
	if got := rec.snapshot(); len(got) != 1 {
		t.Errorf("statuses after clearing the sink = %v, want no new update", got)
	}
}

// Test_progressSink_retryStatusFromClient wires a real HTTP client the same way
// [get] does: retry observation points at the sink, which forwards to a
// renderer. It guards the client -> sink -> renderer path of the retry status.
func Test_progressSink_retryStatusFromClient(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			http.Error(w, "slow down", http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(srv.Close)

	rec := &recordingProgress{}
	sink := &progressSink{}
	sink.set(rec)

	client := httpclient.New(
		slog.New(slog.DiscardHandler),
		httpclient.WithRetryStatus(sink.status),
		httpclient.WithRetryBackoff(2, time.Millisecond, 2*time.Millisecond),
	)
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	resp.Body.Close()

	statuses := rec.snapshot()
	if len(statuses) < 2 {
		t.Fatalf("statuses = %v, want a retry notice and a clear", statuses)
	}
	if first := statuses[0]; first != "retrying (rate limited)" {
		t.Errorf("first status = %q, want %q", first, "retrying (rate limited)")
	}
	if last := statuses[len(statuses)-1]; last != "" {
		t.Errorf("last status = %q, want it cleared", last)
	}
}

// Test_retryStatusMessage checks the wording of the status line.
func Test_retryStatusMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		st   httpclient.RetryStatus
		want string
	}{
		{name: "idle", st: httpclient.RetryStatus{}, want: ""},
		{name: "rate limited", st: httpclient.RetryStatus{Active: 1, Reason: httpclient.RetryReasonRateLimited}, want: "retrying (rate limited)"},
		{name: "server error", st: httpclient.RetryStatus{Active: 1, Reason: httpclient.RetryReasonServerError}, want: "retrying (server error)"},
		{name: "several", st: httpclient.RetryStatus{Active: 3, Reason: httpclient.RetryReasonTransport}, want: "retrying 3 requests"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := retryStatusMessage(tt.st); got != tt.want {
				t.Errorf("retryStatusMessage() = %q, want %q", got, tt.want)
			}
		})
	}
}
