package httpclient

// NOTE: This file is only needed for observability / tracking retries.

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
)

// RetryReason classifies why a request is being retried.
type RetryReason int

const (
	// RetryReasonRateLimited means the server asked us to slow down. Matricula
	// Online uses 403 for this instead of 429.
	RetryReasonRateLimited RetryReason = iota
	// RetryReasonServerError means the server responded with a 5xx status.
	RetryReasonServerError
	// RetryReasonTransport means the request failed before a response was
	// received, e.g. because of a network problem.
	RetryReasonTransport
)

func (r RetryReason) String() string {
	switch r {
	case RetryReasonRateLimited:
		return "rate limited"
	case RetryReasonServerError:
		return "server error"
	case RetryReasonTransport:
		return "request failed"
	default:
		return "retrying"
	}
}

// RetryStatus describes the requests that are currently backing off before a
// retry. Active is zero when none are.
type RetryStatus struct {
	Active int         // number of requests currently backing off
	Reason RetryReason // reason of the most recent retry decision
}

// RetryStatusFunc receives retry status updates. It is only called when the
// status changes.
type RetryStatusFunc func(RetryStatus)

// retryID identifies one logical request across all of its attempts. Requests
// are identified by an id rather than by URL so that concurrent requests for
// the same URL (e.g. after a redirect) cannot clear each other's state.
type retryID uint64

// retryIDKey is the request context key carrying the [retryID].
type retryIDKey struct{}

// retryTracker aggregates the retry state of concurrent requests. It only
// reports transitions: entering or leaving the "retrying" state, a change of
// reason, and a change of the number of pending retries. It does not report
// every attempt, so a burst of parallel retries does not repaint per attempt.
type retryTracker struct {
	mu         sync.Mutex
	nextID     atomic.Uint64
	active     map[retryID]RetryReason // id -> reason
	lastReason RetryReason
	lastKey    struct {
		count  int
		reason RetryReason
	}
	notify RetryStatusFunc
}

// newID returns a new unique id for one logical request.
func (t *retryTracker) newID() retryID {
	return retryID(t.nextID.Add(1))
}

// start records that the request with the given id is about to back off for a
// retry.
func (t *retryTracker) start(id retryID, reason RetryReason) {
	t.mu.Lock()
	if t.active == nil {
		t.active = make(map[retryID]RetryReason)
	}
	t.active[id] = reason
	t.lastReason = reason
	status, changed := t.publishLocked()
	t.mu.Unlock()
	if changed && t.notify != nil {
		t.notify(status)
	}
}

// done records that the request with the given id has finished (successfully
// or not), which ends its retry sequence.
func (t *retryTracker) done(id retryID) {
	t.mu.Lock()
	delete(t.active, id)
	status, changed := t.publishLocked()
	t.mu.Unlock()
	if changed && t.notify != nil {
		t.notify(status)
	}
}

// publishLocked computes the status and reports whether the reported state
// changed. Only transitions are reported (see [retryTracker]).
func (t *retryTracker) publishLocked() (status RetryStatus, changed bool) {
	status = RetryStatus{Active: len(t.active), Reason: t.lastReason}

	key := struct {
		count  int
		reason RetryReason
	}{count: status.Active, reason: status.Reason}
	if key == t.lastKey {
		return status, false
	}
	t.lastKey = key
	return status, true
}

// retryReason classifies why a request is being retried.
func retryReason(resp *http.Response, err error) RetryReason {
	switch {
	case isRateLimited(resp):
		return RetryReasonRateLimited
	case resp != nil && resp.StatusCode >= http.StatusInternalServerError:
		return RetryReasonServerError
	default:
		return RetryReasonTransport
	}
}

// isRateLimited reports whether the response indicates rate limiting. Matricula
// Online uses 403 for this instead of 429.
func isRateLimited(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusTooManyRequests:
		return true
	default:
		return false
	}
}

// statusTransport owns the lifetime of a logical request (including all of its
// retry attempts) and reports when it is finished.
type statusTransport struct {
	next    http.RoundTripper
	tracker *retryTracker
}

func (t *statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Tag the request with an identity that the retrying client's CheckRetry
	// callback reads back from the request context. The retry attempts reuse
	// the same context, so one retry sequence maps to exactly one tracker
	// entry.
	id := t.tracker.newID()
	req = req.WithContext(context.WithValue(req.Context(), retryIDKey{}, id))

	resp, err := t.next.RoundTrip(req)
	t.tracker.done(id)
	return resp, err
}
