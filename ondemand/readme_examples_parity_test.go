package ondemand_test

// Ports the applicable examples of tests/ondemand/ondemand_readme_examples.cpp.
//
// Many C++ examples print values without asserting them. The Go subtests keep
// the input and read the same values, and assert where the C++ test asserts.
// Examples that only compile a template, need a twitter.json file, use
// current_location(), unescape(), or a visitor are marked in the audit.

import (
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

const odReadmeCarsJSON = `[
    { "make": "Toyota", "model": "Camry",  "year": 2018, ` +
	`"tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
    { "make": "Kia",    "model": "Soul",   "year": 2012, ` +
	`"tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
    { "make": "Toyota", "model": "Tercel", "year": 1999, ` +
	`"tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
]`

// odReadmeWalk recursively reads a value, like recursive_print_json.
func odReadmeWalk(t *testing.T, v ondemand.Value) {
	t.Helper()
	typ, err := v.Type()
	if err != nil {
		t.Fatal(err)
	}
	switch typ {
	case ondemand.TypeArray:
		arr, err := v.Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			child, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				return
			}
			odReadmeWalk(t, child)
		}
	case ondemand.TypeObject:
		obj, err := v.Object()
		if err != nil {
			t.Fatal(err)
		}
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				return
			}
			if _, err := field.UnescapedKey(); err != nil {
				t.Fatal(err)
			}
			odReadmeWalk(t, field.Val)
		}
	case ondemand.TypeNumber:
		if _, err := v.Float64(); err != nil {
			t.Fatal(err)
		}
	case ondemand.TypeString:
		if _, err := v.String(); err != nil {
			t.Fatal(err)
		}
	case ondemand.TypeBool:
		if _, err := v.Bool(); err != nil {
			t.Fatal(err)
		}
	case ondemand.TypeNull:
		if _, err := v.IsNull(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnDemandReadmeFatalErrorParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(`{ "make": "Toyota", "model": "Camry",  "year"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = doc.Root().FindField("year")
	if err == nil || !sj.CodeOf(err).IsFatal() {
		t.Fatalf("error=%v, want a fatal error", err)
	}
	if doc.IsAlive() {
		t.Errorf("document still alive after a fatal error")
	}
}

func TestOnDemandReadmeBasicExamplesParity(t *testing.T) {
	t.Run("to string object", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"\u0062\u0065\u0062\u0065": 2} }`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		keys := 0
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			key, err := field.UnescapedKey()
			if err != nil {
				t.Fatal(err)
			}
			if key != "bebe" {
				t.Fatalf("key=%q", key)
			}
			keys++
		}
		if keys != 1 {
			t.Fatalf("keys=%d", keys)
		}
	})
	t.Run("simple pad", func(t *testing.T) {
		if _, err := new(ondemand.Parser).IteratePadded(sj.Pad("[1]")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("string examples", func(t *testing.T) {
		if string(sj.Pad("my data")[:7]) != "my data" {
			t.Fatal("padded string content changed")
		}
	})
	t.Run("to string example", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{
  "name": "Daniel",
  "age": 42
}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("name")
		if err != nil {
			t.Fatal(err)
		}
		name, err := field.String()
		if err != nil || name != "Daniel" {
			t.Fatalf("name=%q, %v", name, err)
		}
	})
	t.Run("basics 2", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte("[1,2,3]"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Root().Array(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("basics 3 padded view", func(t *testing.T) {
		padded := sj.Pad("[1]")
		view := sj.NewPaddedView(padded[:3], len(padded))
		doc, err := new(ondemand.Parser).IterateView(view)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Root().Array(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOnDemandReadmeWildcardBasicsParity(t *testing.T) {
	const json = `
{
  "firstName": "John",
  "lastName": "doe",
  "age": 26,
  "address": {
    "streetAddress": "naist street",
    "city": "Nara",
    "postalCode": "630-0192"
  },
  "phoneNumbers": [
    {"type": "iPhone", "numbers": ["0123-4567-8888", "0123-4567-8788"]},
    {"type": "home", "numbers": ["0123-4567-8910"]}
  ]
}`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	var fields []string
	err = doc.ForEachAtPathWithWildcard("$.address.*", func(v ondemand.Value) error {
		if s, err := v.String(); err == nil {
			fields = append(fields, s)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFields := []string{"naist street", "Nara", "630-0192"}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("fields=%v want %v", fields, wantFields)
	}

	var numbers []string
	err = doc.ForEachAtPathWithWildcard(
		"$.phoneNumbers[*].numbers[*]",
		func(v ondemand.Value) error {
			if s, err := v.String(); err == nil {
				numbers = append(numbers, s)
			}
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	wantNumbers := []string{"0123-4567-8888", "0123-4567-8788", "0123-4567-8910"}
	if !reflect.DeepEqual(numbers, wantNumbers) {
		t.Fatalf("numbers=%v want %v", numbers, wantNumbers)
	}
}

func TestOnDemandReadmeCaptureAndRawJSONParity(t *testing.T) {
	t.Run("main capture", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a":[1,2,3], "b": 2, "c": "hello"}`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		var fields []string
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			raw, err := field.Val.RawJSON()
			if err != nil {
				t.Fatal(err)
			}
			fields = append(fields, string(raw))
		}
		want := []string{"[1,2,3]", "2", `"hello"`}
		if !reflect.DeepEqual(fields, want) {
			t.Fatalf("fields=%v want %v", fields, want)
		}
	})
	t.Run("gen raw 1", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"value":123}`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := obj.RawJSON()
		if err != nil || string(raw) != `{"value":123}` {
			t.Fatalf("raw=%q, %v", raw, err)
		}
	})
	t.Run("gen raw 2", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`[1,2,3]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := arr.RawJSON()
		if err != nil || string(raw) != `[1,2,3]` {
			t.Fatalf("raw=%q, %v", raw, err)
		}
	})
	t.Run("gen raw 3 reset", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"value":123}`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := obj.RawJSON()
		if err != nil || string(raw) != `{"value":123}` {
			t.Fatalf("raw=%q, %v", raw, err)
		}
		if err := obj.Reset(); err != nil {
			t.Fatal(err)
		}
		v, err := obj.FindField("value")
		if err != nil {
			t.Fatal(err)
		}
		n, err := v.Uint64()
		if err != nil || n != 123 {
			t.Fatalf("value=%d, %v", n, err)
		}
	})
	t.Run("value raw json array", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`[1,2,"fds", {"a":1}, [1,344]]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"1", "2", `"fds"`, `{"a":1}`, "[1,344]"}
		for i, w := range want {
			el, ok, err := arr.Next()
			if err != nil || !ok {
				t.Fatalf("element %d: %v, %v", i, ok, err)
			}
			raw, err := el.RawJSON()
			if err != nil || string(raw) != w {
				t.Fatalf("element %d raw=%q want %q (%v)", i, raw, w, err)
			}
		}
	})
	t.Run("value raw json object", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"key1":1,"key2":2,"key3":"fds", "key4":{"a":1}, "key5":[1,344]}`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"1", "2", `"fds"`, `{"a":1}`, "[1,344]"}
		for i, w := range want {
			field, ok, err := obj.Next()
			if err != nil || !ok {
				t.Fatalf("field %d: %v, %v", i, ok, err)
			}
			raw, err := field.Val.RawJSON()
			if err != nil || string(raw) != w {
				t.Fatalf("field %d raw=%q want %q (%v)", i, raw, w, err)
			}
		}
	})
	t.Run("big integer", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"value":12321323213213213213213213213211223}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.Root().FindField("value")
		if err != nil {
			t.Fatal(err)
		}
		token, err := v.RawJSONToken()
		if err != nil || string(token) != "12321323213213213213213213213211223" {
			t.Fatalf("token=%q, %v", token, err)
		}
	})
	t.Run("big integer in string", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"value":"12321323213213213213213213213211223"}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.Root().FindField("value")
		if err != nil {
			t.Fatal(err)
		}
		token, err := v.RawJSONToken()
		if err != nil || string(token) != `"12321323213213213213213213213211223"` {
			t.Fatalf("token=%q, %v", token, err)
		}
	})
	t.Run("key raw json token", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` {"name"   : "Jack The Ripper \u0033"} `))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		field, ok, err := obj.Next()
		if err != nil || !ok {
			t.Fatalf("Next: %v, %v", ok, err)
		}
		if got := string(field.RawToken()); got != `"name"   ` {
			t.Errorf("raw key token=%q, want %q", got, `"name"   `)
		}
	})
}

func TestOnDemandReadmeJSONDollarAndCountsParity(t *testing.T) {
	t.Run("json dollar", func(t *testing.T) {
		json := `{ "c" :{ "foo": { "a": [ 10, 20, 30 ] }}, ` +
			`"d": { "foo2": { "a": [ 10, 20, 30 ] }} , "e": 120 }`
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		x, err := obj.AtPath("$.c.foo.a[1]")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := x.Int64(); err != nil || n != 20 {
			t.Fatalf("x=%d, %v", n, err)
		}
		x, err = obj.AtPath("$.d.foo2.a.2")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := x.Int64(); err != nil || n != 30 {
			t.Fatalf("x=%d, %v", n, err)
		}
	})
	t.Run("array with array count", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`[ 40.1, 39.9, 37.7, 40.4 ]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			count, err := arr.CountElements()
			if err != nil || count != 4 {
				t.Fatalf("count=%d, %v", count, err)
			}
		}
		values := 0
		for {
			_, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			values++
		}
		if values != 4 {
			t.Fatalf("values=%d", values)
		}
	})
	t.Run("value with array count", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"array":[ 40.1, 39.9, 37.7, 40.4 ]}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.Root().FindField("array")
		if err != nil {
			t.Fatal(err)
		}
		arr, err := v.Array()
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if count, err := arr.CountElements(); err != nil || count != 4 {
				t.Fatalf("count=%d, %v", count, err)
			}
		}
	})
	t.Run("array count complex", func(t *testing.T) {
		json := `{ "test":[ { "val1":1, "val2":2 }, ` +
			`{ "val1":1, "val2":2 }, { "val1":1, "val2":2 } ] }`
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.Root().FindField("test")
		if err != nil {
			t.Fatal(err)
		}
		arr, err := v.Array()
		if err != nil {
			t.Fatal(err)
		}
		count, err := arr.CountElements()
		if err != nil || count != 3 {
			t.Fatalf("count=%d, %v", count, err)
		}
		c := 0
		for {
			el, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			if _, err := el.Object(); err != nil {
				t.Fatal(err)
			}
			c++
		}
		if c != count {
			t.Fatalf("iterated=%d count=%d", c, count)
		}
	})
	t.Run("object count", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{ "test":{ "val1":1, "val2":2 } }`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		if count, err := obj.CountFields(); err != nil || count != 1 {
			t.Fatalf("root count=%d, %v", count, err)
		}
		v, err := obj.FindField("test")
		if err != nil {
			t.Fatal(err)
		}
		inner, err := v.Object()
		if err != nil {
			t.Fatal(err)
		}
		if count, err := inner.CountFields(); err != nil || count != 2 {
			t.Fatalf("inner count=%d, %v", count, err)
		}
	})
}

func TestOnDemandReadmeUsingParsedJSONParity(t *testing.T) {
	t.Run("forward only find field", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`  { "x": 1, "y": 2 }  `))
		if err != nil {
			t.Fatal(err)
		}
		yField, err := doc.Root().FindField("y")
		if err != nil {
			t.Fatal(err)
		}
		if y, err := yField.Int64(); err != nil || y != 2 {
			t.Fatalf("y=%d, %v", y, err)
		}
		if _, err := doc.Root().FindField("x"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("x error=%v, want no such field", err)
		}
	})
	t.Run("unordered find field", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`  { "x": 1, "y": 2 }  `))
		if err != nil {
			t.Fatal(err)
		}
		yField, err := doc.Root().FindFieldUnordered("y")
		if err != nil {
			t.Fatal(err)
		}
		if y, err := yField.Int64(); err != nil || y != 2 {
			t.Fatalf("y=%d, %v", y, err)
		}
		xField, err := doc.Root().FindFieldUnordered("x")
		if err != nil {
			t.Fatal(err)
		}
		if x, err := xField.Int64(); err != nil || x != 1 {
			t.Fatalf("x=%d, %v", x, err)
		}
	})
	t.Run("car array", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odReadmeCarsJSON))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			el, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			obj, err := el.Object()
			if err != nil {
				t.Fatal(err)
			}
			makeField, err := obj.FindField("make")
			if err != nil {
				t.Fatal(err)
			}
			makeName, err := makeField.String()
			if err != nil {
				t.Fatal(err)
			}
			yearField, err := obj.FindField("year")
			if err != nil {
				t.Fatal(err)
			}
			year, err := yearField.Uint64()
			if err != nil {
				t.Fatal(err)
			}
			if 2020-year != 2 && 2020-year != 8 && 2020-year != 21 {
				t.Fatalf("make=%q year=%d", makeName, year)
			}
			pressures, err := obj.FindField("tire_pressure")
			if err != nil {
				t.Fatal(err)
			}
			parr, err := pressures.Array()
			if err != nil {
				t.Fatal(err)
			}
			total := 0.0
			for {
				pv, ok, err := parr.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					break
				}
				d, err := pv.Float64()
				if err != nil {
					t.Fatal(err)
				}
				total += d
			}
			if total == 0 {
				t.Fatal("no tire pressure")
			}
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})
	t.Run("car object fields", func(t *testing.T) {
		json := `{
    "identifier1":{ "make": "Toyota", "model": "Camry",  "year": 2018, ` +
			`"tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
    "identifier2":{ "make": "Kia",    "model": "Soul",   "year": 2012, ` +
			`"tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
    "identifier3":{ "make": "Toyota", "model": "Tercel", "year": 1999, ` +
			`"tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
  }`
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			if _, err := field.UnescapedKey(); err != nil {
				t.Fatal(err)
			}
			car, err := field.Val.Object()
			if err != nil {
				t.Fatal(err)
			}
			makeField, err := car.FindField("make")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := makeField.String(); err != nil {
				t.Fatal(err)
			}
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})
	t.Run("rewind document", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odReadmeCarsJSON))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		countToyotas := func() int {
			count := 0
			for {
				el, ok, err := arr.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					return count
				}
				obj, err := el.Object()
				if err != nil {
					t.Fatal(err)
				}
				makeField, err := obj.FindField("make")
				if err != nil {
					t.Fatal(err)
				}
				if name, err := makeField.String(); err == nil && name == "Toyota" {
					count++
				}
			}
		}
		if got := countToyotas(); got != 2 {
			t.Fatalf("first pass Toyotas=%d", got)
		}
		if err := doc.Rewind(); err != nil {
			t.Fatal(err)
		}
		arr, err = doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		if got := countToyotas(); got != 2 {
			t.Fatalf("second pass Toyotas=%d", got)
		}
	})
	t.Run("rewind array", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odReadmeCarsJSON))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		consume := func() int {
			n := 0
			for {
				_, ok, err := arr.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					return n
				}
				n++
			}
		}
		if n := consume(); n != 3 {
			t.Fatalf("first=%d", n)
		}
		if err := arr.Reset(); err != nil {
			t.Fatal(err)
		}
		if n := consume(); n != 3 {
			t.Fatalf("second=%d", n)
		}
	})
	t.Run("points", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`[
      {  "12345" : {"x":12.34, "y":56.78, "z": 9998877}   },
      {  "12545" : {"x":11.44, "y":12.78, "z": 11111111}  }
    ]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		ids := 0
		for {
			el, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			obj, err := el.Object()
			if err != nil {
				t.Fatal(err)
			}
			field, ok, err := obj.Next()
			if err != nil || !ok {
				t.Fatalf("field: %v, %v", ok, err)
			}
			if _, err := field.UnescapedKey(); err != nil {
				t.Fatal(err)
			}
			xyz, err := field.Val.Object()
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"x", "y", "z"} {
				f, err := xyz.FindField(key)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Float64(); err != nil {
					t.Fatal(err)
				}
			}
			ids++
		}
		if ids != 2 {
			t.Fatalf("ids=%d", ids)
		}
	})
	t.Run("abstract chain", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{ "str" : { "123" : {"abc" : 3.14 } } }`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.Root().FindField("str")
		if err != nil {
			t.Fatal(err)
		}
		v, err = v.FindField("123")
		if err != nil {
			t.Fatal(err)
		}
		v, err = v.FindField("abc")
		if err != nil {
			t.Fatal(err)
		}
		if f, err := v.Float64(); err != nil || f != 3.14 {
			t.Fatalf("f=%v, %v", f, err)
		}
	})
	t.Run("exception free object loop", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"k\u0065y": 1}`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			key, err := field.UnescapedKey()
			if err != nil {
				t.Fatal(err)
			}
			if key == "key" {
				if n, err := field.Val.Uint64(); err != nil || n != 1 {
					t.Fatalf("value=%d, %v", n, err)
				}
				found = true
			}
		}
		if !found {
			t.Fatal("key not found")
		}
	})
}

