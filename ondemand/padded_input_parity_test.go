package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_padded_input.cpp using the Go
// PaddedView API. The C++ is_view() accessor is an internal detail with no Go
// equivalent; parsing through a view is checked instead.

func TestOnDemandPaddedInputFromStringViewParity(t *testing.T) {
	view := sj.NewPaddedViewString("[1,2,3]")
	doc, err := new(ondemand.Parser).IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if _, err := val.Int64(); err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("elements = %d, want 3", count)
	}
}

func TestOnDemandPaddedInputFromCStringParity(t *testing.T) {
	const json = `{"key": "value"}`
	view := sj.NewPaddedViewString(json)
	doc, err := new(ondemand.Parser).IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	field, err := doc.FindField("key")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := field.String(); err != nil || value != "value" {
		t.Fatalf("key = %q, %v", value, err)
	}
}

func TestOnDemandPaddedInputNestedJSONParity(t *testing.T) {
	view := sj.NewPaddedViewString(`{"a":{"b":[1,2,{"c":true}]}}`)
	doc, err := new(ondemand.Parser).IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	aField, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	aObj, err := aField.Object()
	if err != nil {
		t.Fatal(err)
	}
	bField, err := aObj.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	bArr, err := bField.Array()
	if err != nil {
		t.Fatal(err)
	}
	third, err := bArr.At(2)
	if err != nil {
		t.Fatal(err)
	}
	thirdObj, err := third.Object()
	if err != nil {
		t.Fatal(err)
	}
	cField, err := thirdObj.FindField("c")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := cField.Bool(); err != nil || !c {
		t.Fatalf("c = %v, %v", c, err)
	}
}

func TestOnDemandPaddedInputDOMViewParity(t *testing.T) {
	var p dom.Parser
	el, err := p.ParseView(sj.NewPaddedViewString("[1,2,3]"))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := el.Array()
	if err != nil || arr.Len() != 3 {
		t.Fatalf("array = %v, %v", arr.Len(), err)
	}

	el, err = p.ParseView(sj.NewPaddedViewString(`{"name":"simdjson","version":42}`))
	if err != nil {
		t.Fatal(err)
	}
	nameEl, err := el.Get("name")
	if err != nil {
		t.Fatal(err)
	}
	if name, err := nameEl.String(); err != nil || name != "simdjson" {
		t.Fatalf("name = %q, %v", name, err)
	}
}

func TestOnDemandPaddedInputReservedCapacityParity(t *testing.T) {
	json := []byte(`{"key": "value"}`)
	buf := make([]byte, len(json), len(json)+100)
	copy(buf, json)
	view := sj.PadWithReserve(buf)
	doc, err := new(ondemand.Parser).IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	field, err := doc.FindField("key")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := field.String(); err != nil || value != "value" {
		t.Fatalf("key = %q, %v", value, err)
	}
}
