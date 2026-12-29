package decode

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

type optExtInner struct {
	N int    `json:"n"`
	S string `json:"s"`
}

type optExtHook struct {
	V string
}

func (h *optExtHook) UnmarshalJSON(b []byte) error {
	if string(b) == `"bad"` {
		return errors.New("optExtHook: bad value")
	}
	h.V = string(b)
	return nil
}

type optExtText string

func (t *optExtText) UnmarshalText(b []byte) error {
	*t = optExtText("T:" + string(b))
	return nil
}

type optExtDoc struct {
	MS         map[string]string         `json:"ms"`
	MI         map[string]int            `json:"mi"`
	MAny       map[string]any            `json:"many"`
	MStruct    map[string]optExtInner    `json:"mstruct"`
	MPtr       map[string]*optExtInner   `json:"mptr"`
	MSlice     map[string][]string       `json:"mslice"`
	MMap       map[string]map[string]int `json:"mmap"`
	MList      map[string][]optExtInner  `json:"mlist"`
	Any        any                       `json:"any"`
	List       []any                     `json:"list"`
	Strings    []string                  `json:"strings"`
	Ints       []int                     `json:"ints"`
	Ptrs       []*optExtInner            `json:"ptrs"`
	Hook       optExtHook                `json:"hook"`
	HookPtr    *optExtHook               `json:"hptr"`
	Text       optExtText                `json:"text"`
	Num        json.Number               `json:"num"`
	Raw        json.RawMessage           `json:"raw"`
	Bytes      []byte                    `json:"bytes"`
	Quoted     int                       `json:"q,string"`
	Strict     int                       `json:"strict,case:strict"`
	Fold       int                       `json:"FoldMe"`
	NestedAny  []any                     `json:"nested_any"`
	MapAnyList map[string]any            `json:"map_any_list"`
	Inner      optExtInner               `json:"inner"`
}

type optExtWeird struct {
	Back  int `json:"a\\b"` //nolint:staticcheck // malformed key on purpose
	Quote int `json:"q\"t"` //nolint:staticcheck // malformed key on purpose
}

