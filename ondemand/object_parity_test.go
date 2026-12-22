package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_object_tests.cpp. C++ result
// wrappers and exceptions collapse to Go's (value, error) returns. Object
// positions (get_current_position/revert_position) are not part of the Go API.

func TestOnDemandObjectIssue1979Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
  "@avito-core/toggles:6.1.18": { "add_model_review_from": true }
 }`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, err := obj.FindFieldUnordered("@avito-core/toggles:6.1.18")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := field.Object(); err != nil {
		t.Fatal(err)
	}
}

func TestOnDemandObjectTestingToStringParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"\u0062\u0065\u0062\u0065": 2} }`))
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
		key, err := field.UnescapedKey()
		if err != nil || key != "bebe" {
			t.Fatalf("key = %q, %v", key, err)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("fields = %d, want 1", count)
	}
}

func TestOnDemandObjectIssue1977Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"1": 2} foo }`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	for {
		_, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}
	if doc.AtEnd() {
		t.Fatal("document at end after only the first object")
	}
}

//nolint:lll // Verbatim C++ JWK corpus.
const jwkJSON = `{
  "keys": [
    {
      "kid": "bbd2ac7c4c5eb8adc8eeffbc8f5a2dd6cf7545e4",
      "e": "AQAB",
      "alg": "RS256",
      "use": "sig",
      "n": "y930dtGTeMG52IPsKmMuEpPHLaxuYQlduZd6BqFVjc2-UFZR8fNqtnYzAjbXWJD_Tqxgdlj_MW4vogvX4sHwVpZONvdyeGoIyDQtis6iuGQhQamV85F_JbrEUnEw3QCO87Liz5UXG6BK2HRyPhDfMex1_tO0ROmySLFdCTS17D0wah71Ibpi0gI8LUi6kzVRjYDIC1oE-iK3Y9s88Bi4ZGYJxXAbnNwbwVkGOKCXja9k0jjBGRxZD-4KDuf493lFOOEGSLDA2Qp9rDqrURP12XYgvf_zJx_kSDipnr0gL6Vz2n3H4-XN4tA45zuzRkHoE7-XexPq-tv7kQ8pSjY2uQ",
      "kty": "RSA"
    },
    {
      "kty": "RSA",
      "n": "zMHxWuxztMKXdBhv3rImlUvW_yp6nO03cVXPyA0Vyq0-M7LfOJJIF-OdNoRGdsFPHVKCFoo6qGhR8rBCmMxA4fM-Ubk5qKuUqCN9eP3yZJq8Cw9tUrt_qh7uW-qfMr0upcyeSHhC_zW1lTGs5sowDorKN_jQ1Sfh9hfBxfc8T7dQAAgEqqMcE3u-2J701jyhJz0pvurCfziiB3buY6SGREhBQwNwpnQjt_lE2U4km8FS0woPzt0ccE3zsGL2qM-LWZbOm9aXquSnqNJLt3tGVvShnev-GiJ1XfQ3EWm0f4w0TX9fTOkxstl0vo_vW_FjGQ0D1pXSjqb7n-hAdXwc9w",
      "alg": "RS256",
      "kid": "85828c59284a69b54b27483e487c3bd46cd2a2b3",
      "e": "AQAB",
      "use": "sig"
    }
  ]
}`

func TestOnDemandObjectIssue1745Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(jwkJSON))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := doc.FindField("keys")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := keys.Array()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		obj, err := val.Object()
		if err != nil {
			t.Fatal(err)
		}
		ktyField, err := obj.FindFieldUnordered("kty")
		if err != nil {
			t.Fatal(err)
		}
		kty, err := ktyField.String()
		if err != nil {
			t.Fatal(err)
		}
		useField, err := obj.FindFieldUnordered("use")
		if err != nil {
			t.Fatal(err)
		}
		use, err := useField.String()
		if err != nil {
			t.Fatal(err)
		}
		if kty != "RSA" && use != "sig" {
			continue
		}
		algField, err := obj.FindFieldUnordered("alg")
		if err != nil {
			t.Fatal(err)
		}
		if alg, err := algField.String(); err != nil || alg != "RS256" {
			t.Fatalf("alg = %q, %v", alg, err)
		}
		if use != "sig" || kty != "RSA" {
			t.Fatalf("use/kty = %q/%q", use, kty)
		}
		nField, err := obj.FindFieldUnordered("n")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := nField.String(); err != nil || len(n) != 342 {
			t.Fatalf("n length = %d, %v", len(n), err)
		}
		eField, err := obj.FindFieldUnordered("e")
		if err != nil {
			t.Fatal(err)
		}
		if e, err := eField.String(); err != nil || e != "AQAB" {
			t.Fatalf("e = %q, %v", e, err)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("seen = %d, want 2", seen)
	}
}

func TestOnDemandObjectIssue1723Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
    "contents":
    {
      "bids":[ {"offset":"1", "price":"1.1", "size":"4.1"} ],
      "asks":[ {"offset":"1111", "price":"1.100", "size":"114.1"} ]
    }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	contents, err := doc.FindField("contents")
	if err != nil {
		t.Fatal(err)
	}
	content, err := contents.Object()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bids", "asks"} {
		arrField, err := content.FindFieldUnordered(name)
		if err != nil {
			t.Fatal(err)
		}
		arr, err := arrField.Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			aux, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			obj, err := aux.Object()
			if err != nil {
				t.Fatal(err)
			}
			offsetField, err := obj.FindFieldUnordered("offset")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := offsetField.Uint64InString(); err != nil {
				t.Fatal(err)
			}
			priceField, err := obj.FindFieldUnordered("price")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := priceField.Float64InString(); err != nil {
				t.Fatal(err)
			}
			sizeField, err := obj.FindFieldUnordered("size")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sizeField.Float64InString(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestOnDemandObjectMissingKeysParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[{"a":"a"},{}]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	counter := 0
	for {
		elem, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		_, err = elem.FindFieldUnordered("a")
		if counter == 0 {
			if err != nil {
				t.Fatalf("first element: %v", err)
			}
		} else if sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("second element error = %v, want no such field", err)
		}
		counter++
	}
	if counter != 2 {
		t.Fatalf("elements = %d, want 2", counter)
	}

	// Every element of the array misses this key.
	doc, err = new(ondemand.Parser).Iterate([]byte(`[{"a":"a"},{}]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		elem, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if _, err := elem.FindFieldUnordered("keynotfound"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("missing key error = %v", err)
		}
	}

	// An empty top-level object misses every key.
	doc, err = new(ondemand.Parser).Iterate([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindFieldUnordered("keynotfound"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("empty object missing key error = %v", err)
	}
}

func TestOnDemandObjectMissingKeyContinueParity(t *testing.T) {
	const input = `{"a":0, "b":1, "c":2}`
	doc, err := new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"a", "b", "c"} {
		field, err := doc.FindField(key)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := field.Int64(); err != nil || got != int64(i) {
			t.Fatalf("%s = %d, %v", key, got, err)
		}
	}

	// Start again, but omit a key.
	doc, err = new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if field, err := doc.FindField("a"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 0 {
		t.Fatalf("a = %d", got)
	}
	if field, err := doc.FindField("c"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 2 {
		t.Fatalf("c = %d", got)
	}

	// Start again, but request a missing key in the middle.
	doc, err = new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if field, err := obj.FindFieldUnordered("a"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 0 {
		t.Fatalf("a = %d", got)
	}
	if _, err := obj.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v", err)
	}
	if field, err := obj.FindFieldUnordered("c"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 2 {
		t.Fatalf("c = %d", got)
	}

	// Missing key first.
	doc, err = new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v", err)
	}
	if field, err := obj.FindFieldUnordered("a"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 0 {
		t.Fatalf("a = %d", got)
	}

	// Missing key twice, then a full circle makes earlier keys reachable again.
	doc, err = new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if field, err := obj.FindFieldUnordered("a"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 0 {
		t.Fatalf("a = %d", got)
	}
	if _, err := obj.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v", err)
	}
	if _, err := obj.FindFieldUnordered("z"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("z error = %v", err)
	}
	for _, tc := range []struct {
		key  string
		want int64
	}{{"a", 0}, {"b", 1}, {"b", 1}, {"a", 0}} {
		field, err := obj.FindFieldUnordered(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		if got, _ := field.Int64(); got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.key, got, tc.want)
		}
	}
	if _, err := obj.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v", err)
	}
	if field, err := obj.FindFieldUnordered("a"); err != nil {
		t.Fatal(err)
	} else if got, _ := field.Int64(); got != 0 {
		t.Fatalf("a = %d", got)
	}
}

func TestOnDemandObjectIterateParity(t *testing.T) {
	const json = `{ "a": 1, "b": 2, "c": 3 }`
	wantKeys := []string{"a", "b", "c"}
	wantValues := []uint64{1, 2, 3}

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		key, err := field.UnescapedKey()
		if err != nil || key != wantKeys[i] {
			t.Fatalf("key[%d] = %q, %v", i, key, err)
		}
		value, err := field.Value().Uint64()
		if err != nil || value != wantValues[i] {
			t.Fatalf("value[%d] = %d, %v", i, value, err)
		}
		i++
	}
	if i != len(wantKeys) {
		t.Fatalf("fields = %d, want %d", i, len(wantKeys))
	}

	// Reset the object itself and walk again.
	if err := obj.Reset(); err != nil {
		t.Fatal(err)
	}
	i = 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		key, _ := field.UnescapedKey()
		value, _ := field.Value().Uint64()
		if key != wantKeys[i] || value != wantValues[i] {
			t.Fatalf("reset[%d] = %q/%d", i, key, value)
		}
		i++
	}
	if i != len(wantKeys) {
		t.Fatalf("reset fields = %d, want %d", i, len(wantKeys))
	}
}

