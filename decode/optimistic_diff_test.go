package decode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	sj "github.com/sleepingeight/sj"
)

// The types below exercise the optimistic single-pass decoder: plain scalars,
// nested structs, pointers, slices, recursion, and case-insensitive matching.

type optDiffInner struct {
	Ex   string `json:"ex"`
	Val  int    `json:"val"`
	Flag bool
}

type optDiffOdd struct {
	Q int    `json:"q"`
	R string `json:"r"`
}

type optDiffPlain struct {
	A     int           `json:"a"`
	B     int8          `json:"b"`
	C     uint16        `json:"c"`
	D     uint64        `json:"d"`
	E     float64       `json:"e"`
	F     string        `json:"f"`
	G     bool          `json:"g"`
	H     string        // matches "h" case-insensitively
	Inner optDiffInner  `json:"inner"`
	Ptr   *optDiffInner `json:"ptr"`
	Val   *int          `json:"val"`
	S     *string       `json:"s"`
	Ptrs  []*optDiffOdd `json:"ptrs"`
	Nums  []int         `json:"nums"`
	Strs  []string      `json:"strs"`
	Table []optDiffOdd  `json:"table"`
	Maybe *optDiffOdd   `json:"maybe"`
}

type optDiffNode struct {
	Name string         `json:"name"`
	Kids []*optDiffNode `json:"kids"`
	Next *optDiffNode   `json:"next"`
}

// optDiffFallback has a field the optimistic path does not cover, so it must
// always use the canonical pipeline.
type optDiffFallback struct {
	M map[string]int  `json:"m"`
	R json.RawMessage `json:"r"`
	I any             `json:"i"`
	Q int             `json:"q,string"`
	B []byte          `json:"b"`
}

func optDiffSameErr(a, b error) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if a == nil {
		return true
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	if a.Error() != b.Error() {
		return false
	}
	ea, aok := a.(*sj.Error)
	eb, bok := b.(*sj.Error)
	if aok != bok {
		return false
	}
	if aok && (ea.Code != eb.Code || ea.Offset != eb.Offset) {
		return false
	}
	return true
}

// canonicalDecodeForTest runs the canonical pipeline without the optimistic
// decoder. It mirrors unmarshalJSON.
func canonicalDecodeForTest(b []byte, out any) error {
	if len(b) >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return errAt(sj.CodeSyntax, 0)
	}
	if handled, err := decodeRootRawFast(b, out, false); handled {
		return err
	}
	p := borrowParser()
	p.rawUTF8 = false
	defer releaseParser(p)
	v, err := p.iterate(b)
	if err != nil {
		return err
	}
	if v.it == nil {
		return errAt(sj.CodeIncomplete, 0)
	}
	savedDepth := v.it.depth
	if handled, err := decodeStrictBuiltinSlice(v, out); handled {
		v.it.depth = savedDepth
		return err
	}
	if tryDecodeRootStructSliceValidating(v, out) {
		v.it.depth = savedDepth
		return nil
	}
	if tryDecodeRootAnyValidating(v, out) {
		v.it.depth = savedDepth
		return nil
	}
	src := b
	var rootEnd, strBytes int
	if rootRawTarget(out) {
		v.it.noArrMeta = true
		rootEnd, _, strBytes, err = validateSyntaxRoot(v)
		v.it.noArrMeta = false
	} else {
		rootEnd, _, strBytes, err = validateSyntaxRootGrammar(v)
	}
	if err != nil {
		v.it.depth = savedDepth
		return grammarErrorWithPrecedence(v, err)
	}
	if handled, err := decodeRootRawHook(v, out, src, rootEnd); handled {
		v.it.depth = savedDepth
		return err
	}
	hint := 0
	if strBytes > 0 {
		hint = strBytes + 16
	}
	err = decodeValidatedMode(v, out, src, hint)
	v.it.depth = savedDepth
	return err
}