func TestOptimisticExtDirectAndDelegated(t *testing.T) {
	docT := reflect.TypeFor[optExtDoc]()
	full := `{"ms":{"a":"1","b":"x"},"mi":{"a":1,"b":-2},` +
		`"many":{"s":"v","n":3,"f":1.5,"t":true,"z":null,"arr":[1,"x",{"k":2}]},` +
		`"mstruct":{"k":{"n":1,"s":"v"}},"mptr":{"k":{"n":2,"s":"w"},"z":null},` +
		`"mslice":{"a":["x","y"]},"mmap":{"a":{"b":1}},"mlist":{"a":[{"n":1,"s":"s"}]},` +
		`"any":{"a":[1,2.5,"x",true,null,{"b":2}]},"list":[1,"two",false,null,{"k":3},[4]],` +
		`"strings":["a","b",""],"ints":[1,-2,0],"ptrs":[{"n":1,"s":"p"},null],` +
		`"hook":{"x":1},"hptr":{"y":[1,2]},"text":"hello",` +
		`"num":1234.5,"raw":{"r":[1]},"bytes":"aGVsbG8=","q":"42","strict":7,` +
		`"FoldMe":8,"FOLDME":9,` +
		`"nested_any":[{"a":[1,{"b":"c"}]},null],"map_any_list":{"x":[1,2]},` +
		`"inner":{"n":4,"s":"q"}}`
	cases := []struct{ name, in string }{
		{"full", full},
		{"empty", `{}`},
		{"spaces", " \n\t" + full + " \r\n"},
		{"nulls", `{"ms":null,"mi":null,"many":null,"mstruct":null,"mptr":null,` +
			`"mslice":null,"mmap":null,"mlist":null,` +
			`"any":null,"list":null,"strings":null,"ints":null,"ptrs":null,` +
			`"hook":null,"hptr":null,"text":null,` +
			`"num":null,"raw":null,"bytes":null,"q":null,"strict":null,` +
			`"FoldMe":null,"nested_any":null,"map_any_list":null,"inner":null}`},
		{"unknown", `{"ms":{"a":"b"},"unknown":{"deep":[1,2,{"x":null}]},"inner":{"n":1,"s":"a"}}`},
		{"order", `{"inner":{"s":"z","n":9},"mi":{"b":2,"a":1},"FoldMe":3,"ms":{"a":"b"}}`},
		{"dupMap", `{"ms":{"a":"1"},"ms":{"b":"2","a":"3"}}`},
		{"dupMapNull", `{"ms":{"a":"1"},"ms":null}`},
		{"dupField", `{"FoldMe":1,"foldme":2,"FOLDME":3}`},
		{"foldLower", `{"foldme":5}`},
		{"foldUpper", `{"FOLDME":6}`},
		{"strictExact", `{"strict":1}`},
		{"strictWrongCase", `{"STRICT":2,"Strict":3}`},
		{"strictFoldOther", `{"FoldMe":1,"STRICT":4}`},
		{"escapedKey", `{"m\u0073":{"a":"b"},"\u0046oldMe":7,"in\u006eer":{"n":1}}`},
		{"escapedValue", `{"ms":{"a":"\u0041\n\t\"x\""}}`},
		{"mapWrongShape", `{"ms":["a"]}`},
		{"mapBadValue", `{"mi":{"a":"x"}}`},
		{"mapBadNested", `{"mlist":{"a":[{"n":"x"}]}}`},
		{"mapNullVal", `{"mi":{"a":null},"mstruct":{"k":null},"mptr":{"k":null}}`},
		{"mapBadKeyEscape", `{"ms":{"a\u00":"b"}}`},
		{"mapBadKeyUTF8", "{\"ms\":{\"k\xff\":\"v\"}}"},
		{"mapBadValUTF8", "{\"ms\":{\"k\":\"v\xff\"}}"},
		{"mapAnyBadUTF8", "{\"many\":{\"k\xff\":\"v\xff\",\"arr\":[\"a\xffb\"]}}"},
		{"anyBadUTF8", "{\"any\":{\"a\":\"x\xffy\"},\"list\":[\"p\xffq\",{\"z\":\"r\xffs\"}]}"},
		{"stringsUTF8", "{\"strings\":[\"a\xffb\",\"ok\"],\"ints\":[1]}"},
		{"mapTrailingComma", `{"ms":{"a":"b",}}`},
		{"mapMissingColon", `{"ms":{"a" "b"}}`},
		{"mapUnclosed", `{"ms":{"a":"b"}`},
		{"anyBad", `{"any":[1,]}`},
		{"listBad", `{"list":[1,2}`},
		{"anyDeep", `{"any":` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}`},
		{"anyExp", `{"any":1e5,"list":[1e-3],"map_any_list":{"x":2.5e2}}`},
		{"anyOverflow", `{"any":1e400}`},
		{"floatOverflowInner", `{"inner":{"n":1},"any":"x"}`},
		{"badHookError", `{"hook":"bad"}`},
		{"badHookSyntax", `{"hook":[1,]}`},
		{"badHookPtrError", `{"hptr":"bad"}`},
		{"hookPtrNull", `{"hptr":null}`},
		{"hookNumber", `{"hook":12}`},
		{"hookBool", `{"hook":false}`},
		{"hookNull", `{"hook":null}`},
		{"textType", `{"text":"t"}`},
		{"textBad", `{"text":5}`},
		{"numString", `{"num":"12.5"}`},
		{"numBad", `{"num":"x"}`},
		{"numBool", `{"num":true}`},
		{"bytesBad", `{"bytes":"!!!"}`},
		{"bytesWrong", `{"bytes":7}`},
		{"qBad", `{"q":"abc"}`},
		{"qUnquoted", `{"q":12}`},
		{"rawBad", `{"raw":{"a":}}`},
		{"rawNull", `{"raw":null}`},
		{"ptrsBad", `{"ptrs":[{"n":1},[]]}`},
		{"intsOverflow", `{"ints":[99999999999999999999999]}`},
		{"intsBool", `{"ints":[true]}`},
		{"negZero", `{"any":-0,"list":[-0.0]}`},
		{"bigNum", `{"any":123456789012345678901234567890,"num":123456789012345678901234567890}`},
		{"trailing", `{"inner":{"n":1}} x`},
		{"trailingCommaRoot", `{"inner":{"n":1},}`},
		{"unclosedRoot", `{"inner":{"n":1}`},
		{"emptyInput", ``},
		{"wsOnly", " \n\t"},
	}
	for _, tc := range cases {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), docT)
	}
	// Root interface target takes the optimistic any decoder.
	anyT := reflect.TypeFor[any]()
	for _, tc := range []struct{ name, in string }{
		{"anyFull", `{"a":[1,2.5,"x",true,false,null,{"b":[]}],"c":"d"}`},
		{"anyArray", `[1,"two",null,{"k":[3]}]`},
		{"anyScalar", `"hello"`},
		{"anyNumber", `-12.5`},
		{"anyUTF8", "{\"k\xff\":\"v\xff\",\"a\":[\"q\xffr\"]}"},
		{"anyBad", `{"a":[1,]}`},
		{"anyTrailing", `[1] 2`},
		{"anyDeep", strings.Repeat("[", 200) + strings.Repeat("]", 200)},
		{"anyEmptyObj", `{}`},
		{"anyEmptyArr", `[]`},
		{"anyExp", `1e5`},
		{"anyOverflow", `1e400`},
	} {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), anyT)
	}
	// Root slices with direct element kinds.
	for _, typ := range []reflect.Type{
		reflect.TypeFor[[]optExtDoc](),
		reflect.TypeFor[[]*optExtDoc](),
		reflect.TypeFor[[]optExtInner](),
		reflect.TypeFor[[]map[string]any](),
		reflect.TypeFor[[]string](),
	} {
		checkOptimisticTarget(t, "slice-"+typ.String(), []byte("["+full+"]"), typ)
		if typ == reflect.TypeFor[[]optExtInner]() || typ == reflect.TypeFor[[]string]() {
			checkOptimisticTarget(t, "slice-wrong-"+typ.String(), []byte("["+full+"]"), typ)
		}
	}
	checkOptimisticTarget(t, "slicePtrs", []byte(`[{"n":1,"s":"a"},null,{"n":2}]`),
		reflect.TypeFor[[]*optExtInner]())
	checkOptimisticTarget(t, "sliceMaps", []byte(`[{"a":1},{"b":[1,2]}]`),
		reflect.TypeFor[[]map[string]any]())
}

func TestOptimisticExtUnsafeFieldNames(t *testing.T) {
	typ := reflect.TypeFor[optExtWeird]()
	for _, tc := range []struct{ name, in string }{
		{"both", `{"a\\b":1,"q\"t":2}`},
		{"backOnly", `{"a\\b":3}`},
		{"quoteOnly", `{"q\"t":4}`},
		{"folded", `{"A\\B":5}`},
		{"escapedUnicode", `{"a\u005cb":6,"q\u0022t":7}`},
		// Invalid JSON where the closing quote is actually escaped must
		// still fail, matching canonical.
		{"invalidEscapedClose", `{"a\":1}`},
		{"invalidQuoteClose", `{"q\":1}`},
		{"unknown", `{"a\\b":1,"other":2}`},
	} {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), typ)
	}
}

