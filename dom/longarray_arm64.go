//go:build arm64

package dom

import sjstrings "github.com/sleepingeight/sj/internal/strings"

// tryPlainLongArray is the ARM64 DOM long string array seam. It uses the
// shared plain-array kernel and falls back to the portable writer on escapes.
func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	if out, ok := sjstrings.TryPlainLongArray(dst, values, p); ok {
		return out, true
	}
	return appendPlainLongArray(dst, values, p)
}
