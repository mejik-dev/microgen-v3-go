package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// capturedRequest records one inbound HTTP request for assertions.
type capturedRequest struct {
	method   string
	path     string
	rawPath  string
	rawQuery string
	query    url.Values
	header   http.Header
	body     []byte
}

// newCaptureServer starts an httptest server that records every request on the
// returned channel and always replies with responseBody. When status is
// non-zero it is used as the response status; a non-empty body is served as
// application/json. Any extraHeaders are set on every response.
func newCaptureServer(t *testing.T, status int, responseBody string, extraHeaders ...map[string]string) (*httptest.Server, <-chan capturedRequest) {
	t.Helper()

	requests := make(chan capturedRequest, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		body, _ := io.ReadAll(r.Body)
		requests <- capturedRequest{
			method:   r.Method,
			path:     r.URL.Path,
			rawPath:  r.URL.EscapedPath(),
			rawQuery: r.URL.RawQuery,
			query:    r.URL.Query(),
			header:   r.Header.Clone(),
			body:     body,
		}

		for _, headers := range extraHeaders {
			for key, value := range headers {
				w.Header().Set(key, value)
			}
		}
		if responseBody != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = w.Write([]byte(responseBody))
	}))

	t.Cleanup(server.Close)
	return server, requests
}

// takeRequest blocks until a request has been recorded, failing the test after
// a short timeout.
func takeRequest(t *testing.T, requests <-chan capturedRequest) capturedRequest {
	t.Helper()
	select {
	case req := <-requests:
		return req
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for request")
		return capturedRequest{}
	}
}
