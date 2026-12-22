//go:build arm64

package builder

import sjstrings "github.com/sleepingeight/sj/internal/strings"

// tryPlainLongArray is the ARM64 plain long string array seam. The shared
// kernel writes the unescaped array in one pass; escapes fall back to the
// portable writer.
func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	if out, ok := sjstrings.TryPlainLongArray(dst, values, p); ok {
		return out, true
	}
	return appendPlainLongArray(dst, values, p)
}