// checkOptimisticTarget checks one input against one zero target type.
func checkOptimisticTarget(t *testing.T, name string, b []byte, typ reflect.Type) {
	t.Helper()
	canon := reflect.New(typ).Interface()
	canonErr := canonicalDecodeForTest(b, canon)

	// unmarshalJSON (with the optimistic hook) must match the canonical
	// result exactly, both value and error.
	got := reflect.New(typ).Interface()
	gotErr := unmarshalJSON(b, got, false)
	if !optDiffSameErr(canonErr, gotErr) {
		t.Fatalf("%s %s: unmarshal error %v, canonical %v", name, typ, gotErr, canonErr)
	}
	if canonErr == nil && !reflect.DeepEqual(canon, got) {
		t.Fatalf("%s %s: unmarshal value mismatch\n got=%#v\ncanon=%#v", name, typ, got, canon)
	}

	// Exercise the optimistic entry point directly. On true the value must
	// match canonical; on false the target must be untouched.
	opt := reflect.New(typ).Interface()
	p := borrowParser()
	p.rawUTF8 = false
	ok := tryOptimisticUnmarshal(b, opt, p)
	releaseParser(p)
	if ok {
		if canonErr != nil {
			t.Fatalf("%s %s: optimistic succeeded but canonical failed: %v", name, typ, canonErr)
		}
		if !reflect.DeepEqual(canon, opt) {
			t.Fatalf("%s %s: optimistic value mismatch\n opt=%#v\ncanon=%#v", name, typ, opt, canon)
		}
	} else if !reflect.DeepEqual(opt, reflect.New(typ).Interface()) {
		t.Fatalf("%s %s: optimistic failed but changed the target: %#v", name, typ, opt)
	}
}

