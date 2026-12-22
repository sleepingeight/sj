//go:build !amd64

package simd

func detectX86Features() X86Feature { return 0 }