func TestOptimisticExtRootMaps(t *testing.T) {
	mapTypes := []reflect.Type{
		reflect.TypeFor[map[string]string](),
		reflect.TypeFor[map[string]int](),
		reflect.TypeFor[map[string]any](),
		reflect.TypeFor[map[string]*optExtInner](),
		reflect.TypeFor[map[string][]int](),
		reflect.TypeFor[map[string]map[string]string](),
		reflect.TypeFor[map[int]string](),
		reflect.TypeFor[map[string]optExtHook](),
	}
	inputs := []struct{ name, in string }{
		{"empty", `{}`},
		{"spaces", " \n\t{ \"a\" : \"1\" , \"b\" : \"2\" } \r\n"},
		{"strings", `{"a":"x","b":""}`},
		{"ints", `{"a":1,"b":-2,"c":0}`},
		{"nested", `{"a":{"n":1,"s":"v","any":[1,{"k":"q"}],"hook":{"z":1}},"b":null}`},
		{"escaped", `{"a\u0062":"\u0041\n\t\"x\"","\u0063":2}`},
		{"dup", `{"a":"1","a":"2"}`},
		{"badUTF8Key", "{\"k\xff\":\"v\"}"},
		{"badUTF8Val", "{\"k\":\"v\xff\"}"},
		{"badUTF8Any", "{\"k\":\"v\xff\",\"n\":[\"a\xffb\"],\"inner\":{\"n\":\"x\xff\"}}"},
		{"nullVal", `{"a":null,"b":null}`},
		{"nullRoot", `null`},
		{"wrongShapeArr", `[1,2]`},
		{"wrongShapeStr", `"x"`},
		{"wrongVal", `{"a":"x"}`},
		{"badNested", `{"a":[1,]}`},
		{"trailingComma", `{"a":1,}`},
		{"missingColon", `{"a" 1}`},
		{"unclosed", `{"a":1`},
		{"trailing", `{"a":1} x`},
		{"badEscape", `{"a\u00":"b"}`},
		{"deep", `{"a":` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}`},
		{"anyExp", `{"a":1e5,"b":-0,"c":123456789012345678901234567890}`},
		{"anyOverflow", `{"a":1e400}`},
		{"badNum", `{"a":01}`},
	}
	for _, typ := range mapTypes {
		for _, tc := range inputs {
			checkOptimisticTarget(t, tc.name, []byte(tc.in), typ)
		}
	}
}

type optExtArrays struct {
	Coords [][][2]float64 `json:"coords"`
	Fixed  [3]int         `json:"fixed"`
	Bools  [2]bool        `json:"bools"`
	Nested [2][2]float64  `json:"nested"`
	Strs   [2]string      `json:"strs"`
	Slices [2][]int       `json:"slices"`
	Short  [4]int         `json:"short"`
	Long   [2]int         `json:"long"`
	Escape [2]string      `json:"escape"`
}

func TestOptimisticExtArrays(t *testing.T) {
	typ := reflect.TypeFor[optExtArrays]()
	cases := []struct{ name, in string }{
		{
			"full",
			`{"coords":[[[1,2],[3.5,-4]],[]],"fixed":[1,2,3],"bools":[true,false],` +
				`"nested":[[1,2],[3,4]],"strs":["a","b"],"slices":[[1,2],[3]],` +
				`"short":[1,2,3,4],"long":[5,6],"escape":["x\ny","z"]}`,
		},
		{"emptyObj", `{}`},
		{
			"nulls",
			`{"coords":null,"fixed":null,"bools":null,"nested":null,"strs":null,` +
				`"slices":null,"short":null,"long":null}`,
		},
		{"fewer", `{"fixed":[1],"nested":[[1]],"strs":["a"],"short":[1,2],"slices":[[]]}`},
		{
			"extra",
			`{"fixed":[1,2,3,4,5],"long":[7,8,9,10],"strs":["a","b","c"],"slices":[[1],[2],[3,4]]}`,
		},
		{"nullElems", `{"fixed":[1,null,3],"long":[null,2],"nested":[[1,2],null],` +
			`"strs":[null,"x"],"slices":[null,[1]]}`},
		{"dup", `{"fixed":[1,2,3],"fixed":[4],"nested":[[1,2],[3,4]],"nested":[[5]]}`},
		{"wrongShape", `{"fixed":{}}`},
		{"badElem", `{"fixed":[1,"x",3]}`},
		{"badNested", `{"coords":[[[1,2],[3]]]}`},
		{"badNestedShape", `{"coords":[[1,2]]}`},
		{"badBool", `{"bools":[true,1]}`},
		{"trailingComma", `{"fixed":[1,2,3,]}`},
		{"unclosed", `{"fixed":[1,2,3}`},
		{"deep", `{"coords":` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}`},
		{"trailing", `{"fixed":[1,2,3]} 1`},
		{"utf8", "{\"strs\":[\"a\xffb\",\"ok\"]}"},
	}
	for _, tc := range cases {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), typ)
	}
	for _, typ := range []reflect.Type{
		reflect.TypeFor[[3]int](),
		reflect.TypeFor[[2][2]float64](),
		reflect.TypeFor[[2]string](),
		reflect.TypeFor[[2]bool](),
		reflect.TypeFor[[]([2]float64)](),
		reflect.TypeFor[[][][2]float64](),
	} {
		for _, tc := range cases {
			checkOptimisticTarget(t, "root-"+tc.name, []byte(tc.in), typ)
		}
	}
	checkOptimisticTarget(t, "rootArr", []byte(`[1,2]`), reflect.TypeFor[[2]float64]())
	checkOptimisticTarget(t, "rootArrFew", []byte(`[1]`), reflect.TypeFor[[3]int]())
	checkOptimisticTarget(t, "rootArrMany", []byte(`[1,2,3,4]`), reflect.TypeFor[[2]int]())
}