func TestOnDemandReadmeTreeWalkParity(t *testing.T) {
	docs := []string{
		odReadmeCarsJSON,
		`{"key":"value"}`,
		`[12,3]`,
	}
	var p ondemand.Parser
	for _, json := range docs {
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		odReadmeWalk(t, doc.Root())
	}

	// The breakline variant reads CurrentDepth. The root is depth 1 and each
	// child is deeper.
	doc, err := p.Iterate([]byte(`{"a":{"b":[1]}}`))
	if err != nil {
		t.Fatal(err)
	}
	maxDepth := 0
	var walk func(v ondemand.Value)
	walk = func(v ondemand.Value) {
		if d := v.CurrentDepth(); d > maxDepth {
			maxDepth = d
		}
		typ, err := v.Type()
		if err != nil {
			t.Fatal(err)
		}
		switch typ {
		case ondemand.TypeArray:
			arr, err := v.Array()
			if err != nil {
				t.Fatal(err)
			}
			for {
				el, ok, err := arr.Next()
				if err != nil || !ok {
					return
				}
				walk(el)
			}
		case ondemand.TypeObject:
			obj, err := v.Object()
			if err != nil {
				t.Fatal(err)
			}
			for {
				f, ok, err := obj.Next()
				if err != nil || !ok {
					return
				}
				walk(f.Val)
			}
		}
	}
	walk(doc.Root())
	if maxDepth < 3 {
		t.Fatalf("max depth=%d, want at least 3", maxDepth)
	}
}

