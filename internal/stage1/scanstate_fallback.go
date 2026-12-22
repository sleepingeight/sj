//go:build !arm64 && !amd64

package stage1

// scanState carries optional work through a stage-1 scan. Architectures
// without an assembly scanner need no extra state.
type scanState struct {
	validate     bool
	utf8Err      bool
	braces       []uint64
	braceOK      bool
	padScratch   *[512]byte
	sawBackslash bool
}
