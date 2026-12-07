// Package replay serves recorded upstream HTTP responses ("cassettes") to
// tests, so packages that talk to Matricula Online can be exercised end to end
// without touching the network.
//
// Cassettes live in testdata/cassettes.json and are matched by request path
// and query; a request without a matching cassette gets a 404. Bodies are read
// from testdata/ and are embedded, so a test never depends on the working
// directory. Use [Update] and [UpdateImages] to refresh bodies from upstream.
package replay

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"sync"
	"testing"
)

//go:embed testdata
var testdata embed.FS

// Cassette is a single recorded HTTP response. An empty Method matches any
// method; an empty Status means 200. If BodyFile is set, the response body is
// read from testdata/BodyFile and Content-Length is derived from it.
type Cassette struct {
	URL         string            `json:"url"`
	Method      string            `json:"method,omitempty"`
	Status      int               `json:"status,omitempty"`
	ContentType string            `json:"content_type,omitempty"`
	BodyFile    string            `json:"body_file,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

// cassettes parses testdata/cassettes.json.
func cassettes() ([]Cassette, error) {
	data, err := testdata.ReadFile("testdata/cassettes.json")
	if err != nil {
		return nil, fmt.Errorf("read cassettes: %w", err)
	}
	var cs []Cassette
	if err := json.Unmarshal(data, &cs); err != nil {
		return nil, fmt.Errorf("parse cassettes: %w", err)
	}
	return cs, nil
}

// matches reports whether the request maps to the cassette: same path, equal
// query parameter set, and (if set) the same method.
func (c Cassette) matches(r *http.Request) bool {
	if c.Method != "" && c.Method != r.Method {
		return false
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return false
	}
	if r.URL.Path != u.Path {
		return false
	}
	return reflect.DeepEqual(r.URL.Query(), u.Query())
}

// Server is an [httptest.Server] that replays the cassettes and records every
// incoming request.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	requests []string
}

// New starts a replay server and registers its cleanup.
func New(t testing.TB) *Server {
	t.Helper()

	cs, err := cassettes()
	if err != nil {
		t.Fatal(err)
	}

	s := &Server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.URL.String())
		s.mu.Unlock()

		for _, c := range cs {
			if c.matches(r) {
				serve(t, w, r, c)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

// Requests returns the URLs of all requests received so far, in arrival order.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

// serve writes the cassette response. The body is skipped for HEAD requests.
func serve(t testing.TB, w http.ResponseWriter, r *http.Request, c Cassette) {
	status := c.Status
	if status == 0 {
		status = http.StatusOK
	}
	for k, v := range c.Headers {
		w.Header().Set(k, v)
	}
	if c.ContentType != "" {
		w.Header().Set("Content-Type", c.ContentType)
	}

	if c.BodyFile == "" {
		if status >= 400 {
			http.Error(w, http.StatusText(status), status)
			return
		}
		w.WriteHeader(status)
		return
	}

	body, err := testdata.ReadFile("testdata/" + c.BodyFile)
	if err != nil {
		t.Errorf("replay: cassette %s: read body %s: %v", c.URL, c.BodyFile, err)
		http.Error(w, "missing cassette body", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

// Body returns the recorded response body for the given URL. It fails the test
// if no cassette with a body matches.
func Body(t testing.TB, target string) []byte {
	t.Helper()

	u, err := url.Parse(target)
	if err != nil {
		t.Fatalf("replay: parse %s: %v", target, err)
	}

	cs, err := cassettes()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.BodyFile == "" {
			continue
		}
		cu, err := url.Parse(c.URL)
		if err != nil || cu.Path != u.Path || !reflect.DeepEqual(cu.Query(), u.Query()) {
			continue
		}
		body, err := testdata.ReadFile("testdata/" + c.BodyFile)
		if err != nil {
			t.Fatalf("replay: read body %s: %v", c.BodyFile, err)
		}
		return body
	}
	t.Fatalf("replay: no cassette body for %s", target)
	return nil
}
