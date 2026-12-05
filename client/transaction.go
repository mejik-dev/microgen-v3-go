package client

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// Session is a server-side database session that groups one or more
// transactions. Sessions expire server-side after roughly one minute.
type Session struct {
	ID string
}

// Transaction is a single transaction inside a Session. ID is the numeric
// server identifier rendered as a string.
type Transaction struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// TransactionClient manages the session and transaction lifecycle. Every
// operation requires an authenticated bearer token, read from the shared
// TokenStore on each request so tokens set by the auth client are picked up
// automatically.
type TransactionClient struct {
	token      *TokenStore
	httpClient *HTTPClient
}

// NewTransactionClient builds a TransactionClient rooted at baseURL (the API
// base URL including the API key path segment).
func NewTransactionClient(baseURL string, token *TokenStore, timeout time.Duration) *TransactionClient {
	return &TransactionClient{
		token:      token,
		httpClient: NewHTTPClient(baseURL, nil, timeout),
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (t *TransactionClient) WithContext(ctx context.Context) *TransactionClient {
	cloned := *t
	cloned.httpClient = t.httpClient.WithContext(ctx)
	return &cloned
}

// txnRecord is the wire shape shared by the create and status endpoints. The
// numeric identifier may arrive as either "_id" or "id".
type txnRecord struct {
	ID     int64  `json:"_id"`
	IDAlt  int64  `json:"id"`
	Status string `json:"status"`
}

// txnFirstNonZero returns the first non-zero identifier, falling back to the
// alternate alias when the primary key is absent from the payload.
func txnFirstNonZero(id, alt int64) int64 {
	if id != 0 {
		return id
	}
	return alt
}

// txnFromRecord converts a decoded txnRecord into the public Transaction type.
func txnFromRecord(record txnRecord) *Transaction {
	return &Transaction{
		ID:     strconv.FormatInt(txnFirstNonZero(record.ID, record.IDAlt), 10),
		Status: record.Status,
	}
}

// authHeaders builds the Authorization header from the stored token. Every
// transaction endpoint requires a non-empty token.
func (t *TransactionClient) authHeaders() (map[string]string, *MicrogenError) {
	if t.token == nil {
		return nil, invalidArgument("authentication token is required for transactions")
	}

	token := t.token.Get()
	if strings.TrimSpace(token) == "" {
		return nil, invalidArgument("authentication token is required for transactions")
	}

	return bearerHeader(token), nil
}

// sessionsPath is the collection URL for sessions.
func (t *TransactionClient) sessionsPath() string {
	return "/_txn/sessions"
}

// sessionPath is the URL for a single session.
func (t *TransactionClient) sessionPath(session *Session) string {
	return t.sessionsPath() + "/" + session.ID
}

// txnsPath is the collection URL for transactions within a session.
func (t *TransactionClient) txnsPath(session *Session) string {
	return t.sessionPath(session) + "/txns"
}

// txnPath is the URL for a single transaction within a session.
func (t *TransactionClient) txnPath(session *Session, txn *Transaction) string {
	return t.txnsPath(session) + "/" + txn.ID
}

// CreateSession creates a new session and returns its server-assigned id.
func (t *TransactionClient) CreateSession() (*Session, *MicrogenError) {
	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := t.httpClient.Post(t.sessionsPath(), map[string]any{}, headers)
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	sid, _ := data["sid"].(string)
	return &Session{ID: sid}, nil
}

// CloseSession destroys a session on the server.
func (t *TransactionClient) CloseSession(session *Session) *MicrogenError {
	if session == nil {
		return invalidArgument("session is required")
	}

	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return mgErr
	}

	if _, mgErr := t.httpClient.Delete(t.sessionPath(session), headers); mgErr != nil {
		return mgErr
	}

	return nil
}

// CreateTransaction creates a transaction inside session.
func (t *TransactionClient) CreateTransaction(session *Session) (*Transaction, *MicrogenError) {
	if session == nil {
		return nil, invalidArgument("session is required")
	}

	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := t.httpClient.Post(t.txnsPath(session), map[string]any{}, headers)
	if mgErr != nil {
		return nil, mgErr
	}

	var record txnRecord
	if mgErr := decodeResponseBody(resp, &record); mgErr != nil {
		return nil, mgErr
	}

	return txnFromRecord(record), nil
}

// GetTransactionStatus returns the current transaction for session, or
// (nil, nil) when the session has no active transaction.
func (t *TransactionClient) GetTransactionStatus(session *Session) (*Transaction, *MicrogenError) {
	if session == nil {
		return nil, invalidArgument("session is required")
	}

	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := t.httpClient.Get(t.txnsPath(session), headers)
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	raw, present := data["currentTxn"]
	if !present || raw == nil {
		return nil, nil
	}

	var record txnRecord
	if mgErr := decodeInto(raw, &record); mgErr != nil {
		return nil, mgErr
	}

	return txnFromRecord(record), nil
}

// Commit makes the transaction's changes permanent.
func (t *TransactionClient) Commit(session *Session, txn *Transaction) *MicrogenError {
	if session == nil {
		return invalidArgument("session is required")
	}
	if txn == nil {
		return invalidArgument("transaction is required")
	}

	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return mgErr
	}

	if _, mgErr := t.httpClient.Patch(t.txnPath(session, txn), map[string]any{}, headers); mgErr != nil {
		return mgErr
	}

	return nil
}

// Abort rolls back the transaction, discarding its changes.
func (t *TransactionClient) Abort(session *Session, txn *Transaction) *MicrogenError {
	if session == nil {
		return invalidArgument("session is required")
	}
	if txn == nil {
		return invalidArgument("transaction is required")
	}

	headers, mgErr := t.authHeaders()
	if mgErr != nil {
		return mgErr
	}

	if _, mgErr := t.httpClient.Delete(t.txnPath(session, txn), headers); mgErr != nil {
		return mgErr
	}

	return nil
}
