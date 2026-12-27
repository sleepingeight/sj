package encode

import (
	"encoding"
	encodingjson "encoding/json"
	"strconv"
	"testing"
)

var (
	_ encoding.TextMarshaler = textKey(0)
	_ encoding.TextMarshaler = pairKey{}
)

// textKey is an integer map key. Its text form is not its decimal value.
type textKey int

func (k textKey) MarshalText() ([]byte, error) {
	return []byte("t" + strconv.Itoa(int(k))), nil
}

// pairKey is a struct map key. It marshals through TextMarshaler.
type pairKey struct{ A, B int }

func (k pairKey) MarshalText() ([]byte, error) {
	return []byte(strconv.Itoa(k.A) + "-" + strconv.Itoa(k.B)), nil
}

// namedKey is a string kind map key without hooks.
type namedKey string

// plainPairKey is a struct map key without a text form.
type plainPairKey struct{ A int }

func TestMarshalMapKeyOrder(t *testing.T) {
	check := func(name string, v any, want string) {
		t.Helper()
		got, err := Marshal(v)
		if err != nil {
			t.Fatalf("%s: Marshal: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("%s: Marshal = %s, want %s", name, got, want)
		}
	}
	check("string keys", map[string]int{"b": 1, "a": 2, "c": 3, "aa": 4},
		`{"a":2,"aa":4,"b":1,"c":3}`)
	check("int keys sort by text", map[int]int{10: 1, 2: 2, -3: 3, 0: 4, 100: 5},
		`{"-3":3,"0":4,"10":1,"100":5,"2":2}`)
	check("uint keys sort by text", map[uint]string{10: "x", 2: "y", 0: "z"},
		`{"0":"z","10":"x","2":"y"}`)
	check("text keys", map[textKey]int{10: 1, 2: 2, 0: 3}, `{"t0":3,"t10":1,"t2":2}`)
	check("struct text keys", map[pairKey]int{{1, 2}: 1, {0, 9}: 2}, `{"0-9":2,"1-2":1}`)
	check("named string key uses string value", map[namedKey]int{"b": 1, "a": 2},
		`{"a":2,"b":1}`)
	check("one entry", map[string]int{"only": 1}, `{"only":1}`)
	check("nested maps", map[string]any{
		"b": map[string]any{"z": 1, "y": []any{2, 1}},
		"a": map[string]int{"q": 1, "p": 2},
	}, `{"a":{"p":2,"q":1},"b":{"y":[2,1],"z":1}}`)
	check("escape key", map[string]int{"a\"b": 1, "a\nb": 2},
		`{"a\nb":2,"a\"b":1}`)
	big := make(map[string]int, 64)
	for i := range 64 {
		big["k"+strconv.Itoa(i)] = i
	}
	out, err := Marshal(big)
	if err != nil {
		t.Fatalf("big map: Marshal: %v", err)
	}
	want := `{"k0":0,"k1":1,"k10":10,"k11":11,"k12":12,"k13":13,"k14":14,` +
		`"k15":15,"k16":16,"k17":17,"k18":18,"k19":19,"k2":2,"k20":20,` +
		`"k21":21,"k22":22,"k23":23,"k24":24,"k25":25,"k26":26,"k27":27,` +
		`"k28":28,"k29":29,"k3":3,"k30":30,"k31":31,"k32":32,"k33":33,` +
		`"k34":34,"k35":35,"k36":36,"k37":37,"k38":38,"k39":39,"k4":4,` +
		`"k40":40,"k41":41,"k42":42,"k43":43,"k44":44,"k45":45,"k46":46,` +
		`"k47":47,"k48":48,"k49":49,"k5":5,"k50":50,"k51":51,"k52":52,` +
		`"k53":53,"k54":54,"k55":55,"k56":56,"k57":57,"k58":58,"k59":59,` +
		`"k6":6,"k60":60,"k61":61,"k62":62,"k63":63,"k7":7,"k8":8,"k9":9}`
	if string(out) != want {
		t.Fatalf("big map: Marshal = %s, want %s", out, want)
	}
	if _, err := Marshal(map[plainPairKey]int{{1}: 1}); err == nil {
		t.Fatal("struct-keyed map: Marshal succeeded, want error")
	}
}

// TestMarshalMapKeyOrderPackedPaths checks the packed prefix sort and the
// full-key tie fix for maps of many sizes. The cases include keys that share
// long prefixes and maps larger than a 16-bit entry index.
func TestMarshalMapKeyOrderPackedPaths(t *testing.T) {
	check := func(name string, m map[string]int) {
		t.Helper()
		got, err := Marshal(m)
		if err != nil {
			t.Fatalf("%s: Marshal: %v", name, err)
		}
		want, err := encodingjson.Marshal(m)
		if err != nil {
			t.Fatalf("%s: encoding/json.Marshal: %v", name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s: Marshal mismatch, got %.120s want %.120s", name, got, want)
		}
	}
	shared := make(map[string]int, 40)
	for i := range 40 {
		shared["prefix_"+strconv.Itoa(i)] = i
	}
	check("shared six-byte prefix", shared)
	twoByte := make(map[string]int, 400)
	for i := range 400 {
		twoByte["ab"+strconv.Itoa(i)] = i
	}
	check("shared two-byte prefix", twoByte)
	huge := make(map[string]int, 70000)
	for i := range 70000 {
		huge["k"+strconv.Itoa(i)] = i
	}
	check("over 16-bit index", huge)
}

// TestMarshalMapKeyOrderLargeNested checks that both key orders stay correct
// when a map has more keys than the on-stack scratch. The nested map has the
// same shape.
func TestMarshalMapKeyOrderLargeNested(t *testing.T) {
	inner := make(map[string]any, 100)
	typedInner := make(map[string]int, 100)
	for i := range 100 {
		k := "inner_key_" + strconv.Itoa(i)
		inner[k] = i
		typedInner[k] = i
	}
	outer := make(map[string]any, 100)
	typedOuter := make(map[string]map[string]int, 100)
	for i := range 100 {
		outer["outer_key_"+strconv.Itoa(i)] = i
		typedOuter["outer_key_"+strconv.Itoa(i)] = typedInner
	}
	outer["outer_key_0"] = inner
	cases := []struct {
		name string
		v    any
	}{
		{"any", outer},
		{"typed", typedOuter},
	}
	for _, tc := range cases {
		got, err := Marshal(tc.v)
		if err != nil {
			t.Fatalf("%s: Marshal: %v", tc.name, err)
		}
		want, err := encodingjson.Marshal(tc.v)
		if err != nil {
			t.Fatalf("%s: encoding/json.Marshal: %v", tc.name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s: Marshal mismatch, got %.120s want %.120s",
				tc.name, got, want)
		}
		for range 10 {
			again, err := Marshal(tc.v)
			if err != nil {
				t.Fatalf("%s: Marshal again: %v", tc.name, err)
			}
			if string(again) != string(got) {
				t.Fatalf("%s: Marshal not deterministic", tc.name)
			}
		}
	}
}

// TestMarshalMapDeterministic checks that repeated calls that encode the same
// map produce identical bytes. The cases include maps that reuse the map order
// scratch.
func TestMarshalMapDeterministic(t *testing.T) {
	anyMap := make(map[string]any, 16)
	intMap := make(map[int]string, 16)
	for i := range 16 {
		anyMap["k"+strconv.Itoa(i)] = i
		intMap[i] = strconv.Itoa(i)
	}
	wantAny, err := Marshal(anyMap)
	if err != nil {
		t.Fatalf("Marshal(any map): %v", err)
	}
	wantInt, err := Marshal(intMap)
	if err != nil {
		t.Fatalf("Marshal(int map): %v", err)
	}
	for i := range 50 {
		got, err := Marshal(anyMap)
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		if string(got) != string(wantAny) {
			t.Fatalf("any map order changed: %s != %s", got, wantAny)
		}
		got, err = Marshal(intMap)
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		if string(got) != string(wantInt) {
			t.Fatalf("int map order changed: %s != %s", got, wantInt)
		}
	}
}

// mapMutatingValue deletes and adds entries in its parent map during
// MarshalJSON. This type checks that the encoder takes a snapshot of the
// entries before it calls value hooks.
type mapMutatingValue struct {
	m map[string]any
}

func (v mapMutatingValue) MarshalJSON() ([]byte, error) {
	delete(v.m, "z")
	v.m["new"] = 1
	return []byte("1"), nil
}

// TestMarshalMapSnapshotBeforeHook checks that the encoder snapshots map
// entries before value hooks run. The cases cover the small-group, slot, and
// range paths.
func TestMarshalMapSnapshotBeforeHook(t *testing.T) {
	for _, n := range []int{1, 2, 3, 5, 9, 20, 100} {
		m := make(map[string]any, n+1)
		plain := make(map[string]any, n+1)
		for i := range n {
			k := "a" + strconv.Itoa(i)
			m[k] = i
			plain[k] = i
		}
		m["z"] = 99
		plain["z"] = 99
		plain["a0"] = 1
		m["a0"] = mapMutatingValue{m: m}
		want, err := encodingjson.Marshal(plain)
		if err != nil {
			t.Fatalf("n=%d: encoding/json.Marshal: %v", n, err)
		}
		got, err := Marshal(m)
		if err != nil {
			t.Fatalf("n=%d: Marshal: %v", n, err)
		}
		if _, ok := m["z"]; ok {
			t.Fatalf("n=%d: hook did not run", n)
		}
		if string(got) != string(want) {
			t.Fatalf("n=%d: Marshal = %.120s, want %.120s", n, got, want)
		}
	}
}

// myInt is a named integer map key kind.
type myInt int32

// myUint is a named unsigned map key kind.
type myUint uint16

// parityMap checks that Marshal matches encoding/json for v. It also checks
// that repeated calls return the same bytes.
func parityMap(t *testing.T, name string, v any) {
	t.Helper()
	got, err := Marshal(v)
	if err != nil {
		t.Fatalf("%s: Marshal: %v", name, err)
	}
	want, err := encodingjson.Marshal(v)
	if err != nil {
		t.Fatalf("%s: encoding/json.Marshal: %v", name, err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s: Marshal mismatch, got %.160s want %.160s", name, got, want)
	}
	for range 3 {
		again, err := Marshal(v)
		if err != nil {
			t.Fatalf("%s: Marshal again: %v", name, err)
		}
		if string(again) != string(got) {
			t.Fatalf("%s: Marshal not deterministic", name)
		}
	}
}

// TestMarshalMapSortParityTyped checks sorted output for typed maps against
// encoding/json. The keys are strings, signed integers, or unsigned integers,
// and the sizes range from small to large. The cases include keys with
// escape characters and long keys.
func TestMarshalMapSortParityTyped(t *testing.T) {
	keys := []string{
		"", "a", "ab", "abc", "abcd", "abcde", "abcdef", "abcdefg",
		"abcdefgh", "abcdefghi", "abcdefghijklmnop", "abcdefghijklmnopq",
		"x" + string(make([]byte, 0)), "long_key_that_is_much_longer_than_sixteen_bytes",
		"profile_1", "profile_10", "profile_2", "profile_20", "profile_3",
		"a\"b", "a\\b", "a\nb", "a\tb", "a\x01b", "a<b", "a>b", "a&b",
		"caf\u00e9", "a\u2028b", "a\u2029b", "zz", "z", "0", "00", "01",
	}
	for _, n := range []int{1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 64, 300} {
		m := make(map[string]int, n)
		for i := range n {
			m[keys[i%len(keys)]+strconv.Itoa(i)] = i
		}
		parityMap(t, "string keys n="+strconv.Itoa(n), m)
		m2 := make(map[int]string, n)
		for i := range n {
			m2[i*7-n*3] = strconv.Itoa(i)
		}
		parityMap(t, "int keys n="+strconv.Itoa(n), m2)
		m3 := make(map[uint64]int, n)
		for i := range n {
			m3[uint64(i)*1000000007] = i
		}
		parityMap(t, "uint64 keys n="+strconv.Itoa(n), m3)
	}
}

// TestMarshalMapSortParityKeyKinds checks the text order of integer keys. The
// cases cover negative values, mixed digit lengths, limit values, and named
// key kinds.
func TestMarshalMapSortParityKeyKinds(t *testing.T) {
	parityMap(t, "small int order", map[int]int{10: 1, 2: 2, -1: 3, 0: 4, 100: 5, -10: 6})
	parityMap(t, "int8", map[int8]int{10: 1, 2: 2, -1: 3, 0: 4, 100: 5, -10: 6, 127: 7, -128: 8})
	parityMap(t, "int16", map[int16]int{10: 1, 2: 2, -1: 3, 0: 4, 100: 5, -10: 6})
	parityMap(t, "int32", map[int32]int{10: 1, 2: 2, -1: 3, 0: 4, 100: 5, -10: 6})
	parityMap(t, "int64 limits", map[int64]int{
		-9223372036854775808: 1, 9223372036854775807: 2,
		-1: 3, 0: 4, 10: 5, 2: 6, -10: 7, 100: 8, -100: 9,
	})
	parityMap(t, "uint limits", map[uint64]int{
		0: 1, 1: 2, 2: 3, 10: 4, 100: 5, 18446744073709551615: 6,
		18446744073709551614: 7, 95: 8, 9999999999999999999: 9,
	})
	parityMap(t, "uint8", map[uint8]int{0: 0, 1: 1, 9: 2, 10: 3, 99: 4, 100: 5, 255: 6})
	parityMap(t, "named int", map[myInt]int{10: 1, 2: 2, -1: 3, 0: 4})
	parityMap(t, "named uint", map[myUint]int{10: 1, 2: 2, 0: 3, 65535: 4})
	parityMap(t, "named string", map[namedKey]int{"b": 1, "a": 2, "ab": 3, "": 4})
	parityMap(t, "int to any", map[int]any{
		10: "x", 2: []int{1}, -1: nil, 0: map[string]int{"b": 1, "a": 2},
	})
	parityMap(t, "string to any large", func() map[string]any {
		m := make(map[string]any, 100)
		for i := range 100 {
			m["profile_"+strconv.Itoa(i)] = i
		}
		return m
	}())
}

// TestMarshalMapSortParitySizes checks map output for each size from 1 to 40
// and for a few larger sizes. The cases cover the small, slot, and sort
// paths.
func TestMarshalMapSortParitySizes(t *testing.T) {
	for n := 1; n <= 40; n++ {
		m := make(map[string]int, n)
		im := make(map[int]int, n)
		for i := range n {
			k := "key_" + strconv.Itoa((i*37)%n)
			m[k] = i
			im[(i*37)%n-n/2] = i
		}
		parityMap(t, "string n="+strconv.Itoa(n), m)
		parityMap(t, "int n="+strconv.Itoa(n), im)
	}
	for _, n := range []int{100, 500, 1000, 5000} {
		m := make(map[string]int, n)
		im := make(map[int64]string, n)
		for i := range n {
			k := "shared_prefix_" + strconv.Itoa((i*7919)%n)
			m[k] = i
			im[int64(i*7919%n-n/2)] = k
		}
		parityMap(t, "string n="+strconv.Itoa(n), m)
		parityMap(t, "int64 n="+strconv.Itoa(n), im)
	}
}

// TestMarshalMapSortTextKeysAndNested checks TextMarshaler keys, pointer
// keys, and nested maps of several shapes.
func TestMarshalMapSortTextKeysAndNested(t *testing.T) {
	tk := make(map[textKey]int, 20)
	for i := range 20 {
		tk[textKey(i-10)] = i
	}
	parityMap(t, "text keys", tk)
	pk := make(map[pairKey]int, 10)
	for i := range 10 {
		pk[pairKey{i, 10 - i}] = i
	}
	parityMap(t, "pair text keys", pk)
	inner := make(map[int]map[string]int, 5)
	for i := range 5 {
		inner[i] = map[string]int{"b": i, "a": i + 1, "aa": i + 2}
	}
	parityMap(t, "nested int to string map", inner)
	wrapped := make(map[string]any, 10)
	for i := range 10 {
		wrapped["k"+strconv.Itoa(i)] = map[int]any{i: map[string]string{"z": "1", "a": "2"}}
	}
	parityMap(t, "nested any maps", wrapped)
}

// TestMarshalMapTypedSnapshotBeforeHook checks that the encoder snapshots the
// entries of typed maps before value hooks can change the parent map.
func TestMarshalMapTypedSnapshotBeforeHook(t *testing.T) {
	for _, n := range []int{1, 2, 3, 5, 9, 20, 100} {
		m := make(map[int]any, n+1)
		plain := make(map[int]any, n+1)
		for i := range n {
			m[i] = i
			plain[i] = i
		}
		m[1000] = 99
		plain[1000] = 99
		plain[0] = 1
		m[0] = mapMutatingTypedValue{m: m}
		want, err := encodingjson.Marshal(plain)
		if err != nil {
			t.Fatalf("n=%d: encoding/json.Marshal: %v", n, err)
		}
		got, err := Marshal(m)
		if err != nil {
			t.Fatalf("n=%d: Marshal: %v", n, err)
		}
		if _, ok := m[1000]; ok {
			t.Fatalf("n=%d: hook did not run", n)
		}
		if string(got) != string(want) {
			t.Fatalf("n=%d: Marshal = %.160s, want %.160s", n, got, want)
		}
	}
}

// TestMarshalMapFrameSnapshotGating checks the frame snapshot for two dynamic
// values. A pure value leaves the active map frame unsnapped. A value that
// has a hook snapshots the frame first.
func TestMarshalMapFrameSnapshotGating(t *testing.T) {
	m := map[string]any{"a": 1, "z": 2}
	var o marshalOut
	o.buf = make([]byte, 0, 64)
	fi := o.pushAnyFrame(m, len(m))
	o.writeValueAny(int(7))
	if o.mapFrames[fi].snapped {
		t.Fatal("pure int value snapshotted the frame")
	}
	o.writeValueAny(mapMutatingValue{m: m})
	if !o.mapFrames[fi].snapped {
		t.Fatal("hook value did not snapshot the frame")
	}
	o.popAnyFrame(fi)
}

// zeroMutator reports false from IsZero and deletes its key from the parent
// map. This type checks that IsZero counts as user code for frame
// snapshots.
type zeroMutator struct{ m map[string]any }

func (z zeroMutator) IsZero() bool {
	delete(z.m, "z")
	return false
}

// zeroCarrier holds a field whose omitzero test calls zeroMutator.IsZero.
type zeroCarrier struct {
	Z zeroMutator `json:"z,omitzero"`
}

// hookFieldCarrier holds a field with a MarshalJSON method.
type hookFieldCarrier struct {
	H mapMutatingValue `json:"h"`
}

// textMutatingValue mutates its parent map from MarshalText.
type textMutatingValue struct{ m map[string]any }

func (v textMutatingValue) MarshalText() ([]byte, error) {
	delete(v.m, "z")
	return []byte("t"), nil
}

// TestMarshalMapFrameSnapshotKinds checks that each kind of user code that a
// dynamic value can reach forces a frame snapshot before it runs.
func TestMarshalMapFrameSnapshotKinds(t *testing.T) {
	m := map[string]any{"a": 1, "z": 2}
	cases := []struct {
		name string
		v    any
	}{
		{"hook", mapMutatingValue{m: m}},
		{"hook field", hookFieldCarrier{H: mapMutatingValue{m: m}}},
		{"pointer hook field", &hookFieldCarrier{H: mapMutatingValue{m: m}}},
		{"text", textMutatingValue{m: m}},
		{"iszero field", zeroCarrier{Z: zeroMutator{m: m}}},
		{"interface", any(mapMutatingValue{m: m})},
	}
	for _, tc := range cases {
		var o marshalOut
		o.buf = make([]byte, 0, 64)
		fi := o.pushAnyFrame(m, len(m))
		o.writeValueAny(int(7))
		if o.mapFrames[fi].snapped {
			t.Fatalf("%s: pure value snapshotted the frame", tc.name)
		}
		o.writeValueAny(tc.v)
		if !o.mapFrames[fi].snapped {
			t.Fatalf("%s: user code did not snapshot the frame", tc.name)
		}
		o.popAnyFrame(fi)
	}
}

// TestMarshalMapIntMapThenHook checks a map[string]any with two special
// values. The first value is a map with int keys. A later value is a hook
// that changes the parent map. The output must contain the entries that were
// present before the hook ran.
func TestMarshalMapIntMapThenHook(t *testing.T) {
	for _, n := range []int{1, 2, 3, 5, 9, 20, 100} {
		m := make(map[string]any, n+1)
		plain := make(map[string]any, n+1)
		for i := range n {
			k := "a" + strconv.Itoa(i)
			inner := map[string]any{"n": i}
			m[k] = inner
			plain[k] = inner
		}
		m["z"] = 99
		plain["z"] = 99
		plain["a0"] = 1
		m["a0"] = mapMutatingValue{m: m}
		want, err := encodingjson.Marshal(plain)
		if err != nil {
			t.Fatalf("n=%d: encoding/json.Marshal: %v", n, err)
		}
		got, err := Marshal(m)
		if err != nil {
			t.Fatalf("n=%d: Marshal: %v", n, err)
		}
		if _, ok := m["z"]; ok {
			t.Fatalf("n=%d: hook did not run", n)
		}
		if string(got) != string(want) {
			t.Fatalf("n=%d: Marshal = %.160s, want %.160s", n, got, want)
		}
	}
}

// mapMutatingTypedValue mutates its parent int-keyed map during MarshalJSON.
type mapMutatingTypedValue struct {
	m map[int]any
}

func (v mapMutatingTypedValue) MarshalJSON() ([]byte, error) {
	delete(v.m, 1000)
	v.m[2000] = 2
	return []byte("1"), nil
}

// BenchmarkMarshalMapSort benchmarks Marshal on maps with various key kinds
// and sizes.
func BenchmarkMarshalMapSort(b *testing.B) {
	for _, n := range []int{2, 4, 8, 32, 128} {
		sm := make(map[string]int, n)
		im := make(map[int]int, n)
		for i := range n {
			sm["profile_key_"+strconv.Itoa(i)] = i
			im[i*13-n] = i
		}
		b.Run("string/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Marshal(sm); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("int/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Marshal(im); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