func TestOptimisticDiffCorpus(t *testing.T) {
	var inputs []struct {
		name string
		data []byte
	}
	addDir := func(dir string) {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			inputs = append(inputs, struct {
				name string
				data []byte
			}{path, data})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	addDir("../json/testdata/JSONTestSuite")
	addDir("../testdata/corpus")
	for _, dir := range []string{"../json/testdata/fuzz", "../decode/testdata/fuzz"} {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if data, ok := fuzzSeedBytes(raw); ok {
				inputs = append(inputs, struct {
					name string
					data []byte
				}{path, data})
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	inputs = append(inputs, struct {
		name string
		data []byte
	}{"twitter", mustRead(t, "../testdata/twitter.json")})

	for _, in := range inputs {
		checkOptimisticTarget(t, in.name, in.data, reflect.TypeFor[optDiffPlain]())
		checkOptimisticTarget(t, in.name, in.data, reflect.TypeFor[[]optDiffPlain]())
		checkOptimisticTarget(t, in.name, in.data, reflect.TypeFor[[]*optDiffPlain]())
		checkOptimisticTarget(t, in.name, in.data, reflect.TypeFor[optDiffFallback]())
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOptimisticDiffTargeted(t *testing.T) {
	plain := reflect.TypeFor[optDiffPlain]()
	sliceVal := reflect.TypeFor[[]optDiffPlain]()
	slicePtr := reflect.TypeFor[[]*optDiffPlain]()
	node := reflect.TypeFor[optDiffNode]()
	fallback := reflect.TypeFor[optDiffFallback]()
	ints := reflect.TypeFor[[]int]()
	strs := reflect.TypeFor[[]string]()

	cases := []struct {
		name string
		json string
		typ  reflect.Type
	}{
		{"empty", ``, plain},
		{"ws", " \t\r\n ", plain},
		{"emptyobj", `{}`, plain},
		{"emptyarr", `[]`, sliceVal},
		{"emptyarrptr", `[]`, slicePtr},
		{"null", `null`, plain},
		{"nullslice", `null`, sliceVal},
		{"plain", `{"a":1,"b":-2,"c":3,"d":4,"e":1.5,"f":"x","g":true,"h":"y",` +
			`"inner":{"ex":"e","val":2,"flag":true},"ptr":{"ex":"p","val":3},"val":7,"s":"ss",` +
			`"ptrs":[{"q":1,"r":"a"},null,{"q":2}],"nums":[1,2,3],"strs":["a","b"],` +
			`"table":[{"q":9}],"maybe":null}`, plain},
		{"plainOrder", `{"maybe":{"q":1},"H":"fold","h":"exact"}`, plain},
		{"caseFold", `{"A":5,"INNER":{"EX":"z"},"ptr":{"Ex":"q"}}`, plain},
		{"dupkeys", `{"a":1,"a":2,"inner":{"ex":"a"},"inner":{"val":9}}`, plain},
		{"unknownNested", `{"u":{"deep":[1,2,{"x":"y"}],"b":true,"n":null},"a":4}`, plain},
		{"unknownBadString", `{"u":"bad\u00zz","a":1}`, plain},
		{"escapes", `{"f":"a\"b\\c\/d\b\f\n\r\t\u00e9\ud83d\ude00"}`, plain},
		{"loneSurrogate", `{"f":"\ud800"}`, plain},
		{"controlChar", "{\"f\":\"a\x01b\"}", plain},
		{"invalidUTF8", "{\"f\":\"a\xffb\"}", plain},
		{"invalidUTF8Key", "{\"a\xff\":1}", plain},
		{"escapedKey", `{"\u0061":1,"\u0049nner":{"ex":"q"}}`, plain},
		{"intOverflow", `{"b":200}`, plain},
		{"intOverflowNeg", `{"b":-200}`, plain},
		{"intBoundary", `{"a":9223372036854775807,"b":-128,"c":65535,` +
			`"d":18446744073709551615}`, plain},
		{"intBoundaryOver", `{"a":9223372036854775808}`, plain},
		{"uintNeg", `{"d":-1}`, plain},
		{"uintFraction", `{"d":1.5}`, plain},
		{"floatOverflow", `{"e":1e999}`, plain},
		{"floatUnderflow", `{"e":1e-999}`, plain},
		{"floatNegZero", `{"e":-0.0}`, plain},
		{"numberSyntax", `{"a":01}`, plain},
		{"numberSyntax2", `{"a":+1}`, plain},
		{"numberSyntax3", `{"a":1.}`, plain},
		{"numberSyntax4", `{"a":1e}`, plain},
		{"floatIntInput", `{"e":3}`, plain},
		{"stringNull", `{"f":null,"h":null,"s":null,"ptr":null,"vals":null}`, plain},
		{"scalarNull", `{"a":null,"g":null,"e":null}`, plain},
		{"typeMismatch", `{"a":"str"}`, plain},
		{"typeMismatchNested", `{"inner":5}`, plain},
		{"typeMismatchSlice", `{"nums":5}`, plain},
		{"sliceElemMismatch", `{"nums":[1,"2"]}`, plain},
		{"sliceNullElem", `{"nums":[null,1]}`, plain},
		{"rootSlice", `[{"a":1,"ptr":{"val":2}},{"a":3},{}]`, sliceVal},
		{"rootSliceNullElem", `[{"a":1},null,{"a":2}]`, sliceVal},
		{"rootSlicePtr", `[{"a":1},{"a":2},null]`, slicePtr},
		{"rootSliceWrong", `[{"a":1},"x"]`, sliceVal},
		{"rootSliceObj", `{}`, sliceVal},
		{"trailing", `{"a":1} x`, plain},
		{"trailingComma", `{"a":1,}`, plain},
		{"trailingCommaArr", `{"nums":[1,2,]}`, plain},
		{"missingColon", `{"a" 1}`, plain},
		{"unquotedKey", `{a:1}`, plain},
		{"unclosed", `{"a":1`, plain},
		{"unclosedStr", `{"f":"abc}`, plain},
		{"badLiteral", `{"g":tru}`, plain},
		{"badLiteral2", `{"g":truex}`, plain},
		{"recursive", `{"name":"root","kids":[{"name":"a","kids":[{"name":"b",` +
			`"next":{"name":"c"}}]},{"name":"d"}],"next":{"name":"e"}}`, node},
		{"recursiveNull", `{"name":"r","kids":null,"next":null}`, node},
		{"fallback", `{"m":{"k":1},"r":{"a":[1,2]},"i":[1,{"x":true}],"q":5,"b":"aGk="}`, fallback},
		{"ints", `[1,-2,3]`, ints},
		{"intOverflowArr", `[1,9223372036854775808]`, ints},
		{"strs", `["a","b","c"]`, strs},
		{"strsBadElem", `["a",1]`, strs},
		{"bom", "\xef\xbb\xbf{\"a\":1}", plain},
		{"deepUnknown", `{"u":` + repeatStr("[", 500) + repeatStr("]", 500) + `,"a":1}`, plain},
		{
			"deepUnknownLimit",
			`{"u":` + repeatStr("[", 10001) + repeatStr("]", 10001) + `,"a":1}`,
			plain,
		},
	}
	for _, tc := range cases {
		checkOptimisticTarget(t, tc.name, []byte(tc.json), tc.typ)
	}
}

func repeatStr(s string, n int) string {
	b := make([]byte, 0, len(s)*n)
	for range n {
		b = append(b, s...)
	}
	return string(b)
}

func TestOptimisticDiffMutations(t *testing.T) {
	seeds := []string{
		`{"a":1,"b":-2,"c":3,"d":4,"e":1.5,"f":"x","g":true,"h":"y",` +
			`"inner":{"ex":"e","val":2,"flag":true},"ptr":{"ex":"p","val":3},"val":7,"s":"ss",` +
			`"ptrs":[{"q":1,"r":"a"},null,{"q":2}],"nums":[1,2,3],"strs":["a","b"],` +
			`"table":[{"q":9}],"maybe":null}`,
		`[{"a":1,"f":"x"},{"a":2,"f":"\u00e9"},{"a":3}]`,
		`{"name":"r","kids":[{"name":"a","next":{"name":"b"}}],"next":null}`,
	}
	plain := reflect.TypeFor[optDiffPlain]()
	sliceVal := reflect.TypeFor[[]optDiffPlain]()
	slicePtr := reflect.TypeFor[[]*optDiffPlain]()
	node := reflect.TypeFor[optDiffNode]()
	targets := []struct {
		typ reflect.Type
		len int
	}{
		{plain, 80},
		{sliceVal, 80},
		{slicePtr, 80},
		{node, 80},
	}
	inserts := []byte("{[]}\"\\,:01-+.eE truefalsnul\t\n\r")
	for si, seed := range seeds {
		for _, tg := range targets {
			// Byte deletions and replacements across the seed.
			step := max(1, len(seed)/tg.len)
			for i := 0; i < len(seed); i += step {
				del := seed[:i] + seed[i+1:]
				checkOptimisticTarget(t, "del", []byte(del), tg.typ)
				for _, ch := range inserts {
					rep := seed[:i] + string(ch) + seed[i+1:]
					checkOptimisticTarget(t, "rep", []byte(rep), tg.typ)
				}
				for _, ch := range inserts[:12] {
					ins := seed[:i] + string(ch) + seed[i:]
					checkOptimisticTarget(t, "ins", []byte(ins), tg.typ)
				}
			}
			_ = si
		}
	}
}

// fuzzSeedBytes extracts the first []byte argument from a Go fuzz corpus file.
func fuzzSeedBytes(raw []byte) ([]byte, bool) {
	lines := strings.Split(string(raw), "\n")
	for _, line := range lines[1:] {
		if !strings.HasPrefix(line, "[]byte(") || !strings.HasSuffix(line, ")") {
			continue
		}
		lit := line[len("[]byte(") : len(line)-1]
		if v, err := strconv.Unquote(lit); err == nil {
			return []byte(v), true
		}
	}
	return nil, false
}
