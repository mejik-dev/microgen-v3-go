package client

import "sync"

// BulkResponse is the standard envelope for list-oriented operations
// (find, createMany, updateMany, deleteMany, ...). Data carries the affected
// records; Count carries the server-reported affected count when the API
// answers a bulk operation with a count object instead of a record array.
type BulkResponse struct {
	Status     int
	StatusText string
	Data       []map[string]any
	Count      int64
	Limit      int
	Skip       int
}

// SingleResponse is the standard envelope for single-resource operations
// (getById, create, updateById, ...).
type SingleResponse struct {
	Status     int
	StatusText string
	Data       map[string]any
}

// CountResponse is the envelope returned by the count endpoint.
type CountResponse struct {
	Status     int
	StatusText string
	Count      int64
}

// TokenResponse is returned by login/register and carries the bearer token
// together with the authenticated user.
type TokenResponse struct {
	Token string         `json:"token"`
	User  map[string]any `json:"user"`
}

// RegolResponse is returned by loginWithRegolQR and carries the QR content.
type RegolResponse struct {
	Content string `json:"content"`
}

// ChangePasswordResponse is returned by changePassword.
type ChangePasswordResponse struct {
	Message string `json:"message"`
}

// Storage describes the metadata of an uploaded file.
type Storage struct {
	ID       string `json:"_id"`
	FileName string `json:"fileName"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
	URL      string `json:"url"`
}

// StorageResponse is the envelope returned by storage upload operations.
type StorageResponse struct {
	Status     int
	StatusText string
	Data       Storage
}

// TokenStore is a concurrency-safe holder for the bearer token shared by the
// Auth, Storage and Transaction clients. Its zero value is ready to use.
type TokenStore struct {
	mu    sync.RWMutex
	token string
}

// NewTokenStore returns an empty TokenStore.
func NewTokenStore() *TokenStore {
	return &TokenStore{}
}

// Get returns the stored token, or "" when none is set. It is safe to call on
// a nil store.
func (s *TokenStore) Get() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

// Set replaces the stored token. It is safe to call on a nil store, where it is
// a no-op.
func (s *TokenStore) Set(token string) {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// Clear removes the stored token. It is safe to call on a nil store, where it
// is a no-op.
func (s *TokenStore) Clear() {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = ""
}
