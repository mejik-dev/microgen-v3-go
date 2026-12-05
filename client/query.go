package client

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mejik-dev/microgen-v3-go/options"
	"github.com/mejik-dev/microgen-v3-go/utils"
)

// QueryClient is the CRUD client for a single table / service. It also exposes
// the table's schema through the embedded Field sub-client.
//
// A QueryClient may be turned into a transactional client with WithTxn; every
// subsequent request then carries the `$sid` / `$txn` query parameters.
type QueryClient struct {
	url        string
	headers    map[string]string
	token      *TokenStore
	httpClient *HTTPClient

	// Field is the schema sub-client rooted at
	// "{baseURL}/tables/{table}/fields".
	Field *FieldClient

	sessionID string
	txnID     string
}

// NewQueryClient builds a QueryClient for the table URL (typically
// "{apiBase}/{tableName}"). The supplied headers are copied and never mutated.
// The Field sub-client is derived from the table URL. The Authorization header
// is taken from headers and is not refreshed from a token store.
func NewQueryClient(url string, headers map[string]string, timeout time.Duration) *QueryClient {
	return NewQueryClientWithToken(url, headers, nil, timeout)
}

// NewQueryClientWithToken builds a QueryClient that resolves the Authorization
// header from token on every request, so a client created before login
// authenticates as soon as a token is stored. token takes precedence over any
// Authorization entry in headers. The supplied headers are copied.
func NewQueryClientWithToken(url string, headers map[string]string, token *TokenStore, timeout time.Duration) *QueryClient {
	copied := copyHeaders(headers)
	if token != nil {
		// The token store is the single source of truth for Authorization on
		// token-aware clients, so a stale header entry cannot leak through.
		copied = withoutAuthorization(copied)
	}

	return &QueryClient{
		url:        url,
		headers:    copied,
		token:      token,
		httpClient: NewHTTPClient(url, copied, timeout),
		Field:      NewFieldClientWithToken(fieldsURL(url), copied, token, timeout),
	}
}

// WithContext returns a copy of the client that sends every request with ctx.
// The receiver is left untouched; use the returned value.
func (q *QueryClient) WithContext(ctx context.Context) *QueryClient {
	cloned := *q
	cloned.httpClient = q.httpClient.WithContext(ctx)
	if q.Field != nil {
		cloned.Field = q.Field.WithContext(ctx)
	}
	return &cloned
}

// WithTxn returns a copy of the client that appends `?$sid=…&$txn=…` to every
// request. The original client is left untouched.
func (q *QueryClient) WithTxn(sessionID, txnID string) *QueryClient {
	return &QueryClient{
		url:        q.url,
		headers:    copyHeaders(q.headers),
		token:      q.token,
		httpClient: q.httpClient,
		Field:      q.Field,
		sessionID:  sessionID,
		txnID:      txnID,
	}
}

// fieldsURL turns a table URL "{base}/{table}" into the schema collection URL
// "{base}/tables/{table}/fields". A URL without a table segment is returned as
// "{url}/fields".
func fieldsURL(tableURL string) string {
	trimmed := strings.TrimRight(tableURL, "/")
	idx := strings.LastIndex(trimmed, "/")
	if idx <= 0 || idx == len(trimmed)-1 {
		return trimmed + "/fields"
	}

	return trimmed[:idx] + "/tables/" + trimmed[idx+1:] + "/fields"
}

// withTxn appends the transaction parameters to an already-built path/query.
// Both a session and a transaction id must be present, mirroring the Rust SDK.
func (q *QueryClient) withTxn(path string) string {
	if q.sessionID == "" || q.txnID == "" {
		return path
	}

	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}

	return path + separator +
		"$sid=" + url.QueryEscape(q.sessionID) +
		"&$txn=" + url.QueryEscape(q.txnID)
}

// pathWithQuery joins a base path with a pre-built query string and applies the
// transaction parameters.
func (q *QueryClient) pathWithQuery(base, query string) string {
	if query != "" {
		if base == "" {
			base = "?" + query
		} else {
			base = base + "?" + query
		}
	}

	return q.withTxn(base)
}

