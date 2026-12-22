package strings

// TryPlainLongArray writes values as a JSON array of quoted plain strings at
// dst[p:]. The caller must have reserved room for the unescaped array. It
// returns ok=false for an empty values slice, when the architecture kernel is
// unavailable, or when any value needs escaping. The kernel handles strings
// of any length; callers choose it for their plain-string fast path.
func TryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	return tryPlainLongArray(dst, values, p)
}
