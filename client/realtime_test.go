package client

import (
	"net/url"
	"strings"
	"testing"

	"github.com/mejik-dev/microgen-v3-go/options"
)

func TestRealtimeWSURLWithoutToken(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com", "key1", NewTokenStore())

	got := r.wsURL()
	want := "wss://stream.example.com/connection/key1/websocket"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestRealtimeWSURLWithToken(t *testing.T) {
	store := NewTokenStore()
	store.Set("tok-abc")
	r := NewRealtimeClient("http://stream.example.com", "key1", store)

	got := r.wsURL()
	want := "ws://stream.example.com/connection/key1/websocket?token=tok-abc"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
	if strings.Contains(got, "82abe1de") {
		t.Error("hardcoded token must not appear")
	}
}

func TestRealtimeQueryChannel(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com", "key1", NewTokenStore())

	if got := r.queryChannel("tbl", options.SubscribeOptions{}); got != "query:tbl:*" {
		t.Errorf("expected default event wildcard, got %q", got)
	}
	if got := r.queryChannel("tbl", options.SubscribeOptions{Event: options.RealtimeCreate}); got != "query:tbl:CREATE_RECORD" {
		t.Errorf("unexpected channel: %q", got)
	}
}

func TestRealtimeQueryChannelWithWhere(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com", "key1", NewTokenStore())

	got := r.queryChannel("tbl", options.SubscribeOptions{
		Event: options.RealtimeUpdate,
		Where: options.WhereClause{"name": "Ega"},
	})
	if !strings.HasPrefix(got, "query:tbl:UPDATE_RECORD:") {
		t.Errorf("expected where suffix, got %q", got)
	}
	if !strings.Contains(got, "name=Ega") {
		t.Errorf("expected name=Ega in channel, got %q", got)
	}
}

func TestRealtimeRegolChannel(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com", "key1", NewTokenStore())

	if got := r.regolChannel("device-1", options.SubscribeOptions{Event: options.RealtimeUserLoggedIn}); got != "auth:device-1:USER_LOGGED_IN" {
		t.Errorf("unexpected regol channel: %q", got)
	}
}

func TestRealtimeGetTableID(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"name":"query:123:CREATE_RECORD"}`)

	r := NewRealtimeClient(server.URL, "key1", NewTokenStore())
	id, err := r.GetTableID("Movies")
	if err != nil {
		t.Fatalf("GetTableID returned error: %v", err)
	}
	if id != "123" {
		t.Errorf("expected table id 123, got %q", id)
	}

	req := takeRequest(t, requests)
	if req.path != "/channel/key1/Movies" {
		t.Errorf("expected /channel/key1/Movies, got %s", req.path)
	}
}

func TestRealtimeGetTableIDMalformed(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"name":"bad"}`)

	r := NewRealtimeClient(server.URL, "key1", NewTokenStore())
	if _, err := r.GetTableID("Movies"); err == nil {
		t.Fatal("expected an error for a malformed channel name")
	}
}

func TestRealtimeCloseEmpty(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com", "key1", NewTokenStore())
	if err := r.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
	if err := r.Unsubscribe("missing"); err == nil {
		t.Fatal("expected an error unsubscribing an unknown key")
	}
}

func TestRealtimeWSURLTrailingSlash(t *testing.T) {
	r := NewRealtimeClient("https://stream.example.com/", "key1", NewTokenStore())

	got := r.wsURL()
	want := "wss://stream.example.com/connection/key1/websocket"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestRealtimeWSURLEscapesToken(t *testing.T) {
	store := NewTokenStore()
	store.Set("tok en&x=y")
	r := NewRealtimeClient("https://stream.example.com", "key1", store)

	parsed, err := url.Parse(r.wsURL())
	if err != nil {
		t.Fatalf("invalid ws URL: %v", err)
	}
	if got := parsed.Query().Get("token"); got != "tok en&x=y" {
		t.Errorf("expected the token to round-trip, got %q", got)
	}
}

func TestRealtimeChannelBaseURL(t *testing.T) {
	cases := []struct {
		stream string
		want   string
	}{
		{"wss://stream.example.com", "https://stream.example.com"},
		{"ws://stream.example.com", "http://stream.example.com"},
		{"https://stream.example.com/", "https://stream.example.com"},
	}

	for _, tc := range cases {
		r := NewRealtimeClient(tc.stream, "key1", NewTokenStore())
		if got := r.channelBaseURL(); got != tc.want {
			t.Errorf("channelBaseURL(%q) = %q, want %q", tc.stream, got, tc.want)
		}
	}
}

func TestRealtimeGetTableIDEscapesName(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"name":"query:123:CREATE_RECORD"}`)

	r := NewRealtimeClient(server.URL, "key1", NewTokenStore())
	if _, err := r.GetTableID("a/b"); err != nil {
		t.Fatalf("GetTableID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.rawPath != "/channel/key1/a%2Fb" {
		t.Errorf("expected escaped table name, got %q", req.rawPath)
	}
}
