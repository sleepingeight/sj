package ondemand

import (
	"runtime"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

type canonicalTestIngredient struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"`
}

func decodeCanonicalTest(t *testing.T, data string) []canonicalTestIngredient {
	t.Helper()
	padded := sj.Pad(data)
	var parser Parser
	var doc Document
	if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatalf("IterateIntoPadded(%q): %v", data, err)
	}
	var out []canonicalTestIngredient
	if err := Decode(doc.Root(), &out); err != nil {
		t.Fatalf("Decode(%q): %v", data, err)
	}
	return out
}

func TestDecodeDirectCanonicalStringOwnership(t *testing.T) {
	data := `[{"name":"ingredient number 0","amount":1.5,"unit":"grams"},` +
		`{"name":"ingredient number 1","amount":25.25,"unit":"g"}]`
	padded := sj.Pad(data)
	var parser Parser
	var doc Document
	if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatal(err)
	}
	var out []canonicalTestIngredient
	if err := Decode(doc.Root(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Name != "ingredient number 0" || out[0].Amount != 1.5 ||
		out[0].Unit != "grams" ||
		out[1].Name != "ingredient number 1" ||
		out[1].Amount != 25.25 ||
		out[1].Unit != "g" {
		t.Fatalf("out=%+v", out)
	}
	// Owned strings must survive input mutation, GC, and parser reuse.
	first := out[0]
	for i := range padded {
		padded[i] = 'x'
	}
	runtime.GC()
	if first.Name != "ingredient number 0" || first.Unit != "grams" {
		t.Fatalf("decoded strings aliased input: %+v", first)
	}
	if _, err := parser.IterateIntoPadded(
		&doc,
		sj.Pad(`[{"name":"other","amount":-0.75,"unit":"kg"}]`),
	); err != nil {
		t.Fatal(err)
	}
	var second []canonicalTestIngredient
	if err := Decode(doc.Root(), &second); err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].Name != "other" || second[0].Amount != -0.75 ||
		second[0].Unit != "kg" {
		t.Fatalf("second=%+v", second)
	}
	if first.Name != "ingredient number 0" || first.Unit != "grams" {
		t.Fatalf("decoded strings changed after parser reuse: %+v", first)
	}
}

func TestDecodeDirectCanonicalFallbackParity(t *testing.T) {
	longName := strings.Repeat("n", 40)
	cases := []struct {
		name string
		data string
		want []canonicalTestIngredient
	}{
		{
			"reordered",
			`[{"unit":"g","amount":12.5,"name":"x"}]`,
			[]canonicalTestIngredient{{Name: "x", Amount: 12.5, Unit: "g"}},
		},
		{
			"escaped",
			`[{"name":"a\nb","amount":-2.25,"unit":"kg"}]`,
			[]canonicalTestIngredient{{Name: "a\nb", Amount: -2.25, Unit: "kg"}},
		},
		{
			"long",
			`[{"name":"` + longName + `","amount":0.5,"unit":"mg"}]`,
			[]canonicalTestIngredient{{Name: longName, Amount: 0.5, Unit: "mg"}},
		},
		{
			"whitespace",
			`[ { "name" : "x" , "amount" : 12.5 , "unit" : "g" } ]`,
			[]canonicalTestIngredient{{Name: "x", Amount: 12.5, Unit: "g"}},
		},
		{
			"integer_float",
			`[{"name":"x","amount":12,"unit":"g"}]`,
			[]canonicalTestIngredient{{Name: "x", Amount: 12, Unit: "g"}},
		},
		{
			"extra_field",
			`[{"name":"x","amount":1.5,"unit":"g","extra":1}]`,
			[]canonicalTestIngredient{{Name: "x", Amount: 1.5, Unit: "g"}},
		},
		{
			"leading_extra",
			`[{"extra":1,"name":"x","amount":1.5,"unit":"g"}]`,
			[]canonicalTestIngredient{{Name: "x", Amount: 1.5, Unit: "g"}},
		},
		{
			"duplicate_key",
			`[{"name":"x","amount":1.5,"unit":"g","name":"y"}]`,
			[]canonicalTestIngredient{{Name: "y", Amount: 1.5, Unit: "g"}},
		},
		{"nulls", `[{"name":null,"amount":null,"unit":null}]`, []canonicalTestIngredient{{}}},
	}
	for _, tc := range cases {
		got := decodeCanonicalTest(t, tc.data)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: len=%d want %d", tc.name, len(got), len(tc.want))
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: got %+v want %+v", tc.name, got[i], tc.want[i])
			}
		}
	}
	bad := []string{
		`[{"name":"x","amount":01.5,"unit":"g"}]`,
		`[{"name":"x","amount":1.5,"unit":"g"}`,
		`[{"name":"x","amount":1.5,"unit":"g"}, 1]`,
	}
	for _, in := range bad {
		padded := sj.Pad(in)
		var parser Parser
		var doc Document
		if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
			continue
		}
		var out []canonicalTestIngredient
		if err := Decode(doc.Root(), &out); err == nil {
			t.Fatalf("Decode(%q) unexpectedly succeeded: %+v", in, out)
		}
	}
}

func TestDecodeDirectCanonicalTypedNilAndCache(t *testing.T) {
	padded := sj.Pad(`[{"name":"a","amount":1.5,"unit":"g"}]`)
	var parser Parser
	var doc Document
	if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatal(err)
	}
	var out []canonicalTestIngredient
	if err := Decode(doc.Root(), &out); err != nil {
		t.Fatal(err)
	}
	var nilOut *[]canonicalTestIngredient
	if err := Decode(doc.Root(), nilOut); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("typed nil err=%v want incorrect type", err)
	}
	for range 17 {
		var many []canonicalTestIngredient
		var sb strings.Builder
		sb.WriteByte('[')
		for j := range 17 {
			if j > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(`{"name":"n","amount":2.5,"unit":"u"}`)
		}
		sb.WriteByte(']')
		if _, err := parser.IterateIntoPadded(&doc, sj.Pad(sb.String())); err != nil {
			t.Fatal(err)
		}
		if err := Decode(doc.Root(), &many); err != nil {
			t.Fatal(err)
		}
		if len(many) != 17 || many[16].Name != "n" || many[16].Amount != 2.5 ||
			many[16].Unit != "u" {
			t.Fatalf("many=%+v", many)
		}
	}
}