type optExtIntMaps struct {
	I  map[int64]string       `json:"i"`
	U  map[uint64][]int       `json:"u"`
	I8 map[int8]int           `json:"i8"`
	U8 map[uint8]string       `json:"u8"`
	SI map[int]any            `json:"si"`
	S  map[string]optExtInner `json:"s"`
}

func TestOptimisticExtIntMaps(t *testing.T) {
	mapTypes := []reflect.Type{
		reflect.TypeFor[map[int64]string](),
		reflect.TypeFor[map[uint64][]int](),
		reflect.TypeFor[map[int8]int](),
		reflect.TypeFor[map[uint8]string](),
		reflect.TypeFor[map[int]any](),
		reflect.TypeFor[map[int64]struct {
			A int    `json:"a"`
			B string `json:"b"`
		}](),
	}
	inputs := []struct{ name, in string }{
		{"empty", `{}`},
		{"pos", `{"1":"a","+2":"b","0":"z"}`},
		{"neg", `{"-1":"a","-0":"b"}`},
		{"leadingZero", `{"01":"a","007":"b"}`},
		{"minMax", `{"-128":1,"127":2}`},
		{"overflow8", `{"128":1}`},
		{"underflow8", `{"-129":1}`},
		{"overflow64", `{"99999999999999999999":"x"}`},
		{"uintNeg", `{"-1":"x"}`},
		{"notNumber", `{"x":"y"}`},
		{"emptyKey", `{"":"v"}`},
		{"floatKey", `{"1.5":"v"}`},
		{"expKey", `{"1e2":"v"}`},
		{"spaceKey", `{" 1":"v"}`},
		{"dup", `{"1":"a","1":"b"}`},
		{"nullVal", `{"1":null}`},
		{"wrongVal", `{"1":"x"}`},
		{"escapedKey", `{"\u0031":"a"}`},
		{"badUTF8Key", "{\"1\xff\":\"v\"}"},
		{"badUTF8Val", "{\"1\":\"v\xff\"}"},
		{"nested", `{"1":[1,2],"2":null}`},
		{"wrongShape", `[1]`},
		{"trailingComma", `{"1":"a",}`},
		{"unclosed", `{"1":"a"}`},
		{"trailing", `{"1":"a"} x`},
	}
	for _, typ := range mapTypes {
		for _, tc := range inputs {
			checkOptimisticTarget(t, tc.name, []byte(tc.in), typ)
		}
	}
	docT := reflect.TypeFor[optExtIntMaps]()
	for _, tc := range inputs {
		checkOptimisticTarget(t, "doc-"+tc.name, []byte(tc.in), docT)
	}
	checkOptimisticTarget(
		t,
		"doc-full",
		[]byte(
			`{"i":{"1":"a"},"u":{"2":[1,2]},"i8":{"-3":4},"u8":{"7":"x"},`+
				`"si":{"9":{"k":[1]}},"s":{"k":{"n":1,"s":"v"}}}`,
		),
		docT,
	)
}

