package options

// FindOptions configures a Find query.
type FindOptions struct {
	Skip   *int
	Limit  *int
	Sort   any
	Select any
	Lookup any
	Where  WhereClause
	Or     any
}

// Find creates an empty FindOptions builder.
func Find() *FindOptions {
	return &FindOptions{}
}

// SetSkip sets the number of records to skip.
func (f *FindOptions) SetSkip(i int) *FindOptions {
	f.Skip = &i
	return f
}

// SetLimit sets the maximum number of records to return.
func (f *FindOptions) SetLimit(i int) *FindOptions {
	f.Limit = &i
	return f
}

// SetSort sets the sort specification.
func (f *FindOptions) SetSort(s any) *FindOptions {
	f.Sort = s
	return f
}

// SetSelect sets the fields to include in the result.
func (f *FindOptions) SetSelect(s any) *FindOptions {
	f.Select = s
	return f
}

// SetLookup sets the relations to expand.
func (f *FindOptions) SetLookup(l any) *FindOptions {
	f.Lookup = l
	return f
}

// SetWhere sets the where clause.
func (f *FindOptions) SetWhere(w WhereClause) *FindOptions {
	f.Where = w
	return f
}

// SetOr sets the list of alternative where clauses combined with OR.
func (f *FindOptions) SetOr(or any) *FindOptions {
	f.Or = or
	return f
}
