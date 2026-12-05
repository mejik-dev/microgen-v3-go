package microgen

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mejik-dev/microgen-v3-go/client"
)

func TestNewClientRequiresAPIKey(t *testing.T) {
	if _, err := NewClient(ClientOptions{}); err == nil {
		t.Fatal("expected an error for an empty API key")
	}
	if _, err := NewClient(ClientOptions{APIKey: "   "}); err == nil {
		t.Fatal("expected an error for a blank API key")
	}
}

func TestNewClientBuildsDefaultURLs(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	if c.queryURL != "https://database-query.v3.microgen.id/api/v1/key123" {
		t.Errorf("unexpected query URL: %s", c.queryURL)
	}
	if c.Auth == nil || c.Storage == nil || c.Realtime == nil || c.Transactions == nil {
		t.Fatal("expected all sub-clients to be initialised")
	}
}

func TestNewClientInsecureScheme(t *testing.T) {
	secure := false
	c, err := NewClient(ClientOptions{APIKey: "key123", IsSecure: &secure})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}
	if c.queryURL != "http://database-query.v3.microgen.id/api/v1/key123" {
		t.Errorf("unexpected query URL: %s", c.queryURL)
	}
}

func TestNewClientOverrides(t *testing.T) {
	c, err := NewClient(ClientOptions{
		APIKey:   "key123",
		Host:     "example.com",
		QueryURL: "http://localhost:8080/api/",
		Timeout:  5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}
	if c.queryURL != "http://localhost:8080/api/key123" {
		t.Errorf("expected trailing slash stripped, got %s", c.queryURL)
	}
	if c.timeout != 5*time.Second {
		t.Errorf("expected timeout 5s, got %s", c.timeout)
	}
}

func TestTokenRoundTrip(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	if c.Token() != "" {
		t.Errorf("expected empty initial token, got %q", c.Token())
	}
	c.SaveToken("abc")
	if c.Token() != "abc" {
		t.Errorf("expected token abc, got %q", c.Token())
	}
}

func TestServiceBuildsQueryClient(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	svc := c.Service("posts")
	if svc == nil {
		t.Fatal("expected a query client")
	}
	if svc.Field == nil {
		t.Fatal("expected the query client to expose a Field sub-client")
	}
}

func TestDefaultURLs(t *testing.T) {
	if DefaultURL() != "https://database-query.v3.microgen.id/api/v1" {
		t.Errorf("unexpected DefaultURL: %s", DefaultURL())
	}
	if DefaultStreamURL() != "https://database-stream.v3.microgen.id" {
		t.Errorf("unexpected DefaultStreamURL: %s", DefaultStreamURL())
	}
}

func TestServiceSendsTokenStoredAfterCreation(t *testing.T) {
	captured := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"_id":"1"}`))
	}))
	t.Cleanup(server.Close)

	c, err := NewClient(ClientOptions{APIKey: "key123", QueryURL: server.URL})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	svc := c.Service("posts")
	c.SaveToken("tok123")

	if _, mgErr := svc.GetByID("1"); mgErr != nil {
		t.Fatalf("GetByID returned error: %v", mgErr)
	}

	select {
	case got := <-captured:
		if got != "Bearer tok123" {
			t.Errorf("expected the post-creation token to be sent, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for request")
	}
}

func TestNilTokenStoreIsSafe(t *testing.T) {
	var store *client.TokenStore

	if got := store.Get(); got != "" {
		t.Errorf("expected empty token from a nil store, got %q", got)
	}
	store.Set("ignored")
	store.Clear()
}

func TestClientWithContextPropagatesToService(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, mgErr := c.WithContext(ctx).Service("posts").GetByID("1")
	if mgErr == nil {
		t.Fatal("expected a request error for a canceled context")
	}
	if mgErr.Kind != client.KindRequest {
		t.Errorf("expected KindRequest, got %d", mgErr.Kind)
	}
	if !errors.Is(mgErr, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got %v", mgErr)
	}
}

func TestClientWithContextPropagatesToAuth(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, mgErr := c.WithContext(ctx).Auth.Login(map[string]any{"email": "a@b.c"})
	if mgErr == nil {
		t.Fatal("expected a request error for a canceled context")
	}
	if !errors.Is(mgErr, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got %v", mgErr)
	}

	_, mgErr = c.WithContext(ctx).Storage.Upload([]byte("data"), "a.txt")
	if mgErr == nil {
		t.Fatal("expected a request error for a canceled context")
	}
	if !errors.Is(mgErr, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got %v", mgErr)
	}

	c.SaveToken("tok123")
	_, mgErr = c.WithContext(ctx).Transactions.CreateSession()
	if mgErr == nil {
		t.Fatal("expected a request error for a canceled context")
	}
	if !errors.Is(mgErr, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got %v", mgErr)
	}
}

func TestClientWithContextLeavesOriginalUntouched(t *testing.T) {
	c, err := NewClient(ClientOptions{APIKey: "key123"})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	bound := c.WithContext(ctx)
	if bound == c {
		t.Fatal("expected WithContext to return a copy")
	}
	if bound.Auth == c.Auth {
		t.Error("expected Auth to be replaced on the copy")
	}
	if bound.Realtime != c.Realtime {
		t.Error("expected Realtime to stay shared")
	}
	if c.ctx != nil {
		t.Error("original client must not retain the context")
	}
}
