package client

import (
	"errors"
	"net/http"
	"testing"
)

func TestTransactionCreateSession(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"sid":"sess-1"}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	session, err := txn.CreateSession()
	if err != nil {
		t.Fatalf("CreateSession returned error: %v", err)
	}
	if session.ID != "sess-1" {
		t.Fatalf("expected sid sess-1, got %q", session.ID)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPost || req.path != "/_txn/sessions" {
		t.Errorf("expected POST /_txn/sessions, got %s %s", req.method, req.path)
	}
	if req.header.Get("Authorization") != "Bearer tok123" {
		t.Errorf("expected bearer token, got %q", req.header.Get("Authorization"))
	}
}

func TestTransactionCloseSession(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	if err := txn.CloseSession(&Session{ID: "sess-1"}); err != nil {
		t.Fatalf("CloseSession returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodDelete || req.path != "/_txn/sessions/sess-1" {
		t.Errorf("expected DELETE /_txn/sessions/sess-1, got %s %s", req.method, req.path)
	}
}

func TestTransactionCreate(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":7,"status":"IN"}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	transaction, err := txn.CreateTransaction(&Session{ID: "sess-1"})
	if err != nil {
		t.Fatalf("CreateTransaction returned error: %v", err)
	}
	if transaction.ID != "7" {
		t.Errorf("expected id 7, got %q", transaction.ID)
	}
	if transaction.Status != "IN" {
		t.Errorf("expected status IN, got %q", transaction.Status)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPost || req.path != "/_txn/sessions/sess-1/txns" {
		t.Errorf("expected POST /_txn/sessions/sess-1/txns, got %s %s", req.method, req.path)
	}
}

func TestTransactionCreateAcceptsIDAlias(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"id":8,"status":"IN"}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	transaction, err := txn.CreateTransaction(&Session{ID: "s"})
	if err != nil {
		t.Fatalf("CreateTransaction returned error: %v", err)
	}
	if transaction.ID != "8" {
		t.Errorf("expected id 8 from alias, got %q", transaction.ID)
	}
}

func TestTransactionStatus(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"currentTxn":{"_id":7,"status":"IN"}}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	transaction, err := txn.GetTransactionStatus(&Session{ID: "sess-1"})
	if err != nil {
		t.Fatalf("GetTransactionStatus returned error: %v", err)
	}
	if transaction == nil || transaction.ID != "7" {
		t.Fatalf("expected transaction 7, got %#v", transaction)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodGet || req.path != "/_txn/sessions/sess-1/txns" {
		t.Errorf("expected GET /_txn/sessions/sess-1/txns, got %s %s", req.method, req.path)
	}
}

func TestTransactionStatusAbsent(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)

	transaction, err := txn.GetTransactionStatus(&Session{ID: "sess-1"})
	if err != nil {
		t.Fatalf("GetTransactionStatus returned error: %v", err)
	}
	if transaction != nil {
		t.Fatalf("expected nil transaction, got %#v", transaction)
	}
}

func TestTransactionCommitAndAbort(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{}`)

	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient(server.URL, store, 0)
	session := &Session{ID: "sess-1"}
	transaction := &Transaction{ID: "7"}

	if err := txn.Commit(session, transaction); err != nil {
		t.Fatalf("Commit returned error: %v", err)
	}
	commit := takeRequest(t, requests)
	if commit.method != http.MethodPatch || commit.path != "/_txn/sessions/sess-1/txns/7" {
		t.Errorf("expected PATCH /_txn/sessions/sess-1/txns/7, got %s %s", commit.method, commit.path)
	}

	if err := txn.Abort(session, transaction); err != nil {
		t.Fatalf("Abort returned error: %v", err)
	}
	abort := takeRequest(t, requests)
	if abort.method != http.MethodDelete || abort.path != "/_txn/sessions/sess-1/txns/7" {
		t.Errorf("expected DELETE /_txn/sessions/sess-1/txns/7, got %s %s", abort.method, abort.path)
	}
}

func TestTransactionRequiresToken(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"sid":"sess-1"}`)

	txn := NewTransactionClient(server.URL, NewTokenStore(), 0)
	_, err := txn.CreateSession()
	if err == nil {
		t.Fatal("expected an error when no token is stored")
	}
	if !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("expected KindInvalidArgument, got %v", err)
	}
}

func TestTransactionRejectsNilSession(t *testing.T) {
	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient("https://example.com", store, 0)

	if err := txn.CloseSession(nil); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("CloseSession(nil) = %v, want KindInvalidArgument", err)
	}
	if _, err := txn.CreateTransaction(nil); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("CreateTransaction(nil) = %v, want KindInvalidArgument", err)
	}
	if _, err := txn.GetTransactionStatus(nil); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("GetTransactionStatus(nil) = %v, want KindInvalidArgument", err)
	}
}

func TestTransactionRejectsNilTransaction(t *testing.T) {
	store := NewTokenStore()
	store.Set("tok123")
	txn := NewTransactionClient("https://example.com", store, 0)
	session := &Session{ID: "sess-1"}

	if err := txn.Commit(session, nil); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("Commit(session, nil) = %v, want KindInvalidArgument", err)
	}
	if err := txn.Abort(session, nil); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("Abort(session, nil) = %v, want KindInvalidArgument", err)
	}
	if err := txn.Commit(nil, &Transaction{ID: "7"}); !errors.Is(err, &MicrogenError{Kind: KindInvalidArgument}) {
		t.Errorf("Commit(nil, txn) = %v, want KindInvalidArgument", err)
	}
}
