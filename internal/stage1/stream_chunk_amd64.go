//go:build amd64

package stage1

// scanStreamChunk is the x86-64 stream chunk scanner seam. The portable
// implementation stays active until the x86 tier dispatch commit replaces it.
func scanStreamChunk(b []byte, indexes []uint32, braces []uint64, out *StreamChunkScan) {
	scanStreamChunkPortable(b, indexes, braces, out)
}
