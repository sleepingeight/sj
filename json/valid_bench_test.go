package json_test

import (
	stdjson "encoding/json"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

var validBenchDocs = map[string][]byte{
	"small": []byte(`{"id":12345,"name":"widget","tags":["a","b","c"],` +
		`"active":true,"score":12.5}`),
	"medium": []byte(`{"users":[` +
		`{"id":1,"name":"alice","roles":["admin","dev"],` +
		`"meta":{"age":30,"active":true}},` +
		`{"id":2,"name":"bob","roles":["user"],` +
		`"meta":{"age":25,"active":false}}],"page":1,"total":2}`),
	"large": []byte(`[` +
		`{"id":1,"name":"alice","tags":["a","b","c"],` +
		`"nested":{"x":1.5,"y":null,"z":[true,false,"text"]}},` +
		`{"id":2,"name":"bob","tags":["d","e"],` +
		`"nested":{"x":-2.5,"y":true,"z":[1,2,3]}}]`),
}

func BenchmarkValid(b *testing.B) {
	for _, name := range []string{"small", "medium", "large"} {
		doc := validBenchDocs[name]
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if !sjjson.Valid(doc) {
					b.Fatal("invalid")
				}
			}
		})
	}
}

func BenchmarkValidDocsStdlib(b *testing.B) {
	for _, name := range []string{"small", "medium", "large"} {
		doc := validBenchDocs[name]
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if !stdjson.Valid(doc) {
					b.Fatal("invalid")
				}
			}
		})
	}
}
