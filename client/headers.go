package client

import "strings"

// copyHeaders returns an independent copy of headers. A nil map yields an empty
// non-nil map so callers can add entries without a nil check.
func copyHeaders(headers map[string]string) map[string]string {
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		copied[k] = v
	}
	return copied
}

// withoutAuthorization returns a copy of headers without any Authorization
// entry. It is used for the HTTP client defaults when the bearer token is
// resolved per request instead.
func withoutAuthorization(headers map[string]string) map[string]string {
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		if strings.EqualFold(k, "Authorization") {
			continue
		}
		copied[k] = v
	}
	return copied
}

// resolveHeaders returns a copy of base with the Authorization header derived
// from token. An empty or nil token leaves any existing Authorization value
// intact.
func resolveHeaders(base map[string]string, token *TokenStore) map[string]string {
	resolved := copyHeaders(base)
	if value := token.Get(); value != "" {
		resolved["Authorization"] = "Bearer " + value
	}
	return resolved
}
