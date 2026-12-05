package client

import (
	"encoding/json"
	"fmt"
)

// decodeInto re-encodes an already-decoded JSON value into out. It is shared by
// the feature clients so response shapes are validated in one place and every
// failure surfaces as a *MicrogenError.
func decodeInto(data any, out any) *MicrogenError {
	raw, err := json.Marshal(data)
	if err != nil {
		return serializationError(err)
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return serializationError(err)
	}

	return nil
}

// decodeResponseBody decodes the raw response body into out. Unlike decodeInto
// it skips the intermediate any value, so numbers keep their full precision and
// no extra marshal round-trip is needed. A response without decoded data (empty
// body or non-JSON content type) leaves out untouched.
func decodeResponseBody(resp *HTTPResponse, out any) *MicrogenError {
	if resp == nil || resp.Data == nil {
		return nil
	}

	if err := json.Unmarshal(resp.Body, out); err != nil {
		return serializationError(err)
	}

	return nil
}

// asMap coerces a decoded response body into a JSON object. A nil body yields a
// nil map and no error.
func asMap(data any) (map[string]any, *MicrogenError) {
	if data == nil {
		return nil, nil
	}

	m, ok := data.(map[string]any)
	if !ok {
		return nil, serializationError(fmt.Errorf("expected JSON object, got %T", data))
	}

	return m, nil
}

// asMapSlice coerces a decoded response body into a JSON array of objects. A nil
// body yields a nil slice and no error.
func asMapSlice(data any) ([]map[string]any, *MicrogenError) {
	if data == nil {
		return nil, nil
	}

	items, ok := data.([]any)
	if !ok {
		return nil, serializationError(fmt.Errorf("expected JSON array, got %T", data))
	}

	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, serializationError(fmt.Errorf("expected JSON object element, got %T", item))
		}
		out = append(out, m)
	}

	return out, nil
}

// decodeBulk coerces a bulk-operation response into its records and count.
//
// Bulk endpoints answer with either a JSON array of records (the default) or a
// JSON object carrying a "count" field when the x-bulk-response-type header is
// set to count/total. Some API versions wrap the records under a "total" key,
// which is recursed into for forward compatibility.
func decodeBulk(data any) ([]map[string]any, int64, *MicrogenError) {
	if data == nil {
		return nil, 0, nil
	}

	if items, ok := data.([]any); ok {
		out, mgErr := asMapSlice(items)
		if mgErr != nil {
			return nil, 0, mgErr
		}
		return out, int64(len(out)), nil
	}

	obj, ok := data.(map[string]any)
	if !ok {
		return nil, 0, serializationError(fmt.Errorf("expected JSON array or count object, got %T", data))
	}

	if raw, present := obj["count"]; present {
		count, mgErr := numericCount(raw)
		if mgErr != nil {
			return nil, 0, mgErr
		}
		return nil, count, nil
	}

	if raw, present := obj["total"]; present {
		return decodeBulk(raw)
	}

	return nil, 0, serializationError(fmt.Errorf("expected JSON array or count object, got object without count"))
}

// numericCount coerces a decoded JSON number into an int64.
func numericCount(value any) (int64, *MicrogenError) {
	switch n := value.(type) {
	case nil:
		return 0, nil
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case json.Number:
		parsed, err := n.Int64()
		if err != nil {
			return 0, serializationError(err)
		}
		return parsed, nil
	default:
		return 0, serializationError(fmt.Errorf("expected numeric count, got %T", value))
	}
}

// bearerHeader returns an Authorization header map for a non-empty token, or nil
// when no token is available.
func bearerHeader(token string) map[string]string {
	if token == "" {
		return nil
	}

	return map[string]string{"Authorization": "Bearer " + token}
}