// requestHeaders resolves the stored token into the Authorization header. The
// base headers are copied so the caller's map is never mutated.
func (q *QueryClient) requestHeaders() map[string]string {
	return resolveHeaders(q.headers, q.token)
}

// bulkHeaders copies the client headers and adds the bulk response header when
// a behavior is requested.
func (q *QueryClient) bulkHeaders(bulk options.BulkBehavior) map[string]string {
	headers := q.requestHeaders()

	if value := bulk.HeaderValue(); value != "" {
		headers["x-bulk-response-type"] = value
	}

	return headers
}

// buildFindQuery flattens a FindOptions into the query string expected by the
// API. Where-clause entries are promoted to the top level.
func buildFindQuery(opts *options.FindOptions) (string, *MicrogenError) {
	if opts == nil {
		return "", nil
	}

	filter := make(map[string]any)

	if opts.Or != nil {
		filter["$or"] = opts.Or
	}
	if opts.Skip != nil {
		filter["$skip"] = *opts.Skip
	}
	if opts.Limit != nil {
		filter["$limit"] = *opts.Limit
	}
	if opts.Sort != nil {
		filter["$sort"] = opts.Sort
	}
	if opts.Select != nil {
		filter["$select"] = opts.Select
	}
	if opts.Lookup != nil {
		filter["$lookup"] = opts.Lookup
	}
	for key, value := range opts.Where {
		filter[key] = value
	}

	query, err := utils.Marshal(filter)
	if err != nil {
		return "", serializationError(err)
	}

	return query, nil
}

// buildGetByIDQuery builds the $select / $lookup query for GetByID.
func buildGetByIDQuery(opts *options.GetByIDOptions) (string, *MicrogenError) {
	if opts == nil {
		return "", nil
	}

	filter := make(map[string]any)
	if opts.Select != nil {
		filter["$select"] = opts.Select
	}
	if opts.Lookup != nil {
		filter["$lookup"] = opts.Lookup
	}

	query, err := utils.Marshal(filter)
	if err != nil {
		return "", serializationError(err)
	}

	return query, nil
}

// buildCountQuery builds the $or / where query for Count.
func buildCountQuery(opts *options.CountOptions) (string, *MicrogenError) {
	if opts == nil {
		return "", nil
	}

	filter := make(map[string]any)
	if opts.Or != nil {
		filter["$or"] = opts.Or
	}
	for key, value := range opts.Where {
		filter[key] = value
	}

	query, err := utils.Marshal(filter)
	if err != nil {
		return "", serializationError(err)
	}

	return query, nil
}

// firstFindOption returns the first FindOptions, or nil when none was supplied.
func firstFindOption(opts []*options.FindOptions) *options.FindOptions {
	if len(opts) == 0 {
		return nil
	}
	return opts[0]
}

// firstGetByIDOption returns the first GetByIDOptions, or nil.
func firstGetByIDOption(opts []*options.GetByIDOptions) *options.GetByIDOptions {
	if len(opts) == 0 {
		return nil
	}
	return opts[0]
}

// firstCountOption returns the first CountOptions, or nil.
func firstCountOption(opts []*options.CountOptions) *options.CountOptions {
	if len(opts) == 0 {
		return nil
	}
	return opts[0]
}

