package client

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestErrorParsesStringMessage(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusBadRequest, `{"message":"Bad request"}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]any{"name": "x"})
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
	_, err := q.Create(map[string]any{"name": "x"})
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
	_, err := q.Create(map[string]any{"name": "x"})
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
	if _, err := q.Create(map[string]any{"name": "x"}); err != nil {
		t.Fatalf("unexpected error for 204: %v", err)
	}
}

func TestErrorIsMatchesKindAndStatus(t *testing.T) {
	server, _ := newCaptureServer(t, http.StatusForbidden, `{"message":"nope"}`)

	q := NewQueryClient(server.URL, nil, 0)
	_, err := q.Create(map[string]any{"name": "x"})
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
	if got := websocketError("closed", errors.New("dial failed")).Error(); !strings.Contains(got, "closed") {
		t.Errorf("websocketError string missing message: %q", got)
	}
	if got := websocketError("closed", errors.New("dial failed")).Error(); !strings.Contains(got, "dial failed") {
		t.Errorf("websocketError string missing cause: %q", got)
	}
	if got := invalidArgument("missing key").Error(); !strings.Contains(got, "missing key") {
		t.Errorf("invalidArgument string missing message: %q", got)
	}
}

func TestWebSocketErrorWithoutCause(t *testing.T) {
	err := websocketError("connection closed", nil)

	if got := err.Error(); !strings.Contains(got, "connection closed") {
		t.Errorf("websocketError string missing message: %q", got)
	}
	if err.Unwrap() != nil {
		t.Errorf("expected no cause, got %v", err.Unwrap())
	}
	if !errors.Is(err, &MicrogenError{Kind: KindWebSocket}) {
		t.Error("expected errors.Is to match KindWebSocket")
	}
}

func TestWebSocketErrorUnwrapsCause(t *testing.T) {
	cause := errors.New("dial failed")
	err := websocketError("failed to connect", cause)

	if !errors.Is(err, cause) {
		t.Error("expected errors.Is to reach the wrapped cause")
	}
	var target *MicrogenError
	if !errors.As(err, &target) || target.Kind != KindWebSocket {
		t.Errorf("expected errors.As to yield a KindWebSocket error, got %v", target)
	}
}

func TestClientWithContextCopiesWithoutMutating(t *testing.T) {
	store := NewTokenStore()
	store.Set("tok123")

	auth := NewAuthClient("https://example.com", store, 0)
	if auth.WithContext(context.Background()) == auth {
		t.Error("expected AuthClient.WithContext to return a copy")
	}
	if auth.Token() != "tok123" {
		t.Errorf("expected the copy to share the token store, got %q", auth.Token())
	}

	storage := NewStorageClient("https://example.com", store, 0)
	if storage.WithContext(context.Background()) == storage {
		t.Error("expected StorageClient.WithContext to return a copy")
	}

	transaction := NewTransactionClient("https://example.com", store, 0)
	if transaction.WithContext(context.Background()) == transaction {
		t.Error("expected TransactionClient.WithContext to return a copy")
	}

	query := NewQueryClient("https://example.com", nil, 0)
	copied := query.WithContext(context.Background())
	if copied == query {
		t.Error("expected QueryClient.WithContext to return a copy")
	}
	if copied.Field == nil || copied.Field == query.Field {
		t.Error("expected the Field sub-client to be copied too")
	}

	field := NewFieldClient("https://example.com", nil, 0)
	if field.WithContext(context.Background()) == field {
		t.Error("expected FieldClient.WithContext to return a copy")
	}

	httpClient := NewHTTPClient("https://example.com", nil, 0)
	if httpClient.WithContext(context.Background()) == httpClient {
		t.Error("expected HTTPClient.WithContext to return a copy")
	}
}
