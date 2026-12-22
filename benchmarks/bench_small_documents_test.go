package benchmarks

import (
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_small_documents.cpp.

const smallBenchCount = 10000

func smallBenchReadDOM(e dom.Element, sink *uint64) error {
	switch e.Type() {
	case dom.TypeNumber:
		num, err := e.Number()
		if err != nil {
			return err
		}
		switch num.Kind {
		case dom.NumInt64:
			*sink += uint64(num.I64)
		case dom.NumUint64:
			*sink += num.U64
		case dom.NumFloat64:
			if num.F64 != 0 {
				*sink++
			}
		}
	case dom.TypeBool:
		v, err := e.Bool()
		if err != nil {
			return err
		}
		if v {
			*sink++
		}
	case dom.TypeNull:
		*sink++
	case dom.TypeString:
		n, err := e.StringLength()
		if err != nil {
			return err
		}
		*sink += uint64(n)
	case dom.TypeArray:
		a, err := e.Array()
		if err != nil {
			return err
		}
		*sink += uint64(a.Len())
	case dom.TypeObject:
		o, err := e.Object()
		if err != nil {
			return err
		}
		*sink += uint64(o.Len())
	case dom.TypeBigInt:
	}
	return nil
}

func smallBenchReadOndemand(doc *ondemand.Document, sink *uint64) error {
	t, err := doc.Type()
	if err != nil {
		return err
	}
	switch t {
	case ondemand.TypeNumber:
		nt, err := doc.NumberType()
		if err != nil {
			return err
		}
		switch nt {
		case ondemand.NumInt64:
			v, err := doc.Int64()
			if err != nil {
				return err
			}
			*sink += uint64(v)
		case ondemand.NumUint64:
			v, err := doc.Uint64()
			if err != nil {
				return err
			}
			*sink += v
		default:
			v, err := doc.Float64()
			if err != nil {
				return err
			}
			if v != 0 {
				*sink++
			}
		}
	case ondemand.TypeBool:
		v, err := doc.Bool()
		if err != nil {
			return err
		}
		if v {
			*sink++
		}
	case ondemand.TypeNull:
		v, err := doc.IsNull()
		if err != nil {
			return err
		}
		if v {
			*sink++
		}
	case ondemand.TypeString:
		v, err := doc.String()
		if err != nil {
			return err
		}
		*sink += uint64(len(v))
	case ondemand.TypeArray:
		a, err := doc.Root().Array()
		if err != nil {
			return err
		}
		n, err := a.CountElements()
		if err != nil {
			return err
		}
		*sink += uint64(n)
	case ondemand.TypeObject:
		o, err := doc.Root().Object()
		if err != nil {
			return err
		}
		n, err := o.CountFields()
		if err != nil {
			return err
		}
		*sink += uint64(n)
	default:
		return fmt.Errorf("unexpected json type %v", t)
	}
	return nil
}

func smallBenchDOM(b *testing.B, text string, expectError bool) {
	b.Helper()
	json := []byte(text)
	var parser dom.Parser
	var sink uint64
	b.SetBytes(int64(len(json)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e, err := parser.Parse(json)
		if err == nil {
			err = smallBenchReadDOM(e, &sink)
		}
		if (err != nil) != expectError {
			if err != nil {
				b.Fatalf("unexpected error: %v", err)
			}
			b.Fatal("unexpected success")
		}
	}
	smallBenchUintSink = sink
}

func smallBenchOndemand(b *testing.B, text string, expectError bool) {
	b.Helper()
	json := []byte(text)
	var parser ondemand.Parser
	var sink uint64
	b.SetBytes(int64(len(json)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := parser.Iterate(json)
		if err == nil {
			err = smallBenchReadOndemand(doc, &sink)
		}
		if (err != nil) != expectError {
			if err != nil {
				b.Fatalf("unexpected error: %v", err)
			}
			b.Fatal("unexpected success")
		}
	}
	smallBenchUintSink = sink
}

func smallBenchMakeDoubles(kind string) []float64 {
	rng := newMT19937_64(1234)
	out := make([]float64, smallBenchCount)
	for i := range out {
		r := rng.next()
		switch kind {
		case "prices":
			out[i] = float64(r%100000) / 100.0
		case "integers":
			out[i] = float64(r % 1000000)
		case "short_decimals":
			scale := uint64(1000)
			switch r % 3 {
			case 0:
				scale = 10
			case 1:
				scale = 100
			}
			out[i] = float64((r>>8)%(100*scale)) / float64(scale)
		case "coordinates":
			out[i] = math.Ldexp(float64(r>>11), -53)*360.0 - 180.0
		case "unit_interval":
			out[i] = math.Ldexp(float64(r>>11), -53)
		default:
			for {
				bits := rng.next()
				x := math.Float64frombits(bits)
				if !math.IsNaN(x) && !math.IsInf(x, 0) {
					out[i] = x
					break
				}
			}
		}
	}
	return out
}

func smallBenchMakeInt64(minDigits, maxDigits uint) []int64 {
	rng := newMT19937_64(1234)
	out := make([]int64, smallBenchCount)
	for i := range out {
		digits := minDigits + uint(rng.next()%(uint64(maxDigits-minDigits)+1))
		lo := uint64(1)
		for j := uint(1); j < digits; j++ {
			lo *= 10
		}
		hi := lo*10 - 1
		if digits >= 19 {
			hi = math.MaxInt64
		}
		if digits == 1 {
			lo = 0
		}
		v := int64(lo + rng.next()%(hi-lo+1))
		if rng.next()&1 != 0 {
			v = -v
		}
		out[i] = v
	}
	return out
}

func smallBenchMakeUint64Full() []uint64 {
	rng := newMT19937_64(1234)
	out := make([]uint64, smallBenchCount)
	for i := range out {
		out[i] = rng.next() | (uint64(1) << 63)
	}
	return out
}

func BenchmarkDomAtomTrue(b *testing.B)          { smallBenchDOM(b, "true", false) }
func BenchmarkOndemandAtomTrue(b *testing.B)     { smallBenchOndemand(b, "true", false) }
func BenchmarkDomAtomFalse(b *testing.B)         { smallBenchDOM(b, "false", false) }
func BenchmarkOndemandAtomFalse(b *testing.B)    { smallBenchOndemand(b, "false", false) }
func BenchmarkDomAtomNull(b *testing.B)          { smallBenchDOM(b, "null", false) }
func BenchmarkOndemandAtomNull(b *testing.B)     { smallBenchOndemand(b, "null", false) }
func BenchmarkDomAtomZero(b *testing.B)          { smallBenchDOM(b, "0", false) }
func BenchmarkOndemandAtomZero(b *testing.B)     { smallBenchOndemand(b, "0", false) }
func BenchmarkDomAtomIntShort(b *testing.B)      { smallBenchDOM(b, "42", false) }
func BenchmarkOndemandAtomIntShort(b *testing.B) { smallBenchOndemand(b, "42", false) }
func BenchmarkDomAtomIntNegative(b *testing.B)   { smallBenchDOM(b, "-123456789", false) }
func BenchmarkOndemandAtomIntNegative(b *testing.B) {
	smallBenchOndemand(b, "-123456789", false)
}
func BenchmarkDomAtomUint64AboveInt64Max(b *testing.B) {
	smallBenchDOM(b, "18446744073709551615", false)
}
func BenchmarkOndemandAtomUint64AboveInt64Max(b *testing.B) {
	smallBenchOndemand(b, "18446744073709551615", false)
}
func BenchmarkDomAtomDoubleShort(b *testing.B) {
	smallBenchDOM(b, "3.25", false)
}
func BenchmarkOndemandAtomDoubleShort(b *testing.B) {
	smallBenchOndemand(b, "3.25", false)
}
func BenchmarkDomAtomDoubleLong(b *testing.B) {
	smallBenchDOM(b, "-1.2345678901234567e-89", false)
}
func BenchmarkOndemandAtomDoubleLong(b *testing.B) {
	smallBenchOndemand(b, "-1.2345678901234567e-89", false)
}
func BenchmarkDomAtomWithWhiteSpace(b *testing.B) {
	smallBenchDOM(b, "  \n 42 \t\r\n", false)
}
func BenchmarkOndemandAtomWithWhiteSpace(b *testing.B) {
	smallBenchOndemand(b, "  \n 42 \t\r\n", false)
}
func BenchmarkDomAtomNumber62Chars(b *testing.B) {
	smallBenchDOM(b, "1."+smallBenchRepeat('7', 60), false)
}
func BenchmarkOndemandAtomNumber62Chars(b *testing.B) {
	smallBenchOndemand(b, "1."+smallBenchRepeat('7', 60), false)
}
func BenchmarkDomLongNumber80Chars(b *testing.B) {
	smallBenchDOM(b, "1."+smallBenchRepeat('7', 78), false)
}
func BenchmarkOndemandLongNumber80Chars(b *testing.B) {
	smallBenchOndemand(b, "1."+smallBenchRepeat('7', 78), false)
}
func BenchmarkDomStringHello(b *testing.B)      { smallBenchDOM(b, `"hello"`, false) }
func BenchmarkOndemandStringHello(b *testing.B) { smallBenchOndemand(b, `"hello"`, false) }
func BenchmarkDomString40B(b *testing.B) {
	smallBenchDOM(b, `"`+smallBenchRepeat('x', 40)+`"`, false)
}
func BenchmarkOndemandString40B(b *testing.B) {
	smallBenchOndemand(b, `"`+smallBenchRepeat('x', 40)+`"`, false)
}
func BenchmarkDomObjectOneField(b *testing.B)      { smallBenchDOM(b, `{"a":1}`, false) }
func BenchmarkOndemandObjectOneField(b *testing.B) { smallBenchOndemand(b, `{"a":1}`, false) }
func BenchmarkDomObjectThreeFields(b *testing.B) {
	smallBenchDOM(b, `{"id":12,"name":"abc","ok":true}`, false)
}
func BenchmarkOndemandObjectThreeFields(b *testing.B) {
	smallBenchOndemand(b, `{"id":12,"name":"abc","ok":true}`, false)
}
func BenchmarkDomArrayThreeInts(b *testing.B)      { smallBenchDOM(b, `[1,2,3]`, false) }
func BenchmarkOndemandArrayThreeInts(b *testing.B) { smallBenchOndemand(b, `[1,2,3]`, false) }
func BenchmarkDomArrayEmpty(b *testing.B)          { smallBenchDOM(b, `[]`, false) }
func BenchmarkOndemandArrayEmpty(b *testing.B)     { smallBenchOndemand(b, `[]`, false) }
func BenchmarkDomErrorTruex(b *testing.B)          { smallBenchDOM(b, "truex", true) }
func BenchmarkOndemandErrorTruex(b *testing.B)     { smallBenchOndemand(b, "truex", true) }
func BenchmarkDomErrorDoubleDot(b *testing.B)      { smallBenchDOM(b, "1.2.3", true) }
func BenchmarkOndemandErrorDoubleDot(b *testing.B) { smallBenchOndemand(b, "1.2.3", true) }
func BenchmarkDomErrorUnclosedObject(b *testing.B) {
	smallBenchDOM(b, `{"a":1`, true)
}
func BenchmarkOndemandErrorUnclosedObject(b *testing.B) {
	smallBenchOndemand(b, `{"a":1`, true)
}

func smallBenchRepeat(c byte, n int) string {
	buf := make([]byte, n)
	for i := range buf {
		buf[i] = c
	}
	return string(buf)
}

func smallBenchDOMToString(b *testing.B, file string) {
	b.Helper()
	path := fixturePath(b, file)
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatalf("read %s: %v", path, err)
	}
	var parser dom.Parser
	doc, err := parser.Parse(data)
	if err != nil {
		b.Fatalf("could not parse %s: %v", file, err)
	}
	var outputBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := doc.MarshalJSON()
		if err != nil {
			b.Fatalf("marshal %s: %v", file, err)
		}
		smallBenchBytesSink = out
		outputBytes = len(out)
	}
	b.SetBytes(int64(outputBytes))
}

// bench_small_documents.cpp: dom_to_string cases.

func BenchmarkDomToStringCanadaJson(b *testing.B) {
	smallBenchDOMToString(b, "canada.json")
}
func BenchmarkDomToStringMeshJson(b *testing.B) {
	smallBenchDOMToString(b, "mesh.json")
}
func BenchmarkDomToStringNumbersJson(b *testing.B) {
	smallBenchDOMToString(b, "numbers.json")
}
func BenchmarkDomToStringRandomJson(b *testing.B) {
	smallBenchDOMToString(b, "random.json")
}
func BenchmarkDomToStringTwitterJson(b *testing.B) {
	smallBenchDOMToString(b, "twitter.json")
}
