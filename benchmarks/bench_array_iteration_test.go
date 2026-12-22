package benchmarks

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// Port of benchmark/bench_array_iteration.cpp.

type coreBenchTraversal int

const (
	coreBenchTraversalForward coreBenchTraversal = iota
	coreBenchTraversalReverse
	coreBenchTraversalBufferedReverse
)

func coreBenchBuildArrayJSON(count int, pattern int) string {
	const lValue = uint64('l') << 56
	mixed := []string{"null", "true", "1.5", "\"text\"", "-1", "18446744073709551615"}
	var sb strings.Builder
	sb.WriteByte('[')
	for i := range count {
		if i > 0 {
			sb.WriteByte(',')
		}
		switch pattern {
		case 0:
			sb.WriteString(strconv.Itoa(i))
		case 1:
			sb.WriteString(mixed[i%6])
		case 2:
			sb.WriteString(`{"a":[1,2,3],"b":{"c":true}}`)
		case 3:
			if i+1 == count {
				sb.WriteString("null")
			} else {
				sb.WriteString(strconv.FormatUint(lValue, 10))
			}
		case 4, 5:
			if pattern == 5 && i%2 == 0 {
				sb.WriteString(strconv.FormatUint(lValue, 10))
				break
			}
			sb.WriteByte('[')
			for j := range 64 {
				if j > 0 {
					sb.WriteByte(',')
				}
				sb.WriteString(strconv.FormatUint(lValue, 10))
			}
			sb.WriteByte(']')
		case 6:
			childStart := uint64(2 + (i/2)*134)
			if i%2 == 0 {
				sb.WriteByte('[')
				for range 64 {
					sb.WriteString(strconv.FormatUint(lValue, 10))
					sb.WriteByte(',')
				}
				sb.WriteString(strconv.FormatUint((uint64('[')<<56)|(childStart+134), 10))
				sb.WriteByte(']')
			} else {
				sb.WriteString(strconv.FormatUint((uint64(']')<<56)|(childStart+130), 10))
			}
		}
	}
	sb.WriteByte(']')
	return sb.String()
}

// coreBenchForwardArray performs one C++ range-for equivalent forward
// traversal. Keeping the loop outside the b.Loop body avoids the testing
// package's KeepAlive marks, which make the loop locals address-taken.
func coreBenchForwardArrayFlat(array dom.Array) {
	for it := array.Iterator(); it.Valid(); it = it.AdvanceFlat() {
		coreBenchSinkElement = it.Current()
	}
}

func coreBenchForwardArrayGeneral(array dom.Array) {
	for it := array.Iterator(); it.Valid(); it = it.Advance() {
		coreBenchSinkElement = it.Current()
	}
}

// coreBenchReverseArray performs one C++ reverse range-for equivalent. The
// loop stays outside b.Loop for the same reason as the forward helper.
func coreBenchReverseArray(array dom.Array) {
	for it := array.ReverseIterator(); it.Valid(); it = it.Advance() {
		coreBenchSinkElement = it.Current()
	}
}

// coreBenchBufferedReverseArray fills a caller-owned reusable buffer with the
// array handles, then visits it backward. This mirrors the C++ clear,
// push_back, and reverse loop while keeping the buffer allocation outside the
// measured region.
func coreBenchBufferedReverseArray(array dom.Array, buffer []dom.Element) {
	buffer = array.AppendElements(buffer[:0])
	for i := range slices.Backward(buffer) {
		coreBenchSinkElement = buffer[i]
	}
}

func coreBenchRunArrayIteration(b *testing.B, order coreBenchTraversal) {
	sizes := []int{0, 1, 2, 4, 8, 16, 256, 4096}
	for pattern := range 7 {
		for _, size := range sizes {
			b.Run(fmt.Sprintf("%d/%d", size, pattern), func(b *testing.B) {
				jsonText := coreBenchBuildArrayJSON(size, pattern)
				padded := sj.Pad(jsonText)
				var parser dom.Parser
				root, err := parser.ParsePadded(padded)
				if err != nil {
					b.Fatalf("parse pattern=%d size=%d: %v", pattern, size, err)
				}
				array, err := root.Array()
				if err != nil {
					b.Fatal(err)
				}
				var buffer []dom.Element
				if order == coreBenchTraversalBufferedReverse {
					buffer = make([]dom.Element, 0, size)
				}
				b.ReportAllocs()
				b.ResetTimer()
				switch order {
				case coreBenchTraversalForward:
					if array.IsFlat() {
						for b.Loop() {
							coreBenchForwardArrayFlat(array)
						}
					} else {
						for b.Loop() {
							coreBenchForwardArrayGeneral(array)
						}
					}
				case coreBenchTraversalReverse:
					for b.Loop() {
						coreBenchReverseArray(array)
					}
				default:
					for b.Loop() {
						coreBenchBufferedReverseArray(array, buffer)
					}
				}
				if size > 0 {
					b.ReportMetric(float64(size), "elements/op")
				}
			})
		}
	}
}

func BenchmarkArrayIterationTraversalForward(b *testing.B) {
	coreBenchRunArrayIteration(b, coreBenchTraversalForward)
}

func BenchmarkArrayIterationTraversalReverse(b *testing.B) {
	coreBenchRunArrayIteration(b, coreBenchTraversalReverse)
}

func BenchmarkArrayIterationTraversalBufferedReverse(b *testing.B) {
	coreBenchRunArrayIteration(b, coreBenchTraversalBufferedReverse)
}
