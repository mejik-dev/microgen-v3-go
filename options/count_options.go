package options

// CountOptions configures a Count query.
type CountOptions struct {
	Where WhereClause
	Or    interface{}
}

// Count creates an empty CountOptions builder.
func Count() *CountOptions {
	return &CountOptions{}
}

// SetWhere sets the where clause.
func (c *CountOptions) SetWhere(w WhereClause) *CountOptions {
	c.Where = w
	return c
}

// SetOr sets the list of alternative where clauses combined with OR.
func (c *CountOptions) SetOr(or interface{}) *CountOptions {
	c.Or = or
	return c
}