type optExtEmbedded struct {
	optExtInner
	Extra int    `json:"extra"`
	Tag   string `json:"tag,omitempty"`
}

type optExtEmbPtr struct {
	*optExtInner
	Extra int `json:"extra"`
}

type optExtTimeDoc struct {
	T time.Time  `json:"t"`
	P *time.Time `json:"p"`
	X int        `json:"x"`
}

func TestOptimisticExtTimeAndEmbedded(t *testing.T) {
	timeT := reflect.TypeFor[optExtTimeDoc]()
	for _, tc := range []struct{ name, in string }{
		{"valid", `{"t":"2024-01-02T03:04:05Z","p":"2024-01-02T03:04:05.123456789+02:00","x":1}`},
		{"null", `{"t":null,"p":null,"x":2}`},
		{"pNullTBad", `{"t":"bad","p":null}`},
		{"badTime", `{"t":"2024-13-01T00:00:00Z"}`},
		{"timeNumber", `{"t":1700000000}`},
		{"timeObject", `{"t":{"a":1}}`},
		{"pBadTime", `{"p":"nope"}`},
		{"pNumber", `{"p":5}`},
		{"empty", `{}`},
		{"dup", `{"t":"2024-01-02T03:04:05Z","t":"2024-05-06T07:08:09Z"}`},
		{"dupNull", `{"t":"2024-01-02T03:04:05Z","t":null}`},
		{"trailing", `{"t":"2024-01-02T03:04:05Z"} x`},
		{"badNum", `{"x":1.5}`},
	} {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), timeT)
	}
	for _, typ := range []reflect.Type{
		reflect.TypeFor[optExtEmbedded](),
		reflect.TypeFor[optExtEmbPtr](),
		reflect.TypeFor[*optExtEmbedded](),
	} {
		for _, tc := range []struct{ name, in string }{
			{"full", `{"n":1,"s":"v","extra":2,"tag":"t"}`},
			{"shared", `{"n":1,"s":"v","extra":2,"optExtInner":{"n":9,"s":"z"}}`},
			{"null", `{"n":null,"s":null,"extra":3}`},
			{"wrong", `{"extra":"x"}`},
			{"unknown", `{"n":1,"other":{"a":[1]}}`},
			{"dup", `{"n":1,"N":2,"s":"a","n":3}`},
			{"trailing", `{"extra":1} 2`},
		} {
			checkOptimisticTarget(t, "emb-"+tc.name, []byte(tc.in), typ)
		}
	}
	// A struct whose only fields are plain strings is left to the canonical
	// decoder; it must still decode identically.
	checkOptimisticTarget(t, "strings", []byte(`{"a":"x","b":"y"}`), reflect.TypeFor[struct {
		A string `json:"a"`
		B string `json:"b"`
	}]())
}

