package builder

import (
	"math"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file ports the parts of tests/builder/builder_string_builder_tests.cpp
// that have a Go equivalent. The C++ test drives simdjson::builder::string_builder;
// in Go the same API is Builder. Cases that need C++ move semantics, concepts,
// template key APIs, allocator replacement, or the NaN/Inf extension are not
// reproducible and are recorded in the parity audit instead.

// allUTF8Codepoints returns the UTF-8 encoding of every Unicode scalar value,
// like get_utf8_codepoints in the C++ test. Surrogates are skipped.
func allUTF8Codepoints() string {
	var out strings.Builder
	out.Grow(1 << 22)
	for cp := rune(0); cp <= 0x10FFFF; cp++ {
		if cp >= 0xD800 && cp <= 0xDFFF {
			continue
		}
		out.WriteRune(cp)
	}
	return out.String()
}

// TestStringBuilderCPPAllCodepoints ports allchar_test. The C++ test calls
// string_builder::validate_unicode(); the Go builder has no such method, so
// the produced JSON is checked with the public UTF-8 validator instead.
func TestStringBuilderCPPAllCodepoints(t *testing.T) {
	all := allUTF8Codepoints()
	var b Builder
	b.StartObject()
	b.Key("input")
	b.AppendString(all)
	b.EndObject()
	out, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if !sj.ValidateUTF8(out) {
		t.Fatal("built JSON with all code points is not valid UTF-8")
	}

	var dp dom.Parser
	el, err := dp.Parse(out)
	if err != nil {
		t.Fatalf("DOM parse: %v", err)
	}
	child, err := el.Get("input")
	if err != nil {
		t.Fatalf("DOM get input: %v", err)
	}
	recovered, err := child.String()
	if err != nil {
		t.Fatalf("DOM string: %v", err)
	}
	if recovered != all {
		t.Fatalf("DOM recovered %d bytes, want %d", len(recovered), len(all))
	}

	var op ondemand.Parser
	doc, err := op.Iterate(out)
	if err != nil {
		t.Fatalf("On-Demand iterate: %v", err)
	}
	value, err := doc.FindField("input")
	if err != nil {
		t.Fatalf("On-Demand find input: %v", err)
	}
	recovered, err = value.String()
	if err != nil {
		t.Fatalf("On-Demand string: %v", err)
	}
	if recovered != all {
		t.Fatalf("On-Demand recovered %d bytes, want %d", len(recovered), len(all))
	}
}

// TestStringBuilderCPPBadUTF8 ports bad_utf8_test: an invalid byte is written
// as-is, so the result must fail UTF-8 validation.
func TestStringBuilderCPPBadUTF8(t *testing.T) {
	var b Builder
	b.StartObject()
	b.Key("input")
	b.AppendString("\xff")
	b.EndObject()
	out, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if sj.ValidateUTF8(out) {
		t.Fatalf("ValidateUTF8(%q) = true, want false", out)
	}
}

// TestStringBuilderCPPNanInfAsNull ports nan_inf_as_null. The Go builder has
// no NaN/Inf extension: it writes non-finite floats as null, like the C++
// build without SIMDJSON_ENABLE_NAN_INF.
func TestStringBuilderCPPNanInfAsNull(t *testing.T) {
	var b Builder
	b.StartArray()
	b.AppendFloat64(1.5)
	b.AppendFloat64(math.NaN())
	b.AppendFloat64(math.Inf(1))
	b.AppendFloat64(math.Inf(-1))
	b.AppendFloat32(float32(math.NaN()))
	b.AppendFloat32(float32(math.Inf(-1)))
	b.EndArray()
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	const want = "[1.5,null,null,null,null,null]"
	if got != want {
		t.Fatalf("nan/inf array = %q, want %q", got, want)
	}
	var p dom.Parser
	if _, err := p.Parse([]byte(got)); err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
}

// TestStringBuilderCPPEmptyInputs ports empty_inputs: empty raw appends are
// no-ops, while an empty string value still writes its quotes. The C++ test
// ends with escape_and_append(empty), which writes nothing; Go has no public
// unquoted escape API, so that step is omitted.
func TestStringBuilderCPPEmptyInputs(t *testing.T) {
	var b Builder
	b.AppendRaw(nil)
	b.AppendRaw([]byte{})
	b.AppendString("")
	b.AppendRaw([]byte("x"))
	b.AppendRaw(nil)
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	if want := `""x`; got != want {
		t.Fatalf("empty inputs = %q, want %q", got, want)
	}
}
