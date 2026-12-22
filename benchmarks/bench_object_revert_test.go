package benchmarks

import (
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_object_revert_position.cpp.
//
// object_revert/revert_position has no Go counterpart: the On-Demand API has
// no revert_position. It stays in the manifest as api_blocked.

func workloadBenchObjectRevertDataset() []byte {
	const fieldCount = 20
	var out []byte
	out = append(out, '{')
	for i := range fieldCount {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '"', 'f')
		out = strconv.AppendInt(out, int64(i), 10)
		out = append(out, '"', ':')
		out = strconv.AppendInt(out, int64(i), 10)
	}
	out = append(out, '}')
	return out
}

func BenchmarkResetOnMiss(b *testing.B) {
	const fieldCount = 20
	const probeAfter = fieldCount / 2
	json := workloadBenchPad(workloadBenchObjectRevertDataset())
	var parser ondemand.Parser
	b.SetBytes(int64(len(json) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		objVal, err := doc.Root().Object()
		if err != nil {
			b.Fatal(err)
		}
		obj := objVal
		var sum int64
		for i := range probeAfter {
			value, err := obj.FindField("f" + strconv.Itoa(i))
			if err != nil {
				b.Fatal(err)
			}
			v, err := value.Int64()
			if err != nil {
				b.Fatal(err)
			}
			sum += v
		}
		if _, err := obj.FindField("optional"); err == nil {
			b.Fatal("unexpected optional field")
		} else if sj.CodeOf(err) != sj.CodeNoSuchField {
			b.Fatal(err)
		}
		if err := obj.Reset(); err != nil {
			b.Fatal(err)
		}
		for i := range fieldCount {
			value, err := obj.FindField("f" + strconv.Itoa(i))
			if err != nil {
				b.Fatal(err)
			}
			v, err := value.Int64()
			if err != nil {
				b.Fatal(err)
			}
			sum += v
		}
		workloadBenchSinkUint64 = uint64(sum)
	}
}

func BenchmarkFindFieldUnorderedContext(b *testing.B) {
	const fieldCount = 20
	const probeAfter = fieldCount / 2
	json := workloadBenchPad(workloadBenchObjectRevertDataset())
	var parser ondemand.Parser
	b.SetBytes(int64(len(json) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		objVal, err := doc.Root().Object()
		if err != nil {
			b.Fatal(err)
		}
		obj := objVal
		var sum int64
		for i := range probeAfter {
			value, err := obj.FindFieldUnordered("f" + strconv.Itoa(i))
			if err != nil {
				b.Fatal(err)
			}
			v, err := value.Int64()
			if err != nil {
				b.Fatal(err)
			}
			sum += v
		}
		if _, err := obj.FindFieldUnordered("optional"); err == nil {
			b.Fatal("unexpected optional field")
		} else if sj.CodeOf(err) != sj.CodeNoSuchField {
			b.Fatal(err)
		}
		for i := probeAfter; i < fieldCount; i++ {
			value, err := obj.FindFieldUnordered("f" + strconv.Itoa(i))
			if err != nil {
				b.Fatal(err)
			}
			v, err := value.Int64()
			if err != nil {
				b.Fatal(err)
			}
			sum += v
		}
		workloadBenchSinkUint64 = uint64(sum)
	}
}
