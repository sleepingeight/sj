//go:build amd64

package dom

// tryArchTape is the x86-64 DOM tape emitter seam. It returns handled=false
// until the x86 emitter commit provides a kernel.
func (*Parser) tryArchTape(_ []byte, _ int, _ []uint32) (Element, bool, error) {
	return Element{}, false, nil
}
