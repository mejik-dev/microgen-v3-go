package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/mejik-dev/microgen-v3-go/options"
)

func TestFindBuildsQueryAndReadsPagination(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"},{"_id":"2"}]`, map[string]string{
		"x-pagination-limit": "10",
		"x-pagination-skip":  "2",
	})

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.Find(options.Find().
		SetLimit(10).
		SetSkip(2).
		SetSelect([]any{"name", "notes"}).
		SetWhere(options.WhereClause{"name": &options.FieldFilter{Ne: "Ega"}}))
	if err != nil {
		t.Fatalf("Find returned error: %v", err)
	}

	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 records, got %d", len(resp.Data))
	}
	if resp.Limit != 10 || resp.Skip != 2 {
		t.Fatalf("expected limit=10 skip=2, got limit=%d skip=%d", resp.Limit, resp.Skip)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodGet {
		t.Errorf("expected GET, got %s", req.method)
	}
	if !strings.Contains(req.rawQuery, "name[%24ne]=Ega") {
		t.Errorf("expected name[%%24ne]=Ega in query, got %q", req.rawQuery)
	}
	if !strings.Contains(req.rawQuery, "%24limit=10") {
		t.Errorf("expected %%24limit=10 in query, got %q", req.rawQuery)
	}
	if !strings.Contains(req.rawQuery, "%24select[]=name") {
		t.Errorf("expected %%24select[]=name in query, got %q", req.rawQuery)
	}
}

func TestGetByIDAppliesLookupAndSelect(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"abc"}`)

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.GetByID("abc", options.GetByID().
		SetLookup([]any{"categories"}).
		SetSelect([]any{"name"}))
	if err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	if resp.Data["_id"] != "abc" {
		t.Fatalf("unexpected data: %#v", resp.Data)
	}

	req := takeRequest(t, requests)
	if req.path != "/abc" {
		t.Errorf("expected path /abc, got %s", req.path)
	}
	if !strings.Contains(req.rawQuery, "%24lookup") {
		t.Errorf("expected $lookup in query, got %q", req.rawQuery)
	}
	if !strings.Contains(req.rawQuery, "%24select") {
		t.Errorf("expected $select in query, got %q", req.rawQuery)
	}
}

func TestCreateSendsJSONBody(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1","name":"Post"}`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.Create(map[string]any{"name": "Post"}); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPost {
		t.Errorf("expected POST, got %s", req.method)
	}
	if req.header.Get("Content-Type") != "application/json" {
		t.Errorf("expected JSON content type, got %q", req.header.Get("Content-Type"))
	}

	var body map[string]any
	if err := json.Unmarshal(req.body, &body); err != nil {
		t.Fatalf("invalid request body: %v", err)
	}
	if body["name"] != "Post" {
		t.Errorf("unexpected body: %#v", body)
	}
}

