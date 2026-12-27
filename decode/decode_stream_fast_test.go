package decode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

type fastRow struct {
	ID     int64   `json:"id"`
	Clicks int     `json:"clicks"`
	Ratio  float64 `json:"ratio"`
	Active bool    `json:"active"`
}

type fastBitsRow struct {
	I8  int8    `json:"i8"`
	U16 uint16  `json:"u16"`
	I64 int64   `json:"i64"`
	U64 uint64  `json:"u64"`
	F64 float64 `json:"f64"`
	B   bool    `json:"b"`
}

type fastStrRow struct {
	Name string `json:"name"`
	ID   int64  `json:"id"`
}

func fastTestData(t *testing.T) []fastRow {
	t.Helper()
	rows := make([]fastRow, 5000)
	for i := range rows {
		rows[i] = fastRow{
			ID:     int64(i) - 2500,
			Clicks: (i * 3) % 997,
			Ratio:  float64(i) / 7,
			Active: i%2 == 0,
		}
	}
	return rows
}

func TestStreamFastMatchesEncodingJSON(t *testing.T) {
	rows := fastTestData(t)
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var want []fastRow
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	sizes := []int{1, 2, 3, 5, 7, 13, 16, 64, 1024, 4096, 8192, 16384, 16385, len(data)}
	for _, size := range sizes {
		var got []fastRow
		dec := NewDecoder(&chunkReader{data: data, n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: decoded value mismatch", size)
		}
	}
}

func TestStreamFastMatchesEncodingJSONWithStrings(t *testing.T) {
	rows := make([]fastStrRow, 3000)
	for i := range rows {
		rows[i] = fastStrRow{
			Name: fmt.Sprintf("row-%d-%s", i, strings.Repeat("x", i%11)),
			ID:   int64(i),
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var want []fastStrRow
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 3, 7, 64, 4096, 16384, len(data)} {
		var got []fastStrRow
		dec := NewDecoder(&chunkReader{data: data, n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: decoded value mismatch", size)
		}
	}
}

func TestStreamFastScalarKinds(t *testing.T) {
	in := `[{"i8":-128,"u16":65535,"i64":-9223372036854775808,"u64":18446744073709551615,` +
		`"f64":-1.25e-7,"b":true},{"i8":127,"u16":0,"i64":9223372036854775807,` +
		`"u64":0,"f64":0.5,"b":false},{"i8":0,"u16":1,"i64":0,"u64":1,"f64":-0,"b":true}]`
	var want []fastBitsRow
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 4, 17, 64, 4096} {
		var got []fastBitsRow
		dec := NewDecoder(&chunkReader{data: []byte(in), n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: got %+v, want %+v", size, got, want)
		}
	}
}

func TestStreamFastObjectForms(t *testing.T) {
	inputs := []string{
		`[]`,
		` [ ] `,
		`[{}]`,
		`[null,{"id":1,"clicks":2,"ratio":3.5,"active":true},null]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true,"extra":[1,{"a":2}]}]`,
		`[{"active":true,"ratio":1.5,"clicks":7,"id":9}]`,
		`[{"ID":1,"Clicks":2,"RATIO":3.5,"ACTIVE":false}]`,
		`[{"\u0069d":1,"clicks":2,"ratio":3.5,"active":true}]`,
		`[{"id":1,"id":2,"clicks":3,"ratio":4,"active":true}]`,
		`[ { "id" : 1 , "clicks" : 2 , "ratio" : 3.5 , "active" : true } ]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true},]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true}`,
		`[{"id":01,"clicks":2,"ratio":3.5,"active":true}]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true "id":3}]`,
		`[{"id":1.0,"clicks":2,"ratio":3.5,"active":true}]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":tru}]`,
		`[{"id":1,"clicks":2,"ratio":-,"active":true}]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true},5]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true} {"id":2}]`,
		`[{"id":1,"clicks":2,"ratio":3.5,"active":true},"x"]`,
	}
	for _, in := range inputs {
		for _, size := range []int{1, 3, 7, 16, 64, 4096} {
			var got []fastRow
			gotErr := NewDecoder(&chunkReader{data: []byte(in), n: size}).Decode(&got)
			var want []fastRow
			wantErr := UnmarshalJSON([]byte(in), &want)
			if (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("input %q chunk %d: Decode err = %v, UnmarshalJSON err = %v",
					in, size, gotErr, wantErr)
			}
			if gotErr != nil {
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("input %q chunk %d: got %+v, want %+v", in, size, got, want)
			}
		}
	}
}

func TestStreamFastReusesSlice(t *testing.T) {
	in := `[{"id":1,"clicks":2,"ratio":3.5,"active":true},` +
		`{"id":4,"clicks":5,"ratio":6.5,"active":false}]`
	var want []fastRow
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	for _, pre := range [][]fastRow{nil, {}, make([]fastRow, 0, 8), make([]fastRow, 5)} {
		out := pre
		if err := NewDecoder(strings.NewReader(in)).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(out, want) {
			t.Fatalf("%#v: got %+v, want %+v", pre, out, want)
		}
	}
	var empty []fastRow
	if err := NewDecoder(strings.NewReader(`[]`)).Decode(&empty); err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty array decoded to %#v", empty)
	}
}

func TestStreamFastAllocsBounded(t *testing.T) {
	rows := fastTestData(t)
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(data)
	out := make([]fastRow, 0, len(rows))
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := NewDecoder(r).Decode(&out); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if len(out) != len(rows) {
		t.Fatalf("decoded %d rows, want %d", len(out), len(rows))
	}
	alloc := after.TotalAlloc - before.TotalAlloc
	if alloc > 1<<16 {
		t.Fatalf("%d bytes allocated for %d-row stream", alloc, len(rows))
	}
}

func TestStreamFastLargeElement(t *testing.T) {
	big := strings.Repeat("ab", 9000)
	in := `[{"name":"` + big + `","id":1},{"name":"x","id":2}]`
	var want []fastStrRow
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{7, 4096, len(in)} {
		var got []fastStrRow
		dec := NewDecoder(&chunkReader{data: []byte(in), n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: decoded mismatch", size)
		}
	}
}

func TestStreamFastMultipleValues(t *testing.T) {
	in := `[{"id":1,"clicks":2,"ratio":3.5,"active":true}]` +
		` [{"id":4,"clicks":5,"ratio":6.5,"active":false}]`
	dec := NewDecoder(strings.NewReader(in))
	var first, second []fastRow
	if err := dec.Decode(&first); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(&second); err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].ID != 1 || len(second) != 1 || second[0].ID != 4 {
		t.Fatalf("decoded %+v and %+v", first, second)
	}
	if err := dec.Decode(&first); err != io.EOF {
		t.Fatalf("third Decode err = %v, want io.EOF", err)
	}
}
