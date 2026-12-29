package llm

import (
	"net"
	"net/http"
	"time"
)

// connectTimeout bounds each of the two steps of one connection attempt: TCP
// connect (with the DNS lookup) and TLS handshake. The SDKs make up to three
// attempts, so an unreachable provider is reported after about 17 seconds.
const connectTimeout = 5 * time.Second

// HTTPClient is the client for all providers. They share it, so that open
// connections stay in use when the config is reloaded.
var HTTPClient = newHTTPClient(connectTimeout)

// newHTTPClient returns a client with Go's default settings, such as the proxy
// from the environment, but with its own connection timeout. There is no limit
// for the answer: a slow model can take minutes.
func newHTTPClient(timeout time.Duration) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = timeout
	return &http.Client{Transport: t}
}
