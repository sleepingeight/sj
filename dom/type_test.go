package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj/dom"
)

func TestTypeString(t *testing.T) {
	tests := []struct {
		typ  dom.Type
		want string
	}{
		{typ: dom.TypeNull, want: "null"},
		{typ: dom.TypeBool, want: "bool"},
		{typ: dom.TypeNumber, want: "number"},
		{typ: dom.TypeString, want: "string"},
		{typ: dom.TypeArray, want: "array"},
		{typ: dom.TypeObject, want: "object"},
		{typ: dom.TypeBigInt, want: "bigint"},
		{typ: dom.Type(200), want: "unknown"},
	}
	for _, tt := range tests {
		if got := tt.typ.String(); got != tt.want {
			t.Errorf("Type(%d).String() = %q, want %q", tt.typ, got, tt.want)
		}
	}
}

func TestZeroCoreValues(t *testing.T) {
	var element dom.Element
	var object dom.Object
	var array dom.Array

	sameElement := element
	if !element.Equal(sameElement) || element.Less(sameElement) {
		t.Fatal("zero Element ordering is not reflexive and strict")
	}
	if !object.Element().Equal(element) {
		t.Fatal("zero Object should convert to zero Element")
	}
	if !array.Element().Equal(element) {
		t.Fatal("zero Array should convert to zero Element")
	}
}
