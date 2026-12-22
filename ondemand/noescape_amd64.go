//go:build amd64

package ondemand

import "unsafe"

// noEscapePtr is the x86-64 escape-analysis seam. The identity fallback stays
// active until the x86 noescape helper replaces it.
func noEscapePtr(p unsafe.Pointer) unsafe.Pointer { return p }
