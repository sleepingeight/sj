//go:build arm64

package strings

import "unsafe"

//go:noescape
func appendPlainQuotedStringsARM(dst *byte, values *string, count int) int

func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	if len(values) == 0 {
		return nil, false
	}
	base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), p)
	n := appendPlainQuotedStringsARM((*byte)(base), unsafe.SliceData(values), len(values))
	if n < 0 {
		return nil, false
	}
	return dst[:p+n], true
}
