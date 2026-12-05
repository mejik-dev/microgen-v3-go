package options

// FieldFilter describes the operators available for a single field in a
// where clause. All fields are optional; omitted operators are not
// serialized (omitempty).
type FieldFilter struct {
	In          any   `json:"$in,omitempty"`
	Nin         any   `json:"$nin,omitempty"`
	Ne          any   `json:"$ne,omitempty"`
	Contains    any   `json:"$contains,omitempty"`
	NotContains any   `json:"$notContains,omitempty"`
	Lt          any   `json:"$lt,omitempty"`
	Lte         any   `json:"$lte,omitempty"`
	Gt          any   `json:"$gt,omitempty"`
	Gte         any   `json:"$gte,omitempty"`
	IsEmpty     *bool `json:"isEmpty,omitempty"`
	IsNotEmpty  *bool `json:"isNotEmpty,omitempty"`
}

// WhereClause maps a field name to a plain value, a *FieldFilter, or a
// nested map describing the condition.
type WhereClause map[string]any

// SortDirection is a sort direction that serializes to 1 for ascending and
// -1 for descending, matching the Rust SDK's SortDirection.
type SortDirection int

const (
	SortAsc  SortDirection = 1
	SortDesc SortDirection = -1
)
