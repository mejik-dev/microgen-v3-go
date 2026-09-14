package microgen

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mejik-dev/microgen-v3-go/options"
)

// The integration suite talks to a live Microgen API. Everything is skipped
// unless MICROGEN_API_KEY is set, keeping `go test ./...` offline by default.
//
// Base configuration:
//
//	MICROGEN_API_KEY      required to run any integration test
//	MICROGEN_HOST         API host, e.g. "stagingv3.microgen.id"
//	MICROGEN_QUERY_URL    override the query base URL
//	MICROGEN_STREAM_URL   override the stream base URL
//	MICROGEN_TABLE        table to query (default "Movies")
//	MICROGEN_TOKEN        pre-issued bearer token (skips login)
//	MICROGEN_EMAIL        email for login-backed tests
//	MICROGEN_PASSWORD     password for login-backed tests
//
// Opt-in feature flags:
//
//	MICROGEN_WRITE=1      run the CRUD, query-option and transaction tests
//	MICROGEN_STORAGE=1    run the storage upload test
//	MICROGEN_REALTIME=1   run the realtime connection/subscription test
//
// Event *delivery* is not asserted: the staging project rejects query-channel
// subscriptions with "103: permission denied" for every auth placement (URL
// token, connect token, Authorization header), matching the Rust SDK which only
// verifies getTableId. Enable it once the backend grants realtime permission.
//
// Write tests accept templates so they work on tables with different required
// fields. "{{UNIQ}}" is replaced with a per-run unique suffix:
//
//	MICROGEN_CREATE_BODY  create payload, default {"name":"mg-sdk-probe-{{UNIQ}}"}
//	MICROGEN_UPDATE_BODY  update payload, default {"name":"mg-sdk-updated-{{UNIQ}}"}
//
// The link/unlink test needs a relation configured for the table under test:
//
//	MICROGEN_LINK_TABLE        related table to create the target record in
//	MICROGEN_LINK_FIELD        link field on the main table (e.g. "PackageVersions")
//	MICROGEN_LINK_CREATE_BODY  target payload, default {"name":"mg-sdk-link-target-{{UNIQ}}"}

// newIntegrationClient builds a client from the environment, skipping the test
// when no API key is configured. A pre-issued MICROGEN_TOKEN is loaded if set.
func newIntegrationClient(t *testing.T) *Client {
	t.Helper()

	apiKey := os.Getenv("MICROGEN_API_KEY")
	if apiKey == "" {
		t.Skip("MICROGEN_API_KEY not set; skipping integration test")
	}

	c, err := NewClient(ClientOptions{
		APIKey:    apiKey,
		Host:      os.Getenv("MICROGEN_HOST"),
		QueryURL:  os.Getenv("MICROGEN_QUERY_URL"),
		StreamURL: os.Getenv("MICROGEN_STREAM_URL"),
	})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	if token := os.Getenv("MICROGEN_TOKEN"); token != "" {
		c.SaveToken(token)
	}

	return c
}

// authenticate ensures the client carries a bearer token, either from
// MICROGEN_TOKEN or by logging in with MICROGEN_EMAIL/MICROGEN_PASSWORD.
func authenticate(t *testing.T, c *Client) {
	t.Helper()

	if c.Token() != "" {
		return
	}

	email := os.Getenv("MICROGEN_EMAIL")
	password := os.Getenv("MICROGEN_PASSWORD")
	if email == "" || password == "" {
		t.Skip("MICROGEN_TOKEN or MICROGEN_EMAIL/MICROGEN_PASSWORD required for authenticated tests")
	}

	if _, err := c.Auth.Login(map[string]interface{}{"email": email, "password": password}); err != nil {
		t.Fatalf("login returned error: %v", err)
	}
}

// integrationTable returns the configured table, defaulting to "Movies".
func integrationTable() string {
	if table := os.Getenv("MICROGEN_TABLE"); table != "" {
		return table
	}
	return "Movies"
}

