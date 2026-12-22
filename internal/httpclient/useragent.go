package httpclient

import (
	"net/http"
	"os"

	"github.com/lsg551/matricula-online/internal/config"
)

// userAgentEnv overrides the User-Agent sent with every request.
const userAgentEnv = "MATRICULA_USER_AGENT"

// defaultUserAgent returns the User-Agent for outgoing requests:
// "matricula-online/<version>", or the value of [userAgentEnv] when set.
func defaultUserAgent() string {
	if ua := os.Getenv(userAgentEnv); ua != "" {
		return ua
	}
	return "matricula-online/" + config.Version
}

// userAgentTransport sets the User-Agent header on outgoing requests that do
// not already carry one.
type userAgentTransport struct {
	next      http.RoundTripper
	userAgent string
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", t.userAgent)
	}
	return t.next.RoundTrip(req)
}
