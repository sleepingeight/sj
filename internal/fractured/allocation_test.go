package fractured_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/fractured"
)

var _formattedSink []byte

func TestAppendFormatPreallocatedScalarAllocations(t *testing.T) {
	v, err := parseTestValue(`"hello world"`)
	if err != nil {
		t.Fatal(err)
	}
	opts := fractured.DefaultOptions()
	dst := make([]byte, 0, 128)

	allocs := testing.AllocsPerRun(100, func() {
		_formattedSink = fractured.AppendFormat(dst[:0], v, opts)
	})
	if allocs != 0 {
		t.Fatalf("AppendFormat scalar allocations = %.2f, want 0", allocs)
	}
	if got, want := string(_formattedSink), `"hello world"`; got != want {
		t.Fatalf("AppendFormat = %q, want %q", got, want)
	}
}

func TestAppendFormatReusesDestination(t *testing.T) {
	v, err := parseTestValue(`{"a": 1}`)
	if err != nil {
		t.Fatal(err)
	}
	opts := fractured.DefaultOptions()
	dst := make([]byte, 0, 256)
	dst = append(dst, "prefix:"...)
	start := &dst[:1][0]

	out := fractured.AppendFormat(dst, v, opts)
	if &out[:1][0] != start {
		t.Fatal("AppendFormat reallocated a sufficiently sized destination")
	}
	if got, want := string(out), `prefix:{"a": 1}`; got != want {
		t.Fatalf("AppendFormat = %q, want %q", got, want)
	}
	if string(dst) != "prefix:" {
		t.Fatalf("AppendFormat modified input prefix: %q", dst)
	}
}

func TestAppendFormatContainerAllocations(t *testing.T) {
	cases := []struct {
		name  string
		input string
		max   float64
	}{
		{name: "inline array", input: `[1, 2, 3]`, max: 3},
		{name: "object", input: `{"a": 1, "b": "hello"}`, max: 2},
		{
			name: "table",
			input: `[{"id": 1, "name": "Alice", "active": true},` +
				`{"id": 2, "name": "Bob", "active": false},` +
				`{"id": 3, "name": "Carol", "active": true},` +
				`{"id": 4, "name": "Dan", "active": false}]`,
			max: 40,
		},
	}
	opts := fractured.DefaultOptions()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := parseTestValue(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			dst := make([]byte, 0, 4096)
			allocs := testing.AllocsPerRun(100, func() {
				_formattedSink = fractured.AppendFormat(dst[:0], v, opts)
			})
			if allocs > tc.max {
				t.Fatalf("AppendFormat allocations = %.2f, want <= %.0f", allocs, tc.max)
			}
		})
	}
}