// TestOptimisticExtFastPath asserts that representative documents for every
// extended capability really decode on the optimistic path (rather than
// silently falling back to canonical) and match the canonical result.
func TestOptimisticExtFastPath(t *testing.T) {
	extFull := `{"ms":{"a":"1","b":"x"},"mi":{"a":1,"b":-2},` +
		`"many":{"s":"v","n":3,"f":1.5,"t":true,"z":null,"arr":[1,"x",{"k":2}]},` +
		`"mstruct":{"k":{"n":1,"s":"v"}},"mptr":{"k":{"n":2,"s":"w"},"z":null},` +
		`"mslice":{"a":["x","y"]},"mmap":{"a":{"b":1}},"mlist":{"a":[{"n":1,"s":"s"}]},` +
		`"any":{"a":[1,2.5,"x",true,null,{"b":2}]},"list":[1,"two",false,null,{"k":3},[4]],` +
		`"strings":["a","b",""],"ints":[1,-2,0],"ptrs":[{"n":1,"s":"p"},null],` +
		`"hook":{"x":1},"hptr":{"y":[1,2]},"text":"hello",` +
		`"num":1234.5,"raw":{"r":[1]},"bytes":"aGVsbG8=","q":"42","strict":7,` +
		`"FoldMe":8,"FOLDME":9,` +
		`"nested_any":[{"a":[1,{"b":"c"}]},null],"map_any_list":{"x":[1,2]},` +
		`"inner":{"n":4,"s":"q"}}`
	delFull := `{"id":7,"label":"x","m":{"a":"b","c":""},` +
		`"mi":{"k":1,"neg":-2},"ms":{"one":{"name":"a","n":1}},` +
		`"ma":{"s":"v","n":3,"f":1.5,"b":true,"z":null,"arr":[1,"x"],"obj":{"k":1}},` +
		`"any":{"a":[1,2,{"b":null}]},"list":[1,"two",false,null,{"k":3},[4]],` +
		`"raw":{"deep":[1,2,3]},"num":1234.5,"b64":"aGVsbG8=",` +
		`"qint":"42","qstr":"\"quoted\"","qbool":"true",` +
		`"hook":{"x":1},"since":"2024-01-02T03:04:05Z",` +
		`"maybe_ptr":{"name":"p","n":2},"maybe_map":{"a":[{"name":"z","n":9}]},` +
		`"nested":[{"name":"n1","n":1},{"name":"n2","n":2}]}`
	cases := []struct {
		name string
		in   string
		typ  reflect.Type
	}{
		{"ext", extFull, reflect.TypeFor[optExtDoc]()},
		{"extSlice", "[" + extFull + "]", reflect.TypeFor[[]optExtDoc]()},
		{"extPtrSlice", "[" + extFull + "]", reflect.TypeFor[[]*optExtDoc]()},
		{"delegate", delFull, reflect.TypeFor[optDelegateDoc]()},
		{"delegateSlice", "[" + delFull + "]", reflect.TypeFor[[]optDelegateDoc]()},
		{"rootAny", `{"a":[1,2.5,"x",true,null,{"b":2}],"s":"v"}`, reflect.TypeFor[any]()},
		{"rootAnyArray", `[1,"two",null,{"k":[3]}]`, reflect.TypeFor[any]()},
		{"rootMap", `{"a":{"n":1,"s":"x"},"b":{"n":2}}`, reflect.TypeFor[map[string]optExtInner]()},
		{"rootMapAny", `{"a":[1,{"b":null}]}`, reflect.TypeFor[map[string]any]()},
		{"rootIntMap", `{"1":"a","2":"b"}`, reflect.TypeFor[map[int]string]()},
		{
			"time",
			`{"t":"2024-01-02T03:04:05Z","p":"2024-01-02T03:04:05Z","x":1}`,
			reflect.TypeFor[optExtTimeDoc](),
		},
		{"embedded", `{"n":1,"s":"v","extra":2,"tag":"t"}`, reflect.TypeFor[optExtEmbedded]()},
		{"weirdKeys", `{"a\\b":1,"q\"t":2}`, reflect.TypeFor[optExtWeird]()},
	}
	for _, tc := range cases {
		canon := reflect.New(tc.typ).Interface()
		if err := canonicalDecodeForTest([]byte(tc.in), canon); err != nil {
			t.Fatalf("%s: canonical failed: %v", tc.name, err)
		}
		got := reflect.New(tc.typ).Interface()
		p := borrowParser()
		p.rawUTF8 = false
		ok := tryOptimisticUnmarshal([]byte(tc.in), got, p)
		releaseParser(p)
		if !ok {
			t.Fatalf("%s %s: optimistic path did not accept the document", tc.name, tc.typ)
		}
		if !reflect.DeepEqual(canon, got) {
			t.Fatalf("%s %s: value mismatch\n opt=%#v\ncanon=%#v", tc.name, tc.typ, got, canon)
		}
	}
}

