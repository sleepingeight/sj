//go:build arm64

package ondemand

import "unsafe"

// noEscapePtr is the ARM64 escape-analysis seam. The identity fallback stays
// active until the ARM64 noescape helper replaces it.
func noEscapePtr(p unsafe.Pointer) unsafe.Pointer { return p }