func TestOnDemandReadmeAtEndParity(t *testing.T) {
	for _, json := range []string{`[1, 2] foo ]`, `["extra close"]])`} {
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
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
		// The C++ example only prints when AtEnd is false; there is no
		// assertion. Exercise the call.
		_ = doc.AtEnd()
	}
}

func TestOnDemandReadmeBigNumbersParity(t *testing.T) {
	doc, err := new(
		ondemand.Parser,
	).Iterate([]byte(`[-9223372036854775809, 18446744073709551617, 99999999999999999999999 ]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	// raw_json_token spans to the next structural, so the last element keeps
	// the space before the closing bracket.
	wantTokens := []string{
		"-9223372036854775809", "18446744073709551617", "99999999999999999999999 ",
	}
	wantDoubles := []float64{-9223372036854775808.0, 18446744073709551616.0, 1e23}
	for i := range wantTokens {
		el, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("element %d: %v, %v", i, ok, err)
		}
		kind, err := el.NumberType()
		if err != nil || kind != ondemand.NumBigInt {
			t.Fatalf("element %d kind=%v, %v", i, kind, err)
		}
		token, err := el.RawJSONToken()
		if err != nil || string(token) != wantTokens[i] {
			t.Fatalf("element %d token=%q want %q (%v)", i, token, wantTokens[i], err)
		}
		f, err := el.Float64()
		if err != nil || f != wantDoubles[i] {
			t.Fatalf("element %d double=%v want %v (%v)", i, f, wantDoubles[i], err)
		}
	}
}

func TestOnDemandReadmeJSONPointerAndPathParity(t *testing.T) {
	carsJSON := odReadmeCarsJSON
	t.Run("json pointer simple", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carsJSON))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPointer("/0/tire_pressure/1")
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Float64(); err != nil || x != 39.9 {
			t.Fatalf("x=%v, %v", x, err)
		}
	})
	t.Run("json pointer unicode", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"é":123}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPointer("/é")
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Int64(); err != nil || x != 123 {
			t.Fatalf("x=%d, %v", x, err)
		}
		doc, err = new(ondemand.Parser).Iterate([]byte(`{"\u00E9":123}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err = doc.AtPointer(`/\u00E9`)
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Int64(); err != nil || x != 123 {
			t.Fatalf("x=%d, %v", x, err)
		}
		if _, err := doc.AtPointer("/é"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("raw key error=%v", err)
		}
	})
	t.Run("json path simple", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carsJSON))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPath("[0].tire_pressure[1]")
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Float64(); err != nil || x != 39.9 {
			t.Fatalf("x=%v, %v", x, err)
		}
	})
	t.Run("json path unicode", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"é":123}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPath(".é")
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Int64(); err != nil || x != 123 {
			t.Fatalf("x=%d, %v", x, err)
		}
		doc, err = new(ondemand.Parser).Iterate([]byte(`{"\u00E9":123}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err = doc.AtPath(`.\u00E9`)
		if err != nil {
			t.Fatal(err)
		}
		if x, err := v.Int64(); err != nil || x != 123 {
			t.Fatalf("x=%d, %v", x, err)
		}
		if _, err := doc.AtPath(".é"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("raw key error=%v", err)
		}
	})
	t.Run("invalid json path", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carsJSON))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.AtPath("[0].tire_presure[1"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Fatalf("error=%v", err)
		}
		if _, err := doc.AtPath("[0].incorrect_field[1]"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("pointer and path multiple", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carsJSON))
		if err != nil {
			t.Fatal(err)
		}
		root, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		size, err := root.CountElements()
		if err != nil {
			t.Fatal(err)
		}
		want := []float64{39.9, 31, 30}
		for i := range size {
			doc, err := new(ondemand.Parser).Iterate([]byte(carsJSON))
			if err != nil {
				t.Fatal(err)
			}
			ptr := "/" + odItoa(i) + "/tire_pressure/1"
			v, err := doc.AtPointer(ptr)
			if err != nil {
				t.Fatal(err)
			}
			if x, err := v.Float64(); err != nil || x != want[i] {
				t.Fatalf("pointer %d x=%v want %v (%v)", i, x, want[i], err)
			}
			doc, err = new(ondemand.Parser).Iterate([]byte(carsJSON))
			if err != nil {
				t.Fatal(err)
			}
			path := "[" + odItoa(i) + "].tire_pressure[1]"
			v, err = doc.AtPath(path)
			if err != nil {
				t.Fatal(err)
			}
			if x, err := v.Float64(); err != nil || x != want[i] {
				t.Fatalf("path %d x=%v want %v (%v)", i, x, want[i], err)
			}
		}
	})
	t.Run("pointer rewind", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{
  "k0": 27,
  "k1": [13,26],
  "k2": true
  }`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPointer("/k1/1")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := v.Uint64(); err != nil || n != 26 {
			t.Fatalf("n=%d, %v", n, err)
		}
		v, err = doc.AtPointer("/k2")
		if err != nil {
			t.Fatal(err)
		}
		if b, err := v.Bool(); err != nil || !b {
			t.Fatalf("b=%v, %v", b, err)
		}
		if err := doc.Rewind(); err != nil {
			t.Fatal(err)
		}
		v, err = doc.Root().FindField("k0")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := v.Uint64(); err != nil || n != 27 {
			t.Fatalf("n=%d, %v", n, err)
		}
	})
}

