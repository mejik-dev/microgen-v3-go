package options

// UserOptions configures the current-user lookup.
type UserOptions struct {
	Lookup any
}

// User creates an empty UserOptions builder.
func User() *UserOptions {
	return &UserOptions{}
}

// SetLookup sets the relations to expand.
func (u *UserOptions) SetLookup(l any) *UserOptions {
	u.Lookup = l
	return u
}
