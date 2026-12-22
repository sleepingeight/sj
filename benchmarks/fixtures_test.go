package benchmarks

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/benchmarks/workload"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/fractured"
	"github.com/sleepingeight/sj/ondemand"
)

// Package-level sinks prevent the compiler from eliminating measured work.
var (
	sinkAny    any
	sinkBytes  []byte
	sinkString string
	sinkUint64 uint64
	sinkBool   bool
	sinkErr    error
	sinkDOM    dom.Element
	sinkODDoc  *ondemand.Document
)

type dataset struct {
	name string
	data []byte
}

func allDatasets() []dataset {
	ints, _ := workload.Ints()
	floats, _ := workload.Floats()
	strs, _ := workload.Strings()
	escaped, _ := workload.Escaped()
	records, _ := workload.Records()
	feed, _ := workload.FeedJSON()
	return []dataset{
		{name: "small", data: workload.Small()},
		{name: "ints", data: ints},
		{name: "floats", data: floats},
		{name: "strings", data: strs},
		{name: "escaped", data: escaped},
		{name: "records", data: records},
		{name: "feed", data: feed},
		{name: "nested", data: workload.Nested()},
	}
}

func datasetByName(name string) []byte {
	switch name {
	case "small":
		return workload.Small()
	case "ints":
		data, _ := workload.Ints()
		return data
	case "floats":
		data, _ := workload.Floats()
		return data
	case "strings":
		data, _ := workload.Strings()
		return data
	case "escaped":
		data, _ := workload.Escaped()
		return data
	case "records":
		data, _ := workload.Records()
		return data
	case "feed":
		data, _ := workload.FeedJSON()
		return data
	case "nested":
		return workload.Nested()
	}
	panic("unknown dataset: " + name)
}

func paddedCopy(data []byte) []byte {
	return sj.Pad(string(data))
}

func TestWorkloads(t *testing.T) {
	for _, ds := range allDatasets() {
		if !json.Valid(ds.data) {
			t.Fatalf("%s is not valid JSON", ds.name)
		}
		var dp dom.Parser
		if _, err := dp.Parse(ds.data); err != nil {
			t.Fatalf("%s DOM parse: %v", ds.name, err)
		}
		var op ondemand.Parser
		doc, err := op.Iterate(ds.data)
		if err != nil {
			t.Fatalf("%s On-Demand iterate: %v", ds.name, err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("%s On-Demand validate: %v", ds.name, err)
		}
	}

	checkTypedJSON[workload.SmallDoc](t, "small", workload.Small())
	ints, _ := workload.Ints()
	checkTypedJSON[[]int64](t, "ints", ints)
	floats, _ := workload.Floats()
	checkTypedJSON[[]float64](t, "floats", floats)
	strs, _ := workload.Strings()
	checkTypedJSON[[]string](t, "strings", strs)
	escaped, _ := workload.Escaped()
	checkTypedJSON[[]string](t, "escaped", escaped)
	records, recVals := workload.Records()
	checkTypedJSON[[]workload.Record](t, "records", records)
	feed, feedVal := workload.FeedJSON()
	checkTypedJSON[workload.Feed](t, "feed", feed)
	if len(recVals) != workload.RecordCount {
		t.Fatalf("record count = %d", len(recVals))
	}
	if len(feedVal.Statuses) != workload.FeedStatusCount {
		t.Fatalf("status count = %d", len(feedVal.Statuses))
	}

	ndjson, ndRecords := workload.NDJSON()
	lines := bytes.Split(ndjson, []byte{'\n'})
	if len(lines) != len(ndRecords) {
		t.Fatalf("ndjson lines = %d, want %d", len(lines), len(ndRecords))
	}
	for i, line := range lines {
		if !json.Valid(line) {
			t.Fatalf("ndjson line %d is not valid JSON", i)
		}
	}

	for _, name := range []string{"malformed_small", "malformed_large"} {
		data := workload.MalformedSmall()
		if name == "malformed_large" {
			data = workload.MalformedLarge()
		}
		if json.Valid(data) {
			t.Fatalf("%s unexpectedly valid", name)
		}
		var dp dom.Parser
		if _, err := dp.Parse(data); err == nil {
			t.Fatalf("%s DOM parse unexpectedly succeeded", name)
		}
		var op ondemand.Parser
		doc, err := op.Iterate(data)
		if err == nil {
			err = doc.Validate()
		}
		if err == nil {
			t.Fatalf("%s On-Demand validate unexpectedly succeeded", name)
		}
	}

	pass, fail, err := workload.LoadCorpus("../testdata/corpus/jsonchecker")
	if err != nil {
		t.Fatal(err)
	}
	if len(pass) == 0 || len(fail) == 0 {
		t.Fatalf("corpus pass=%d fail=%d", len(pass), len(fail))
	}

	if out := fractured.JSONString(string(workload.Small())); !json.Valid([]byte(out)) {
		t.Fatalf("fractured output is not valid JSON: %q", out)
	}
	recordsOut, err := buildRecordsManual(&builderForTest, recVals)
	if err != nil {
		t.Fatalf("manual builder: %v", err)
	}
	if !json.Valid(recordsOut) {
		t.Fatal("manual builder output is not valid JSON")
	}
	var builderRecords []workload.Record
	if err := json.Unmarshal(recordsOut, &builderRecords); err != nil {
		t.Fatalf("decode manual builder output: %v", err)
	}
	if len(builderRecords) != len(recVals) {
		t.Fatalf("manual builder records = %d, want %d", len(builderRecords), len(recVals))
	}
}

func checkTypedJSON[T any](t *testing.T, name string, data []byte) {
	t.Helper()
	var want T
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("%s encoding/json: %v", name, err)
	}
	got, err := ondemand.From[T](data)
	if err != nil {
		t.Fatalf("%s On-Demand From: %v", name, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s On-Demand From differs from encoding/json", name)
	}
}

func TestFracturedRecordsOutput(t *testing.T) {
	records, _ := workload.Records()
	out := fractured.JSONString(string(records))
	if !json.Valid([]byte(out)) {
		t.Fatal("fractured records output is not valid JSON")
	}
	if !strings.Contains(out, "\n") {
		t.Fatal("fractured records output has no line breaks")
	}
}
