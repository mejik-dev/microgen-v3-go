package options

import "encoding/json"

// UpdateBody is the payload for update operations. It flattens Fields at the
// top level of the JSON object and adds a single "$inc" object only when Inc
// contains entries.
type UpdateBody struct {
	Fields map[string]interface{}
	Inc    map[string]int64
}

// Update creates an empty UpdateBody ready for chained Set/SetInc calls.
func Update() *UpdateBody {
	return &UpdateBody{}
}

// Set assigns a field to a value, replacing any previous value.
func (u *UpdateBody) Set(field string, value interface{}) *UpdateBody {
	if u.Fields == nil {
		u.Fields = make(map[string]interface{})
	}
	u.Fields[field] = value
	return u
}

// SetInc registers an atomic increment of delta on a numeric field.
func (u *UpdateBody) SetInc(field string, delta int64) *UpdateBody {
	if u.Inc == nil {
		u.Inc = make(map[string]int64)
	}
	u.Inc[field] = delta
	return u
}

// MarshalJSON flattens Fields and appends "$inc" only when Inc is non-empty.
func (u *UpdateBody) MarshalJSON() ([]byte, error) {
	out := make(map[string]interface{}, len(u.Fields)+1)
	for k, v := range u.Fields {
		out[k] = v
	}
	if len(u.Inc) > 0 {
		out["$inc"] = u.Inc
	}
	return json.Marshal(out)
}
