package ondemand_test

// Ports tests/ondemand/ondemand_tag_invoke_exception_tests.cpp.
//
// C++ has error codes and exceptions; Go has one error return. A tag_invoke
// that throws maps to an UnmarshalJSONValue that returns an error. The tests
// below keep the run-time behavior: error propagation, and which elements a
// container keeps when an element fails.

import (
	"errors"
	"io"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

var errOdTIENegative = errors.New("negative")

// odTIEThrowing mirrors throwing_type.
type odTIEThrowing struct{ X int64 }

func (v *odTIEThrowing) UnmarshalJSONValue(val ondemand.Value) error {
	x, err := val.Int64()
	if err != nil {
		return err
	}
	if x < 0 {
		return errOdTIENegative
	}
	v.X = x
	return nil
}

// odTIELarge partially fills itself before failing, so a failed element left
// in a container would be visible.
type odTIELarge struct {
	X       int64
	Name    string
	Padding string
}

func (v *odTIELarge) UnmarshalJSONValue(val ondemand.Value) error {
	v.Name = "partial"
	x, err := val.Int64()
	if err != nil {
		return err
	}
	v.X = x
	if x < 0 {
		return errOdTIENegative
	}
	v.Name = "complete"
	return nil
}

func TestOnDemandTagInvokeExceptionErrorCodeParity(t *testing.T) {
	t.Run("string container", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": ["x", "y", 1, "z"]}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		if err := ondemand.Decode(field, &out); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("error=%v", err)
		}
		// C++ keeps the two strings decoded before the failure.
		if len(out) != 2 || out[0] != "x" || out[1] != "y" {
			t.Errorf("out=%v, want the C++ partial result [x y]", out)
		}
	})

	t.Run("large container", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": [1, 2, "x", 4]}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out []odTIELarge
		if err := ondemand.Decode(field, &out); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("error=%v", err)
		}
		// C++ keeps the completed elements [1, 2] and the second one is
		// "complete".
		if len(out) != 2 || out[0].X != 1 || out[1].X != 2 || out[1].Name != "complete" {
			t.Errorf("out=%+v, want the C++ partial result", out)
		}
	})
}

func TestOnDemandTagInvokeExceptionPropagationParity(t *testing.T) {
	t.Run("through value", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": -1}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ondemand.Get[odTIEThrowing](field); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
	})

	t.Run("through document", func(t *testing.T) {
		if _, err := ondemand.From[odTIEThrowing]([]byte("-1")); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
		var target odTIEThrowing
		if err := ondemand.Unmarshal([]byte("-1"), &target); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("target error=%v", err)
		}
	})

	t.Run("through document reference", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateMany([]byte("-1 -1"))
		count := 0
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ondemand.Get[odTIEThrowing](
				doc.Root(),
			); !errors.Is(
				err,
				errOdTIENegative,
			) {
				t.Fatalf("count=%d error=%v", count, err)
			}
			count++
		}
		if count != 2 {
			t.Fatalf("count=%d, want 2", count)
		}
	})

	t.Run("through container", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": [1, 2, -1, 4]}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out []odTIEThrowing
		if err := ondemand.Decode(field, &out); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
		// C++ keeps the two elements decoded before the throw.
		if len(out) != 2 || out[0].X != 1 || out[1].X != 2 {
			t.Errorf("out=%+v, want the C++ partial result", out)
		}
	})

	t.Run("through map", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": {"x": 1, "y": -1, "z": 3}}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]odTIEThrowing
		if err := ondemand.Decode(field, &out); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
		// C++ keeps the entry decoded before the throw.
		if len(out) != 1 || out["x"].X != 1 {
			t.Errorf("out=%+v, want the C++ partial result", out)
		}
	})

	t.Run("through unique ptr", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": -1}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out *odTIEThrowing
		if err := ondemand.Decode(field, &out); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
		if out != nil {
			t.Fatalf("out=%v, want nil", out)
		}
	})
}

type odTIEHolder struct {
	ID int64         `json:"id"`
	T  odTIEThrowing `json:"t"`
}

type odTIEOuter struct {
	ID    int64       `json:"id"`
	Inner odTIEHolder `json:"inner"`
}

type odTIETree struct {
	V        int64       `json:"v"`
	Children []odTIETree `json:"children"`
}

type odTIENode struct {
	V    int64      `json:"v"`
	Next *odTIENode `json:"next"`
}

func TestOnDemandTagInvokeExceptionReflectedStructParity(t *testing.T) {
	t.Run("holder", func(t *testing.T) {
		if _, err := ondemand.From[odTIEHolder](
			[]byte(`{"id": 7, "t": -1}`),
		); !errors.Is(
			err,
			errOdTIENegative,
		) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("nested outer", func(t *testing.T) {
		if _, err := ondemand.From[odTIEOuter](
			[]byte(`{"id": 1, "inner": {"id": 7, "t": -1}}`),
		); !errors.Is(
			err,
			errOdTIENegative,
		) {
			t.Fatalf("error=%v", err)
		}
		got, err := ondemand.From[odTIEOuter]([]byte(`{"id": 1, "inner": {"id": 7, "t": 5}}`))
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != 1 || got.Inner.ID != 7 || got.Inner.T.X != 5 {
			t.Fatalf("outer=%+v", got)
		}
	})
	t.Run("container of holder", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate(
			[]byte(`{"a": [{"id": 1, "t": 1}, {"id": 2, "t": -1}, {"id": 3, "t": 3}]}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out []odTIEHolder
		if err := ondemand.Decode(field, &out); !errors.Is(err, errOdTIENegative) {
			t.Fatalf("error=%v", err)
		}
		// C++ keeps the first element.
		if len(out) != 1 || out[0].ID != 1 {
			t.Errorf("out=%+v, want the C++ partial result", out)
		}
	})
	t.Run("recursive tree", func(t *testing.T) {
		tree, err := ondemand.From[odTIETree](
			[]byte(`{"v": 1, "children": [{"v": 2, "children": []}]}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		if tree.V != 1 || len(tree.Children) != 1 || tree.Children[0].V != 2 ||
			len(tree.Children[0].Children) != 0 {
			t.Fatalf("tree=%+v", tree)
		}
	})
	t.Run("recursive node", func(t *testing.T) {
		node, err := ondemand.From[odTIENode]([]byte(`{"v": 1, "next": {"v": 2}}`))
		if err != nil {
			t.Fatal(err)
		}
		if node.V != 1 || node.Next == nil || node.Next.V != 2 {
			t.Fatalf("node=%+v", node)
		}
	})
}

func TestOnDemandTagInvokeExceptionNoThrowOnValidInputParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": [1, 2, 3], "b": 4}`))
	if err != nil {
		t.Fatal(err)
	}
	aField, err := doc.Root().FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	a, err := ondemand.Get[[]odTIEThrowing](aField)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 3 || a[2].X != 3 {
		t.Fatalf("a=%+v", a)
	}
	bField, err := doc.Root().FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ondemand.Get[odTIEThrowing](bField)
	if err != nil {
		t.Fatal(err)
	}
	if b.X != 4 {
		t.Fatalf("b=%+v", b)
	}
}

func TestOnDemandTagInvokeExceptionCompileTimeNoexceptParity(t *testing.T) {
	// The C++ file is mostly static_asserts over noexcept: get<T>() is
	// noexcept when the tag_invoke is, containers of allocating types are
	// noexcept(false), and reflected structs are noexcept(false). Go has no
	// noexcept and no compile-time exception specification, so there is no
	// runtime behavior to port.
	t.Skip("noexcept static assertions are C++-only")
}
