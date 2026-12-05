package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mejik-dev/microgen-v3-go/options"
	"github.com/mejik-dev/microgen-v3-go/utils"

	"github.com/centrifugal/centrifuge-go"
)

// realtimeMetadataTimeout bounds the HTTP calls that resolve channel metadata.
const realtimeMetadataTimeout = 30 * time.Second

// RealtimeClient manages WebSocket subscriptions for database change events
// (query channels) and Regol authentication events (auth channels) over
// centrifuge-go.
//
// Every call to Subscribe/SubscribeRegol opens its own connection and returns
// a unique key. The live connection is stored under that exact key so that
// Unsubscribe/UnsubscribeRegol can tear it down again. Re-subscribing to the
// same table or device disconnects the previous connection first.
type RealtimeClient struct {
	streamURL string
	apiKey    string
	token     *TokenStore

	httpClient *HTTPClient

	mu                 sync.Mutex
	counter            uint64
	subscriptions      map[string]*centrifuge.Client
	regolSubscriptions map[string]*centrifuge.Client
	tableKeys          map[string]string
	deviceKeys         map[string]string
}

// NewRealtimeClient builds a RealtimeClient for streamURL (an http(s) base URL)
// authenticated with apiKey. token is the shared token store and may be nil.
func NewRealtimeClient(streamURL, apiKey string, token *TokenStore) *RealtimeClient {
	r := &RealtimeClient{
		streamURL:          streamURL,
		apiKey:             apiKey,
		token:              token,
		subscriptions:      make(map[string]*centrifuge.Client),
		regolSubscriptions: make(map[string]*centrifuge.Client),
		tableKeys:          make(map[string]string),
		deviceKeys:         make(map[string]string),
	}
	r.httpClient = NewHTTPClient(r.channelBaseURL()+"/channel/"+apiKey, nil, realtimeMetadataTimeout)
	return r
}

// GetTableID resolves a human-readable table name to its numeric table ID via
// the channel endpoint. The returned channel name is expected to be shaped like
// "...:{table_id}:..." and its second segment is returned.
func (r *RealtimeClient) GetTableID(tableName string) (string, error) {
	return r.GetTableIDContext(context.Background(), tableName)
}

// GetTableIDContext is GetTableID bound to ctx, so callers can bound or cancel
// the metadata request.
func (r *RealtimeClient) GetTableIDContext(ctx context.Context, tableName string) (string, error) {
	httpClient := r.httpClient
	if httpClient == nil {
		httpClient = NewHTTPClient(r.channelBaseURL()+"/channel/"+r.apiKey, nil, realtimeMetadataTimeout)
	}
	httpClient = httpClient.WithContext(ctx)

	resp, httpErr := httpClient.Get("/"+url.PathEscape(tableName), nil)
	if httpErr != nil {
		return "", fmt.Errorf("realtime: failed to resolve table %q: %w", tableName, httpErr)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		return "", fmt.Errorf("realtime: unexpected response resolving table %q", tableName)
	}

	name, ok := data["name"].(string)
	if !ok || name == "" {
		return "", fmt.Errorf("realtime: missing channel name for table %q", tableName)
	}

	parts := strings.Split(name, ":")
	if len(parts) < 2 || parts[1] == "" {
		return "", fmt.Errorf("realtime: malformed channel name %q", name)
	}

	return parts[1], nil
}

// Subscribe attaches opts to the query channel for tableID and returns the key
// identifying the connection.
func (r *RealtimeClient) Subscribe(tableID string, opts options.SubscribeOptions) (string, error) {
	return r.startSubscription(tableID, r.queryChannel(tableID, opts), opts, false)
}

// Unsubscribe tears down the query subscription created under key.
func (r *RealtimeClient) Unsubscribe(key string) error {
	return r.removeSubscription(key, false)
}

// SubscribeRegol attaches opts to the Regol auth channel for deviceID and
// returns the key identifying the connection.
func (r *RealtimeClient) SubscribeRegol(deviceID string, opts options.SubscribeOptions) (string, error) {
	return r.startSubscription(deviceID, r.regolChannel(deviceID, opts), opts, true)
}