func TestOnDemandReadmeStreamParity(t *testing.T) {
	t.Run("iterate many", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateMany([]byte(`[1,2,3]  {"1":1,"2":3,"4":4} [1,2,3]  `))
		wantIndex := []int{0, 9, 29}
		wantDoc := []string{"[1,2,3]", `{"1":1,"2":3,"4":4}`, "[1,2,3]"}
		count := 0
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := doc.Type(); err != nil {
				t.Fatal(err)
			}
			if count >= len(wantIndex) || stream.CurrentIndex() != wantIndex[count] ||
				string(stream.Source()) != wantDoc[count] {
				t.Fatalf("doc %d index=%d source=%q", count, stream.CurrentIndex(), stream.Source())
			}
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})
	t.Run("iterate many truncated", func(t *testing.T) {
		json := []byte(`[1,2,3]  {"1":1,"2":3,"4":4} {"key":"intentionally unclosed string  `)
		var p ondemand.Parser
		stream := p.IterateMany(json)
		want := []string{"[1,2,3]", `{"1":1,"2":3,"4":4}`}
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if count >= len(want) || string(stream.Source()) != want[count] {
				t.Fatalf("doc %d source=%q", count, stream.Source())
			}
			count++
		}
		if got := stream.TruncatedBytes(); got != 39 {
			t.Fatalf("truncated=%d, want 39", got)
		}
	})
	t.Run("ndjson basics", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateMany([]byte(`{ "foo": 1 } { "foo": 2 } { "foo": 3 } `))
		want := []int64{1, 2, 3}
		count := 0
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			field, err := doc.Root().FindField("foo")
			if err != nil {
				t.Fatal(err)
			}
			n, err := field.Int64()
			if err != nil || n != want[count] {
				t.Fatalf("doc %d foo=%d, %v", count, n, err)
			}
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})
	t.Run("comma separated", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateManyWithFormat(
			[]byte(` 1, 2, 3, 4, "a", "b", "c", {"hello": "world"} , [1, 2, 3]`),
			ondemand.CommaDelimited,
		)
		want := []ondemand.Type{
			ondemand.TypeNumber, ondemand.TypeNumber, ondemand.TypeNumber, ondemand.TypeNumber,
			ondemand.TypeString, ondemand.TypeString, ondemand.TypeString,
			ondemand.TypeObject, ondemand.TypeArray,
		}
		var got []ondemand.Type
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			typ, err := doc.Type()
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, typ)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("types=%v want %v", got, want)
		}
	})
}