func TestUpdateByIDSupportsInc(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	q := NewQueryClient(server.URL, nil, 0)
	body := options.Update().Set("name", "Updated").SetInc("views", 2)
	if _, err := q.UpdateByID("1", body); err != nil {
		t.Fatalf("UpdateByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodPatch {
		t.Errorf("expected PATCH, got %s", req.method)
	}

	var decoded map[string]any
	if err := json.Unmarshal(req.body, &decoded); err != nil {
		t.Fatalf("invalid request body: %v", err)
	}
	if decoded["name"] != "Updated" {
		t.Errorf("expected name=Updated, got %#v", decoded["name"])
	}
	inc, ok := decoded["$inc"].(map[string]any)
	if !ok {
		t.Fatalf("expected $inc object, got %#v", decoded["$inc"])
	}
	if inc["views"] != float64(2) {
		t.Errorf("expected $inc.views=2, got %#v", inc["views"])
	}
}

func TestCreateManySendsBulkHeader(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.CreateMany([]map[string]any{{"name": "a"}}, options.BulkCount); err != nil {
		t.Fatalf("CreateMany returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("x-bulk-response-type"); got != "count" {
		t.Errorf("expected x-bulk-response-type=count, got %q", got)
	}
}

func TestUpdateManySendsBulkHeader(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.UpdateMany(map[string]any{"name": "a"}, options.BulkTotal); err != nil {
		t.Fatalf("UpdateMany returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("x-bulk-response-type"); got != "total" {
		t.Errorf("expected x-bulk-response-type=total, got %q", got)
	}
}

func TestCreateManyWithoutBulkOmitsHeader(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.CreateMany([]map[string]any{{"name": "a"}}, options.BulkNone); err != nil {
		t.Fatalf("CreateMany returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if _, present := req.header["X-Bulk-Response-Type"]; present {
		t.Errorf("did not expect a bulk header, got %q", req.header.Get("x-bulk-response-type"))
	}
}

func TestDeleteManySendsRecordIDs(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.DeleteMany([]string{"a", "b", "c"}, options.BulkCount); err != nil {
		t.Fatalf("DeleteMany returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.method != http.MethodDelete {
		t.Errorf("expected DELETE, got %s", req.method)
	}
	if !strings.Contains(req.rawQuery, "recordIds=a,b,c") {
		t.Errorf("expected recordIds=a,b,c, got %q", req.rawQuery)
	}
	if got := req.header.Get("x-bulk-response-type"); got != "count" {
		t.Errorf("expected x-bulk-response-type=count, got %q", got)
	}
}

func TestWithTxnAppendsSessionAndTransaction(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	q := NewQueryClient(server.URL, nil, 0).WithTxn("sess-1", "7")
	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if !strings.Contains(req.rawQuery, "$sid=sess-1") {
		t.Errorf("expected $sid=sess-1, got %q", req.rawQuery)
	}
	if !strings.Contains(req.rawQuery, "$txn=7") {
		t.Errorf("expected $txn=7, got %q", req.rawQuery)
	}
}

func TestWithTxnDoesNotMutateOriginal(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	q := NewQueryClient(server.URL, nil, 0)
	q.WithTxn("sess-1", "7")
	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if strings.Contains(req.rawQuery, "$sid") {
		t.Errorf("original client should not carry txn params, got %q", req.rawQuery)
	}
}

func TestCountDecodesCount(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"count":42}`)

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.Count(options.Count().SetWhere(options.WhereClause{"active": true}))
	if err != nil {
		t.Fatalf("Count returned error: %v", err)
	}
	if resp.Count != 42 {
		t.Fatalf("expected count 42, got %d", resp.Count)
	}

	req := takeRequest(t, requests)
	if req.path != "/count" {
		t.Errorf("expected path /count, got %s", req.path)
	}
	if !strings.Contains(req.rawQuery, "active=true") {
		t.Errorf("expected active=true, got %q", req.rawQuery)
	}
}

func TestLinkAndUnlinkUseExtensionMethods(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.Link("1", map[string]any{"categories": "c1"}); err != nil {
		t.Fatalf("Link returned error: %v", err)
	}
	link := takeRequest(t, requests)
	if link.method != "LINK" {
		t.Errorf("expected LINK, got %s", link.method)
	}

	if _, err := q.Unlink("1", map[string]any{"categories": "c1"}); err != nil {
		t.Fatalf("Unlink returned error: %v", err)
	}
	unlink := takeRequest(t, requests)
	if unlink.method != "UNLINK" {
		t.Errorf("expected UNLINK, got %s", unlink.method)
	}
}

func TestNewQueryClientBuildsFieldSubClient(t *testing.T) {
	q := NewQueryClient("https://example.com/api/v1/key/posts", nil, 0)
	if q.Field == nil {
		t.Fatal("expected Field sub-client")
	}
	if q.Field.url != "https://example.com/api/v1/key/tables/posts/fields" {
		t.Errorf("unexpected field URL: %s", q.Field.url)
	}
}

func TestNewQueryClientCopiesHeaders(t *testing.T) {
	headers := map[string]string{"Authorization": "Bearer original"}
	q := NewQueryClient("https://example.com", headers, 0)

	headers["Authorization"] = "Bearer mutated"

	if q.headers["Authorization"] != "Bearer original" {
		t.Errorf("client headers must be a copy, got %q", q.headers["Authorization"])
	}
}

func TestCreateManyDecodesCountResponse(t *testing.T) {
	server, _ := newCaptureServer(t, 201, `{"count":2}`, map[string]string{
		"x-bulk-response-type": "count",
	})

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.CreateMany([]map[string]any{{"name": "a"}, {"name": "b"}}, options.BulkCount)
	if err != nil {
		t.Fatalf("CreateMany returned error: %v", err)
	}
	if resp.Count != 2 {
		t.Fatalf("expected count 2, got %d", resp.Count)
	}
	if len(resp.Data) != 0 {
		t.Fatalf("expected no records for a count response, got %d", len(resp.Data))
	}
}

func TestDeleteManyDecodesCountResponse(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"count":3}`)

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.DeleteMany([]string{"a", "b", "c"}, options.BulkTotal)
	if err != nil {
		t.Fatalf("DeleteMany returned error: %v", err)
	}
	if resp.Count != 3 {
		t.Fatalf("expected count 3, got %d", resp.Count)
	}
}

func TestUpdateManyDecodesArrayResponse(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `[{"_id":"1"},{"_id":"2"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	resp, err := q.UpdateMany([]map[string]any{{"_id": "1"}, {"_id": "2"}}, options.BulkNone)
	if err != nil {
		t.Fatalf("UpdateMany returned error: %v", err)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 records, got %d", len(resp.Data))
	}
	if resp.Count != 2 {
		t.Fatalf("expected count 2 for an array response, got %d", resp.Count)
	}
}

func TestBulkRejectsUnexpectedShape(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"message":"unexpected"}`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.CreateMany([]map[string]any{{"name": "a"}}, options.BulkCount); err == nil {
		t.Fatal("expected a serialization error for an object without a count field")
	}
}

func TestQueryClientResolvesTokenPerRequest(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	store := NewTokenStore()
	q := NewQueryClientWithToken(server.URL, nil, store, 0)

	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	anonymous := takeRequest(t, requests)
	if got := anonymous.header.Get("Authorization"); got != "" {
		t.Errorf("expected no Authorization before a token is stored, got %q", got)
	}

	store.Set("tok123")
	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	authenticated := takeRequest(t, requests)
	if got := authenticated.header.Get("Authorization"); got != "Bearer tok123" {
		t.Errorf("expected the stored token to be sent, got %q", got)
	}

	store.Clear()
	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	cleared := takeRequest(t, requests)
	if got := cleared.header.Get("Authorization"); got != "" {
		t.Errorf("expected no Authorization after Clear, got %q", got)
	}
}

func TestQueryClientTokenOverridesHeader(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	store := NewTokenStore()
	store.Set("store-token")
	q := NewQueryClientWithToken(server.URL, map[string]string{"Authorization": "Bearer stale"}, store, 0)

	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("Authorization"); got != "Bearer store-token" {
		t.Errorf("expected the token store to win, got %q", got)
	}
}

func TestQueryClientWithTxnKeepsToken(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	store := NewTokenStore()
	store.Set("tok123")
	q := NewQueryClientWithToken(server.URL, nil, store, 0).WithTxn("sess-1", "7")

	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.header.Get("Authorization"); got != "Bearer tok123" {
		t.Errorf("expected the token to survive WithTxn, got %q", got)
	}
}

func TestQueryClientWithContextCanceled(t *testing.T) {
	server, _ := newCaptureServer(t, 200, `{"_id":"1"}`)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	q := NewQueryClient(server.URL, nil, 0).WithContext(ctx)
	_, err := q.GetByID("1")
	if err == nil {
		t.Fatal("expected a request error for a canceled context")
	}
	if err.Kind != KindRequest {
		t.Errorf("expected KindRequest, got %d", err.Kind)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got %v", err)
	}
}

func TestQueryClientEscapesIDs(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"a/b?c"}`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.GetByID("a/b?c"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if req.rawPath != "/a%2Fb%3Fc" {
		t.Errorf("expected escaped path /a%%2Fb%%3Fc, got %q", req.rawPath)
	}
	if req.rawQuery != "" {
		t.Errorf("expected the escaped id to stay out of the query, got %q", req.rawQuery)
	}
}

func TestDeleteManyEscapesIDs(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `[{"_id":"1"}]`)

	q := NewQueryClient(server.URL, nil, 0)
	if _, err := q.DeleteMany([]string{"a&b", "c d"}, options.BulkNone); err != nil {
		t.Fatalf("DeleteMany returned error: %v", err)
	}

	req := takeRequest(t, requests)
	ids := req.query["recordIds"]
	if len(ids) != 1 || ids[0] != "a&b,c d" {
		t.Errorf("expected recordIds to round-trip as a&b,c d, got %#v", ids)
	}
}

func TestWithTxnEscapesParams(t *testing.T) {
	server, requests := newCaptureServer(t, 200, `{"_id":"1"}`)

	q := NewQueryClient(server.URL, nil, 0).WithTxn("s 1", "a&b")
	if _, err := q.GetByID("1"); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}

	req := takeRequest(t, requests)
	if got := req.query.Get("$sid"); got != "s 1" {
		t.Errorf("expected $sid to round-trip, got %q", got)
	}
	if got := req.query.Get("$txn"); got != "a&b" {
		t.Errorf("expected $txn to round-trip, got %q", got)
	}
}
