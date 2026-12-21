package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func TestTypeString(t *testing.T) {
	tests := []struct {
		typ  ondemand.Type
		want string
	}{
		{typ: ondemand.TypeNull, want: "null"},
		{typ: ondemand.TypeBool, want: "bool"},
		{typ: ondemand.TypeNumber, want: "number"},
		{typ: ondemand.TypeString, want: "string"},
		{typ: ondemand.TypeArray, want: "array"},
		{typ: ondemand.TypeObject, want: "object"},
		{typ: ondemand.TypeBigInt, want: "bigint"},
		{typ: ondemand.Type(200), want: "unknown"},
	}
	for _, tt := range tests {
		if got := tt.typ.String(); got != tt.want {
			t.Errorf("Type(%d).String() = %q, want %q", tt.typ, got, tt.want)
		}
	}
}

func TestZeroCoreValues(t *testing.T) {
	var doc ondemand.Document
	var val ondemand.Value
	var field ondemand.Field
	var object ondemand.Object
	var array ondemand.Array

	if root := doc.Root(); root.IsAlive() || root.IsScalar() {
		t.Fatal("zero Document root is active")
	}
	if _, err := doc.Type(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Document.Type error = %v", err)
	}
	if _, err := val.Type(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Value.Type error = %v", err)
	}
	if err := val.Rewind(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("zero Value.Rewind error = %v", err)
	}
	if field.Value().IsAlive() || field.RawToken() != nil || field.EscapedKey() != "" {
		t.Fatal("zero Field has active state")
	}
	if ondemand.RawString(nil).String() != "" {
		t.Fatal("zero RawString is not empty")
	}
	if object.Value().IsAlive() || array.Value().IsAlive() {
		t.Fatal("zero Object or Array has active state")
	}
}