// UnsubscribeRegol tears down the Regol subscription created under key.
func (r *RealtimeClient) UnsubscribeRegol(key string) error {
	return r.removeSubscription(key, true)
}

// Close disconnects every live subscription. It is safe to call before
// anything has been subscribed.
func (r *RealtimeClient) Close() error {
	r.mu.Lock()
	clients := make([]*centrifuge.Client, 0, len(r.subscriptions)+len(r.regolSubscriptions))
	for _, client := range r.subscriptions {
		clients = append(clients, client)
	}
	for _, client := range r.regolSubscriptions {
		clients = append(clients, client)
	}
	r.subscriptions = make(map[string]*centrifuge.Client)
	r.regolSubscriptions = make(map[string]*centrifuge.Client)
	r.tableKeys = make(map[string]string)
	r.deviceKeys = make(map[string]string)
	r.mu.Unlock()

	var firstErr error
	for _, client := range clients {
		if client == nil {
			continue
		}
		if err := client.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ensureStateLocked lazily initialises the tracking maps so a zero-value
// RealtimeClient cannot panic. The caller must hold r.mu.
func (r *RealtimeClient) ensureStateLocked() {
	if r.subscriptions == nil {
		r.subscriptions = make(map[string]*centrifuge.Client)
	}
	if r.regolSubscriptions == nil {
		r.regolSubscriptions = make(map[string]*centrifuge.Client)
	}
	if r.tableKeys == nil {
		r.tableKeys = make(map[string]string)
	}
	if r.deviceKeys == nil {
		r.deviceKeys = make(map[string]string)
	}
}

// startSubscription opens a connection for channel, registers the option
// callbacks, stores the live client under a fresh key and returns that key.
func (r *RealtimeClient) startSubscription(target, channel string, opts options.SubscribeOptions, regol bool) (string, error) {
	r.cancelTarget(target, regol)

	client := centrifuge.NewJsonClient(r.wsURL(), centrifuge.DefaultConfig())
	client.OnConnect(&eventHandler{onConnect: opts.OnConnect})
	client.OnDisconnect(&eventHandler{onDisconnect: opts.OnDisconnect})
	client.OnError(&eventHandler{onError: opts.OnError})

	sub, err := client.NewSubscription(channel)
	if err != nil {
		_ = client.Close()
		return "", websocketError("failed to create subscription", err)
	}
	sub.OnPublish(&subEventHandler{onMessage: opts.OnMessage})

	if err := client.Connect(); err != nil {
		_ = client.Close()
		return "", websocketError("failed to connect", err)
	}
	if err := sub.Subscribe(); err != nil {
		_ = client.Close()
		return "", websocketError("failed to subscribe", err)
	}

	r.mu.Lock()
	r.ensureStateLocked()
	r.counter++
	key := fmt.Sprintf("%s-%d", target, r.counter)
	if regol {
		r.regolSubscriptions[key] = client
		r.deviceKeys[target] = key
	} else {
		r.subscriptions[key] = client
		r.tableKeys[target] = key
	}
	r.mu.Unlock()

	return key, nil
}

// cancelTarget disconnects and forgets any existing connection for target.
func (r *RealtimeClient) cancelTarget(target string, regol bool) {
	r.mu.Lock()
	var previous *centrifuge.Client
	if regol {
		if key, ok := r.deviceKeys[target]; ok {
			previous = r.regolSubscriptions[key]
			delete(r.regolSubscriptions, key)
			delete(r.deviceKeys, target)
		}
	} else {
		if key, ok := r.tableKeys[target]; ok {
			previous = r.subscriptions[key]
			delete(r.subscriptions, key)
			delete(r.tableKeys, target)
		}
	}
	r.mu.Unlock()

	if previous != nil {
		_ = previous.Disconnect()
	}
}

// removeSubscription detaches the subscription stored under key and
// disconnects its connection.
func (r *RealtimeClient) removeSubscription(key string, regol bool) error {
	r.mu.Lock()
	subscriptions := r.subscriptions
	keys := r.tableKeys
	if regol {
		subscriptions = r.regolSubscriptions
		keys = r.deviceKeys
	}

	client, ok := subscriptions[key]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("realtime: subscription %q not found", key)
	}

	delete(subscriptions, key)
	for target, targetKey := range keys {
		if targetKey == key {
			delete(keys, target)
			break
		}
	}
	r.mu.Unlock()

	if client == nil {
		return nil
	}
	return client.Disconnect()
}

// wsURL converts the stream base URL into a WebSocket URL and appends the
// stored bearer token only when one is present.
func (r *RealtimeClient) wsURL() string {
	parsed, err := url.Parse(r.streamURL)
	if err != nil {
		return ""
	}

	switch parsed.Scheme {
	case "http":
		parsed.Scheme = "ws"
	case "https":
		parsed.Scheme = "wss"
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/") +
		"/connection/" + url.PathEscape(r.apiKey) + "/websocket"

	query := parsed.Query()
	if token := r.storedToken(); token != "" {
		query.Set("token", token)
	}
	parsed.RawQuery = query.Encode()

	return parsed.String()
}

// channelBaseURL derives the HTTP base used to resolve channel metadata from
// the stream URL.
func (r *RealtimeClient) channelBaseURL() string {
	parsed, err := url.Parse(r.streamURL)
	if err != nil {
		return ""
	}

	switch parsed.Scheme {
	case "ws":
		parsed.Scheme = "http"
	case "wss":
		parsed.Scheme = "https"
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")

	return parsed.String()
}

// queryChannel builds "query:{tableID}:{event}" and appends the serialized
// where clause when one is supplied.
func (r *RealtimeClient) queryChannel(tableID string, opts options.SubscribeOptions) string {
	channel := "query:" + tableID + ":" + r.eventName(opts.Event)
	if len(opts.Where) > 0 {
		if query, err := utils.Marshal(map[string]any(opts.Where)); err == nil && query != "" {
			channel += ":" + query
		}
	}
	return channel
}

// regolChannel builds "auth:{deviceID}:{event}".
func (r *RealtimeClient) regolChannel(deviceID string, opts options.SubscribeOptions) string {
	return "auth:" + deviceID + ":" + r.eventName(opts.Event)
}

// eventName falls back to the wildcard event when none is supplied.
func (r *RealtimeClient) eventName(event string) string {
	if event == "" {
		return options.RealtimeAll
	}
	return event
}

// storedToken returns the shared token, tolerating a nil store.
func (r *RealtimeClient) storedToken() string {
	return r.token.Get()
}

// eventHandler adapts the centrifuge client callbacks to the callbacks carried
// by options.SubscribeOptions.
type eventHandler struct {
	onConnect    func()
	onDisconnect func()
	onError      func(event string, payload map[string]any) error
}

func (h *eventHandler) OnConnect(_ *centrifuge.Client, _ centrifuge.ConnectEvent) {
	if h.onConnect != nil {
		h.onConnect()
	}
}

func (h *eventHandler) OnDisconnect(_ *centrifuge.Client, _ centrifuge.DisconnectEvent) {
	if h.onDisconnect != nil {
		h.onDisconnect()
	}
}

func (h *eventHandler) OnError(_ *centrifuge.Client, e centrifuge.ErrorEvent) {
	if h.onError == nil {
		return
	}
	_ = h.onError(options.RealtimeError, map[string]any{"message": e.Message})
}

// subEventHandler adapts a channel publication to the OnMessage callback.
type subEventHandler struct {
	onMessage func(event string, payload map[string]any) error
}

func (s *subEventHandler) OnPublish(_ *centrifuge.Subscription, e centrifuge.PublishEvent) {
	if s.onMessage == nil {
		return
	}

	var msg Message
	if err := json.Unmarshal(e.Data, &msg); err != nil {
		return
	}

	_ = s.onMessage(msg.Event, msg.Payload)
}

// Message is the shape published to realtime channels.
type Message struct {
	Event   string         `json:"eventType"`
	Payload map[string]any `json:"payload"`
}
