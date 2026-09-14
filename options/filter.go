package options

// FieldFilter describes the operators available for a single field in a
// where clause. All fields are optional; omitted operators are not
// serialized (omitempty).
type FieldFilter struct {
	In          interface{} `json:"$in,omitempty"`
	Nin         interface{} `json:"$nin,omitempty"`
	Ne          interface{} `json:"$ne,omitempty"`
	Contains    interface{} `json:"$contains,omitempty"`
	NotContains interface{} `json:"$notContains,omitempty"`
	Lt          interface{} `json:"$lt,omitempty"`
	Lte         interface{} `json:"$lte,omitempty"`
	Gt          interface{} `json:"$gt,omitempty"`
	Gte         interface{} `json:"$gte,omitempty"`
	IsEmpty     *bool       `json:"isEmpty,omitempty"`
	IsNotEmpty  *bool       `json:"isNotEmpty,omitempty"`
}

// WhereClause maps a field name to a plain value, a *FieldFilter, or a
// nested map describing the condition.
type WhereClause map[string]interface{}

// SortDirection is a sort direction that serializes to 1 for ascending and
// -1 for descending, matching the Rust SDK's SortDirection.
type SortDirection int

const (
	SortAsc  SortDirection = 1
	SortDesc SortDirection = -1
)
