//go:build amd64

package simd

func currentArch() Arch { return ArchAMD64 }

func hasNEON() bool { return false }
