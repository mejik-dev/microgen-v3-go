package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// HTTPClient is a thin HTTP transport shared by the SDK's feature clients.
//
// It owns a private copy of the default headers so that callers may pass a
// shared map without risking mutation or a data race.
type HTTPClient struct {
	baseURL        string
	defaultHeaders map[string]string
	client         *http.Client
	ctx            context.Context
}

// HTTPResponse is the decoded result of an HTTP call.
type HTTPResponse struct {
	StatusCode int
	StatusText string
	Header     http.Header
	Body       []byte
	// Data holds the JSON-decoded body when the response advertises a JSON
	// content type and the body is non-empty; it is nil otherwise.
	Data any
}

// NewHTTPClient builds an HTTPClient for baseURL. The supplied headers are
// copied; the caller's map is never retained or mutated.
func NewHTTPClient(baseURL string, headers map[string]string, timeout time.Duration) *HTTPClient {
	return &HTTPClient{
		baseURL:        baseURL,
		defaultHeaders: copyHeaders(headers),
		client:         &http.Client{Timeout: timeout},
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (h *HTTPClient) WithContext(ctx context.Context) *HTTPClient {
	cloned := *h
	cloned.ctx = ctx
	return &cloned
}

// DoJSON marshals payload as JSON and sends it. A nil payload produces an empty
// body and sets no Content-Type header.
func (h *HTTPClient) DoJSON(method, path string, payload any, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	if payload == nil {
		return h.do(method, path, nil, "", headers)
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, serializationError(err)
	}

	return h.do(method, path, bytes.NewReader(encoded), "application/json", headers)
}

// DoRaw sends a pre-built body (for example a multipart form). Content-Type is
// only set when contentType is non-empty.
func (h *HTTPClient) DoRaw(method, path string, body io.Reader, contentType string, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.do(method, path, body, contentType, headers)
}

// Get performs a GET request.
func (h *HTTPClient) Get(path string, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.do(http.MethodGet, path, nil, "", headers)
}

// Post performs a POST request with a JSON body.
func (h *HTTPClient) Post(path string, payload any, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.DoJSON(http.MethodPost, path, payload, headers)
}

// Patch performs a PATCH request with a JSON body.
func (h *HTTPClient) Patch(path string, payload any, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.DoJSON(http.MethodPatch, path, payload, headers)
}

// Delete performs a DELETE request.
func (h *HTTPClient) Delete(path string, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.do(http.MethodDelete, path, nil, "", headers)
}

// Send dispatches an arbitrary method with an optional JSON payload.
func (h *HTTPClient) Send(method, path string, payload any, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	return h.DoJSON(method, path, payload, headers)
}

// do is the single request path shared by every helper.
func (h *HTTPClient) do(method, path string, body io.Reader, contentType string, headers map[string]string) (*HTTPResponse, *MicrogenError) {
	ctx := h.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	req, err := http.NewRequestWithContext(ctx, method, h.baseURL+path, body)
	if err != nil {
		return nil, requestError(err)
	}

	// Headers are applied to the request only: defaults first, then the explicit
	// content type, then per-request overrides. The stored default map is never
	// mutated.
	for k, v := range h.defaultHeaders {
		req.Header.Set(k, v)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, requestError(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, requestError(err)
	}

	statusText := parseStatusText(resp.StatusCode, resp.Status)

	if resp.StatusCode >= http.StatusBadRequest {
		return nil, buildAPIError(resp.StatusCode, statusText, raw)
	}

	response := &HTTPResponse{
		StatusCode: resp.StatusCode,
		StatusText: statusText,
		Header:     resp.Header,
		Body:       raw,
	}

	if len(raw) > 0 && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json") {
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, serializationError(err)
		}
		response.Data = decoded
	}

	return response, nil
}

// buildAPIError converts a non-success response into a *MicrogenError without
// panicking on any server payload shape. It prefers a JSON "message" field and
// otherwise falls back to the raw body text.
func buildAPIError(status int, statusText string, body []byte) *MicrogenError {
	message := string(body) // fallback: raw body text

	if len(body) > 0 {
		var decoded any
		if err := json.Unmarshal(body, &decoded); err == nil {
			if obj, ok := decoded.(map[string]any); ok {
				if rawMessage, present := obj["message"]; present {
					if msg, ok := rawMessage.(string); ok {
						message = msg
					} else {
						message = fmt.Sprint(rawMessage)
					}
				}
			} else if decoded != nil {
				if _, isString := decoded.(string); !isString {
					message = fmt.Sprint(decoded)
				}
			}
		}
	}

	err := apiError(status, statusText, string(body))
	err.Message = message
	return err
}

// parseStatusText strips the numeric code prefix from resp.Status, e.g.
// "404 Not Found" becomes "Not Found".
func parseStatusText(code int, status string) string {
	return strings.TrimSpace(strings.TrimPrefix(status, strconv.Itoa(code)))
}
