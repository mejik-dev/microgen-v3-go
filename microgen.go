// Package microgen provides the official Go SDK for the Microgen API, a
// no-code backend platform. NewClient returns a Client whose Auth, Storage,
// Realtime and Transactions sub-clients share a single bearer token store, and
// whose Service method returns per-table CRUD clients.
package microgen

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mejik-dev/microgen-v3-go/client"
)

// ClientOptions configures a Microgen client. Only APIKey is required; every
// other field falls back to a production default.
type ClientOptions struct {
	APIKey    string        // required
	Host      string        // default "v3.microgen.id"
	IsSecure  *bool         // default true → https/wss
	QueryURL  string        // default "{scheme}://database-query.{host}/api/v1/"
	StreamURL string        // default "{wsScheme}://database-stream.{host}"
	Timeout   time.Duration // default 30s
}

// Client is the main entry point for the Microgen SDK.
type Client struct {
	Auth         *client.AuthClient
	Storage      *client.StorageClient
	Realtime     *client.RealtimeClient
	Transactions *client.TransactionClient

	queryURL string
	timeout  time.Duration

	ctx   context.Context
	token *client.TokenStore
}

const (
	defaultHost     = "v3.microgen.id"
	defaultTimeout  = 30 * time.Second
	defaultQueryURL = "https://database-query.v3.microgen.id/api/v1"
	defaultStream   = "https://database-stream.v3.microgen.id"
)

// DefaultURL returns the default database query base URL.
func DefaultURL() string {
	return defaultQueryURL
}

// DefaultStreamURL returns the default realtime stream base URL.
func DefaultStreamURL() string {
	return defaultStream
}

// NewClient builds a Client from opts. It returns an error when APIKey is
// empty. Auth, Storage, Transactions and every Service query client share a
// single token store, so logging in through Auth authenticates all of them.
func NewClient(opts ClientOptions) (*Client, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, fmt.Errorf("microgen: apiKey is required")
	}

	secure := true
	if opts.IsSecure != nil {
		secure = *opts.IsSecure
	}

	scheme := "https"
	wsScheme := "wss"
	if !secure {
		scheme = "http"
		wsScheme = "ws"
	}

	host := opts.Host
	if host == "" {
		host = defaultHost
	}

	queryURL := opts.QueryURL
	if queryURL == "" {
		queryURL = scheme + "://database-query." + host + "/api/v1/"
	}
	baseURL := strings.TrimRight(queryURL, "/") + "/" + opts.APIKey

	streamURL := opts.StreamURL
	if streamURL == "" {
		streamURL = wsScheme + "://database-stream." + host
	}

	timeout := opts.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}

	token := client.NewTokenStore()

	return &Client{
		Auth:         client.NewAuthClient(baseURL+"/auth", token, timeout),
		Storage:      client.NewStorageClient(baseURL+"/storage", token, timeout),
		Realtime:     client.NewRealtimeClient(streamURL, opts.APIKey, token),
		Transactions: client.NewTransactionClient(baseURL, token, timeout),
		queryURL:     baseURL,
		timeout:      timeout,
		token:        token,
	}, nil
}

// WithContext returns a copy of the client whose HTTP requests use ctx. The
// receiver is left untouched; use the returned value. Realtime subscriptions
// are unaffected by ctx; use Realtime.GetTableIDContext for metadata calls.
func (c *Client) WithContext(ctx context.Context) *Client {
	cloned := *c
	cloned.ctx = ctx
	cloned.Auth = c.Auth.WithContext(ctx)
	cloned.Storage = c.Storage.WithContext(ctx)
	cloned.Transactions = c.Transactions.WithContext(ctx)
	return &cloned
}

// Token returns the currently stored bearer token, or "" when unset.
func (c *Client) Token() string {
	return c.token.Get()
}

// SaveToken stores a bearer token for subsequent authenticated requests.
func (c *Client) SaveToken(token string) {
	c.token.Set(token)
}

// Service returns a CRUD client for the named table. The client resolves the
// shared bearer token on every request, so a service created before login is
// authenticated after it.
func (c *Client) Service(name string) *client.QueryClient {
	svc := client.NewQueryClientWithToken(c.queryURL+"/"+name, nil, c.token, c.timeout)
	if c.ctx != nil {
		svc = svc.WithContext(c.ctx)
	}
	return svc
}
