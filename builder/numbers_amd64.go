//go:build amd64

package builder

// appendInt64 and appendUint64 are the x86-64 integer formatter seams. The Go
// implementations stay active until the tiered number kernel commit replaces
// them.
func (b *Builder) appendInt64(v int64) *Builder { return b.appendInt64Go(v) }

func (b *Builder) appendUint64(v uint64) *Builder { return b.appendUint64Go(v) }