// TestOptimisticExtLongAnyArrays checks []any and any targets whose arrays
// cross the internal stack-scratch capacity, so elements are copied into the
// per-call arena in the right positions.
func TestOptimisticExtLongAnyArrays(t *testing.T) {
	build := func(n int) string {
		var sb strings.Builder
		sb.WriteByte('[')
		for i := range n {
			if i > 0 {
				sb.WriteByte(',')
			}
			switch i % 4 {
			case 0:
				sb.WriteString(strconv.Itoa(i))
			case 1:
				sb.WriteString(`"s`)
				sb.WriteString(strconv.Itoa(i))
				sb.WriteString(`"`)
			case 2:
				sb.WriteString(`{"k":`)
				sb.WriteString(strconv.Itoa(i))
				sb.WriteString(`}`)
			case 3:
				sb.WriteString(`[` + strconv.Itoa(i) + `]`)
			}
		}
		sb.WriteByte(']')
		return sb.String()
	}
	for _, n := range []int{0, 1, 15, 16, 17, 31, 32, 33, 64, 70} {
		in := build(n)
		checkOptimisticTarget(
			t,
			"long-list",
			[]byte(`{"list":`+in+`}`),
			reflect.TypeFor[optExtDoc](),
		)
		checkOptimisticTarget(t, "long-any", []byte(`{"any":`+in+`}`), reflect.TypeFor[optExtDoc]())
		checkOptimisticTarget(t, "long-root", []byte(in), reflect.TypeFor[any]())
		checkOptimisticTarget(
			t,
			"long-root-list",
			[]byte(`{"x":`+in+`}`),
			reflect.TypeFor[map[string]any](),
		)
	}
	// A long array must really decode on the optimistic path.
	typ := reflect.TypeFor[any]()
	in := build(40)
	got := reflect.New(typ).Interface()
	p := borrowParser()
	p.rawUTF8 = false
	ok := tryOptimisticUnmarshal([]byte(in), got, p)
	releaseParser(p)
	if !ok {
		t.Fatal("long root any array: optimistic path did not accept")
	}
	canon := reflect.New(typ).Interface()
	if err := canonicalDecodeForTest([]byte(in), canon); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(canon, got) {
		t.Fatalf("long root any array mismatch")
	}
	// Exact-name matches outrank case-folded ones, as in encoding/json.
	checkOptimisticTarget(
		t,
		"exact-over-fold",
		[]byte(`{"a":1,"e":3,"f":"f","A":2}`),
		reflect.TypeFor[struct {
			A int `json:"A"`
			E int `json:"e"`
			F int `json:"F"`
		}](),
	)
}

