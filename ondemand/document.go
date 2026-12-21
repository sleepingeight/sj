package ondemand

// Document is a lazy on-demand document. Its root value is consumed in
// order, matching the upstream cursor semantics.
type Document struct{ v Value }

// Root returns the root value.
func (d *Document) Root() Value {
	if d == nil {
		return Value{}
	}
	return d.v
}

// Type returns the root type without consuming it.
func (d *Document) Type() (Type, error) { return d.Root().Type() }

// IsScalar reports whether the root is a scalar.
func (d *Document) IsScalar() bool { return d.Root().IsScalar() }

// Rewind resets the document cursor to the root value.
func (d *Document) Rewind() error { return d.Root().Rewind() }

// IsAlive reports whether the document iterator is still usable.
func (d *Document) IsAlive() bool { return d.Root().IsAlive() }
