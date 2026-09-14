package options

// BulkBehavior controls the response shape of bulk operations
// (createMany, updateMany, deleteMany).
type BulkBehavior int

const (
	// BulkNone leaves the response shape untouched (no header sent).
	BulkNone BulkBehavior = iota
	// BulkCount requests only the count of affected records.
	BulkCount
	// BulkTotal requests the full list of affected records.
	BulkTotal
)

// HeaderValue returns the value for the x-bulk-response-type header, or an
// empty string when no bulk behavior is requested.
func (b BulkBehavior) HeaderValue() string {
	switch b {
	case BulkCount:
		return "count"
	case BulkTotal:
		return "total"
	default:
		return ""
	}
}
