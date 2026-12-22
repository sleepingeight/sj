//go:build arm64

package stage1

// scanStreamChunk is the ARM64 stream chunk scanner seam. The portable
// implementation stays active until the ARM64 scanner commit replaces it.
func scanStreamChunk(b []byte, indexes []uint32, braces []uint64, out *StreamChunkScan) {
	scanStreamChunkPortable(b, indexes, braces, out)
}
