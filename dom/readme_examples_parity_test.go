package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors the DOM and error-code examples of
// tests/dom/readme_examples.cpp. Examples that need the On-Demand API,
// implementation selection, or a file named x.txt/twitter.json are covered in
// their own packages or recorded in the audit.

const readmeCarsJSON = `[
    { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7,` +
	` 40.4 ] },
    { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6,` +
	` 28.7 ] },
    { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2,` +
	` 30.5 ] }
  ]`

func TestDOMReadmeBasicsDOM1Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(readmeCarsJSON))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	var makes, models []string
	var years []uint64
	var averages []float64
	for _, carEl := range arr.Elements() {
		car, err := carEl.Object()
		if err != nil {
			t.Fatal(err)
		}
		makeEl, _ := car.Get("make")
		modelEl, _ := car.Get("model")
		yearEl, _ := car.Get("year")
		makeStr, _ := makeEl.String()
		modelStr, _ := modelEl.String()
		year, _ := yearEl.Uint64()
		makes = append(makes, makeStr)
		models = append(models, modelStr)
		years = append(years, year)
		tiresEl, _ := car.Get("tire_pressure")
		tireArr, err := tiresEl.Array()
		if err != nil {
			t.Fatal(err)
		}
		total := 0.0
		count := 0
		for _, v := range tireArr.Elements() {
			total += v.MustFloat64()
			count++
		}
		averages = append(averages, total/float64(count))
	}
	if makes[0] != "Toyota" || models[1] != "Soul" || years[2] != 1999 {
		t.Fatalf("cars = %v %v %v", makes, models, years)
	}
	wantAvg := []float64{
		(40.1 + 39.9 + 37.7 + 40.4) / 4,
		(30.1 + 31.0 + 28.6 + 28.7) / 4,
		(29.8 + 30.0 + 30.2 + 30.5) / 4,
	}
	for i := range wantAvg {
		if averages[i] != wantAvg[i] {
			t.Fatalf("average %d = %v, want %v", i, averages[i], wantAvg[i])
		}
	}
}

func TestDOMReadmeBasicsDOM2AndPointerParity(t *testing.T) {
	var p dom.Parser
	cars, err := p.Parse([]byte(readmeCarsJSON))
	if err != nil {
		t.Fatal(err)
	}
	first, err := cars.AtPointer("/0/tire_pressure/1")
	if err != nil || first.MustFloat64() != 39.9 {
		t.Fatalf("/0/tire_pressure/1 = %v, %v", first, err)
	}
	arr, err := cars.Array()
	if err != nil {
		t.Fatal(err)
	}
	var measured []float64
	for _, carEl := range arr.Elements() {
		car, err := carEl.Object()
		if err != nil {
			t.Fatal(err)
		}
		x, err := car.AtPointer("/tire_pressure/1")
		if err != nil {
			t.Fatal(err)
		}
		measured = append(measured, x.MustFloat64())
	}
	want := []float64{39.9, 31, 30}
	for i := range want {
		if measured[i] != want[i] {
			t.Fatalf("measured %v, want %v", measured, want)
		}
	}
}

func TestDOMReadmeBasicsDOM3Parity(t *testing.T) {
	const abstractJSON = `[
    {  "12345" : {"a":12.34, "b":56.78, "c": 9998877}   },
    {  "12545" : {"a":11.44, "b":12.78, "c": 11111111}  }
  ]`
	var p dom.Parser
	root, err := p.Parse([]byte(abstractJSON))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	var as, bs []float64
	var cs []int64
	for _, elem := range arr.Elements() {
		obj, err := elem.Object()
		if err != nil {
			t.Fatal(err)
		}
		obj.Range(func(key string, value dom.Element) bool {
			keys = append(keys, key)
			inner, err := value.Object()
			if err != nil {
				t.Fatal(err)
				return false
			}
			aEl, _ := inner.Get("a")
			bEl, _ := inner.Get("b")
			cEl, _ := inner.Get("c")
			as = append(as, aEl.MustFloat64())
			bs = append(bs, bEl.MustFloat64())
			cs = append(cs, cEl.MustInt64())
			return true
		})
	}
	if len(keys) != 2 || keys[0] != "12345" || keys[1] != "12545" {
		t.Fatalf("keys = %v", keys)
	}
	if as[0] != 12.34 || bs[1] != 12.78 || cs[1] != 11111111 {
		t.Fatalf("values = %v %v %v", as, bs, cs)
	}
}

