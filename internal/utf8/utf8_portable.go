//go:build !amd64

package utf8

import stdutf8 "unicode/utf8"

func validUTF8Portable(b []byte, n int) bool {
	return stdutf8.Valid(b[:n])
}