// TestOptimisticExtScalarArrayPrescan covers the element-count prescan used
// for scalar slices: whitespace before elements, strings with commas, brackets
// and escapes, invalid UTF-8, and malformed arrays that must fall back to the
// canonical decoder without changing the target.
func TestOptimisticExtScalarArrayPrescan(t *testing.T) {
	typ := reflect.TypeFor[optExtDoc]()
	for _, tc := range []struct{ name, in string }{
		{"ws", `{"strings":[ "a" , "b" ] , "ints":[ 1 , -2 , 0 ]}`},
		{"nlws", "{\n\"strings\": [\n\"a\",\n\"b\"\n],\n\"ints\": [\n1,\n2\n]\n}"},
		{"escapes", `{"strings":["a,]", "b\"]", "c\\", "q\"t", "]"],"ints":[1,2,3]}`},
		{"invalidUTF8", "{\"strings\":[\"a\xffb\",\"ok\"],\"ints\":[1,2]}"},
		{"nulls", `{"strings":[null,"x"],"ints":[null,1]}`},
		{"empty", `{"strings":[],"ints":[]}`},
		{"unclosed", `{"strings":["a","b"`},
		{"trailingComma", `{"strings":["a",],"ints":[1]}`},
		{"mismatched", `{"strings":["a"},"ints":[1]}`},
		{"badEscape", `{"strings":["a\q"],"ints":[1]}`},
		{"nonScalarElem", `{"strings":[["a"]],"ints":[1]}`},
		{"intsBad", `{"ints":[1,true,3]}`},
		{"intOverflow", `{"ints":[99999999999999999999999]}`},
	} {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), typ)
	}
}