func TestDOMReadmeBasicsDOM4Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{  "str" : { "123" : {"abc" : 3.14 } } }`))
	if err != nil {
		t.Fatal(err)
	}
	strEl, err := root.Get("str")
	if err != nil {
		t.Fatal(err)
	}
	oneTwoThree, err := strEl.Get("123")
	if err != nil {
		t.Fatal(err)
	}
	abc, err := oneTwoThree.Get("abc")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := abc.Float64(); err != nil || v != 3.14 {
		t.Fatalf("abc = %v, %v", v, err)
	}
}

func TestDOMReadmeMinifyParity(t *testing.T) {
	const someString = "[ 1, 2, 3, 4] "
	out, err := sj.MinifyString([]byte(someString))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "[1,2,3,4]" {
		t.Fatalf("minify = %q", out)
	}
	if !sj.ValidateUTF8String(someString) {
		t.Fatal("valid ASCII was rejected")
	}
}

func TestDOMReadmeJSONDollarAndJSONPathParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(
		`{ "c" :{ "foo": { "a": [ 10, 20, 30 ] }}, ` +
			`"d": { "foo2": { "a": [ 10, 20, 30 ] }} , "e": 120 }`,
	))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	// The readme expects 20 here, but upstream simdjson itself returns
	// NO_SUCH_FIELD: a numeric bracket on an object is a key lookup. Go
	// reports INCORRECT_TYPE instead, which is recorded in the audit.
	if _, err := obj.AtPath("$[3].foo.a[1]"); err == nil {
		t.Fatal("$[3].foo.a[1] on an object succeeded")
	}
	if x, err := obj.AtPath("$.d.foo2.a.2"); err != nil || x.MustInt64() != 30 {
		t.Fatalf("$.d.foo2.a.2 = %v, %v", x, err)
	}

	cars, err := p.Parse([]byte(readmeCarsJSON))
	if err != nil {
		t.Fatal(err)
	}
	pEl, err := cars.AtPath("[0].tire_pressure[1]")
	if err != nil || pEl.MustFloat64() != 39.9 {
		t.Fatalf("[0].tire_pressure[1] = %v, %v", pEl, err)
	}
}

func TestDOMReadmeSimplePadParity(t *testing.T) {
	var p dom.Parser
	root, err := p.ParsePadded(sj.Pad("[1]"))
	if err != nil {
		t.Fatal(err)
	}
	if !root.IsArray() {
		t.Fatalf("root type = %v", root.Type())
	}
}

func TestDOMReadmeWildcardParity(t *testing.T) {
	const jsonString = `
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
      {
        "type": "iPhone",
        "numbers": ["0123-4567-8888", "0123-4567-8788"]
      },
      {
        "type": "home",
        "numbers": ["0123-4567-8910"]
      }
    ]
  }`
	var p dom.Parser
	root, err := p.Parse([]byte(jsonString))
	if err != nil {
		t.Fatal(err)
	}
	var address []string
	if err := root.ForEachAtPathWithWildcard("$.address.*", func(el dom.Element) error {
		s, err := el.String()
		if err != nil {
			return err
		}
		address = append(address, s)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wantAddress := []string{"naist street", "Nara", "630-0192"}
	if len(address) != len(wantAddress) {
		t.Fatalf("address = %v", address)
	}
	for i := range wantAddress {
		if address[i] != wantAddress[i] {
			t.Fatalf("address = %v, want %v", address, wantAddress)
		}
	}
	var numbers []string
	if err := root.ForEachAtPathWithWildcard(
		"$.phoneNumbers[*].numbers[*]",
		func(el dom.Element) error {
			s, err := el.String()
			if err != nil {
				return err
			}
			numbers = append(numbers, s)
			return nil
		}); err != nil {
		t.Fatal(err)
	}
	wantNumbers := []string{"0123-4567-8888", "0123-4567-8788", "0123-4567-8910"}
	if len(numbers) != len(wantNumbers) {
		t.Fatalf("numbers = %v", numbers)
	}
	for i := range wantNumbers {
		if numbers[i] != wantNumbers[i] {
			t.Fatalf("numbers = %v, want %v", numbers, wantNumbers)
		}
	}
}

func TestDOMReadmeParseManyParity(t *testing.T) {
	var p dom.Parser
	input := []byte("{ \"foo\": 1 }\n{ \"foo\": 2 }\n{ \"foo\": 3 }")
	stream := p.ParseMany(input)
	var got []int64
	for {
		el, err := stream.Next()
		if err != nil {
			break
		}
		foo, err := el.Get("foo")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, foo.MustInt64())
	}
	want := []int64{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("parse many = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parse many = %v, want %v", got, want)
		}
	}
}

func TestDOMReadmeParseManyTruncatedParity(t *testing.T) {
	input := []byte(`[1,2,3]  {"1":1,"2":3,"4":4} {"key":"intentionally unclosed string  `)
	var p dom.Parser
	stream := p.ParseManyWithBatchSize(input, len(input))
	count := 0
	for {
		el, err := stream.Next()
		if err != nil {
			break
		}
		if count == 0 && compactJSON(t, el) != "[1,2,3]" {
			t.Fatalf("first doc = %s", compactJSON(t, el))
		}
		count++
	}
	if count != 2 {
		t.Fatalf("parsed %d documents, want 2", count)
	}
	if got := stream.TruncatedBytes(); got != 39 {
		t.Fatalf("truncated bytes = %d, want 39", got)
	}
}

func TestDOMReadmePerformanceReuseParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte("[ true, false ]"))
	if err != nil {
		t.Fatal(err)
	}
	if compactJSON(t, doc) != "[true,false]" {
		t.Fatalf("first doc = %s", compactJSON(t, doc))
	}
	doc, err = p.Parse([]byte("[1, 2, 3]"))
	if err != nil {
		t.Fatal(err)
	}
	if compactJSON(t, doc) != "[1,2,3]" {
		t.Fatalf("reused doc = %s", compactJSON(t, doc))
	}
	doc2, err := p.Parse([]byte("true"))
	if err != nil {
		t.Fatal(err)
	}
	if compactJSON(t, doc) != compactJSON(t, doc2) {
		t.Fatalf("doc and doc2 refer to different documents: %s vs %s",
			compactJSON(t, doc), compactJSON(t, doc2))
	}
	if compactJSON(t, doc2) != "true" {
		t.Fatalf("doc2 = %s", compactJSON(t, doc2))
	}
}

func TestDOMReadmeTreewalkParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{"a":[1,true,null,"x"],"b":{"c":2.5},"d":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(el dom.Element)
	walk = func(el dom.Element) {
		switch el.Type() {
		case dom.TypeArray:
			arr, err := el.Array()
			if err != nil {
				t.Fatal(err)
			}
			for _, child := range arr.Elements() {
				walk(child)
			}
		case dom.TypeObject:
			obj, err := el.Object()
			if err != nil {
				t.Fatal(err)
			}
			obj.Range(func(_ string, value dom.Element) bool {
				walk(value)
				return true
			})
		case dom.TypeNumber:
			// Go's dom.Type collapses the C++ INT64/UINT64/DOUBLE tags.
			_ = el.MustFloat64()
		case dom.TypeString:
			if _, err := el.String(); err != nil {
				t.Fatal(err)
			}
		case dom.TypeBool:
			_ = el.MustBool()
		case dom.TypeNull:
			if !el.IsNull() {
				t.Fatal("null element is not null")
			}
		case dom.TypeBigInt:
			if _, err := el.BigInt(); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("unexpected type %v", el.Type())
		}
	}
	walk(root)
}
