package benchmarks

import (
	"math"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_number_accessors.cpp. The C++ reference is
// ns/value; Go reports ns/op over 1,000,000 values, so benchreport divides
// by 1e6 (manifest conversion go_per_value_1e6).

const workloadBenchNumberValueCount = 1000000

var workloadBenchDigitLabels = [3]string{"5", "12", "19"}

type workloadBenchXorshift64 struct {
	state uint64
}

func (x *workloadBenchXorshift64) next() uint64 {
	s := x.state
	s ^= s << 13
	s ^= s >> 7
	s ^= s << 17
	x.state = s
	return s
}

func workloadBenchAppendIntToken(out []byte, rng *workloadBenchXorshift64, which int) []byte {
	var magnitude uint64
	switch which {
	case 0:
		magnitude = 10000 + rng.next()%90000
	case 1:
		magnitude = 100000000000 + rng.next()%900000000000
	case 2:
		magnitude = 1000000000000000000 + rng.next()%8000000000000000000
	}
	if rng.next()&1 != 0 {
		out = append(out, '-')
	}
	return strconv.AppendUint(out, magnitude, 10)
}

func workloadBenchAppendDoubleToken(out []byte, rng *workloadBenchXorshift64, which int) []byte {
	numerator := float64(int64(rng.next()%2000000000) - 1000000000)
	denominator := float64(1 + rng.next()%100000)
	value := numerator / denominator
	if math.IsNaN(value) || math.IsInf(value, 0) {
		value = 1.5
	}
	prec := 4
	switch which {
	case 1:
		prec = 11
	case 2:
		prec = 18
	}
	return strconv.AppendFloat(out, value, 'e', prec, 64)
}

func workloadBenchBuildIntDataset(which int) []byte {
	rng := workloadBenchXorshift64{state: 0x2545f4914f6cdd1d}
	out := make([]byte, 0, workloadBenchNumberValueCount*24)
	out = append(out, '[')
	for i := range workloadBenchNumberValueCount {
		if i > 0 {
			out = append(out, ',')
		}
		out = workloadBenchAppendIntToken(out, &rng, which)
	}
	out = append(out, ']')
	return workloadBenchPad(out)
}

func workloadBenchBuildDoubleDataset(which int) []byte {
	rng := workloadBenchXorshift64{state: 0x9e3779b97f4a7c15}
	out := make([]byte, 0, workloadBenchNumberValueCount*28)
	out = append(out, '[')
	for i := range workloadBenchNumberValueCount {
		if i > 0 {
			out = append(out, ',')
		}
		out = workloadBenchAppendDoubleToken(out, &rng, which)
	}
	out = append(out, ']')
	return workloadBenchPad(out)
}

func workloadBenchBuildMixedDataset(which int) []byte {
	rng := workloadBenchXorshift64{state: 0x853c49e6748fea9b}
	out := make([]byte, 0, workloadBenchNumberValueCount*28)
	out = append(out, '[')
	for i := range workloadBenchNumberValueCount {
		if i > 0 {
			out = append(out, ',')
		}
		if rng.next()&1 != 0 {
			out = workloadBenchAppendIntToken(out, &rng, which)
		} else {
			out = workloadBenchAppendDoubleToken(out, &rng, which)
		}
	}
	out = append(out, ']')
	return workloadBenchPad(out)
}

var (
	workloadBenchIntDatasets    [3][]byte
	workloadBenchDoubleDatasets [3][]byte
	workloadBenchMixedDatasets  [3][]byte
)

func workloadBenchGetIntDataset(which int) []byte {
	if workloadBenchIntDatasets[which] == nil {
		workloadBenchIntDatasets[which] = workloadBenchBuildIntDataset(which)
	}
	return workloadBenchIntDatasets[which]
}

func workloadBenchGetDoubleDataset(which int) []byte {
	if workloadBenchDoubleDatasets[which] == nil {
		workloadBenchDoubleDatasets[which] = workloadBenchBuildDoubleDataset(which)
	}
	return workloadBenchDoubleDatasets[which]
}

func workloadBenchGetMixedDataset(which int) []byte {
	if workloadBenchMixedDatasets[which] == nil {
		workloadBenchMixedDatasets[which] = workloadBenchBuildMixedDataset(which)
	}
	return workloadBenchMixedDatasets[which]
}

func workloadBenchOndemandGetInt64(b *testing.B, which int) {
	dataset := workloadBenchGetIntDataset(which)
	var parser ondemand.Parser
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(dataset)
		if err != nil {
			b.Fatal(err)
		}
		array, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		var sum uint64
		for {
			element, ok, err := array.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			value, err := element.Int64()
			if err != nil {
				b.Fatal(err)
			}
			sum += uint64(value)
		}
		workloadBenchSinkUint64 = sum
	}
}

