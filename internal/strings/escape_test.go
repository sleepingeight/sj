package strings_test

import (
	"testing"

	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func needsEscape(c byte) bool {
	return c == '"' || c == '\\' || c < 0x20
}

func TestEscapePlainRunPlainInputs(t *testing.T) {
	for _, n := range []int{0, 1, 7, 8, 9, 15, 16, 17, 31, 32, 33} {
		src := make([]byte, n)
		for i := range src {
			src[i] = byte('a' + i%26)
		}
		dst := make([]byte, n+2)
		for i := range dst {
			dst[i] = 0xcc
		}

		got := sjstrings.EscapePlainRun(src, dst[:n])
		if got != n {
			t.Fatalf("length %d: copied %d, want %d", n, got, n)
		}
		for i := range n {
			if dst[i] != src[i] {
				t.Fatalf("length %d: byte %d = %#x, want %#x", n, i, dst[i], src[i])
			}
		}
		if dst[n] != 0xcc || dst[n+1] != 0xcc {
			t.Fatalf("length %d: wrote past destination length", n)
		}
	}
}

func TestEscapePlainRunStopsAtEverySpecialByte(t *testing.T) {
	for _, n := range []int{1, 8, 9, 16, 17, 31, 32, 33} {
		for pos := range n {
			for value := range 256 {
				src := make([]byte, n)
				for i := range src {
					src[i] = 'a'
				}
				src[pos] = byte(value)
				dst := make([]byte, n)
				for i := range dst {
					dst[i] = 0xcc
				}

				got := sjstrings.EscapePlainRun(src, dst)
				want := n
				if needsEscape(byte(value)) {
					want = pos
				}
				if got != want {
					t.Fatalf("length=%d pos=%d value=%#02x: copied %d, want %d",
						n, pos, value, got, want)
				}
				for i := range want {
					if dst[i] != src[i] {
						t.Fatalf("length=%d pos=%d value=%#02x: byte %d = %#x, want %#x",
							n, pos, value, i, dst[i], src[i])
					}
				}
				for i := want; i < n; i++ {
					if dst[i] != 0xcc {
						t.Fatalf("length=%d pos=%d value=%#02x: wrote after stop at %d",
							n, pos, value, i)
					}
				}
			}
		}
	}
}

var _escapeRunSink int

func TestEscapePlainRunAllocations(t *testing.T) {
	src := make([]byte, 256)
	for i := range src {
		src[i] = 'a'
	}
	src[200] = '"'
	dst := make([]byte, len(src))

	allocs := testing.AllocsPerRun(100, func() {
		_escapeRunSink = sjstrings.EscapePlainRun(src, dst)
	})
	if allocs != 0 {
		t.Fatalf("EscapePlainRun allocations = %.2f, want 0", allocs)
	}
	if _escapeRunSink != 200 {
		t.Fatalf("EscapePlainRun copied %d, want 200", _escapeRunSink)
	}
}