// envEnabled reports whether an opt-in flag is set to a truthy value.
func envEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// renderJSONTemplate substitutes "{{UNIQ}}" and decodes the result as a JSON
// object.
func renderJSONTemplate(t *testing.T, raw, uniq string) map[string]interface{} {
	t.Helper()

	raw = strings.ReplaceAll(raw, "{{UNIQ}}", uniq)

	var out map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("invalid JSON template %q: %v", raw, err)
	}
	return out
}

// variant clones body, suffixing every string value with marker so bulk creates
// do not trip unique constraints.
func variant(body map[string]interface{}, marker string) map[string]interface{} {
	out := make(map[string]interface{}, len(body))
	for key, value := range body {
		if s, ok := value.(string); ok {
			out[key] = s + "-" + marker
			continue
		}
		out[key] = value
	}
	return out
}

// recordIDs extracts the non-empty "_id" values from a record slice.
func recordIDs(records []map[string]interface{}) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		if id, ok := record["_id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// TestIntegrationFind exercises a plain read against the live API.
func TestIntegrationFind(t *testing.T) {
	c := newIntegrationClient(t)
	table := integrationTable()

	resp, err := c.Service(table).Find()
	if err != nil {
		t.Fatalf("Find returned error: %v", err)
	}
	t.Logf("fetched %d records from %s", len(resp.Data), table)
}

// TestIntegrationAuth exercises login and the authenticated profile endpoints.
func TestIntegrationAuth(t *testing.T) {
	if os.Getenv("MICROGEN_EMAIL") == "" || os.Getenv("MICROGEN_PASSWORD") == "" {
		t.Skip("MICROGEN_EMAIL/MICROGEN_PASSWORD not set; skipping auth integration test")
	}

	c := newIntegrationClient(t)

	login, err := c.Auth.Login(map[string]interface{}{
		"email":    os.Getenv("MICROGEN_EMAIL"),
		"password": os.Getenv("MICROGEN_PASSWORD"),
	})
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if login.Token == "" {
		t.Fatal("Login returned an empty token")
	}

	if _, err := c.Auth.User(); err != nil {
		t.Fatalf("User returned error: %v", err)
	}

	if _, err := c.Auth.VerifyToken(); err != nil {
		t.Fatalf("VerifyToken returned error: %v", err)
	}
}

// TestIntegrationCRUD exercises create/read/update/delete plus both bulk
// response shapes against the live API. It only runs with MICROGEN_WRITE=1 and
// removes every record it creates.
func TestIntegrationCRUD(t *testing.T) {
	if !envEnabled("MICROGEN_WRITE") {
		t.Skip("MICROGEN_WRITE=1 not set; skipping write integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	table := integrationTable()
	svc := c.Service(table)
	uniq := strconv.FormatInt(time.Now().UnixNano(), 36)

	createBody := renderJSONTemplate(t, envOr("MICROGEN_CREATE_BODY", `{"name":"mg-sdk-probe-{{UNIQ}}"}`), uniq)
	updateBody := renderJSONTemplate(t, envOr("MICROGEN_UPDATE_BODY", `{"name":"mg-sdk-updated-{{UNIQ}}"}`), uniq)

	created, err := svc.Create(createBody)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	id, _ := created.Data["_id"].(string)
	if id == "" {
		t.Fatalf("Create response missing _id: %#v", created.Data)
	}
	t.Cleanup(func() {
		if _, err := svc.DeleteByID(id); err != nil {
			t.Logf("cleanup DeleteByID(%s): %v", id, err)
		}
	})

	if _, err := svc.GetByID(id); err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	if _, err := svc.UpdateByID(id, updateBody); err != nil {
		t.Fatalf("UpdateByID returned error: %v", err)
	}
	if _, err := svc.Count(); err != nil {
		t.Fatalf("Count returned error: %v", err)
	}
	if _, err := svc.Field.Find(); err != nil {
		t.Fatalf("Field.Find returned error: %v", err)
	}

	// Bulk create defaults to an array of the created records.
	bulkBody := []map[string]interface{}{
		variant(createBody, "a-"+uniq),
		variant(createBody, "b-"+uniq),
	}
	arrResp, err := svc.CreateMany(bulkBody, options.BulkNone)
	if err != nil {
		t.Fatalf("CreateMany(BulkNone) returned error: %v", err)
	}
	if len(arrResp.Data) != len(bulkBody) {
		t.Fatalf("expected %d created records, got %d", len(bulkBody), len(arrResp.Data))
	}

	bulkIDs := recordIDs(arrResp.Data)
	if len(bulkIDs) != len(bulkBody) {
		t.Fatalf("expected %d record ids, got %v", len(bulkBody), bulkIDs)
	}
	t.Cleanup(func() {
		if len(bulkIDs) > 0 {
			if _, err := svc.DeleteMany(bulkIDs, options.BulkNone); err != nil {
				t.Logf("cleanup DeleteMany(%v): %v", bulkIDs, err)
			}
		}
	})

	// Bulk update answers with a count object: regression coverage for the
	// tolerant bulk decoder.
	updates := make([]map[string]interface{}, 0, len(bulkIDs))
	for _, bulkID := range bulkIDs {
		record := make(map[string]interface{}, len(updateBody)+1)
		for key, value := range updateBody {
			record[key] = value
		}
		record["_id"] = bulkID
		updates = append(updates, record)
	}

	updated, err := svc.UpdateMany(updates, options.BulkCount)
	if err != nil {
		t.Fatalf("UpdateMany(BulkCount) returned error: %v", err)
	}
	if updated.Count != int64(len(bulkIDs)) {
		t.Fatalf("expected UpdateMany count %d, got %d", len(bulkIDs), updated.Count)
	}

	// Bulk delete also answers with a count object and removes the records so
	// the cleanup above becomes a no-op.
	deleted, err := svc.DeleteMany(bulkIDs, options.BulkCount)
	if err != nil {
		t.Fatalf("DeleteMany(BulkCount) returned error: %v", err)
	}
	if deleted.Count != int64(len(bulkIDs)) {
		t.Fatalf("expected DeleteMany count %d, got %d", len(bulkIDs), deleted.Count)
	}
	bulkIDs = nil
}

// TestIntegrationTransactions exercises the session/transaction lifecycle.
func TestIntegrationTransactions(t *testing.T) {
	if !envEnabled("MICROGEN_WRITE") {
		t.Skip("MICROGEN_WRITE=1 not set; skipping transaction integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	session, err := c.Transactions.CreateSession()
	if err != nil {
		t.Fatalf("CreateSession returned error: %v", err)
	}
	if session.ID == "" {
		t.Fatal("CreateSession returned an empty session id")
	}
	t.Cleanup(func() {
		if err := c.Transactions.CloseSession(session); err != nil {
			t.Logf("CloseSession: %v", err)
		}
	})

	txn, err := c.Transactions.CreateTransaction(session)
	if err != nil {
		t.Fatalf("CreateTransaction returned error: %v", err)
	}
	if txn.ID == "" {
		t.Fatal("CreateTransaction returned an empty transaction id")
	}

	if _, err := c.Transactions.GetTransactionStatus(session); err != nil {
		t.Fatalf("GetTransactionStatus returned error: %v", err)
	}
	if err := c.Transactions.Commit(session, txn); err != nil {
		t.Fatalf("Commit returned error: %v", err)
	}
}

// TestIntegrationStorage uploads a small file. Stored files cannot be deleted
// through the SDK, so this test is opt-in via MICROGEN_STORAGE=1.
func TestIntegrationStorage(t *testing.T) {
	if !envEnabled("MICROGEN_STORAGE") {
		t.Skip("MICROGEN_STORAGE=1 not set; skipping storage integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	uniq := strconv.FormatInt(time.Now().UnixNano(), 36)
	resp, err := c.Storage.Upload([]byte("microgen go sdk probe "+uniq), "mg-sdk-probe-"+uniq+".txt")
	if err != nil {
		t.Fatalf("Upload returned error: %v", err)
	}
	if resp.Data.ID == "" {
		t.Fatalf("Upload response missing id: %#v", resp.Data)
	}
	t.Logf("uploaded %s (%d bytes) url=%s", resp.Data.ID, resp.Data.Size, resp.Data.URL)
}

// TestIntegrationRealtime resolves a table id and opens a subscription.
func TestIntegrationRealtime(t *testing.T) {
	if !envEnabled("MICROGEN_REALTIME") {
		t.Skip("MICROGEN_REALTIME=1 not set; skipping realtime integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	table := integrationTable()
	tableID, err := c.Realtime.GetTableID(table)
	if err != nil {
		t.Fatalf("GetTableID returned error: %v", err)
	}
	if tableID == "" {
		t.Fatalf("GetTableID returned an empty id for %s", table)
	}

	connected := make(chan struct{}, 1)
	key, err := c.Realtime.Subscribe(tableID, options.SubscribeOptions{
		Event: options.RealtimeAll,
		OnConnect: func() {
			select {
			case connected <- struct{}{}:
			default:
			}
		},
		OnError: func(event string, payload map[string]interface{}) error {
			t.Logf("realtime error event=%s payload=%v", event, payload)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	t.Cleanup(func() { _ = c.Realtime.Close() })

	select {
	case <-connected:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the realtime connection")
	}

	if err := c.Realtime.Unsubscribe(key); err != nil {
		t.Fatalf("Unsubscribe returned error: %v", err)
	}
}

// TestIntegrationQueryOptions exercises equality filters, $select and pagination
// against the live API. It creates one record and removes it afterwards.
func TestIntegrationQueryOptions(t *testing.T) {
	if !envEnabled("MICROGEN_WRITE") {
		t.Skip("MICROGEN_WRITE=1 not set; skipping query options integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	svc := c.Service(integrationTable())
	uniq := strconv.FormatInt(time.Now().UnixNano(), 36)

	body := renderJSONTemplate(t, envOr("MICROGEN_CREATE_BODY", `{"name":"mg-sdk-probe-{{UNIQ}}"}`), uniq)
	filterField, filterValue := firstStringField(body)
	if filterField == "" {
		t.Skip("create body has no string field to filter on")
	}

	created, err := svc.Create(body)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	id, _ := created.Data["_id"].(string)
	if id == "" {
		t.Fatalf("Create response missing _id: %#v", created.Data)
	}
	t.Cleanup(func() {
		if _, err := svc.DeleteByID(id); err != nil {
			t.Logf("cleanup DeleteByID(%s): %v", id, err)
		}
	})

	// Equality filter: the created record must be in the result set.
	filtered, err := svc.Find(options.Find().SetWhere(options.WhereClause{filterField: filterValue}))
	if err != nil {
		t.Fatalf("Find with where returned error: %v", err)
	}
	if !containsID(recordIDs(filtered.Data), id) {
		t.Fatalf("filter %s=%v did not return record %s (%v)", filterField, filterValue, id, recordIDs(filtered.Data))
	}

	// $select projection: field must be present and the limit honored.
	projected, err := svc.Find(options.Find().SetSelect([]interface{}{filterField}).SetLimit(1))
	if err != nil {
		t.Fatalf("Find with select/limit returned error: %v", err)
	}
	if len(projected.Data) > 1 {
		t.Fatalf("expected at most 1 record with SetLimit(1), got %d", len(projected.Data))
	}

	// $lookup is accepted on the wire for a plain find.
	if _, err := svc.Find(options.Find().SetLookup("*").SetLimit(1)); err != nil {
		t.Fatalf("Find with lookup returned error: %v", err)
	}
}

// TestIntegrationLinkUnlink exercises LINK/UNLINK against a configured relation.
// It requires MICROGEN_LINK_TABLE and MICROGEN_LINK_FIELD to be set.
func TestIntegrationLinkUnlink(t *testing.T) {
	if !envEnabled("MICROGEN_WRITE") {
		t.Skip("MICROGEN_WRITE=1 not set; skipping link integration test")
	}

	linkTable := os.Getenv("MICROGEN_LINK_TABLE")
	linkField := os.Getenv("MICROGEN_LINK_FIELD")
	if linkTable == "" || linkField == "" {
		t.Skip("MICROGEN_LINK_TABLE and MICROGEN_LINK_FIELD required for the link integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	svc := c.Service(integrationTable())
	targetSvc := c.Service(linkTable)
	uniq := strconv.FormatInt(time.Now().UnixNano(), 36)

	sourceBody := renderJSONTemplate(t, envOr("MICROGEN_CREATE_BODY", `{"name":"mg-sdk-link-src-{{UNIQ}}"}`), "src-"+uniq)
	targetBody := renderJSONTemplate(t, envOr("MICROGEN_LINK_CREATE_BODY", `{"name":"mg-sdk-link-target-{{UNIQ}}"}`), uniq)

	source, err := svc.Create(sourceBody)
	if err != nil {
		t.Fatalf("Create source returned error: %v", err)
	}
	sourceID, _ := source.Data["_id"].(string)
	if sourceID == "" {
		t.Fatalf("Create source missing _id: %#v", source.Data)
	}
	t.Cleanup(func() {
		if _, err := svc.DeleteByID(sourceID); err != nil {
			t.Logf("cleanup source DeleteByID(%s): %v", sourceID, err)
		}
	})

	target, err := targetSvc.Create(targetBody)
	if err != nil {
		t.Fatalf("Create target returned error: %v", err)
	}
	targetID, _ := target.Data["_id"].(string)
	if targetID == "" {
		t.Fatalf("Create target missing _id: %#v", target.Data)
	}
	t.Cleanup(func() {
		if _, err := targetSvc.DeleteByID(targetID); err != nil {
			t.Logf("cleanup target DeleteByID(%s): %v", targetID, err)
		}
	})

	linked, err := svc.Link(sourceID, map[string]interface{}{linkField: targetID})
	if err != nil {
		t.Fatalf("Link returned error: %v", err)
	}
	if !containsID(linked.Data[linkField], targetID) {
		t.Fatalf("Link did not attach %s: %#v", targetID, linked.Data[linkField])
	}

	unlinked, err := svc.Unlink(sourceID, map[string]interface{}{linkField: targetID})
	if err != nil {
		t.Fatalf("Unlink returned error: %v", err)
	}
	if containsID(unlinked.Data[linkField], targetID) {
		t.Fatalf("Unlink left %s attached: %#v", targetID, unlinked.Data[linkField])
	}
}

// TestIntegrationTransactionWrite verifies that a write made through a
// transaction is visible after commit and rolled back after abort.
func TestIntegrationTransactionWrite(t *testing.T) {
	if !envEnabled("MICROGEN_WRITE") {
		t.Skip("MICROGEN_WRITE=1 not set; skipping transaction write integration test")
	}

	c := newIntegrationClient(t)
	authenticate(t, c)

	svc := c.Service(integrationTable())
	uniq := strconv.FormatInt(time.Now().UnixNano(), 36)
	body := renderJSONTemplate(t, envOr("MICROGEN_CREATE_BODY", `{"name":"mg-sdk-txn-{{UNIQ}}"}`), "txn-"+uniq)

	session, err := c.Transactions.CreateSession()
	if err != nil {
		t.Fatalf("CreateSession returned error: %v", err)
	}
	t.Cleanup(func() {
		if err := c.Transactions.CloseSession(session); err != nil {
			t.Logf("CloseSession: %v", err)
		}
	})

	txn, err := c.Transactions.CreateTransaction(session)
	if err != nil {
		t.Fatalf("CreateTransaction returned error: %v", err)
	}

	created, err := svc.WithTxn(session.ID, txn.ID).Create(body)
	if err != nil {
		t.Fatalf("transactional Create returned error: %v", err)
	}
	id, _ := created.Data["_id"].(string)
	if id == "" {
		t.Fatalf("transactional Create missing _id: %#v", created.Data)
	}

	if err := c.Transactions.Commit(session, txn); err != nil {
		t.Fatalf("Commit returned error: %v", err)
	}

	if _, err := svc.GetByID(id); err != nil {
		t.Fatalf("record %s missing after commit: %v", id, err)
	}
	t.Cleanup(func() {
		if _, err := svc.DeleteByID(id); err != nil {
			t.Logf("cleanup DeleteByID(%s): %v", id, err)
		}
	})

	// Abort path: a record written inside an aborted transaction must not exist.
	abortSession, err := c.Transactions.CreateSession()
	if err != nil {
		t.Fatalf("CreateSession (abort) returned error: %v", err)
	}
	t.Cleanup(func() {
		if err := c.Transactions.CloseSession(abortSession); err != nil {
			t.Logf("CloseSession (abort): %v", err)
		}
	})

	abortTxn, err := c.Transactions.CreateTransaction(abortSession)
	if err != nil {
		t.Fatalf("CreateTransaction (abort) returned error: %v", err)
	}

	aborted, err := svc.WithTxn(abortSession.ID, abortTxn.ID).Create(variant(body, "abort"))
	if err != nil {
		t.Fatalf("transactional Create (abort) returned error: %v", err)
	}
	abortedID, _ := aborted.Data["_id"].(string)

	if err := c.Transactions.Abort(abortSession, abortTxn); err != nil {
		t.Fatalf("Abort returned error: %v", err)
	}

	if _, err := svc.GetByID(abortedID); err == nil {
		if _, delErr := svc.DeleteByID(abortedID); delErr != nil {
			t.Logf("cleanup leaked aborted record %s: %v", abortedID, delErr)
		}
		t.Fatalf("record %s survived an aborted transaction", abortedID)
	}
}

// TestIntegrationLogout logs in and asserts the token is cleared afterwards.
func TestIntegrationLogout(t *testing.T) {
	if os.Getenv("MICROGEN_EMAIL") == "" || os.Getenv("MICROGEN_PASSWORD") == "" {
		t.Skip("MICROGEN_EMAIL/MICROGEN_PASSWORD not set; skipping logout integration test")
	}

	c := newIntegrationClient(t)

	if _, err := c.Auth.Login(map[string]interface{}{
		"email":    os.Getenv("MICROGEN_EMAIL"),
		"password": os.Getenv("MICROGEN_PASSWORD"),
	}); err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if c.Token() == "" {
		t.Fatal("expected a token after login")
	}

	if _, err := c.Auth.Logout(); err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}
	if c.Token() != "" {
		t.Fatal("token was not cleared after logout")
	}
}

// firstStringField returns the alphabetically first field holding a non-empty
// string, keeping query-option assertions deterministic.
func firstStringField(body map[string]interface{}) (string, interface{}) {
	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		if value, ok := body[key].(string); ok && value != "" {
			return key, value
		}
	}
	return "", nil
}

// containsID reports whether raw (a link field response) holds id.
func containsID(raw interface{}, id string) bool {
	switch value := raw.(type) {
	case string:
		return value == id
	case []string:
		for _, item := range value {
			if item == id {
				return true
			}
		}
	case []interface{}:
		for _, item := range value {
			if item == id {
				return true
			}
		}
	}
	return false
}

// envOr returns the environment value for name, or fallback when unset/blank.
func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
