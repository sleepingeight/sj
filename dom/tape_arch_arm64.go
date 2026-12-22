//go:build arm64

package dom

// tryArchTape is the ARM64 DOM tape emitter seam. It returns handled=false
// until the ARM64 emitter commit provides a kernel.
func (*Parser) tryArchTape(_ []byte, _ int, _ []uint32) (Element, bool, error) {
	return Element{}, false, nil
}
