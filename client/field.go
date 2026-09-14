package client

import "time"

// Field describes a column in a table's schema.
type Field struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	TableID          string                 `json:"tableId"`
	ProjectID        string                 `json:"projectId"`
	Type             string                 `json:"type"`
	Options          map[string]interface{} `json:"options"`
	IsLockedBySystem bool                   `json:"isLockedBySystem"`
	IsRequired       bool                   `json:"isRequired"`
	IsUnique         bool                   `json:"isUnique"`
	DefaultValue     interface{}            `json:"defaultValue"`
}

// FieldOptions is the "config" object sent when creating a field.
type FieldOptions struct {
	Type         string                 `json:"type"`
	TypeOptions  map[string]interface{} `json:"typeOptions"`
	IsRequired   *bool                  `json:"isRequired,omitempty"`
	IsUnique     *bool                  `json:"isUnique,omitempty"`
	DefaultValue interface{}            `json:"defaultValue,omitempty"`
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
	httpClient *HTTPClient
}

// NewFieldClient builds a FieldClient for the already-composed fields URL. The
// supplied headers are copied so the caller's map is never retained or mutated.
func NewFieldClient(fieldsURL string, headers map[string]string, timeout time.Duration) *FieldClient {
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		copied[k] = v
	}

	return &FieldClient{
		url:        fieldsURL,
		headers:    copied,
		httpClient: NewHTTPClient(fieldsURL, copied, timeout),
	}
}

// Find lists every field in the table schema.
func (f *FieldClient) Find() (*FieldBulkResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Get("", f.headers)
	if mgErr != nil {
		return nil, mgErr
	}

	var fields []Field
	if mgErr := decodeInto(resp.Data, &fields); mgErr != nil {
		return nil, mgErr
	}

	return &FieldBulkResponse{Data: fields}, nil
}

// GetByID fetches a single field by its ID.
func (f *FieldClient) GetByID(id string) (*FieldSingleResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Get("/"+id, f.headers)
	if mgErr != nil {
		return nil, mgErr
	}

	var field Field
	if mgErr := decodeInto(resp.Data, &field); mgErr != nil {
		return nil, mgErr
	}

	return &FieldSingleResponse{Data: field}, nil
}

// Create adds a new field to the table schema.
func (f *FieldClient) Create(body CreateFieldBody) (*FieldSingleResponse, *MicrogenError) {
	resp, mgErr := f.httpClient.Post("", body, f.headers)
	if mgErr != nil {
		return nil, mgErr
	}

	var field Field
	if mgErr := decodeInto(resp.Data, &field); mgErr != nil {
		return nil, mgErr
	}

	return &FieldSingleResponse{Data: field}, nil
}
