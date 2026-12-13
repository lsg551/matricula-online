package httpclient

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// statusRecorder collects the retry status updates a client reports.
type statusRecorder struct {
	mu     sync.Mutex
	status []RetryStatus
}

func (r *statusRecorder) record(st RetryStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = append(r.status, st)
}

func (r *statusRecorder) get() []RetryStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]RetryStatus(nil), r.status...)
}

// newTestClient returns a client with tiny retry waits so tests stay fast.
func newTestClient(rec *statusRecorder) *http.Client {
	return New(
		slog.New(slog.DiscardHandler),
		WithRetryStatus(rec.record),
		WithRetryBackoff(2, time.Millisecond, 2*time.Millisecond),
	)
}

// TestNew_retryStatus checks that retries are reported while they are
// pending and cleared once the request finishes.
func TestNew_retryStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		want   RetryReason
	}{
		{name: "server error", status: http.StatusInternalServerError, want: RetryReasonServerError},
		{name: "rate limited", status: http.StatusForbidden, want: RetryReasonRateLimited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				if calls < 2 {
					http.Error(w, "boom", tt.status)
					return
				}
				_, _ = fmt.Fprint(w, "ok")
			}))
			t.Cleanup(srv.Close)

			rec := &statusRecorder{}
			resp, err := newTestClient(rec).Get(srv.URL)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			resp.Body.Close()

			status := rec.get()
			if len(status) < 2 {
				t.Fatalf("status updates = %v, want a retry notice and a clear", status)
			}
			if first := status[0]; first.Active != 1 || first.Reason != tt.want {
				t.Errorf("first status = %+v, want Active 1, Reason %v", first, tt.want)
			}
			if last := status[len(status)-1]; last.Active != 0 {
				t.Errorf("last status = %+v, want it cleared", last)
			}
		})
	}
}

// TestNew_noRetryNoStatus checks that a successful request reports
// nothing.
func TestNew_noRetryNoStatus(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "ok")
	}))
	t.Cleanup(srv.Close)

	rec := &statusRecorder{}
	resp, err := newTestClient(rec).Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	resp.Body.Close()

	if status := rec.get(); len(status) != 0 {
		t.Errorf("status updates = %v, want none", status)
	}
}

// TestNew_retryStatusAfterRedirect is a regression test: the retry
// decision is keyed by the response URL, which differs from the request URL
// after a redirect. The entry must still be cleared, or the status would show
// "retrying" forever.
func TestNew_retryStatusAfterRedirect(t *testing.T) {
	t.Parallel()

	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(w, r, "/b", http.StatusFound)
			return
		}
		hits++
		if hits < 2 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, "ok")
	}))
	t.Cleanup(srv.Close)

	rec := &statusRecorder{}
	resp, err := newTestClient(rec).Get(srv.URL + "/a")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	resp.Body.Close()

	status := rec.get()
	if len(status) == 0 {
		t.Fatal("no status reported, want a retry notice")
	}
	if first := status[0]; first.Active == 0 {
		t.Errorf("first status = %+v, want a retry notice", first)
	}
	if last := status[len(status)-1]; last.Active != 0 {
		t.Errorf("last status = %+v, want it cleared (redirect key mismatch?)", last)
	}
}

func TestRetryTracker_status(t *testing.T) {
	t.Parallel()

	rec := &statusRecorder{}
	tr := &retryTracker{notify: rec.record}

	// two distinct requests entering the retrying state are counted, and the
	// count is reported because it changed
	tr.start(1, RetryReasonRateLimited)
	tr.start(2, RetryReasonRateLimited)

	got := rec.get()
	if len(got) != 2 {
		t.Fatalf("status = %v, want two updates (enter, count change)", got)
	}
	if first := got[0]; first.Active != 1 || first.Reason != RetryReasonRateLimited {
		t.Errorf("first status = %+v, want Active 1, rate limited", first)
	}
	if second := got[1]; second.Active != 2 || second.Reason != RetryReasonRateLimited {
		t.Errorf("second status = %+v, want Active 2, rate limited", second)
	}

	// one finishing is reported, the other keeps the status alive
	tr.done(1)
	got = rec.get()
	if last := got[len(got)-1]; last.Active != 1 {
		t.Errorf("status after one finished = %+v, want Active 1", last)
	}

	// the last one finishing clears the status
	tr.done(2)
	got = rec.get()
	if last := got[len(got)-1]; last.Active != 0 {
		t.Errorf("last status = %+v, want it cleared", last)
	}

	// retrying the same request again must not report another transition
	tr.start(3, RetryReasonRateLimited)
	before := len(rec.get())
	tr.start(3, RetryReasonRateLimited)
	if after := len(rec.get()); after != before {
		t.Errorf("repeated retry published %v, want no change", rec.get()[before:])
	}

	// a new reason is reported even while the count stays the same
	tr.start(4, RetryReasonTransport)
	got = rec.get()
	if last := got[len(got)-1]; last.Reason != RetryReasonTransport || last.Active != 2 {
		t.Errorf("last status = %+v, want Active 2, request failed", last)
	}
}

func TestRetryReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		resp *http.Response
		err  error
		want RetryReason
	}{
		{name: "forbidden is rate limiting", resp: &http.Response{StatusCode: http.StatusForbidden}, want: RetryReasonRateLimited},
		{name: "too many requests is rate limiting", resp: &http.Response{StatusCode: http.StatusTooManyRequests}, want: RetryReasonRateLimited},
		{name: "5xx is a server error", resp: &http.Response{StatusCode: http.StatusBadGateway}, want: RetryReasonServerError},
		{name: "transport error", err: fmt.Errorf("connection reset"), want: RetryReasonTransport},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := retryReason(tt.resp, tt.err); got != tt.want {
				t.Errorf("retryReason() = %v, want %v", got, tt.want)
			}
		})
	}
}