// Find lists records matching the optional filter. Pagination metadata is read
// from the x-pagination-limit / x-pagination-skip response headers.
func (q *QueryClient) Find(opts ...*options.FindOptions) (*BulkResponse, *MicrogenError) {
	query, mgErr := buildFindQuery(firstFindOption(opts))
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := q.httpClient.Get(q.pathWithQuery("", query), q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMapSlice(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	limit, _ := strconv.Atoi(resp.Header.Get("x-pagination-limit"))
	skip, _ := strconv.Atoi(resp.Header.Get("x-pagination-skip"))

	return &BulkResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
		Limit:      limit,
		Skip:       skip,
	}, nil
}

// GetByID fetches a single record, honouring $select / $lookup options.
func (q *QueryClient) GetByID(id string, opts ...*options.GetByIDOptions) (*SingleResponse, *MicrogenError) {
	query, mgErr := buildGetByIDQuery(firstGetByIDOption(opts))
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := q.httpClient.Get(q.pathWithQuery("/"+url.PathEscape(id), query), q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// Create inserts a single record.
func (q *QueryClient) Create(body map[string]any) (*SingleResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Post(q.withTxn(""), body, q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// CreateMany inserts several records at once. body is typically a slice of
// maps. The bulk parameter controls the response shape: BulkNone yields the
// created records in Data, while BulkCount/BulkTotal yield an affected Count.
func (q *QueryClient) CreateMany(body any, bulk options.BulkBehavior) (*BulkResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Post(q.withTxn(""), body, q.bulkHeaders(bulk))
	if mgErr != nil {
		return nil, mgErr
	}

	data, count, mgErr := decodeBulk(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &BulkResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
		Count:      count,
	}, nil
}

// UpdateByID patches a single record. body may be a map[string]any or an
// *options.UpdateBody (supporting $inc).
func (q *QueryClient) UpdateByID(id string, body any) (*SingleResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Patch(q.withTxn("/"+url.PathEscape(id)), body, q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// UpdateMany patches several records. body may be a map[string]any or an
// *options.UpdateBody (supporting $inc); the API also accepts a slice of
// records each carrying its own "_id". The bulk parameter controls the response
// shape.
func (q *QueryClient) UpdateMany(body any, bulk options.BulkBehavior) (*BulkResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Patch(q.withTxn(""), body, q.bulkHeaders(bulk))
	if mgErr != nil {
		return nil, mgErr
	}

	data, count, mgErr := decodeBulk(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &BulkResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
		Count:      count,
	}, nil
}

// DeleteByID removes a single record.
func (q *QueryClient) DeleteByID(id string) (*SingleResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Delete(q.withTxn("/"+url.PathEscape(id)), q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// DeleteMany removes several records identified by ?recordIds=a,b,c. The bulk
// parameter controls the response shape.
func (q *QueryClient) DeleteMany(ids []string, bulk options.BulkBehavior) (*BulkResponse, *MicrogenError) {
	escaped := make([]string, 0, len(ids))
	for _, id := range ids {
		escaped = append(escaped, url.QueryEscape(id))
	}

	path := q.withTxn("?recordIds=" + strings.Join(escaped, ","))

	resp, mgErr := q.httpClient.Delete(path, q.bulkHeaders(bulk))
	if mgErr != nil {
		return nil, mgErr
	}

	data, count, mgErr := decodeBulk(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &BulkResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
		Count:      count,
	}, nil
}

// Link attaches related records to a record using the LINK method.
func (q *QueryClient) Link(id string, body map[string]any) (*SingleResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Send("LINK", q.withTxn("/"+url.PathEscape(id)), body, q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// Unlink detaches related records from a record using the UNLINK method.
func (q *QueryClient) Unlink(id string, body map[string]any) (*SingleResponse, *MicrogenError) {
	resp, mgErr := q.httpClient.Send("UNLINK", q.withTxn("/"+url.PathEscape(id)), body, q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	data, mgErr := asMap(resp.Data)
	if mgErr != nil {
		return nil, mgErr
	}

	return &SingleResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Data:       data,
	}, nil
}

// Count returns the number of records matching the optional filter.
func (q *QueryClient) Count(opts ...*options.CountOptions) (*CountResponse, *MicrogenError) {
	query, mgErr := buildCountQuery(firstCountOption(opts))
	if mgErr != nil {
		return nil, mgErr
	}

	resp, mgErr := q.httpClient.Get(q.pathWithQuery("/count", query), q.requestHeaders())
	if mgErr != nil {
		return nil, mgErr
	}

	var payload struct {
		Count int64 `json:"count"`
	}
	if mgErr := decodeResponseBody(resp, &payload); mgErr != nil {
		return nil, mgErr
	}

	return &CountResponse{
		Status:     resp.StatusCode,
		StatusText: resp.StatusText,
		Count:      payload.Count,
	}, nil
}
