//go:build arm64

package simd

func currentArch() Arch { return ArchARM64 }

func hasNEON() bool { return true }
