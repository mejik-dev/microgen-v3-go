package options

// GetByIDOptions configures a GetByID query.
type GetByIDOptions struct {
	Lookup any
	Select any
}

// GetByID creates an empty GetByIDOptions builder.
func GetByID() *GetByIDOptions {
	return &GetByIDOptions{}
}

// SetLookup sets the relations to expand.
func (g *GetByIDOptions) SetLookup(l any) *GetByIDOptions {
	g.Lookup = l
	return g
}

// SetSelect sets the fields to include in the result.
func (g *GetByIDOptions) SetSelect(s any) *GetByIDOptions {
	g.Select = s
	return g
}
