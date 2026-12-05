package client

import (
	"context"
	"net/url"
	"time"
)

// Field describes a column in a table's schema.
type Field struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	TableID          string         `json:"tableId"`
	ProjectID        string         `json:"projectId"`
	Type             string         `json:"type"`
	Options          map[string]any `json:"options"`
	IsLockedBySystem bool           `json:"isLockedBySystem"`
	IsRequired       bool           `json:"isRequired"`
	IsUnique         bool           `json:"isUnique"`
	DefaultValue     any            `json:"defaultValue"`
}

// FieldOptions is the "config" object sent when creating a field.
type FieldOptions struct {
	Type         string         `json:"type"`
	TypeOptions  map[string]any `json:"typeOptions"`
	IsRequired   *bool          `json:"isRequired,omitempty"`
	IsUnique     *bool          `json:"isUnique,omitempty"`
	DefaultValue any            `json:"defaultValue,omitempty"`
}

// CreateFieldBody is the payload accepted by FieldClient.Create.
type CreateFieldBody struct {
	Name   string       `json:"name"`
	Config FieldOptions `json:"config"`
}

// FieldBulkResponse wraps the field list returned by Find.
type FieldBulkResponse struct {
	Data []Field
}

// FieldSingleResponse wraps the single field returned by GetByID and Create.
type FieldSingleResponse struct {
	Data Field
}

// FieldClient is the schema sub-client for a single table. It is rooted at the
// fully-composed fields URL, e.g. "{baseURL}/tables/{table}/fields".
type FieldClient struct {
	url        string
	headers    map[string]string
	token      *TokenStore
	httpClient *HTTPClient
}

// NewFieldClient builds a FieldClient for the already-composed fields URL. The
// supplied headers are copied so the caller's map is never retained or mutated.
// The Authorization header is taken from headers and is not refreshed from a
// token store.
func NewFieldClient(fieldsURL string, headers map[string]string, timeout time.Duration) *FieldClient {
	return NewFieldClientWithToken(fieldsURL, headers, nil, timeout)
}

// NewFieldClientWithToken builds a FieldClient that resolves the Authorization
// header from token on every request. token takes precedence over any
// Authorization entry in headers. The supplied headers are copied.
func NewFieldClientWithToken(fieldsURL string, headers map[string]string, token *TokenStore, timeout time.Duration) *FieldClient {
	copied := copyHeaders(headers)
	if token != nil {
		// The token store is the single source of truth for Authorization on
		// token-aware clients, so a stale header entry cannot leak through.
		copied = withoutAuthorization(copied)
	}

	return &FieldClient{
		url:        fieldsURL,
		headers:    copied,
		token:      token,
		httpClient: NewHTTPClient(fieldsURL, copied, timeout),
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (f *FieldClient) WithContext(ctx context.Context) *FieldClient {
	cloned := *f
	cloned.httpClient = f.httpClient.WithContext(ctx)
	return &cloned
}

// requestHeaders resolves the stored token into the Authorization header. The
// base headers are copied so the caller's map is never mutated.
func (f *FieldClient) requestHeaders() map[string]string {
	return resolveHeaders(f.headers, f.token)
}

// Find lists every field in the table schema.
func (f *FieldClient) Find() (*FieldBulkResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Get("", f.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	var fields []Field
	if mgErr := decodeResponseBody(resp, &fields); mgErr != nil {
		return nil, mgErr
	}

	return &FieldBulkResponse{Data: fields}, nil
}

// GetByID fetches a single field by its ID.
func (f *FieldClient) GetByID(id string) (*FieldSingleResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Get("/"+url.PathEscape(id), f.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	var field Field
	if mgErr := decodeResponseBody(resp, &field); mgErr != nil {
		return nil, mgErr
	}

	return &FieldSingleResponse{Data: field}, nil
}

// Create adds a new field to the table schema.
func (f *FieldClient) Create(body CreateFieldBody) (*FieldSingleResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Post("", body, f.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	var field Field
	if mgErr := decodeResponseBody(resp, &field); mgErr != nil {
		return nil, mgErr
	}

	return &FieldSingleResponse{Data: field}, nil
}
