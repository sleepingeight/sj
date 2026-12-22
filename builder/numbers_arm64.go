//go:build arm64

package builder

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// numberTableBases holds the digit-table base pointers used by the ARM64
// appenders. The order is {one/two digit table, four-digit table}.
var numberTableBases = [2]unsafe.Pointer{
	unsafe.Pointer(&number.OneOrTwoDigits[0]),
	unsafe.Pointer(&number.FourDigits[0]),
}

// These references document the symbols also used by the assembly tails so
// linters retain them.
var _ = &numberTableBases
var (
	_ = appendInt64Fallback
	_ = appendUint64Fallback
)

// appendInt64 and appendUint64 are the ARM64 integer formatter seams. The
// assembly leaf handles the common top-level capacity path and tail-branches
// to the Go implementations for container state and growth.
func (b *Builder) appendInt64(v int64) *Builder {
	appendInt64ARM(b, v)
	return b
}

func (b *Builder) appendUint64(v uint64) *Builder {
	appendUint64ARM(b, v)
	return b
}

//go:noescape
func appendInt64ARM(b *Builder, v int64)

//go:noescape
func appendUint64ARM(b *Builder, v uint64)

//go:noinline
func appendInt64Fallback(b *Builder, v int64) {
	b.appendInt64Go(v)
}

//go:noinline
func appendUint64Fallback(b *Builder, v uint64) {
	b.appendUint64Go(v)
}
