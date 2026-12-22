//go:build amd64

package simd

//go:noescape
func x86CPUID(eax, ecx uint32) (eaxOut, ebxOut, ecxOut, edxOut uint32)

//go:noescape
func x86XGETBV() (eaxOut, edxOut uint32)

// detectX86Features reads CPUID leaves and XCR0 once during package init.
func detectX86Features() X86Feature {
	var raw X86CPUIDRegisters

	maxBasicLeaf, _, _, _ := x86CPUID(0, 0)
	if maxBasicLeaf >= 1 {
		_, _, ecx, _ := x86CPUID(1, 0)
		raw.Leaf1ECX = ecx
	}
	if maxBasicLeaf >= 7 {
		_, ebx, ecx, _ := x86CPUID(7, 0)
		raw.Leaf7EBX = ebx
		raw.Leaf7ECX = ecx
	}

	maxExtLeaf, _, _, _ := x86CPUID(0x80000000, 0)
	if maxExtLeaf >= 0x80000001 {
		_, _, ecx, _ := x86CPUID(0x80000001, 0)
		raw.ExtLeaf1ECX = ecx
	}

	osxsaveMask := x86CPUIDLeaf1ECXXSAVE | x86CPUIDLeaf1ECXOSXSAVE
	if raw.Leaf1ECX&osxsaveMask == osxsaveMask {
		lo, hi := x86XGETBV()
		raw.XCR0 = uint64(lo) | uint64(hi)<<32
	}

	return X86FeaturesFromCPUID(raw)
}
