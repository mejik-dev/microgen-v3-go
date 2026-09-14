package client

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestErrorParsesStringMessage(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusBadRequest, `{"message":"Bad request"}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]interface{}{"name": "x"})
	if err == nil {
		t.Fatal("expected an error")
	}

	if err.Kind != KindAPI {
		t.Errorf("expected KindAPI, got %d", err.Kind)
	}
	if err.Status != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", err.Status)
	}
	if err.Message != "Bad request" {
		t.Errorf("expected message 'Bad request', got %q", err.Message)
	}
}

func TestErrorDoesNotPanicOnNonStringMessage(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusUnauthorized, `{"message":{"code":401,"reason":"nope"}}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]interface{}{"name": "x"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if err.Message == "" {
		t.Error("expected a non-empty message derived from the object")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("expected status in error string, got %q", err.Error())
	}
}

func TestErrorDoesNotPanicOnNonJSONBody(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusBadGateway, `upstream exploded`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]interface{}{"name": "x"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if err.Message != "upstream exploded" {
		t.Errorf("expected raw body fallback, got %q", err.Message)
	}
}

func TestErrorDoesNotPanicOnEmptyBody(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusNoContent, "")

	q := NewQueryClient(server.URL, nil, 0)
	// 204 is not an error, so the request should succeed with nil data.
	if _, err := q.Create(map[string]interface{}{"name": "x"}); err != nil {
		t.Fatalf("unexpected error for 204: %v", err)
	}
}

func TestErrorIsMatchesKindAndStatus(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusForbidden, `{"message":"nope"}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]interface{}{"name": "x"})
	if err == nil {
		t.Fatal("expected an error")
	}

	if !errors.Is(err, &MicrogenError{Kind: KindAPI}) {
		t.Error("expected errors.Is to match KindAPI")
	}
	if !errors.Is(err, &MicrogenError{Kind: KindAPI, Status: http.StatusForbidden}) {
		t.Error("expected errors.Is to match status 403")
	}
	if errors.Is(err, &MicrogenError{Kind: KindAPI, Status: http.StatusNotFound}) {
		t.Error("did not expect a match for status 404")
	}
	if errors.Is(err, &MicrogenError{Kind: KindRequest}) {
		t.Error("did not expect a KindRequest match")
	}
}

func TestRequestError(t *testing.T) {
	httpClient := NewHTTPClient("http://127.0.0.1:1", nil, 500*time.Millisecond)

	_, err := httpClient.Get("", nil)
	if err == nil {
		t.Fatal("expected a request error")
	}
	if err.Kind != KindRequest {
		t.Errorf("expected KindRequest, got %d", err.Kind)
	}
}

func TestSerializationError(t *testing.T) {
	// A Find expects a JSON array; an object body must fail as serialization.
	server, _ := newCaptureServer(t, 200, `{"not":"an array"}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Find()
	if err == nil {
		t.Fatal("expected a serialization error")
	}
	if err.Kind != KindSerialization {
		t.Errorf("expected KindSerialization, got %d", err.Kind)
	}
}

func TestErrorConstructors(t *testing.T) {
	if got := apiError(400, "Bad Request", "body").Error(); !strings.Contains(got, "400") {
		t.Errorf("apiError string missing status: %q", got)
	}
	if got := requestError(errors.New("boom")).Error(); !strings.Contains(got, "boom") {
		t.Errorf("requestError string missing cause: %q", got)
	}
	if got := serializationError(errors.New("bad json")).Error(); !strings.Contains(got, "bad json") {
		t.Errorf("serializationError string missing cause: %q", got)
	}
	if got := websocketError("closed").Error(); !strings.Contains(got, "closed") {
		t.Errorf("websocketError string missing message: %q", got)
	}
	if got := invalidArgument("missing key").Error(); !strings.Contains(got, "missing key") {
		t.Errorf("invalidArgument string missing message: %q", got)
	}
}
