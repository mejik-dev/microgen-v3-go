# Microgen Go SDK

This is the official Go SDK for the Microgen API.

Microgen is a no-code backend API platform (Backend as a Service) that lets you build a
production-ready backend API without writing backend code.

Visit [Microgen](https://microgen.id) for more information and see
[our documentation](https://docs.microgen.id/mejik-microgen/quickstart) for more technical details.

## API Documentation

For API documentation, visit [Microgen API Reference](https://docs.microgen.id/mejik-microgen/api).

## Installation

```bash
go get -u github.com/mejik-dev/microgen-v3-go
```

Requires Go 1.18 or newer.

## Quick start

Sign up on the [Microgen Dashboard](https://microgen.id) to retrieve an **API key** for your project.

```go
package main

import (
	"fmt"

	"github.com/mejik-dev/microgen-v3-go"
)

func main() {
	mg, err := microgen.NewClient(microgen.ClientOptions{
		APIKey: "YOUR_API_KEY",
	})
	if err != nil {
		panic(err)
	}

	resp, err := mg.Service("posts").Find()
	if err != nil {
		panic(err)
	}

	fmt.Println(resp.Data)
}
```

### Client options

| Option      | Type            | Default                                             |
| ----------- | --------------- | --------------------------------------------------- |
| `APIKey`    | `string`        | **required**                                        |
| `Host`      | `string`        | `v3.microgen.id`                                    |
| `IsSecure`  | `*bool`         | `true` (https/wss)                                  |
| `QueryURL`  | `string`        | `{scheme}://database-query.{host}/api/v1/`          |
| `StreamURL` | `string`        | `{wsScheme}://database-stream.{host}`               |
| `Timeout`   | `time.Duration` | `30s`                                               |

`Auth`, `Storage`, `Transactions` and every `Service` query client share a single token
store, so logging in through `mg.Auth` authenticates all of them. Query clients resolve
the token per request, so a service obtained before login is authenticated once a token
is stored, and stops sending it after logout.

```go
mg, err := microgen.NewClient(microgen.ClientOptions{
	APIKey:   "YOUR_API_KEY",
	Host:     "v3.microgen.id",
	Timeout:  30 * time.Second,
})
```

## Authentication

Every auth method returns `(*client.TokenResponse, *client.MicrogenError)` unless noted.
Successful logins automatically store the bearer token for later requests.

### Register

```go
resp, err := mg.Auth.Register(map[string]any{
	"email":     "user@mail.com",
	"password":  "password",
	"firstName": "Ega",
})
```

### Login

```go
resp, err := mg.Auth.Login(map[string]any{
	"email":    "user@mail.com",
	"password": "password",
})
```

### Social logins

```go
resp, err := mg.Auth.LoginWithGoogle(map[string]any{"idToken": "..."})
resp, err := mg.Auth.LoginWithFacebook(map[string]any{"accessToken": "..."})
resp, err := mg.Auth.LoginWithRegolQR(map[string]any{"deviceId": "..."}) // returns *client.RegolResponse
```

### Get user info

```go
user, err := mg.Auth.User()
user, err := mg.Auth.User(options.User().SetLookup("*"))
```

### Update user info

```go
user, err := mg.Auth.Update(map[string]any{"firstName": "Ega"})
```

### Verify token / change password

```go
resp, err := mg.Auth.VerifyToken()
resp, err := mg.Auth.ChangePassword(map[string]any{
	"oldPassword": "old",
	"newPassword": "new",
})
```

### Logout

```go
resp, err := mg.Auth.Logout() // clears the stored token
```

### Manual token handling

```go
mg.SaveToken("token-from-elsewhere")
fmt.Println(mg.Token())
```

## Database

Obtain a service client with `mg.Service("posts")`.

### Create a record

```go
resp, err := mg.Service("posts").Create(map[string]any{
	"name":  "Post 1",
	"notes": "Hello Microgen",
})
```

### Get a record by ID

```go
resp, err := mg.Service("posts").GetByID("605a251d7b8678bf6811k3b1")
resp, err := mg.Service("posts").GetByID("605a251d7b8678bf6811k3b1",
	options.GetByID().SetLookup("*").SetSelect([]any{"name", "notes"}),
)
```

### Find records

```go
// All records
resp, err := mg.Service("posts").Find()

// With pagination, projection and relations
resp, err := mg.Service("posts").Find(
	options.Find().
		SetLimit(10).
		SetSkip(0).
		SetSelect([]any{"name", "notes"}).
		SetLookup("*"),
)
```

Filters use `options.WhereClause`, with typed operators in `options.FieldFilter`:

```go
resp, err := mg.Service("posts").Find(
	options.Find().SetWhere(options.WhereClause{
		"name": "Ega",
		"status": &options.FieldFilter{
			In: []any{"todo", "done"},
		},
		"views": &options.FieldFilter{
			Gte: 10,
			Lt:  100,
		},
	}),
)
```

`Find` returns `*client.BulkResponse`, whose `Limit` and `Skip` fields reflect the
`x-pagination-limit` and `x-pagination-skip` response headers.

### Update a record

```go
// Plain fields
resp, err := mg.Service("posts").UpdateByID("605a251d7b8678bf6811k3b1",
	map[string]any{"notes": "Hello world"},
)

// Fields plus atomic increments
resp, err := mg.Service("posts").UpdateByID("605a251d7b8678bf6811k3b1",
	options.Update().
		Set("notes", "Hello world").
		SetInc("views", 1),
)
```

### Delete a record

```go
resp, err := mg.Service("posts").DeleteByID("605a251d7b8678bf6811k3b1")
```

### Link / unlink records

```go
resp, err := mg.Service("posts").Link("605a251d7b8678bf6811k3b1", map[string]any{
	"categories": "61d26e8e2adb12b85c33029c",
})

resp, err := mg.Service("posts").Unlink("605a251d7b8678bf6811k3b1", map[string]any{
	"categories": "61d26e8e2adb12b85c33029c",
})
```

### Bulk operations

Bulk methods accept an `options.BulkBehavior` that sets the
`x-bulk-response-type` header:

- `options.BulkNone` (the zero value) omits the header and returns the affected
  records in `resp.Data`.
- `options.BulkCount` / `options.BulkTotal` ask the server for a count and
  return the number of affected records in `resp.Count`.

`UpdateMany` targets records by id, so pass a slice of records that each carry
their `_id` alongside the fields to change.

```go
created, err := mg.Service("posts").CreateMany([]map[string]any{
	{"name": "Post 1"},
	{"name": "Post 2"},
}, options.BulkNone)
fmt.Println(len(created.Data), "records created")

updated, err := mg.Service("posts").UpdateMany([]map[string]any{
	{"_id": "605a251d7b8678bf6811k3b1", "status": "archived"},
	{"_id": "605a251d7b8678bf6811k3b2", "status": "archived"},
}, options.BulkCount)
fmt.Println(updated.Count, "records updated")

deleted, err := mg.Service("posts").DeleteMany(
	[]string{"605a251d7b8678bf6811k3b1", "605a251d7b8678bf6811k3b2"},
	options.BulkCount,
)
fmt.Println(deleted.Count, "records deleted")
```

### Count records

```go
resp, err := mg.Service("posts").Count()
resp, err := mg.Service("posts").Count(
	options.Count().SetWhere(options.WhereClause{"status": "done"}),
)
fmt.Println(resp.Count)
```

### Schema (fields)

Every service exposes its table schema through the embedded `Field` sub-client.

```go
fields, err := mg.Service("posts").Field.Find()
field, err := mg.Service("posts").Field.GetByID("field-id")

required := true
created, err := mg.Service("posts").Field.Create(client.CreateFieldBody{
	Name: "subtitle",
	Config: client.FieldOptions{
		Type:        "text",
		IsRequired:  &required,
		TypeOptions: map[string]any{},
	},
})
```

### Transactions

Transactions group multiple operations into a single database session. Create a
session and a transaction through `mg.Transactions`, then call `WithTxn` on a service.

```go
session, err := mg.Transactions.CreateSession()
if err != nil {
	panic(err)
}
defer mg.Transactions.CloseSession(session)

txn, err := mg.Transactions.CreateTransaction(session)
if err != nil {
	panic(err)
}

posts := mg.Service("posts").WithTxn(session.ID, txn.ID)

if _, err := posts.Create(map[string]any{"name": "Inside txn"}); err != nil {
	_ = mg.Transactions.Abort(session, txn)
	panic(err)
}

if err := mg.Transactions.Commit(session, txn); err != nil {
	panic(err)
}
```

`GetTransactionStatus` returns the current transaction for a session, or `nil, nil`
when none is active.

## Storage

Upload raw bytes or stream a reader. The bearer token is read from the shared store.

```go
file, err := os.Open("your_file.txt")
if err != nil {
	panic(err)
}
defer file.Close()

resp, err := mg.Storage.UploadReader(file, "your_file.txt")
// resp.Data.ID, resp.Data.FileName, resp.Data.MimeType, resp.Data.Size, resp.Data.URL

// or upload a byte slice
resp, err = mg.Storage.Upload([]byte("hello"), "hello.txt")
```

## Realtime

Realtime subscriptions use WebSocket channels. Resolve a table name to its ID first,
then subscribe.

```go
func onMessage(event string, payload map[string]any) error {
	fmt.Println(event, payload)
	return nil
}

func onError(event string, payload map[string]any) error {
	fmt.Println("error:", payload)
	return nil
}

tableID, err := mg.Realtime.GetTableID("Movies")
if err != nil {
	panic(err)
}

key, err := mg.Realtime.Subscribe(tableID, options.SubscribeOptions{
	Event:        options.RealtimeAll,
	OnMessage:    onMessage,
	OnError:      onError,
	OnConnect:    func() { fmt.Println("connected") },
	OnDisconnect: func() { fmt.Println("disconnected") },
})
if err != nil {
	panic(err)
}

// later
if err := mg.Realtime.Unsubscribe(key); err != nil {
	panic(err)
}
```

Available events: `RealtimeAll`, `RealtimeCreate`, `RealtimeUpdate`, `RealtimeDelete`,
`RealtimeLink`, `RealtimeUnlink`, `RealtimeUserLoggedIn`, `RealtimeUserLoggedOut`,
`RealtimeError`.

Filter a query subscription with `Where`:

```go
key, err := mg.Realtime.Subscribe(tableID, options.SubscribeOptions{
	Event: options.RealtimeUpdate,
	Where: options.WhereClause{"status": "published"},
	OnMessage: onMessage,
})
```

### Regol (device) auth events

```go
key, err := mg.Realtime.SubscribeRegol("device-id", options.SubscribeOptions{
	Event:     options.RealtimeUserLoggedIn,
	OnMessage: onMessage,
})
if err != nil {
	panic(err)
}

err = mg.Realtime.UnsubscribeRegol(key)
```

Call `mg.Realtime.Close()` to disconnect every subscription.

## Errors

All failures are returned as `*client.MicrogenError`. Inspect `Kind` directly, or use
`errors.Is` with a zero-value probe.

```go
if errors.Is(err, &client.MicrogenError{Kind: client.KindAPI, Status: 404}) {
	// record not found
}
```

Kinds: `KindAPI`, `KindRequest`, `KindSerialization`, `KindWebSocket`,
`KindInvalidArgument`. Realtime connection and subscription failures surface as
`KindWebSocket` and wrap the underlying centrifuge error, so `errors.Is` / `errors.As`
still work against the cause.

## Contexts

Every client has a `WithContext` method that returns a copy bound to a `context.Context`.
Existing signatures are unchanged; use the returned value.

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

posts := mg.WithContext(ctx).Service("posts")
resp, err := posts.Find()

// Realtime metadata calls take a context directly.
tableID, err := mg.Realtime.GetTableIDContext(ctx, "Movies")
```

`WithContext` on a client copy does not affect the original, and it does not apply to
existing realtime subscriptions: centrifuge owns their lifecycle.

## Testing

The unit tests run offline using `net/http/httptest`:

```bash
go test ./...
```

The integration suite is skipped unless `MICROGEN_API_KEY` is set. Reads only
need the key; write, storage and realtime tests are opted into explicitly and
clean up after themselves.

```bash
# Read-only
MICROGEN_API_KEY=your-key MICROGEN_TABLE=Movies go test ./... -run Integration

# Full run against staging
MICROGEN_API_KEY=your-key \
MICROGEN_HOST=stagingv3.microgen.id \
MICROGEN_TABLE=Packages \
MICROGEN_EMAIL=you@example.com MICROGEN_PASSWORD=secret \
MICROGEN_WRITE=1 MICROGEN_STORAGE=1 MICROGEN_REALTIME=1 \
MICROGEN_CREATE_BODY='{"code":"probe-{{UNIQ}}","slug":"probe-{{UNIQ}}"}' \
MICROGEN_LINK_TABLE=PackageVersions \
MICROGEN_LINK_FIELD=PackageVersions \
MICROGEN_LINK_CREATE_BODY='{"name":"link-{{UNIQ}}"}' \
go test ./... -run Integration
```

The link/unlink test is skipped unless `MICROGEN_LINK_TABLE` and
`MICROGEN_LINK_FIELD` name a relation on the table under test. Realtime verifies
the connection only: event delivery is not asserted because the staging project
rejects query-channel subscriptions with `103: permission denied` regardless of
where the token is supplied.

Supported variables: `MICROGEN_API_KEY`, `MICROGEN_HOST`, `MICROGEN_QUERY_URL`,
`MICROGEN_STREAM_URL`, `MICROGEN_TABLE`, `MICROGEN_TOKEN`, `MICROGEN_EMAIL`,
`MICROGEN_PASSWORD`, `MICROGEN_WRITE`, `MICROGEN_STORAGE`, `MICROGEN_REALTIME`,
`MICROGEN_CREATE_BODY`, `MICROGEN_UPDATE_BODY`, `MICROGEN_LINK_TABLE`,
`MICROGEN_LINK_FIELD` and `MICROGEN_LINK_CREATE_BODY`. `{{UNIQ}}` in a body
template is replaced with a per-run suffix so repeated runs stay distinct.

## License

See [LICENSE](LICENSE).
