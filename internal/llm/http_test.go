package llm

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientGivesUpOnAStalledConnection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // accepts, but never answers
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	start := time.Now()
	resp, err := newHTTPClient(100 * time.Millisecond).Get("https://" + ln.Addr().String())
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("no error")
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Errorf("err = %v, want a timeout", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("gave up after %v", d)
	}
}

// Slow models can take minutes: the timeout is for the connection only.
func TestHTTPClientWaitsForASlowAnswer(t *testing.T) {
	const timeout = 200 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		time.Sleep(3 * timeout)
	}))
	defer srv.Close()

	resp, err := newHTTPClient(timeout).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}
