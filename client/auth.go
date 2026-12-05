package client

import (
	"context"
	"time"

	"github.com/mejik-dev/microgen-v3-go/options"
	"github.com/mejik-dev/microgen-v3-go/utils"
)

// AuthClient exposes the Microgen authentication endpoints. Token state lives in
// a shared *TokenStore so the Auth, Storage and Transaction clients observe the
// same session.
type AuthClient struct {
	token      *TokenStore
	httpClient *HTTPClient
}

// NewAuthClient builds an AuthClient rooted at url (already the "{baseURL}/auth"
// prefix) sharing token with the other feature clients. A nil token store is
// replaced with an empty one.
func NewAuthClient(url string, token *TokenStore, timeout time.Duration) *AuthClient {
	if token == nil {
		token = NewTokenStore()
	}

	return &AuthClient{
		token:      token,
		httpClient: NewHTTPClient(url, nil, timeout),
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (a *AuthClient) WithContext(ctx context.Context) *AuthClient {
	cloned := *a
	cloned.httpClient = a.httpClient.WithContext(ctx)
	return &cloned
}

// Token returns the currently stored bearer token, or "" when unset.
func (a *AuthClient) Token() string {
	return a.token.Get()
}

// SaveToken persists a bearer token for subsequent authenticated calls.
func (a *AuthClient) SaveToken(token string) {
	a.token.Set(token)
}

// postToken performs an unauthenticated POST and, on success, stores the token
// carried by the TokenResponse. It backs login, register and the social logins.
func (a *AuthClient) postToken(path string, body map[string]any) (*TokenResponse, *MicrogenError) {
	resp, err := a.httpClient.Post(path, body, nil)
	if err != nil {
		return nil, err
	}

	var tr TokenResponse
	if err := decodeResponseBody(resp, &tr); err != nil {
		return nil, err
	}

	a.token.Set(tr.Token)
	return &tr, nil
}

// Login authenticates with email and password and stores the returned token.
func (a *AuthClient) Login(body map[string]any) (*TokenResponse, *MicrogenError) {
	return a.postToken("/login", body)
}

// Register creates a new user account and stores the returned token.
func (a *AuthClient) Register(body map[string]any) (*TokenResponse, *MicrogenError) {
	return a.postToken("/register", body)
}

// Logout ends the session, then clears the stored token.
func (a *AuthClient) Logout() (*TokenResponse, *MicrogenError) {
	resp, err := a.httpClient.Post("/logout", map[string]any{}, bearerHeader(a.token.Get()))
	if err != nil {
		return nil, err
	}

	var tr TokenResponse
	if err := decodeResponseBody(resp, &tr); err != nil {
		return nil, err
	}

	a.token.Clear()
	return &tr, nil
}

// User fetches the current user profile. When a UserOptions with a non-nil
// Lookup is supplied, a $lookup query is appended.
func (a *AuthClient) User(opts ...*options.UserOptions) (map[string]any, *MicrogenError) {
	// Plain concatenation is deliberate: the loop appends at most one query
	// string, so strings.Builder would add a buffer allocation without saving
	// any copying.
	path := "/user"

	for _, opt := range opts {
		if opt == nil || opt.Lookup == nil {
			continue
		}

		query, err := utils.Marshal(map[string]any{"$lookup": opt.Lookup})
		if err != nil {
			return nil, serializationError(err)
		}
		if query != "" {
			path += "?" + query
		}
		break
	}

	resp, err := a.httpClient.Get(path, bearerHeader(a.token.Get()))
	if err != nil {
		return nil, err
	}

	var user map[string]any
	if err := decodeResponseBody(resp, &user); err != nil {
		return nil, err
	}

	return user, nil
}

// Update patches the current user profile.
func (a *AuthClient) Update(body map[string]any) (map[string]any, *MicrogenError) {
	resp, err := a.httpClient.Patch("/user", body, bearerHeader(a.token.Get()))
	if err != nil {
		return nil, err
	}

	var user map[string]any
	if err := decodeResponseBody(resp, &user); err != nil {
		return nil, err
	}

	return user, nil
}

// VerifyToken checks whether the stored token is still valid. The stored token
// is not mutated.
func (a *AuthClient) VerifyToken() (*TokenResponse, *MicrogenError) {
	resp, err := a.httpClient.Post("/verify-token", map[string]any{}, bearerHeader(a.token.Get()))
	if err != nil {
		return nil, err
	}

	var tr TokenResponse
	if err := decodeResponseBody(resp, &tr); err != nil {
		return nil, err
	}

	return &tr, nil
}

// ChangePassword updates the password of the authenticated user.
func (a *AuthClient) ChangePassword(body map[string]any) (*ChangePasswordResponse, *MicrogenError) {
	resp, err := a.httpClient.Post("/change-password", body, bearerHeader(a.token.Get()))
	if err != nil {
		return nil, err
	}

	var out ChangePasswordResponse
	if err := decodeResponseBody(resp, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// LoginWithGoogle exchanges a Google identity token and stores the SDK token.
func (a *AuthClient) LoginWithGoogle(body map[string]any) (*TokenResponse, *MicrogenError) {
	return a.postToken("/login/google", body)
}

// LoginWithFacebook exchanges a Facebook access token and stores the SDK token.
func (a *AuthClient) LoginWithFacebook(body map[string]any) (*TokenResponse, *MicrogenError) {
	return a.postToken("/login/facebook", body)
}

// LoginWithRegolQR begins a Regol QR handshake. It is unauthenticated and does
// not touch the stored token.
func (a *AuthClient) LoginWithRegolQR(body map[string]any) (*RegolResponse, *MicrogenError) {
	resp, err := a.httpClient.Post("/login/regol/qr", body, nil)
	if err != nil {
		return nil, err
	}

	var out RegolResponse
	if err := decodeResponseBody(resp, &out); err != nil {
		return nil, err
	}

	return &out, nil
}
