package client

import (
	"net/http"
	"strings"
	"testing"
)

func TestStorageUploadParsesResponse(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{
		"_id": "file123",
		"fileName": "photo.jpg",
		"mimeType": "image/jpeg",
		"size": 1024000,
		"url": "https://storage.microgen.id/file123/photo.jpg"
	}`)

	store := NewTokenStore()
	store.Set("tok123")
	storage := NewStorageClient(server.URL, store, 0)

	resp, err := storage.Upload([]byte("binary-data"), "photo.jpg")
	if err != nil {
		t.Fatalf("Upload returned error: %v", err)
	}

	if resp.Data.ID != "file123" {
		t.Errorf("expected _id file123, got %q", resp.Data.ID)
	}
	if resp.Data.FileName != "photo.jpg" {
		t.Errorf("expected fileName photo.jpg, got %q", resp.Data.FileName)
	}
	if resp.Data.MimeType != "image/jpeg" {
		t.Errorf("expected mimeType image/jpeg, got %q", resp.Data.MimeType)
	}
	if resp.Data.Size != 1024000 {
		t.Errorf("expected size 1024000, got %d", resp.Data.Size)
	}
	if resp.Data.URL == "" {
		t.Error("expected non-empty URL")
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPost || req.path != "/upload" {
		t.Errorf("expected POST /upload, got %s %s", req.method, req.path)
	}
	if !strings.HasPrefix(req.header.Get("Content-Type"), "multipart/form-data") {
		t.Errorf("expected multipart content type, got %q", req.header.Get("Content-Type"))
	}
	if req.header.Get("Authorization") != "Bearer tok123" {
		t.Errorf("expected bearer token, got %q", req.header.Get("Authorization"))
	}
	if !strings.Contains(string(req.body), "photo.jpg") {
		t.Error("expected filename in multipart body")
	}
	if !strings.Contains(string(req.body), "binary-data") {
		t.Error("expected file content in multipart body")
	}
}

func TestStorageUploadReader(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"f1","fileName":"a.txt"}`)

	storage := NewStorageClient(server.URL, NewTokenStore(), 0)
	resp, err := storage.UploadReader(strings.NewReader("streamed"), "a.txt")
	if err != nil {
		t.Fatalf("UploadReader returned error: %v", err)
	}
	if resp.Data.ID != "f1" {
		t.Errorf("expected _id f1, got %q", resp.Data.ID)
	}

	req := takeRequest(t, requests)
	if !strings.Contains(string(req.body), "streamed") {
		t.Error("expected streamed content in multipart body")
	}
}

func TestStorageToleratesNilTokenStore(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"f1"}`)

	storage := NewStorageClient(server.URL, nil, 0)
	if _, err := storage.Upload([]byte("data"), "a.txt"); err != nil {
		t.Fatalf("Upload with a nil token store returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("Authorization"); got != "" {
		t.Errorf("expected no Authorization without a token, got %q", got)
	}
}

func TestStorageRejectsNilReader(t *testing.T) {
	storage := NewStorageClient("https://example.com", NewTokenStore(), 0)

	_, err := storage.UploadReader(nil, "a.txt")
	if err == nil {
		t.Fatal("expected an error for a nil reader")
	}
	if err.Kind != KindInvalidArgument {
		t.Errorf("expected KindInvalidArgument, got %d", err.Kind)
	}
}

func TestStoragePreservesLargeSize(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"_id":"f1","size":9007199254740993}`)

	storage := NewStorageClient(server.URL, NewTokenStore(), 0)
	resp, err := storage.Upload([]byte("data"), "a.txt")
	if err != nil {
		t.Fatalf("Upload returned error: %v", err)
	}

	if resp.Data.Size != 9007199254740993 {
		t.Errorf("expected the exact size to survive decoding, got %d", resp.Data.Size)
	}
}
