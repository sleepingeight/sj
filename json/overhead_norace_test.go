//go:build !race

package json_test

// overheadRaceEnabled reports whether exact Go allocation counts are stable.
// The race detector changes allocation behavior.
const overheadRaceEnabled = false