func TestOnDemandObjectDocumentRewindParity(t *testing.T) {
	const json = `{ "a": 1, "b": 2, "c": 3 }`
	wantKeys := []string{"a", "b", "c"}

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	for {
		_, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}

	// Rewind the document and walk again.
	if err := doc.Rewind(); err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		key, _ := field.UnescapedKey()
		if key != wantKeys[i] {
			t.Fatalf("rewound[%d] = %q", i, key)
		}
		i++
	}
	if i != len(wantKeys) {
		t.Fatalf("rewound fields = %d, want %d", i, len(wantKeys))
	}
}

func TestOnDemandObjectEmptyIterationParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := obj.Next(); err != nil || ok {
		t.Fatalf("empty object Next = %v, %v", ok, err)
	}
	if err := obj.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := obj.Next(); err != nil || ok {
		t.Fatalf("reset empty object Next = %v, %v", ok, err)
	}
}

func TestOnDemandObjectPartialChildrenParity(t *testing.T) {
	json := `
      {
        "scalar_ignore":       0,
        "empty_array_ignore":  [],
        "empty_object_ignore": {},
        "object_break":        { "x": 3, "y": 33 },
        "object_break_unused": { "x": 4, "y": 44 },
        "object_index":        { "x": 5, "y": 55 },
        "object_index_unused": { "x": 6, "y": 66 },
        "array_break":         [ 7, 77, 777 ],
        "array_break_unused":  [ 8, 88, 888 ],
        "quadruple_nested_break": { "a": [ { "b": [ 9, 99 ], "c": 999 }, 9999 ], "d": 99999 },
        "actual_value": 10
      }
    `
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{
		"scalar_ignore", "empty_array_ignore", "empty_object_ignore", "object_break",
		"object_break_unused", "object_index", "object_index_unused", "array_break",
		"array_break_unused", "quadruple_nested_break", "actual_value",
	}
	i := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatalf("field %d: %v", i, err)
		}
		if !ok {
			break
		}
		key, err := field.UnescapedKey()
		if err != nil || key != wantKeys[i] {
			t.Fatalf("key[%d] = %q, %v", i, key, err)
		}
		switch i {
		case 0, 1, 2:
			// Leave the value unconsumed.
		case 3:
			child, err := field.Value().Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Range(func(f ondemand.Field) bool {
				k, _ := f.UnescapedKey()
				if k != "x" {
					t.Fatalf("first child key = %q", k)
				}
				if x, err := f.Value().Uint64(); err != nil || x != 3 {
					t.Fatalf("x = %d, %v", x, err)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 4:
			child, err := field.Value().Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Range(func(f ondemand.Field) bool {
				if k, _ := f.UnescapedKey(); k != "x" {
					t.Fatalf("first child key = %q", k)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 5:
			if x, err := field.Value().FindField("x"); err != nil {
				t.Fatal(err)
			} else if n, _ := x.Uint64(); n != 5 {
				t.Fatalf("x = %d", n)
			}
		case 6:
			if _, err := field.Value().FindField("x"); err != nil {
				t.Fatal(err)
			}
		case 7:
			arr, err := field.Value().Array()
			if err != nil {
				t.Fatal(err)
			}
			v, ok, err := arr.Next()
			if err != nil || !ok {
				t.Fatalf("array Next = %v, %v", ok, err)
			}
			if x, err := v.Uint64(); err != nil || x != 7 {
				t.Fatalf("x = %d, %v", x, err)
			}
		case 8:
			arr, err := field.Value().Array()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok, err := arr.Next(); err != nil || !ok {
				t.Fatalf("array Next = %v, %v", ok, err)
			}
		case 9:
			o1, err := field.Value().Object()
			if err != nil {
				t.Fatal(err)
			}
			if err := o1.Range(func(f1 ondemand.Field) bool {
				a1, err := f1.Value().Array()
				if err != nil {
					t.Error(err)
					return false
				}
				v2, ok, err := a1.Next()
				if err != nil || !ok {
					t.Errorf("a1 Next = %v, %v", ok, err)
					return false
				}
				o2, err := v2.Object()
				if err != nil {
					t.Error(err)
					return false
				}
				if err := o2.Range(func(f2 ondemand.Field) bool {
					a2, err := f2.Value().Array()
					if err != nil {
						t.Error(err)
						return false
					}
					v3, ok, err := a2.Next()
					if err != nil || !ok {
						t.Errorf("a2 Next = %v, %v", ok, err)
						return false
					}
					if x, err := v3.Uint64(); err != nil || x != 9 {
						t.Errorf("deep value = %d, %v", x, err)
					}
					return false
				}); err != nil {
					t.Error(err)
				}
				return false
			}); err != nil {
				t.Fatal(err)
			}
		case 10:
			if v, err := field.Value().Uint64(); err != nil || v != 10 {
				t.Fatalf("actual_value = %d, %v", v, err)
			}
		}
		i++
	}
	if i != len(wantKeys) {
		t.Fatalf("fields = %d, want %d", i, len(wantKeys))
	}
}

func TestOnDemandObjectValueSearchUnescapedKeyParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"k\u0065y": 1}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	gotKey := false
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
			if v, err := field.Value().Int64(); err != nil || v != 1 {
				t.Fatalf("value = %d, %v", v, err)
			}
			gotKey = true
		}
	}
	if !gotKey {
		t.Fatal("unescaped key not found")
	}

	// Raw key stays escaped.
	doc, err = new(ondemand.Parser).Iterate([]byte(`{"k\u0065y": 1}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	gotKey = false
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if raw := field.EscapedKey(); raw == `k\u0065y` {
			if v, err := field.Value().Int64(); err != nil || v != 1 {
				t.Fatalf("raw value = %d, %v", v, err)
			}
			gotKey = true
		}
	}
	if !gotKey {
		t.Fatal("raw key not found")
	}
}

func TestOnDemandObjectIssue1480Parity(t *testing.T) {
	const json = `{ "name"  : "something", "version": "0.13.2", "version_major": 0}`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	majorField, err := obj.FindFieldUnordered("version_major")
	if err != nil {
		t.Fatal(err)
	}
	if major, err := majorField.Uint64(); err != nil || major != 0 {
		t.Fatalf("version_major = %d, %v", major, err)
	}
	versionField, err := obj.FindFieldUnordered("version")
	if err != nil {
		t.Fatal(err)
	}
	if version, err := versionField.String(); err != nil || version != "0.13.2" {
		t.Fatalf("version = %q, %v", version, err)
	}

	// A 512-byte key is longer than any field.
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.FindField(strings.Repeat(" ", 512)); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("big key error = %v", err)
	}

	// Iteration counts each key once.
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var versionCount, majorCount int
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
		switch key {
		case "version":
			versionCount++
		case "version_major":
			majorCount++
		}
	}
	if versionCount != 1 || majorCount != 1 {
		t.Fatalf("counts = %d/%d", versionCount, majorCount)
	}
}

func TestOnDemandObjectEmptyRewindConvolutedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` {} `))
	if err != nil {
		t.Fatal(err)
	}
	val := doc.Root()
	typ, err := val.Type()
	if err != nil || typ != ondemand.TypeObject {
		t.Fatalf("type = %v, %v", typ, err)
	}
	obj, err := val.Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := obj.CountFields(); err != nil || n != 0 {
		t.Fatalf("CountFields = %d, %v", n, err)
	}
}

func TestOnDemandObjectCountsParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` {} `))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := obj.CountFields(); err != nil || n != 0 {
		t.Fatalf("empty count = %d, %v", n, err)
	}

	doc, err = new(ondemand.Parser).Iterate(
		[]byte(` {"a":-55, "b":3.23, "c":100000000000000000000, "d":true, "e":null} `))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := obj.CountFields(); err != nil || n != 5 {
		t.Fatalf("basic count = %d, %v", n, err)
	}

	json := ` {
                      "first": {"a":1, "b":[1,2,3], "c":{}},
                      "second":[true, false, null, {"1":[4,5,6], "2":3.14}]
                    } `
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	root, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := root.CountFields(); err != nil || n != 2 {
		t.Fatalf("complex count = %d, %v", n, err)
	}
	firstField, err := root.FindField("first")
	if err != nil {
		t.Fatal(err)
	}
	first, err := firstField.Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := first.CountFields(); err != nil || n != 3 {
		t.Fatalf("first count = %d, %v", n, err)
	}
	cField, err := first.FindField("c")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cField.Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.CountFields(); err != nil || n != 0 {
		t.Fatalf("c count = %d, %v", n, err)
	}
	second, err := root.AtPointer("/second/3")
	if err != nil {
		t.Fatal(err)
	}
	secondObj, err := second.Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := secondObj.CountFields(); err != nil || n != 2 {
		t.Fatalf("second[3] count = %d, %v", n, err)
	}

	// Malformed objects report tape errors from counting.
	for _, bad := range []string{
		` {"a":5 "b":3} `, ` {"a":5, 3} `, ` {"a":5, "b": } `,
	} {
		doc, err := new(ondemand.Parser).Iterate([]byte(bad))
		if err != nil {
			t.Fatalf("%q: %v", bad, err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("%q: %v", bad, err)
		}
		if _, err := obj.CountFields(); sj.CodeOf(err) != sj.CodeTape {
			t.Fatalf("%q count error = %v", bad, err)
		}
	}

	// Incomplete object at the batch end.
	doc, err = new(ondemand.Parser).Iterate([]byte(` {"a":5, "b":3 `))
	if err != nil {
		t.Fatal(err)
	}
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.CountFields(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete count error = %v", err)
	}
}

func TestOnDemandObjectIssue1974Parity(t *testing.T) {
	// C++ reports the incomplete object from get_object(). The Go object
	// cursor is lazy, so the same error surfaces when the object is consumed.
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"key":111)`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.CountFields(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("CountFields error = %v", err)
	}
}

func TestOnDemandObjectTestStragerParity(t *testing.T) {
	process := func(t *testing.T, root ondemand.Object) (bool, uint64) {
		t.Helper()
		var myint uint64
		aField, err := root.FindFieldUnordered("a")
		if err == nil {
			myintField, err := aField.FindFieldUnordered("myint")
			if err == nil {
				if myint, err = myintField.Uint64(); err != nil {
					t.Fatalf("a.myint: %v", err)
				}
				if _, err := root.FindFieldUnordered("b"); err == nil {
					return false, 0
				}
				return true, myint
			}
		}
		bField, err := root.FindFieldUnordered("b")
		if err == nil {
			myintField, err := bField.FindFieldUnordered("myint")
			if err == nil {
				if myint, err = myintField.Uint64(); err != nil {
					t.Fatalf("b.myint: %v", err)
				}
				return true, myint
			}
		}
		return false, 0
	}

	cases := []struct {
		json   string
		wantOK bool
		want   uint64
	}{
		{`{ "a": { "myint": 42 } }`, true, 42},
		{`{ "b": { "myint": 42 } }`, true, 42},
		{`{ "b": { "myint": 42 }, "a": { "myint": 42 } }`, false, 0},
		{`{ "z": { "myint": 42 }, "y": { "myint": 42 } }`, false, 0},
	}
	for _, tc := range cases {
		doc, err := new(ondemand.Parser).Iterate([]byte(tc.json))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		ok, got := process(t, obj)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("%s: got (%v,%d), want (%v,%d)", tc.json, ok, got, tc.wantOK, tc.want)
		}
	}
}

func TestOnDemandObjectIssue1742Parity(t *testing.T) {
	json := ` {
  "code": 0,
  "method": "subscribe",
  "result": {
    "instrument_name": "DAI_USDC",
    "subscription": "trade.DAI_USDC",
    "channel": "trade",
    "data": [
      {
        "dataTime": 1635315736764,
        "d": 1928673075051012900,
        "s": "SELL",
        "p": 1.0004,
        "q": 0.01,
        "t": 1635315736763,
        "i": "DAI_USDC"
      }
    ]
  }
} `
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	result, err := doc.FindField("result")
	if err != nil {
		t.Fatal(err)
	}
	resultObj, err := result.Object()
	if err != nil {
		t.Fatal(err)
	}
	dataField, err := resultObj.FindField("data")
	if err != nil {
		t.Fatal(err)
	}
	data, err := dataField.Array()
	if err != nil {
		t.Fatal(err)
	}
	val, ok, err := data.Next()
	if err != nil || !ok {
		t.Fatalf("data Next = %v, %v", ok, err)
	}
	obj, err := val.Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := obj.CountFields(); err != nil || n != 7 {
		t.Fatalf("fields = %d, %v", n, err)
	}
}

func TestOnDemandObjectManualIteratorIncrementParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(` {"1":1, "2":2, "3":3} `))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	// Advance once before reading: not recommended usage, but should work.
	if _, _, err := obj.Next(); err != nil {
		t.Fatal(err)
	}
	field, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("second Next = %v, %v", ok, err)
	}
	key, err := field.UnescapedKey()
	if err != nil || key != "2" {
		t.Fatalf("key = %q, %v", key, err)
	}
}
