//go:build !arm64 && !amd64

package ondemand

import "unsafe"

func noEscapePtr(p unsafe.Pointer) unsafe.Pointer { return p }
