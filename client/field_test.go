package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestFieldFind(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"id":"f1","name":"title","type":"text"}]`)

	field := NewFieldClient(server.URL, map[string]string{"X-Test": "1"}, 0)
	resp, err := field.Find()
	if err != nil {
		t.Fatalf("Find returned error: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].Name != "title" {
		t.Fatalf("unexpected fields: %#v", resp.Data)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodGet || req.path != "/" {
		t.Errorf("expected GET /, got %s %s", req.method, req.path)
	}
	if req.header.Get("X-Test") != "1" {
		t.Errorf("expected custom header, got %q", req.header.Get("X-Test"))
	}
}

func TestFieldGetByID(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"id":"f9","name":"age","type":"number"}`)

	field := NewFieldClient(server.URL, nil, 0)
	resp, err := field.GetByID("f9")
	if err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	if resp.Data.ID != "f9" || resp.Data.Name != "age" {
		t.Fatalf("unexpected field: %#v", resp.Data)
	}

	req := takeRequest(t, requests)
	if req.path != "/f9" {
		t.Errorf("expected /f9, got %s", req.path)
	}
}

func TestFieldCreate(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"id":"f2","name":"body","type":"text"}`)

	field := NewFieldClient(server.URL, nil, 0)
	resp, err := field.Create(CreateFieldBody{
		Name:   "body",
		Config: FieldOptions{Type: "text"},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if resp.Data.ID != "f2" {
		t.Fatalf("unexpected field: %#v", resp.Data)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPost {
		t.Errorf("expected POST, got %s", req.method)
	}

	var body map[string]any
	if err := json.Unmarshal(req.body, &body); err != nil {
		t.Fatalf("invalid body: %v", err)
	}
	if body["name"] != "body" {
		t.Errorf("expected name=body, got %#v", body["name"])
	}
	config, ok := body["config"].(map[string]any)
	if !ok || config["type"] != "text" {
		t.Errorf("expected config.type=text, got %#v", body["config"])
	}
}

func TestNewFieldClientCopiesHeaders(t *testing.T) {
	headers := map[string]string{"Authorization": "Bearer original"}
	field := NewFieldClient("https://example.com", headers, 0)

	headers["Authorization"] = "Bearer mutated"

	if field.headers["Authorization"] != "Bearer original" {
		t.Errorf("field client headers must be a copy, got %q", field.headers["Authorization"])
	}
}

func TestFieldGetByIDEscapesID(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"id":"a/b"}`)

	field := NewFieldClient(server.URL, nil, 0)
	if _, err := field.GetByID("a/b"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.rawPath != "/a%2Fb" {
		t.Errorf("expected escaped path /a%%2Fb, got %q", req.rawPath)
	}
}

func TestFieldClientResolvesTokenPerRequest(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"id":"f1"}]`)

	store := NewTokenStore()
	field := NewFieldClientWithToken(server.URL, nil, store, 0)
	store.Set("tok123")

	if _, err := field.Find(); err != nil {
		t.Fatalf("Find returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("Authorization"); got != "Bearer tok123" {
		t.Errorf("expected the stored token to be sent, got %q", got)
	}
}