func TestOnDemandReadmeMiscParity(t *testing.T) {
	t.Run("test load example", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"statuses":[{"id":1234}]}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := doc.AtPointer("/statuses/0/id")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := v.Uint64(); err != nil || n != 1234 {
			t.Fatalf("id=%d, %v", n, err)
		}
	})
	t.Run("example 1", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{
  "statuses": [{"id": 505874924095815700}, {"id": 505874922023837700}],
  "search_metadata": {"count": 100}
}`))
		if err != nil {
			t.Fatal(err)
		}
		meta, err := doc.Root().FindField("search_metadata")
		if err != nil {
			t.Fatal(err)
		}
		countField, err := meta.FindField("count")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := countField.Int64(); err != nil || n != 100 {
			t.Fatalf("count=%d, %v", n, err)
		}
	})
	t.Run("using the parsed json 6", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{ "str" : { "123" : {"abc" : 3.14 } } }`))
		if err != nil {
			t.Fatal(err)
		}
		str, err := doc.Root().FindField("str")
		if err != nil {
			t.Fatal(err)
		}
		nested, err := str.FindField("123")
		if err != nil {
			t.Fatal(err)
		}
		abc, err := nested.FindField("abc")
		if err != nil {
			t.Fatal(err)
		}
		var value float64
		if err := ondemand.Decode(abc, &value); err != nil || value != 3.14 {
			t.Fatalf("value=%v, %v", value, err)
		}
	})
	t.Run("issue 2215", func(t *testing.T) {
		json := `{ "parent": {"child1": {"name": "John"} , ` +
			`"child2": {"name": "Daniel"}} }`
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		parentValue, err := doc.Root().FindField("parent")
		if err != nil {
			t.Fatal(err)
		}
		parent, err := parentValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		c1Value, err := parent.FindField("child1")
		if err != nil {
			t.Fatal(err)
		}
		c1, err := c1Value.Object()
		if err != nil {
			t.Fatal(err)
		}
		name1, err := c1.FindField("name")
		if err != nil {
			t.Fatal(err)
		}
		as1, err := name1.String()
		if err != nil {
			t.Fatal(err)
		}
		c2Value, err := parent.FindFieldUnordered("child2")
		if err != nil {
			t.Fatal(err)
		}
		c2, err := c2Value.Object()
		if err != nil {
			t.Fatal(err)
		}
		name2, err := c2.FindField("name")
		if err != nil {
			t.Fatal(err)
		}
		as2, err := name2.String()
		if err != nil {
			t.Fatal(err)
		}
		if as1 != "John" || as2 != "Daniel" {
			t.Fatalf("%q %q", as1, as2)
		}
	})
	t.Run("to optional", func(t *testing.T) {
		type holder struct {
			Foo *string `json:"foo1"`
		}
		var h holder
		if err := ondemand.Unmarshal([]byte(`{ "foo1": "3.1416" }`), &h); err != nil {
			t.Fatal(err)
		}
		if h.Foo == nil || *h.Foo != "3.1416" {
			t.Fatalf("foo=%v", h.Foo)
		}
	})
	t.Run("temperature example", func(t *testing.T) {
		type weather struct {
			Time        []string  `json:"time"`
			Temperature []float32 `json:"temperature"`
		}
		var w weather
		if err := ondemand.Unmarshal(
			[]byte(`{"time":["2023-03-15T12:00:00Z"],"temperature":[42]}`), &w,
		); err != nil {
			t.Fatal(err)
		}
		if len(w.Time) != 1 || w.Time[0] != "2023-03-15T12:00:00Z" ||
			len(w.Temperature) != 1 || w.Temperature[0] != 42 {
			t.Fatalf("weather=%+v", w)
		}
	})
	t.Run("validate document", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"name":"simdjson","stars":[1,2,3]}`))
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("name")
		if err != nil {
			t.Fatal(err)
		}
		if name, err := field.String(); err != nil || name != "simdjson" {
			t.Fatalf("name=%q, %v", name, err)
		}
	})
	t.Run("validate stream", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateMany([]byte(`{"a":1} [2,3] "four"`))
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
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})
}
