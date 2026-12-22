//go:build !arm64 && !amd64

package simd

func currentArch() Arch { return ArchGeneric }

func hasNEON() bool { return false }
