//go:build arm64 || amd64

package stage1

// scanState carries optional work through a stage-1 scan. The assembly
// scanners also keep the UTF-8 validator state and a fused-path flag.
type scanState struct {
	validate     bool
	utf8Err      bool
	vstate       [6]uint64
	braces       []uint64
	braceOK      bool
	padScratch   *[512]byte
	sawBackslash bool
	fusedBroken  bool
}

func (st *scanState) noteArchState(nextState int) {
	if nextState&4 != 0 && st != nil {
		st.utf8Err = true
	}
	if nextState&16 != 0 && st != nil {
		st.sawBackslash = true
	}
}
