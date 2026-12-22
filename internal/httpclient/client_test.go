package httpclient

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lsg551/matricula-online/internal/config"
)

// newUAServer starts a server that reports the User-Agent of every request on
// the returned channel.
func newUAServer(t *testing.T) (*httptest.Server, <-chan string) {
	t.Helper()
	ch := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ch <- r.UserAgent()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, ch
}

// TestNew_userAgentDefault checks that requests identify themselves as
// "matricula-online/<version>" by default.
func TestNew_userAgentDefault(t *testing.T) {
	t.Parallel()

	srv, ua := newUAServer(t)
	client := New(slog.New(slog.DiscardHandler))

	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	_ = resp.Body.Close()

	want := "matricula-online/" + config.Version
	if got := <-ua; got != want {
		t.Errorf("User-Agent = %q, want %q", got, want)
	}
}

// TestNew_userAgentEnvOverride checks that MATRICULA_USER_AGENT overrides the
// default User-Agent.
//
//nolint:paralleltest // t.Setenv modifies process-wide state
func TestNew_userAgentEnvOverride(t *testing.T) {
	const custom = "custom-agent/9.9"
	t.Setenv(userAgentEnv, custom)

	srv, ua := newUAServer(t)
	client := New(slog.New(slog.DiscardHandler))

	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	_ = resp.Body.Close()

	if got := <-ua; got != custom {
		t.Errorf("User-Agent = %q, want %q", got, custom)
	}
}
