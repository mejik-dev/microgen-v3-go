package microgen

import (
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

	apiKey   string
	queryURL string
	timeout  time.Duration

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

// NewClient builds a Client from options. It returns an error when APIKey is
// empty. Auth, Storage and Transactions share a single token store, so logging
// in through Auth authenticates every other client.
func NewClient(options ClientOptions) (*Client, error) {
	if strings.TrimSpace(options.APIKey) == "" {
		return nil, fmt.Errorf("microgen: apiKey is required")
	}

	secure := true
	if options.IsSecure != nil {
		secure = *options.IsSecure
	}

	scheme := "https"
	wsScheme := "wss"
	if !secure {
		scheme = "http"
		wsScheme = "ws"
	}

	host := options.Host
	if host == "" {
		host = defaultHost
	}

	queryURL := options.QueryURL
	if queryURL == "" {
		queryURL = scheme + "://database-query." + host + "/api/v1/"
	}
	baseURL := strings.TrimRight(queryURL, "/") + "/" + options.APIKey

	streamURL := options.StreamURL
	if streamURL == "" {
		streamURL = wsScheme + "://database-stream." + host
	}

	timeout := options.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}

	token := client.NewTokenStore()

	return &Client{
		Auth:         client.NewAuthClient(baseURL+"/auth", token, timeout),
		Storage:      client.NewStorageClient(baseURL+"/storage", token, timeout),
		Realtime:     client.NewRealtimeClient(streamURL, options.APIKey, token),
		Transactions: client.NewTransactionClient(baseURL, token, timeout),
		apiKey:       options.APIKey,
		queryURL:     baseURL,
		timeout:      timeout,
		token:        token,
	}, nil
}

// Token returns the currently stored bearer token, or "" when unset.
func (c *Client) Token() string {
	return c.token.Get()
}

// SaveToken stores a bearer token for subsequent authenticated requests.
func (c *Client) SaveToken(token string) {
	c.token.Set(token)
}

// Service returns a CRUD client for the named table. A fresh header map is
// built for each call so the shared state is never mutated.
func (c *Client) Service(name string) *client.QueryClient {
	return client.NewQueryClient(c.queryURL+"/"+name, c.headers(), c.timeout)
}

// headers builds a fresh Authorization header map from the shared token store.
func (c *Client) headers() map[string]string {
	headers := map[string]string{}
	if token := c.token.Get(); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return headers
}
