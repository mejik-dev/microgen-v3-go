package options

// Realtime event names used when building subscription channels.
const (
	RealtimeAll           = "*"
	RealtimeCreate        = "CREATE_RECORD"
	RealtimeUpdate        = "UPDATE_RECORD"
	RealtimeDelete        = "DELETE_RECORD"
	RealtimeLink          = "LINK_RECORD"
	RealtimeUnlink        = "UNLINK_RECORD"
	RealtimeUserLoggedIn  = "USER_LOGGED_IN"
	RealtimeUserLoggedOut = "USER_LOGGED_OUT"
	RealtimeError         = "ERROR"
)

// SubscribeOptions configures a realtime subscription.
type SubscribeOptions struct {
	Event        string
	Where        WhereClause
	OnMessage    func(event string, payload map[string]interface{}) error
	OnError      func(event string, payload map[string]interface{}) error
	OnConnect    func()
	OnDisconnect func()
}
