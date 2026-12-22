package benchmarks

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_ondemand_walk.cpp.

func coreBenchWalk(value ondemand.Value, sink *uint64) error {
	t, err := value.Type()
	if err != nil {
		return err
	}
	switch t {
	case ondemand.TypeArray:
		array, err := value.Array()
		if err != nil {
			return err
		}
		for {
			element, ok, err := array.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			if err := coreBenchWalk(element, sink); err != nil {
				return err
			}
		}
	case ondemand.TypeObject:
		object, err := value.Object()
		if err != nil {
			return err
		}
		for {
			field, ok, err := object.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			if err := coreBenchWalk(field.Value(), sink); err != nil {
				return err
			}
		}
	case ondemand.TypeNumber:
		v, err := value.Float64()
		if err != nil {
			return err
		}
		if v != 0 {
			*sink++
		}
		return nil
	case ondemand.TypeString:
		v, err := value.StringBytes()
		if err != nil {
			return err
		}
		*sink += uint64(len(v))
		return nil
	case ondemand.TypeBool:
		v, err := value.Bool()
		if err != nil {
			return err
		}
		if v {
			*sink++
		}
		return nil
	case ondemand.TypeNull:
		v, err := value.IsNull()
		if err != nil {
			return err
		}
		if !v {
			return &sj.Error{Code: sj.CodeNAtom, Offset: -1}
		}
		*sink++
		return nil
	default:
		return &sj.Error{Code: sj.CodeIncorrectType, Offset: -1}
	}
}

func coreBenchWalkDocument(parser *ondemand.Parser, padded []byte, sink *uint64) error {
	doc, err := parser.IteratePadded(padded)
	if err != nil {
		return err
	}
	// Go's Document.AtEnd does not report completion for a fully iterated
	// root array, so trailing content is checked once during setup instead.
	return coreBenchWalk(doc.Root(), sink)
}

func coreBenchRepeat(item string, size int) string {
	var sb strings.Builder
	sb.WriteByte('[')
	sb.WriteString(item)
	for sb.Len()+len(item)+2 <= size {
		sb.WriteByte(',')
		sb.WriteString(item)
	}
	sb.WriteByte(']')
	return sb.String()
}

func coreBenchTinyObjects(size int) string {
	return `{"key":` + coreBenchRepeat(`{"k1":"v1"}`, size-8) + "}"
}

func coreBenchRecords(size int) string {
	return coreBenchRepeat(
		`{"id":12345,"name":"alice","score":98.5,"active":true,"tags":null,"group":"b"}`,
		size,
	)
}

func coreBenchNumbers(size int) string {
	return coreBenchRepeat(`[1,22,333,4444,55555,666666,7777777,88888888]`, size)
}

func coreBenchNested(size int) string {
	return coreBenchRepeat(`{"a":{"x":1,"y":2},"b":[true,false],"c":"z"}`, size)
}

func coreBenchWalkSizes(kind string) []int {
	if kind == "tiny_objects" {
		return []int{32, 1000, 10000}
	}
	return []int{1000, 10000}
}

func coreBenchRunWalk(b *testing.B, makeDoc func(int) string, kind string) {
	for _, size := range coreBenchWalkSizes(kind) {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			text := makeDoc(size)
			padded := sj.Pad(text)
			var parser ondemand.Parser
			setupDoc, err := parser.IteratePadded(padded)
			if err != nil {
				b.Fatal(err)
			}
			if err := setupDoc.Validate(); err != nil {
				b.Fatal(err)
			}
			var sink uint64
			b.ReportAllocs()
			b.SetBytes(int64(len(text)))
			b.ResetTimer()
			for b.Loop() {
				if err := coreBenchWalkDocument(&parser, padded, &sink); err != nil {
					b.Fatal(err)
				}
			}
			coreBenchSinkUint = sink
		})
	}
}

func BenchmarkBenchWalkTinyObjects(b *testing.B) {
	coreBenchRunWalk(b, coreBenchTinyObjects, "tiny_objects")
}

func BenchmarkBenchWalkRecords(b *testing.B) {
	coreBenchRunWalk(b, coreBenchRecords, "records")
}

func BenchmarkBenchWalkNumbers(b *testing.B) {
	coreBenchRunWalk(b, coreBenchNumbers, "numbers")
}

func BenchmarkBenchWalkNested(b *testing.B) {
	coreBenchRunWalk(b, coreBenchNested, "nested")
}

func coreBenchRunValidate(b *testing.B, makeDoc func(int) string, kind string) {
	for _, size := range coreBenchWalkSizes(kind) {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			text := makeDoc(size)
			padded := sj.Pad(text)
			var parser ondemand.Parser
			b.ReportAllocs()
			b.SetBytes(int64(len(text)))
			b.ResetTimer()
			for b.Loop() {
				doc, err := parser.IteratePadded(padded)
				if err != nil {
					b.Fatal(err)
				}
				if err := doc.Validate(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkBenchValidateTinyObjects(b *testing.B) {
	coreBenchRunValidate(b, coreBenchTinyObjects, "tiny_objects")
}

func BenchmarkBenchValidateRecords(b *testing.B) {
	coreBenchRunValidate(b, coreBenchRecords, "records")
}

func BenchmarkBenchValidateNumbers(b *testing.B) {
	coreBenchRunValidate(b, coreBenchNumbers, "numbers")
}

func BenchmarkBenchValidateNested(b *testing.B) {
	coreBenchRunValidate(b, coreBenchNested, "nested")
}

func coreBenchRunDOMWalk(b *testing.B, makeDoc func(int) string, kind string) {
	for _, size := range coreBenchWalkSizes(kind) {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			text := makeDoc(size)
			padded := sj.Pad(text)
			var parser dom.Parser
			b.ReportAllocs()
			b.SetBytes(int64(len(text)))
			b.ResetTimer()
			for b.Loop() {
				doc, err := parser.ParsePadded(padded)
				if err != nil {
					b.Fatal(err)
				}
				coreBenchSinkElement = doc
			}
		})
	}
}

func BenchmarkBenchDomTinyObjects(b *testing.B) {
	coreBenchRunDOMWalk(b, coreBenchTinyObjects, "tiny_objects")
}

func BenchmarkBenchDomRecords(b *testing.B) {
	coreBenchRunDOMWalk(b, coreBenchRecords, "records")
}

func BenchmarkBenchDomNumbers(b *testing.B) {
	coreBenchRunDOMWalk(b, coreBenchNumbers, "numbers")
}

func BenchmarkBenchDomNested(b *testing.B) {
	coreBenchRunDOMWalk(b, coreBenchNested, "nested")
}
