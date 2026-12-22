package benchmarks

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/benchmarks/workload"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

func BenchmarkStreams(b *testing.B) {
	data, _ := workload.NDJSON()
	b.Run("DOM/ndjson", func(b *testing.B) {
		benchDOMStreamID(b, data)
	})
	b.Run("OnDemand/ndjson", func(b *testing.B) {
		benchODStreamID(b, data)
	})
	b.Run("OnDemandDecode/ndjson", func(b *testing.B) {
		benchODStreamDecode(b, data)
	})
	b.Run("EncodingJSON/ndjson", func(b *testing.B) {
		benchStdStreamID(b, data)
	})
	b.Run("EncodingJSONDecode/ndjson", func(b *testing.B) {
		benchStdStreamDecode(b, data)
	})
}

func consumeDOMStreamID(p *dom.Parser, data []byte) (uint64, error) {
	stream := p.ParseManyWithFormat(data, dom.NewlineDelimited)
	var sum uint64
	for {
		el, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idEl, err := el.Get("id")
		if err != nil {
			return 0, err
		}
		id, err := idEl.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func benchDOMStreamID(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeDOMStreamID(&p, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeDOMStreamID(&p, data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeODStreamID(p *ondemand.Parser, data []byte) (uint64, error) {
	stream := p.IterateManyWithFormat(data, ondemand.NewlineDelimited)
	var sum uint64
	for {
		doc, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idVal, err := doc.FindField("id")
		if err != nil {
			return 0, err
		}
		id, err := idVal.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func benchODStreamID(b *testing.B, data []byte) {
	b.Helper()
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeODStreamID(&p, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeODStreamID(&p, data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeODStreamDecode(p *ondemand.Parser, data []byte) (uint64, error) {
	stream := p.IterateManyWithFormat(data, ondemand.NewlineDelimited)
	var sum uint64
	for {
		doc, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		rec, err := ondemand.Get[workload.Record](doc.Root())
		if err != nil {
			return 0, err
		}
		sum += uint64(rec.ID)
	}
}

func benchODStreamDecode(b *testing.B, data []byte) {
	b.Helper()
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeODStreamDecode(&p, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeODStreamDecode(&p, data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeStdStreamID(data []byte) (uint64, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var sum uint64
	for {
		var rec struct {
			ID int64 `json:"id"`
		}
		err := dec.Decode(&rec)
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		sum += uint64(rec.ID)
	}
}

func benchStdStreamID(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeStdStreamID(data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeStdStreamDecode(data []byte) (uint64, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var sum uint64
	for {
		var rec workload.Record
		err := dec.Decode(&rec)
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		sum += uint64(rec.ID)
	}
}

func benchStdStreamDecode(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeStdStreamDecode(data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func BenchmarkCore(b *testing.B) {
	for _, name := range []string{"records", "feed"} {
		data := datasetByName(name)
		b.Run("Minify/"+name, func(b *testing.B) {
			benchMinify(b, data)
		})
		b.Run("EncodingJSONCompact/"+name, func(b *testing.B) {
			benchStdCompact(b, data)
		})
	}
	for _, name := range []string{"strings", "feed"} {
		data := datasetByName(name)
		b.Run("ValidateUTF8/"+name, func(b *testing.B) {
			benchValidateUTF8(b, data)
		})
		b.Run("StdlibUTF8/"+name, func(b *testing.B) {
			benchStdUTF8(b, data)
		})
	}
}

func benchMinify(b *testing.B, data []byte) {
	b.Helper()
	dst := make([]byte, len(data))
	if _, err := sj.Minify(dst, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink []byte
	for i := 0; i < b.N; i++ {
		out, err := sj.Minify(dst, data)
		if err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	sinkBytes = sink
}

func benchStdCompact(b *testing.B, data []byte) {
	b.Helper()
	var buf bytes.Buffer
	buf.Grow(len(data))
	if err := json.Compact(&buf, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		if err := json.Compact(&buf, data); err != nil {
			b.Fatal(err)
		}
	}
	sinkBytes = buf.Bytes()
}

func benchValidateUTF8(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !sj.ValidateUTF8(data) {
			b.Fatal("invalid UTF-8")
		}
	}
}

func benchStdUTF8(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !utf8.Valid(data) {
			b.Fatal("invalid UTF-8")
		}
	}
}

func BenchmarkMalformed(b *testing.B) {
	cases := []struct {
		name string
		data []byte
	}{
		{name: "small", data: workload.MalformedSmall()},
		{name: "large", data: workload.MalformedLarge()},
	}
	for _, tc := range cases {
		b.Run("DOM/"+tc.name, func(b *testing.B) {
			benchDOMMalformed(b, tc.data)
		})
		b.Run("OnDemand/"+tc.name, func(b *testing.B) {
			benchODMalformed(b, tc.data)
		})
		b.Run("EncodingJSON/"+tc.name, func(b *testing.B) {
			benchStdInvalid(b, tc.data)
		})
	}
}

func benchDOMMalformed(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := p.ParsePadded(padded); err == nil {
		b.Fatal("malformed input unexpectedly parsed")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink error
	for i := 0; i < b.N; i++ {
		_, err := p.ParsePadded(padded)
		if err == nil {
			b.Fatal("malformed input unexpectedly parsed")
		}
		sink = err
	}
	sinkErr = sink
}

func benchODMalformed(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if err := validateOD(&p, padded); err == nil {
		b.Fatal("malformed input unexpectedly validated")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink error
	for i := 0; i < b.N; i++ {
		err := validateOD(&p, padded)
		if err == nil {
			b.Fatal("malformed input unexpectedly validated")
		}
		sink = err
	}
	sinkErr = sink
}

func benchStdInvalid(b *testing.B, data []byte) {
	b.Helper()
	if json.Valid(data) {
		b.Fatal("malformed input unexpectedly valid")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		valid := json.Valid(data)
		if valid {
			b.Fatal("malformed input unexpectedly valid")
		}
		sinkBool = valid
	}
}

func BenchmarkCorpus(b *testing.B) {
	pass, fail, err := workload.LoadCorpus("../testdata/corpus/jsonchecker")
	if err != nil {
		b.Fatal(err)
	}
	passBytes := corpusBytes(pass)
	failBytes := corpusBytes(fail)
	b.Run("DOM/ParsePass", func(b *testing.B) {
		benchCorpusDOMPass(b, pass, passBytes)
	})
	b.Run("OnDemand/ValidatePass", func(b *testing.B) {
		benchCorpusODPass(b, pass, passBytes)
	})
	b.Run("EncodingJSON/ValidPass", func(b *testing.B) {
		benchCorpusStdPass(b, pass, passBytes)
	})
	b.Run("DOM/RejectFail", func(b *testing.B) {
		benchCorpusDOMFail(b, fail, failBytes)
	})
	b.Run("OnDemand/RejectFail", func(b *testing.B) {
		benchCorpusODFail(b, fail, failBytes)
	})
	b.Run("EncodingJSON/ValidFail", func(b *testing.B) {
		benchCorpusStdFail(b, fail, failBytes)
	})
}

func corpusBytes(docs []workload.Document) int64 {
	var total int64
	for _, doc := range docs {
		total += int64(len(doc.Data))
	}
	return total
}

func corpusMaxDoc(docs []workload.Document) int {
	largest := 0
	for _, doc := range docs {
		if len(doc.Data) > largest {
			largest = len(doc.Data)
		}
	}
	return largest
}

func benchCorpusDOMPass(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	var p dom.Parser
	p.Allocate(corpusMaxDoc(docs), 0)
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range docs {
			if _, err := p.Parse(docs[j].Data); err != nil {
				b.Fatalf("%s: %v", docs[j].Name, err)
			}
		}
	}
}

func benchCorpusODPass(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	var p ondemand.Parser
	p.Allocate(corpusMaxDoc(docs), 0)
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range docs {
			doc, err := p.Iterate(docs[j].Data)
			if err == nil {
				err = doc.Validate()
			}
			if err != nil {
				b.Fatalf("%s: %v", docs[j].Name, err)
			}
		}
	}
}

func benchCorpusStdPass(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range docs {
			if !json.Valid(docs[j].Data) {
				b.Fatalf("%s: encoding/json rejected pass fixture", docs[j].Name)
			}
		}
	}
}

func benchCorpusDOMFail(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	var p dom.Parser
	p.Allocate(corpusMaxDoc(docs), 0)
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range docs {
			if _, err := p.Parse(docs[j].Data); err == nil {
				b.Fatalf("%s: DOM accepted fail fixture", docs[j].Name)
			}
		}
	}
}

func benchCorpusODFail(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	var p ondemand.Parser
	p.Allocate(corpusMaxDoc(docs), 0)
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range docs {
			doc, err := p.Iterate(docs[j].Data)
			if err == nil {
				err = doc.Validate()
			}
			if err == nil {
				b.Fatalf("%s: On-Demand accepted fail fixture", docs[j].Name)
			}
		}
	}
}

func benchCorpusStdFail(b *testing.B, docs []workload.Document, total int64) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(total)
	b.ReportMetric(float64(len(docs)), "docs/op")
	b.ResetTimer()
	var accepted uint64
	for i := 0; i < b.N; i++ {
		for j := range docs {
			if json.Valid(docs[j].Data) {
				accepted++
			}
		}
	}
	// encoding/json accepts invalid UTF-8 and out-of-range numbers, so it
	// accepts a few files in the shared fail corpus. Record that count.
	sinkUint64 = accepted
}

func BenchmarkFixtures(b *testing.B) {
	dir := os.Getenv("SJ_BENCH_JSONEXAMPLES")
	if dir == "" {
		b.Skip("set SJ_BENCH_JSONEXAMPLES to a jsonexamples directory")
	}
	for _, name := range []string{
		"twitter.json",
		"citm_catalog.json",
		"amazon_cellphones.ndjson",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			b.Run(name, func(b *testing.B) {
				b.Skipf("fixture %s unavailable: %v", name, err)
			})
			continue
		}
		if strings.HasSuffix(name, ".ndjson") {
			b.Run("StreamDOM/"+name, func(b *testing.B) {
				benchDOMStreamValidate(b, data)
			})
			b.Run("StreamOnDemand/"+name, func(b *testing.B) {
				benchODStreamValidate(b, data)
			})
			continue
		}
		b.Run("DOMParse/"+name, func(b *testing.B) {
			benchDOMParsePadded(b, data)
		})
		b.Run("OnDemandIterate/"+name, func(b *testing.B) {
			benchODIterate(b, data)
		})
		b.Run("OnDemandValidate/"+name, func(b *testing.B) {
			benchODValidate(b, data)
		})
		b.Run("DOMSerialize/"+name, func(b *testing.B) {
			benchDOMSerialize(b, data)
		})
		if name == "twitter.json" {
			b.Run("DOMFieldAccess/"+name, func(b *testing.B) {
				benchDOMFieldAccessFeed(b, data)
			})
			b.Run("OnDemandFieldAccess/"+name, func(b *testing.B) {
				benchODFieldAccessFeed(b, data)
			})
		}
	}
}

func consumeDOMStreamValidate(p *dom.Parser, data []byte) (uint64, error) {
	stream := p.ParseManyWithFormat(data, dom.NewlineDelimited)
	var sum uint64
	for {
		el, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		sum += uint64(el.Len())
	}
}

func benchDOMStreamValidate(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeDOMStreamValidate(&p, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeDOMStreamValidate(&p, data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeODStreamValidate(p *ondemand.Parser, data []byte) (uint64, error) {
	stream := p.IterateManyWithFormat(data, ondemand.NewlineDelimited)
	var sum uint64
	for {
		doc, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		if err := doc.Validate(); err != nil {
			return 0, err
		}
		sum += uint64(doc.CurrentDepth())
	}
}

func benchODStreamValidate(b *testing.B, data []byte) {
	b.Helper()
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeODStreamValidate(&p, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeODStreamValidate(&p, data)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}
