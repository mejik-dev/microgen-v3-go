package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mejik-dev/microgen-v3-go/options"
)

func TestLoginStoresToken(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"token":"tok123","user":{"_id":"u1","email":"a@b.c"}}`)

	store := NewTokenStore()
	auth := NewAuthClient(server.URL, store, 0)

	resp, err := auth.Login(map[string]interface{}{"email": "a@b.c", "password": "x"})
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if resp.Token != "tok123" {
		t.Errorf("expected token tok123, got %q", resp.Token)
	}
	if store.Get() != "tok123" {
		t.Errorf("expected stored token, got %q", store.Get())
	}
	if auth.Token() != "tok123" {
		t.Errorf("expected auth.Token() tok123, got %q", auth.Token())
	}

	req := takeRequest(t, requests)
	if req.path != "/login" || req.method != http.MethodPost {
		t.Errorf("expected POST /login, got %s %s", req.method, req.path)
	}
	if req.header.Get("Authorization") != "" {
		t.Errorf("login must not send Authorization, got %q", req.header.Get("Authorization"))
	}
}

func TestLogoutClearsToken(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"token":"","user":{}}`)

	store := NewTokenStore()
	store.Set("tok123")
	auth := NewAuthClient(server.URL, store, 0)

	if _, err := auth.Logout(); err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}
	if store.Get() != "" {
		t.Errorf("expected token to be cleared, got %q", store.Get())
	}

	req := takeRequest(t, requests)
	if req.path != "/logout" || req.method != http.MethodPost {
		t.Errorf("expected POST /logout, got %s %s", req.method, req.path)
	}
	if req.header.Get("Authorization") != "Bearer tok123" {
		t.Errorf("expected bearer token, got %q", req.header.Get("Authorization"))
	}
}

func TestUserAppendsLookup(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"u1"}`)

	store := NewTokenStore()
	store.Set("tok123")
	auth := NewAuthClient(server.URL, store, 0)

	resp, err := auth.User(options.User().SetLookup("*"))
	if err != nil {
		t.Fatalf("User returned error: %v", err)
	}
	if resp["_id"] != "u1" {
		t.Errorf("unexpected user: %#v", resp)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodGet || req.path != "/user" {
		t.Errorf("expected GET /user, got %s %s", req.method, req.path)
	}
	if !strings.Contains(req.rawQuery, "%24lookup") {
		t.Errorf("expected $lookup in query, got %q", req.rawQuery)
	}
}

func TestUpdateUserSendsPatch(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"u1","firstName":"Ega"}`)

	store := NewTokenStore()
	store.Set("tok123")
	auth := NewAuthClient(server.URL, store, 0)

	if _, err := auth.Update(map[string]interface{}{"firstName": "Ega"}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPatch || req.path != "/user" {
		t.Errorf("expected PATCH /user, got %s %s", req.method, req.path)
	}
}

func TestVerifyTokenDoesNotMutateStoredToken(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"token":"fresh","user":{}}`)

	store := NewTokenStore()
	store.Set("old")
	auth := NewAuthClient(server.URL, store, 0)

	if _, err := auth.VerifyToken(); err != nil {
		t.Fatalf("VerifyToken returned error: %v", err)
	}
	if store.Get() != "old" {
		t.Errorf("VerifyToken must not change the stored token, got %q", store.Get())
	}

	req := takeRequest(t, requests)
	if req.path != "/verify-token" {
		t.Errorf("expected /verify-token, got %s", req.path)
	}
}

func TestChangePassword(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"message":"ok"}`)

	store := NewTokenStore()
	store.Set("tok123")
	auth := NewAuthClient(server.URL, store, 0)

	resp, err := auth.ChangePassword(map[string]interface{}{"password": "new"})
	if err != nil {
		t.Fatalf("ChangePassword returned error: %v", err)
	}
	if resp.Message != "ok" {
		t.Errorf("expected message ok, got %q", resp.Message)
	}

	req := takeRequest(t, requests)
	if req.path != "/change-password" {
		t.Errorf("expected /change-password, got %s", req.path)
	}
}

func TestLoginWithRegolQRIsUnauthenticated(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"content":"qr-data"}`)

	store := NewTokenStore()
	store.Set("should-not-be-sent")
	auth := NewAuthClient(server.URL, store, 0)

	resp, err := auth.LoginWithRegolQR(map[string]interface{}{"deviceId": "d1"})
	if err != nil {
		t.Fatalf("LoginWithRegolQR returned error: %v", err)
	}
	if resp.Content != "qr-data" {
		t.Errorf("expected qr-data, got %q", resp.Content)
	}

	req := takeRequest(t, requests)
	if req.path != "/login/regol/qr" {
		t.Errorf("expected /login/regol/qr, got %s", req.path)
	}
	if req.header.Get("Authorization") != "" {
		t.Errorf("regol QR login must not send Authorization, got %q", req.header.Get("Authorization"))
	}
}

func TestSocialLoginPaths(t *testing.T) {
	cases := []struct {
		name string
		path string
		call func(*AuthClient) *MicrogenError
	}{
		{"google", "/login/google", func(a *AuthClient) *MicrogenError {
			_, err := a.LoginWithGoogle(map[string]interface{}{"idToken": "x"})
			return err
		}},
		{"facebook", "/login/facebook", func(a *AuthClient) *MicrogenError {
			_, err := a.LoginWithFacebook(map[string]interface{}{"accessToken": "x"})
			return err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, requests := newCaptureServer(t, 200, `{"token":"t","user":{}}`)
			auth := NewAuthClient(server.URL, NewTokenStore(), 0)

			if err := tc.call(auth); err != nil {
				t.Fatalf("call returned error: %v", err)
			}
			if req := takeRequest(t, requests); req.path != tc.path {
				t.Errorf("expected %s, got %s", tc.path, req.path)
			}
		})
	}
}

func TestRegisterStoresToken(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"token":"reg","user":{"email":"new@b.c"}}`)

	store := NewTokenStore()
	auth := NewAuthClient(server.URL, store, 0)

	if _, err := auth.Register(map[string]interface{}{"email": "new@b.c"}); err != nil {
		t.Fatalf("Register returned error: %v", err)
	}
	if store.Get() != "reg" {
		t.Errorf("expected stored token reg, got %q", store.Get())
	}

	req := takeRequest(t, requests)
	if req.path != "/register" {
		t.Errorf("expected /register, got %s", req.path)
	}
}
