//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"errors"
	"io"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_array_tests.cpp. C++ result
// wrappers collapse to Go's (value, error) returns, so each symbol runs once.

func TestOnDemandArrayStdAdvanceParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(`   [  {"key" : "value1"}, {"key" : "value2"}  ]  `))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	// std::advance(iter, 1) is the second element.
	val, err := arr.At(1)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := val.Object()
	if err != nil {
		t.Fatal(err)
	}
	field, err := obj.FindField("key")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.String(); err != nil || got != "value2" {
		t.Fatalf("key = %q, %v", got, err)
	}
}

func TestOnDemandArrayDocumentTreatedAsObjectParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`   [  {"key" : "value"}  ]  `))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField("key"); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("FindField on array error = %v, want incorrect type", err)
	}
}

func TestOnDemandArrayIssue1977Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[1, 2] foo ]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		_, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}
	if doc.AtEnd() {
		t.Fatal("document at end after only the first array")
	}
}

func TestOnDemandArrayIssue1876Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` [] `))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	count, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	n, err := count.CountElements()
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("count = %d, want 0", n)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatalf("array after count: %v", err)
	}
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if _, err := val.Float64(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnDemandArrayComplexCountParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(` { "zero":[], "test":[ { "val1":1, "val2":2 }, { "val1":1, "val2":2 } ] }   `))
	if err != nil {
		t.Fatal(err)
	}
	zero, err := doc.FindField("zero")
	if err != nil {
		t.Fatal(err)
	}
	first, err := zero.Array()
	if err != nil {
		t.Fatal(err)
	}
	n, err := first.CountElements()
	if err != nil || n != 0 {
		t.Fatalf("zero count = %d, %v", n, err)
	}
	iterated := 0
	for {
		_, ok, err := first.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		iterated++
	}
	if iterated != 0 {
		t.Fatalf("zero iterated = %d, want 0", iterated)
	}

	test, err := doc.FindField("test")
	if err != nil {
		t.Fatal(err)
	}
	second, err := test.Array()
	if err != nil {
		t.Fatal(err)
	}
	n, err = second.CountElements()
	if err != nil || n != 2 {
		t.Fatalf("test count = %d, %v", n, err)
	}
	iterated = 0
	for {
		_, ok, err := second.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		iterated++
	}
	if iterated != int(n) {
		t.Fatalf("test iterated = %d, want %d", iterated, n)
	}
}

func TestOnDemandArraySubArrayCountParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` { "test":[ 1,2,3], "joe": [1,2] }   `))
	if err != nil {
		t.Fatal(err)
	}
	test, err := doc.FindField("test")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := test.Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 3 {
		t.Fatalf("test count = %d, %v", n, err)
	}
	joe, err := doc.FindField("joe")
	if err != nil {
		t.Fatal(err)
	}
	arr, err = joe.Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 2 {
		t.Fatalf("joe count = %d, %v", n, err)
	}
}

func TestOnDemandArrayCountParity(t *testing.T) {
	const json = `[ 1, 10, 100 ]`
	want := []uint64{1, 10, 100}

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	n, err := arr.CountElements()
	if err != nil || n != len(want) {
		t.Fatalf("count = %d, %v", n, err)
	}

	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	n, err = arr.CountElements()
	if err != nil || n != len(want) {
		t.Fatalf("count before decode = %d, %v", n, err)
	}
	i := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Uint64()
		if err != nil {
			t.Fatal(err)
		}
		if got != want[i] {
			t.Fatalf("value[%d] = %d, want %d", i, got, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("decoded %d values, want %d", i, len(want))
	}
}

func TestOnDemandArrayEmptyCountParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 0 {
		t.Fatalf("count = %d, %v", n, err)
	}
	doc, err = new(ondemand.Parser).Iterate([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 0 {
		t.Fatalf("second count = %d, %v", n, err)
	}
	if _, ok, err := arr.Next(); err != nil || ok {
		t.Fatalf("empty array Next = %v, %v", ok, err)
	}
}

func TestOnDemandArrayBadCountParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[ 1, 10 100 ]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := arr.CountElements(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("count error = %v, want tape", err)
	}
}

func TestOnDemandArrayDocumentCountParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` [] `))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 0 {
		t.Fatalf("empty count = %d, %v", n, err)
	}

	doc, err = new(ondemand.Parser).Iterate(
		[]byte(` [-1.234, 100000000000000, null, [1,2,3], {"t":true, "f":false}] `))
	if err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 5 {
		t.Fatalf("basic count = %d, %v", n, err)
	}
}

