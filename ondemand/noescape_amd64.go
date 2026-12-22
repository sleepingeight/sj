//go:build amd64

package ondemand

import "unsafe"

// noEscapePtr returns p unchanged without letting escape analysis connect the
// result back to the argument.
//
//go:noescape
func noEscapePtr(p unsafe.Pointer) unsafe.Pointer
