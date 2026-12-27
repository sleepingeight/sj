package structfields

import (
	"fmt"
	"reflect"
	"testing"
)

func TestHasOption(t *testing.T) {
	tests := []struct {
		opts string
		name string
		want bool
	}{
		{"", "string", false},
		{"string", "string", true},
		{"omitempty,string", "string", true},
		{"ostring", "string", false},
		{"string,omitempty", "omitempty", true},
		{"omitempty", "string", false},
		{"", "", false},
	}
	for _, tt := range tests {
		if got := hasOption(tt.opts, tt.name); got != tt.want {
			t.Errorf("hasOption(%q, %q) = %v, want %v", tt.opts, tt.name, got, tt.want)
		}
	}
}

func TestIsQuotedType(t *testing.T) {
	tests := []struct {
		name string
		typ  reflect.Type
		want bool
	}{
		{"bool", reflect.TypeFor[bool](), true},
		{"string", reflect.TypeFor[string](), true},
		{"int", reflect.TypeFor[int](), true},
		{"int64", reflect.TypeFor[int64](), true},
		{"uint", reflect.TypeFor[uint](), true},
		{"float64", reflect.TypeFor[float64](), true},
		{"pointer to int", reflect.TypeFor[*int](), true},
		{"pointer to string", reflect.TypeFor[*string](), true},
		{"double pointer", reflect.TypeFor[**int](), false},
		{"named string", reflect.TypeFor[textAlias](), true},
		{"struct", reflect.TypeFor[struct{ A int }](), false},
		{"slice", reflect.TypeFor[[]int](), false},
		{"map", reflect.TypeFor[map[string]int](), false},
		{"interface", reflect.TypeFor[any](), false},
	}
	for _, tt := range tests {
		if got := isQuotedType(tt.typ); got != tt.want {
			t.Errorf("isQuotedType(%s) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

type textAlias string

type collectInner struct {
	E string `json:"e"`
	X int    `json:"x,omitempty"`
	Z int    `json:"z,omitzero"`
	W int    `json:"w,omitempty,omitzero"`
}

type collectOuter struct {
	collectInner
	A      int    `json:"a"`
	B      string `json:"-"`
	C      int    `json:"c,string"`
	Hidden int    `json:"-"`
	NoTag  bool
}

func TestCollectFields(t *testing.T) {
	fields := Collect(reflect.TypeFor[collectOuter]())
	type want struct {
		name      string
		index     []int
		tagged    bool
		omitEmpty bool
		omitZero  bool
		quoted    bool
	}
	var got []want
	for _, f := range fields {
		got = append(got, want{
			name:      f.Name,
			index:     f.Index,
			tagged:    f.tagged,
			omitEmpty: f.OmitEmpty,
			omitZero:  f.OmitZero,
			quoted:    f.Quoted,
		})
	}
	// Index order: embedded fields (index [0,i]) come first.
	expect := []want{
		{"e", []int{0, 0}, true, false, false, false},
		{"x", []int{0, 1}, true, true, false, false},
		{"z", []int{0, 2}, true, false, true, false},
		{"w", []int{0, 3}, true, true, true, false},
		{"a", []int{1}, true, false, false, false},
		{"c", []int{3}, true, false, false, true},
		{"NoTag", []int{5}, false, false, false, false},
	}
	if !reflect.DeepEqual(got, expect) {
		t.Errorf("Collect fields =\n%v\nwant\n%v", got, expect)
	}
}

type caseOuter struct {
	A string `json:"a,case:strict"`
	B string `json:"b,omitempty,case:strict"`
	C string `json:"c"`
	D string `json:"d,case:ignore"`
}

func TestCollectCaseStrict(t *testing.T) {
	fields := Collect(reflect.TypeFor[caseOuter]())
	var got []string
	for _, f := range fields {
		got = append(got, fmt.Sprintf("%s:%v", f.Name, f.CaseStrict))
	}
	want := []string{"a:true", "b:true", "c:false", "d:false"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Collect CaseStrict flags = %v, want %v", got, want)
	}
}

func TestCollectDropsAmbiguous(t *testing.T) {
	// StructOf keeps the deliberate duplicate json tag out of go vet.
	inner := reflect.StructOf([]reflect.StructField{
		{Name: "Dup", Type: reflect.TypeFor[int](), Tag: `json:"dup"`},
	})
	ambig := reflect.StructOf([]reflect.StructField{
		{Name: "AmbigA", Type: inner, Anonymous: true},
		{Name: "AmbigB", Type: inner, Anonymous: true},
		{Name: "Keep", Type: reflect.TypeFor[int](), Tag: `json:"keep"`},
	})
	fields := Collect(ambig)
	if len(fields) != 1 || fields[0].Name != "keep" {
		t.Fatalf("ambiguous embedded fields survived: %+v", fields)
	}
}

type shadowed struct {
	collectInner
	E string `json:"e"` // the shallow field takes precedence over promoted collectInner.E
}

func TestCollectShallowDominates(t *testing.T) {
	fields := Collect(reflect.TypeFor[shadowed]())
	var e []Field
	for _, f := range fields {
		if f.Name == "e" {
			e = append(e, f)
		}
	}
	if len(e) != 1 || !reflect.DeepEqual(e[0].Index, []int{1}) {
		t.Fatalf("shadowed field resolution = %+v, want the shallow field at [1]", e)
	}
}
