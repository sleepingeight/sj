package workload

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func checkDecodedEqual[T any](t *testing.T, name string, data []byte, got T) {
	t.Helper()
	var want T
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("%s encoding/json: %v", name, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s generator value differs from encoding/json decode", name)
	}
}

func TestGeneratedValuesMatchJSON(t *testing.T) {
	intsJSON, ints := Ints()
	checkDecodedEqual(t, "ints", intsJSON, ints)

	floatsJSON, floats := Floats()
	checkDecodedEqual(t, "floats", floatsJSON, floats)

	stringsJSON, strings := Strings()
	checkDecodedEqual(t, "strings", stringsJSON, strings)

	escapedJSON, escaped := Escaped()
	checkDecodedEqual(t, "escaped", escapedJSON, escaped)

	recordsJSON, records := Records()
	checkDecodedEqual(t, "records", recordsJSON, records)

	feedJSON, feed := FeedJSON()
	checkDecodedEqual(t, "feed", feedJSON, feed)

	ndjson, ndValues := NDJSON()
	lines := bytes.Split(ndjson, []byte{'\n'})
	if len(lines) != len(ndValues) {
		t.Fatalf("ndjson lines = %d, values = %d", len(lines), len(ndValues))
	}
	for i, line := range lines {
		checkDecodedEqual(t, "ndjson line", line, ndValues[i])
	}
}
