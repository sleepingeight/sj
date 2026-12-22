//go:build !arm64 && !amd64

package builder

func (b *Builder) appendInt64(v int64) *Builder { return b.appendInt64Go(v) }

func (b *Builder) appendUint64(v uint64) *Builder { return b.appendUint64Go(v) }
