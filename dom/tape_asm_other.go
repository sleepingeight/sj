//go:build !arm64 && !amd64

package dom

// asmSession is a placeholder on architectures without an assembly tape
// emitter; tryArchTape returns unhandled there.
type asmSession struct{}
