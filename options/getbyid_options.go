package options

// GetByIDOptions configures a GetByID query.
type GetByIDOptions struct {
	Lookup interface{}
	Select interface{}
}

// GetByID creates an empty GetByIDOptions builder.
func GetByID() *GetByIDOptions {
	return &GetByIDOptions{}
}

// SetLookup sets the relations to expand.
func (g *GetByIDOptions) SetLookup(l interface{}) *GetByIDOptions {
	g.Lookup = l
	return g
}

// SetSelect sets the fields to include in the result.
func (g *GetByIDOptions) SetSelect(s interface{}) *GetByIDOptions {
	g.Select = s
	return g
}