func TestOnDemandArrayBadDocumentCountParity(t *testing.T) {
	cases := []struct {
		json string
		code sj.Code
	}{
		{` [1, 10 1000] `, sj.CodeTape},
		{` [1.23, 2.34 `, sj.CodeIncompleteArrayOrObject},
	}
	for _, tc := range cases {
		doc, err := new(ondemand.Parser).Iterate([]byte(tc.json))
		if err != nil {
			t.Fatalf("%q: %v", tc.json, err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("%q: %v", tc.json, err)
		}
		if _, err := arr.CountElements(); sj.CodeOf(err) != tc.code {
			t.Fatalf("%q count error = %v, want %v", tc.json, err, tc.code)
		}
	}
}

func TestOnDemandArrayDocumentIterationParity(t *testing.T) {
	const json = `[ 1, 10, 100 ]`
	want := []int64{1, 10, 100}

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Int64()
		if err != nil || got != want[i] {
			t.Fatalf("value[%d] = %d, %v", i, got, err)
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("iterated %d, want %d", i, len(want))
	}

	// Document rewind after a full traversal.
	if err := doc.Rewind(); err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	i = 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Int64()
		if err != nil || got != want[i] {
			t.Fatalf("rewound value[%d] = %d, %v", i, got, err)
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("rewound iterated %d, want %d", i, len(want))
	}

	// Array reset after a full traversal.
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, ok, err := arr.Next(); err != nil || !ok {
			break
		}
	}
	if err := arr.Reset(); err != nil {
		t.Fatal(err)
	}
	i = 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Int64()
		if err != nil || got != want[i] {
			t.Fatalf("reset value[%d] = %d, %v", i, got, err)
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("reset iterated %d, want %d", i, len(want))
	}
}

func TestOnDemandArrayEmptyRewindParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` [] `))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, ok, _ := arr.Next(); !ok {
			break
		}
		t.Fatal("unexpected value in empty array")
	}
	if err := arr.Reset(); err != nil {
		t.Fatal(err)
	}
	for {
		if _, ok, _ := arr.Next(); !ok {
			break
		}
		t.Fatal("unexpected value in reset empty array")
	}
}

func TestOnDemandArrayIssue1742Parity(t *testing.T) {
	json := ` {
  "code": 0,
  "method": "subscribe",
  "result": {
    "instrument_name": "DAI_USDC",
    "subscription": "trade.DAI_USDC",
    "channel": "trade",
    "data": [
      [1,2,3,4]
    ]
  }
} `
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	result, err := doc.FindField("result")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := result.Object()
	if err != nil {
		t.Fatal(err)
	}
	dataField, err := obj.FindField("data")
	if err != nil {
		t.Fatal(err)
	}
	data, err := dataField.Array()
	if err != nil {
		t.Fatal(err)
	}
	inner, ok, err := data.Next()
	if err != nil || !ok {
		t.Fatalf("data Next = %v, %v", ok, err)
	}
	innerArr, err := inner.Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := innerArr.CountElements(); err != nil || n != 4 {
		t.Fatalf("inner count = %d, %v", n, err)
	}
}

func TestOnDemandArrayValueToArrayParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` [] `))
	if err != nil {
		t.Fatal(err)
	}
	val := doc.Root()
	typ, err := val.Type()
	if err != nil || typ != ondemand.TypeArray {
		t.Fatalf("type = %v, %v", typ, err)
	}
	arr, err := val.Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 0 {
		t.Fatalf("count = %d, %v", n, err)
	}
}

func TestOnDemandArrayNestedIterationParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` [ [ 1, 10, 100 ] ] `))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint64{1, 10, 100}
	found := false
	for {
		val, ok, err := outer.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if found {
			t.Fatal("more than one outer value")
		}
		found = true
		inner, err := val.Array()
		if err != nil {
			t.Fatal(err)
		}
		i := 0
		for {
			v, ok, err := inner.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			got, err := v.Uint64()
			if err != nil || got != want[i] {
				t.Fatalf("inner[%d] = %d, %v", i, got, err)
			}
			i++
		}
		if i != len(want) {
			t.Fatalf("inner iterated %d, want %d", i, len(want))
		}
	}
	if !found {
		t.Fatal("no outer value")
	}
}

func TestOnDemandArrayEmptyIterationParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, ok, _ := arr.Next(); !ok {
			break
		}
		t.Fatal("unexpected value in empty array")
	}

	// Empty object iteration through the object cursor.
	doc, err = new(ondemand.Parser).Iterate([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := obj.Next(); err != nil || ok {
		t.Fatalf("empty object Next = %v, %v", ok, err)
	}
}

func TestOnDemandArrayStreamEOFParity(t *testing.T) {
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(`[] [1]`))
	count := 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("documents = %d, want 2", count)
	}
}

