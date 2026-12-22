package benchmarks

import (
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Package-level sinks prevent the compiler from eliminating measured work.
// They are written after timing and never read.
var (
	sinkAny     any
	sinkBytes   []byte
	sinkFloat64 float64
	sinkInt64   int64
	sinkDOM     dom.Element
	sinkODDoc   *ondemand.Document
)

// Sinks shared by the ported canonical benchmark files. They keep the old
// per-file names so each benchmark keeps its typed sink and allocation shape.
var (
	coreBenchSinkBytes   []byte
	coreBenchSinkElement dom.Element
	coreBenchSinkUint    uint64
	coreBenchSinkFloats  []float64
	coreBenchSinkBool    bool

	smallBenchUintSink  uint64
	smallBenchBytesSink []byte

	builderBenchSinkBytes []byte

	workloadBenchSinkAny     any
	workloadBenchSinkBytes   []byte
	workloadBenchSinkString  string
	workloadBenchSinkUint64  uint64
	workloadBenchSinkFloat64 float64
)

// Typed deserialization sinks preserve the old allocation behavior: an
// any-typed sink would box each decoded slice.
var (
	deserBenchSinkInt64            int64
	deserBenchSinkUint64           uint64
	deserBenchSinkBool             bool
	deserBenchSinkFloat64          float64
	deserBenchSinkString           string
	deserBenchSinkInt64Slice       []int64
	deserBenchSinkFloat64Slice     []float64
	deserBenchSinkStringSlice      []string
	deserBenchSinkPointSlice       []deserBenchPoint
	deserBenchSinkIngredientSlice  []deserBenchIngredient
	deserBenchSinkVectorInt64Slice [][]int64
	deserBenchSinkInt64Small       []int64
	deserBenchSinkFloat64Small     []float64
	deserBenchSinkStringSmall      []string
	deserBenchSinkPointSmall       []deserBenchPoint
	deserBenchSinkIngredientSmall  []deserBenchIngredient
	deserBenchSinkVectorInt64Small [][]int64
)

// mt19937_64 is the C++ std::mt19937_64 generator with its default
// parameters, so generated benchmark inputs match the C++ suite.
type mt19937_64 struct {
	state [312]uint64
	index int
}

func newMT19937_64(seed uint64) *mt19937_64 {
	r := &mt19937_64{}
	r.state[0] = seed
	for i := 1; i < len(r.state); i++ {
		prev := r.state[i-1]
		r.state[i] = 6364136223846793005*(prev^(prev>>62)) + uint64(i)
	}
	r.index = len(r.state)
	return r
}

func (r *mt19937_64) next() uint64 {
	const (
		n = 312
		m = 156
		a = 0xB5026F5AA96619E9
	)
	if r.index >= n {
		const upperMask = 0xFFFFFFFF80000000
		const lowerMask = 0x7FFFFFFF
		for i := range n {
			x := (r.state[i] & upperMask) | (r.state[(i+1)%n] & lowerMask)
			xA := x >> 1
			if x&1 != 0 {
				xA ^= a
			}
			r.state[i] = r.state[(i+m)%n] ^ xA
		}
		r.index = 0
	}
	y := r.state[r.index]
	r.index++
	y ^= (y >> 29) & 0x5555555555555555
	y ^= (y << 17) & 0x71D67FFFEDA60000
	y ^= (y << 37) & 0xFFF7EEE000000000
	y ^= y >> 43
	return y
}
