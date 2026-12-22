package benchmarks

import (
	"encoding/json"
	"testing"

	"github.com/sleepingeight/sj/benchmarks/workload"
	"github.com/sleepingeight/sj/builder"
)

var builderForTest builder.Builder

func buildRecordsManual(bld *builder.Builder, records []workload.Record) ([]byte, error) {
	bld.Reset()
	bld.StartArray()
	for i := range records {
		rec := &records[i]
		bld.StartObject()
		bld.Key("id").AppendInt64(rec.ID)
		bld.Key("name").AppendString(rec.Name)
		bld.Key("score").AppendFloat64(rec.Score)
		bld.Key("active").AppendBool(rec.Active)
		bld.Key("tags").AppendStrings(rec.Tags)
		bld.Key("group").AppendString(rec.Group)
		bld.EndObject()
	}
	bld.EndArray()
	return bld.Bytes()
}

func BenchmarkBuilder(b *testing.B) {
	_, records := workload.Records()
	out, err := builder.Marshal(records)
	if err != nil {
		b.Fatal(err)
	}
	outLen := len(out)

	b.Run("Manual/records", func(b *testing.B) {
		var bld builder.Builder
		warm, err := buildRecordsManual(&bld, records)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(warm)))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := buildRecordsManual(&bld, records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
	b.Run("Marshal/records", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.Marshal(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
	b.Run("MarshalInto/records", func(b *testing.B) {
		dst := make([]byte, 0, outLen+256)
		if _, err := builder.MarshalInto(dst[:0], records); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.MarshalInto(dst[:0], records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
	b.Run("ToJSON/records", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.ToJSON(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
	b.Run("ToJSONInto/records", func(b *testing.B) {
		dst := make([]byte, 0, outLen+256)
		if _, err := builder.ToJSONInto(dst[:0], records); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.ToJSONInto(dst[:0], records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
	b.Run("EncodingJSON/records", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := json.Marshal(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		sinkBytes = sink
	})
}