func workloadBenchDomSumInt64Flat(array dom.Array) uint64 {
	var sum uint64
	for it := array.Iterator(); it.Valid(); it = it.AdvanceFlat() {
		sum += uint64(it.Current().MustInt64())
	}
	return sum
}

func workloadBenchDomSumInt64General(array dom.Array) uint64 {
	var sum uint64
	for it := array.Iterator(); it.Valid(); it = it.Advance() {
		sum += uint64(it.Current().MustInt64())
	}
	return sum
}

func workloadBenchDomSumInt64(array dom.Array) uint64 {
	if array.IsFlat() {
		return workloadBenchDomSumInt64Flat(array)
	}
	return workloadBenchDomSumInt64General(array)
}

func workloadBenchDomGetInt64(b *testing.B, which int) {
	dataset := workloadBenchGetIntDataset(which)
	var parser dom.Parser
	root, err := parser.ParsePadded(dataset)
	if err != nil {
		b.Fatal(err)
	}
	array, err := root.Array()
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		workloadBenchSinkUint64 = workloadBenchDomSumInt64(array)
	}
}

func workloadBenchOndemandGetDouble(b *testing.B, which int) {
	dataset := workloadBenchGetDoubleDataset(which)
	var parser ondemand.Parser
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(dataset)
		if err != nil {
			b.Fatal(err)
		}
		array, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		var sum float64
		for {
			element, ok, err := array.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			value, err := element.Float64()
			if err != nil {
				b.Fatal(err)
			}
			sum += value
		}
		workloadBenchSinkFloat64 = sum
	}
}

func workloadBenchDomSumDoubleFlat(array dom.Array) float64 {
	var sum float64
	for it := array.Iterator(); it.Valid(); it = it.AdvanceFlat() {
		sum += it.Current().MustFloat64()
	}
	return sum
}

func workloadBenchDomSumDoubleGeneral(array dom.Array) float64 {
	var sum float64
	for it := array.Iterator(); it.Valid(); it = it.Advance() {
		sum += it.Current().MustFloat64()
	}
	return sum
}

func workloadBenchDomSumDouble(array dom.Array) float64 {
	if array.IsFlat() {
		return workloadBenchDomSumDoubleFlat(array)
	}
	return workloadBenchDomSumDoubleGeneral(array)
}

func workloadBenchDomGetDouble(b *testing.B, which int) {
	dataset := workloadBenchGetDoubleDataset(which)
	var parser dom.Parser
	root, err := parser.ParsePadded(dataset)
	if err != nil {
		b.Fatal(err)
	}
	array, err := root.Array()
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		workloadBenchSinkFloat64 = workloadBenchDomSumDouble(array)
	}
}

func workloadBenchOndemandGetFloat(b *testing.B, which int) {
	dataset := workloadBenchGetDoubleDataset(which)
	var parser ondemand.Parser
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(dataset)
		if err != nil {
			b.Fatal(err)
		}
		array, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		var sum float32
		for {
			element, ok, err := array.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			value, err := element.Float32()
			if err != nil {
				b.Fatal(err)
			}
			sum += value
		}
		workloadBenchSinkFloat64 = float64(sum)
	}
}

func workloadBenchOndemandGetNumber(b *testing.B, which int) {
	dataset := workloadBenchGetMixedDataset(which)
	var parser ondemand.Parser
	b.SetBytes(int64(len(dataset) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(dataset)
		if err != nil {
			b.Fatal(err)
		}
		array, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		var sum float64
		for {
			element, ok, err := array.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			number, err := element.Number()
			if err != nil {
				b.Fatal(err)
			}
			if number.IsFloat() {
				sum += number.F64
			} else {
				value, err := number.Int64()
				if err != nil {
					b.Fatal(err)
				}
				sum += float64(value)
			}
		}
		workloadBenchSinkFloat64 = sum
	}
}

func BenchmarkOndemandGetInt64(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchOndemandGetInt64(b, which) })
	}
}

func BenchmarkDomGetInt64(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchDomGetInt64(b, which) })
	}
}

func BenchmarkOndemandGetDouble(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchOndemandGetDouble(b, which) })
	}
}

func BenchmarkDomGetDouble(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchDomGetDouble(b, which) })
	}
}

func BenchmarkOndemandGetFloat(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchOndemandGetFloat(b, which) })
	}
}

func BenchmarkOndemandGetNumber(b *testing.B) {
	for which, label := range workloadBenchDigitLabels {
		b.Run(label, func(b *testing.B) { workloadBenchOndemandGetNumber(b, which) })
	}
}
