package client

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// StorageClient uploads files to the Microgen storage service. The bearer token
// is read from the shared TokenStore on every request so token changes made by
// the auth client are picked up automatically.
type StorageClient struct {
	token      *TokenStore
	httpClient *HTTPClient
}

// NewStorageClient builds a StorageClient rooted at the storage base URL
// (typically "{baseURL}/storage"). Uploads are sent to "{url}/upload".
func NewStorageClient(url string, token *TokenStore, timeout time.Duration) *StorageClient {
	return &StorageClient{
		token:      token,
		httpClient: NewHTTPClient(url, nil, timeout),
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (s *StorageClient) WithContext(ctx context.Context) *StorageClient {
	cloned := *s
	cloned.httpClient = s.httpClient.WithContext(ctx)
	return &cloned
}

// Upload uploads raw file bytes under fileName.
func (s *StorageClient) Upload(data []byte, fileName string) (*StorageResponse, *MicrogenError) {
	return s.UploadReader(bytes.NewReader(data), fileName)
}

// UploadReader reads r into memory and sends it as a multipart/form-data "file"
// part, then decodes the returned file object. The whole reader is buffered so
// the request carries an exact Content-Length.
func (s *StorageClient) UploadReader(r io.Reader, fileName string) (*StorageResponse, *MicrogenError) {
	if r == nil {
		return nil, invalidArgument("an upload reader is required")
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	fw, err := w.CreateFormFile("file", fileName)
	if err != nil {
		return nil, serializationError(err)
	}

	if _, err := io.Copy(fw, r); err != nil {
		return nil, serializationError(err)
	}

	// Close writes the terminating boundary; it must happen before the body is
	// sent or the server cannot parse the form.
	if err := w.Close(); err != nil {
		return nil, serializationError(err)
	}

	resp, mgErr := s.httpClient.DoRaw(
		http.MethodPost,
		"/upload",
		&buf,
		w.FormDataContentType(),
		bearerHeader(s.token.Get()),
	)
	if mgErr != nil {
		return nil, mgErr
	}

	// The API returns the file object at the top level, not wrapped in an
	// envelope, so decode the response body directly into a Storage value.
	var st Storage
	if mgErr := decodeResponseBody(resp, &st); mgErr != nil {
		return nil, mgErr
	}

	return &StorageResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       st,
	}, nil
}