func TestOnDemandArrayIssue1588Parity(t *testing.T) {
	json := `{
    "nodes" : [
        {
            "rotation" : [ 0.16907575726509094, 0.7558803558349609, -0.27217137813568115, 0.570947527885437 ],
            "translation" : [ 4.076245307922363, 5.903861999511719, -1.0054539442062378 ]
        },
        {
            "camera" : 0,
            "rotation" : [ -0.7071067690849304, 0, 0, 0.7071067690849304 ]
        },
        {
            "children" : [ 1 ],
            "translation" : [ 7.358891487121582, 4.958309173583984, 6.925790786743164 ]
        },
        {
            "mesh" : 1,
            "scale" : [ 4.7498908042907715, 4.7498908042907715, 4.7498908042907715 ]
        }
    ]
}`
	// rotation, scale, translation in sequence
	expected := [][3]bool{
		{true, false, true},
		{true, false, false},
		{false, false, true},
		{false, true, false},
	}
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	nodesField, err := doc.FindField("nodes")
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := nodesField.Array()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		val, ok, err := nodes.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		obj, err := val.Object()
		if err != nil {
			t.Fatal(err)
		}
		for j, key := range []string{"rotation", "scale", "translation"} {
			_, err := obj.FindFieldUnordered(key)
			present := err == nil
			if present != expected[i][j] {
				t.Fatalf("node %d field %q present = %v, want %v (err %v)",
					i, key, present, expected[i][j], err)
			}
			if err != nil && sj.CodeOf(err) != sj.CodeNoSuchField {
				t.Fatalf("node %d field %q error = %v", i, key, err)
			}
		}
		i++
	}
	if i != 4 {
		t.Fatalf("nodes = %d, want 4", i)
	}
}

func TestOnDemandArrayPartialChildrenParity(t *testing.T) {
	json := `
      [
        0,
        [],
        {},
        { "x": 3, "y": 33 },
        { "x": 4, "y": 44 },
        { "x": 5, "y": 55 },
        { "x": 6, "y": 66 },
        [ 7, 77, 777 ],
        [ 8, 88, 888 ],
        { "a": [ { "b": [ 9, 99 ], "c": 999 }, 9999 ], "d": 99999 },
        10
      ]
    `
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		value, ok, err := arr.Next()
		if err != nil {
			t.Fatalf("element %d: %v", i, err)
		}
		if !ok {
			break
		}
		switch i {
		case 0, 1, 2:
			// Leaving an empty scalar, array, or object unconsumed.
		case 3:
			// Use the first value in a child object, then stop.
			obj, err := value.Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := obj.Range(func(field ondemand.Field) bool {
				key, err := field.UnescapedKey()
				if err != nil || key != "x" {
					t.Fatalf("first key = %q, %v", key, err)
				}
				x, err := field.Value().Uint64()
				if err != nil || x != 3 {
					t.Fatalf("x = %d, %v", x, err)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 4:
			// Reach but do not use the first value in a child object.
			obj, err := value.Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := obj.Range(func(field ondemand.Field) bool {
				if key, err := field.UnescapedKey(); err != nil || key != "x" {
					t.Fatalf("first key = %q, %v", key, err)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 5:
			// Look up one field in a child object and use it.
			field, err := value.FindField("x")
			if err != nil {
				t.Fatal(err)
			}
			if x, err := field.Uint64(); err != nil || x != 5 {
				t.Fatalf("x = %d, %v", x, err)
			}
		case 6:
			// Look up one field in a child object without using it.
			if _, err := value.FindField("x"); err != nil {
				t.Fatal(err)
			}
		case 7:
			// Use the first value in a child array.
			child, err := value.Array()
			if err != nil {
				t.Fatal(err)
			}
			first, ok, err := child.Next()
			if err != nil || !ok {
				t.Fatalf("child Next = %v, %v", ok, err)
			}
			if x, err := first.Uint64(); err != nil || x != 7 {
				t.Fatalf("first = %d, %v", x, err)
			}
		case 8:
			// Reach but do not use the first value in a child array.
			child, err := value.Array()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok, err := child.Next(); err != nil || !ok {
				t.Fatalf("child Next = %v, %v", ok, err)
			}
		case 9:
			// Break out of nested arrays and objects.
			obj, err := value.Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := obj.Range(func(f1 ondemand.Field) bool {
				a1, err := f1.Value().Array()
				if err != nil {
					t.Error(err)
					return false
				}
				v2, ok, err := a1.Next()
				if err != nil || !ok {
					t.Errorf("a1 Next = %v, %v", ok, err)
					return false
				}
				o2, err := v2.Object()
				if err != nil {
					t.Error(err)
					return false
				}
				if err := o2.Range(func(f2 ondemand.Field) bool {
					a2, err := f2.Value().Array()
					if err != nil {
						t.Error(err)
						return false
					}
					v3, ok, err := a2.Next()
					if err != nil || !ok {
						t.Errorf("a2 Next = %v, %v", ok, err)
						return false
					}
					if x, err := v3.Uint64(); err != nil || x != 9 {
						t.Errorf("deep value = %d, %v", x, err)
					}
					return false
				}); err != nil {
					t.Error(err)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 10:
			if v, err := value.Uint64(); err != nil || v != 10 {
				t.Fatalf("last value = %d, %v", v, err)
			}
		default:
			t.Fatalf("unexpected element %d", i)
		}
		i++
	}
	if i != 11 {
		t.Fatalf("elements = %d, want 11", i)
	}
}
