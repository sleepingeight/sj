// Package simd reports CPU capabilities used to select SIMD kernel tiers.
package simd

// Arch identifies the compile-time target architecture.
type Arch uint8

const (
	// ArchGeneric is any architecture without a dedicated SIMD backend.
	ArchGeneric Arch = iota
	// ArchARM64 is 64-bit ARM with baseline NEON.
	ArchARM64
	// ArchAMD64 is x86-64 with runtime-selected instruction tiers.
	ArchAMD64
)

// String returns the architecture name.
func (a Arch) String() string {
	switch a {
	case ArchARM64:
		return "arm64"
	case ArchAMD64:
		return "amd64"
	default:
		return "generic"
	}
}

// CurrentArch returns the compile-time target architecture.
func CurrentArch() Arch { return currentArch() }

// HasNEON reports whether baseline ARM64 NEON kernels can run. NEON is
// mandatory on AArch64, so this is true only on arm64 builds.
func HasNEON() bool { return hasNEON() }
