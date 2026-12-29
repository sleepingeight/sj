package decode

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// Types for the delegated-field differential tests: maps, interfaces, raw
// hooks, json.Number, []byte, `,string` tags, nullable values, and nested
// combinations are decoded by the canonical pipeline on their raw span.

type optDelegateHook string

func (h *optDelegateHook) UnmarshalJSON(b []byte) error {
	*h = optDelegateHook("J:" + string(b))
	return nil
}

type optDelegateInner struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

type optDelegateDoc struct {
	ID       int                           `json:"id"`
	Label    string                        `json:"label"`
	M        map[string]string             `json:"m"`
	MI       map[string]int                `json:"mi"`
	MS       map[string]optDelegateInner   `json:"ms"`
	MA       map[string]any                `json:"ma"`
	Any      any                           `json:"any"`
	List     []any                         `json:"list"`
	Raw      json.RawMessage               `json:"raw"`
	Num      json.Number                   `json:"num"`
	Bytes    []byte                        `json:"b64"`
	QInt     int                           `json:"qint,string"`
	QStr     string                        `json:"qstr,string"`
	QBool    bool                          `json:"qbool,string"`
	Hook     optDelegateHook               `json:"hook"`
	Since    *time.Time                    `json:"since"`
	MaybePtr *optDelegateInner             `json:"maybe_ptr"`
	MaybeMap map[string][]optDelegateInner `json:"maybe_map"`
	Nested   []optDelegateInner            `json:"nested"`
}

type optDelegateSlice []optDelegateDoc

func TestOptimisticDelegateDiff(t *testing.T) {
	docT := reflect.TypeFor[optDelegateDoc]()
	full := `{"id":7,"label":"x","m":{"a":"b","c":""},` +
		`"mi":{"k":1,"neg":-2},"ms":{"one":{"name":"a","n":1}},` +
		`"ma":{"s":"v","n":3,"f":1.5,"b":true,"z":null,"arr":[1,"x"],"obj":{"k":1}},` +
		`"any":{"a":[1,2,{"b":null}]},"list":[1,"two",false,null,{"k":3},[4]],` +
		`"raw":{"deep":[1,2,3]},"num":1234.5,"b64":"aGVsbG8=",` +
		`"qint":"42","qstr":"\"quoted\"","qbool":"true",` +
		`"hook":{"x":1},"since":"2024-01-02T03:04:05Z",` +
		`"maybe_ptr":{"name":"p","n":2},"maybe_map":{"a":[{"name":"z","n":9}]},` +
		`"nested":[{"name":"n1","n":1},{"name":"n2","n":2}]}`
	cases := []struct{ name, in string }{
		{"full", full},
		{"empty", `{}`},
		{"spaces", " \n\t" + full + " \r\n"},
		{"nulls", `{"id":1,"m":null,"ms":null,"any":null,"list":null,"raw":null,` +
			`"num":null,"b64":null,"qint":null,"qstr":null,"qbool":null,` +
			`"hook":null,"since":null,"maybe_ptr":null,"maybe_map":null,"nested":null}`},
		{"unknown", `{"id":2,"unknown":{"a":[1,{"b":null}]},"label":"y","hook":"raw"}`},
		{"dupKeys", `{"id":1,"m":{"a":"1"},"id":2,"m":{"b":"2"},"label":"q"}`},
		{"dupHook", `{"hook":1,"hook":{"a":2}}`},
		{"hookString", `{"hook":"s"}`},
		{"hookNumber", `{"hook":99}`},
		{"badHookErr", `{"hook":[1,]}`},
		{"badTime", `{"since":"not-a-time"}`},
		{"badTimeType", `{"since":12}`},
		{"timeNull", `{"since":null}`},
		{"badBase64", `{"b64":"!!!"}`},
		{"base64NoPad", `{"b64":"aGk"}`},
		{"base64Empty", `{"b64":""}`},
		{"base64WrongType", `{"b64":5}`},
		{"numInt", `{"num":10}`},
		{"numBad", `{"num":"x"}`},
		{"numHuge", `{"num":1e400}`},
		{"mapWrongType", `{"m":[1,2]}`},
		{"mapBadValue", `{"m":{"a":1}}`},
		{"mapBadKey", `{"mi":{"a":"x"}}`},
		{"mapNestedErr", `{"ms":{"a":{"name":1}}}`},
		{"mapNullVal", `{"mi":{"a":null}}`},
		{"anyBad", `{"any":[1,]}`},
		{"listBad", `{"list":[1,"a",]}`},
		{"rawBad", `{"raw":{"a":}}`},
		{"qintUnquoted", `{"qint":42}`},
		{"qintNotNumber", `{"qint":"abc"}`},
		{"qintNumberString", `{"qint":"42"}`},
		{"qintBool", `{"qint":"true"}`},
		{"qstrBad", `{"qstr":"plain"}`},
		{"qboolBad", `{"qbool":"yes"}`},
		{"qboolUpper", `{"qbool":"TRUE"}`},
		{"nestedBad", `{"nested":[{"name":"a","n":1},{"name":"b","n":"x"}]}`},
		{"nestedNull", `{"nested":[null,{"name":"a"}]}`},
		{"maybePtrNull", `{"maybe_ptr":null}`},
		{"maybePtrBad", `{"maybe_ptr":[]}`},
		{"trailing", `{"id":1} x`},
		{"trailingComma", `{"id":1,}`},
		{"unclosed", `{"m":{"a":"b"}`},
		{"deepMap", `{"any":` + repeatStr("[", 200) + repeatStr("]", 200) + `}`},
		{"invalidUTF8String", "{\"id\":1,\"label\":\"a\xffb\",\"nested\":" +
			"[{\"name\":\"c\xffd\",\"n\":2}],\"any\":\"e\xfff\"," +
			"\"ms\":{\"k\":{\"name\":\"g\xffh\",\"n\":1}}}"},
		{"invalidUTF8Key", "{\"id\":1,\"m\":{\"k\xff\":\"v\"},\"label\":\"ok\"}"},
		{"invalidUTF8Raw", "{\"id\":1,\"raw\":{\"a\":\"b\xffc\"},\"label\":\"ok\"}"},
		{"invalidUTF8Hook", "{\"hook\":\"x\xffy\"}"},
		{"probeThenPlain", `{"m":{"a":"b"},"id":9,"nested":[{"name":"q","n":3}],"label":"l"}`},
	}
	for _, tc := range cases {
		checkOptimisticTarget(t, tc.name, []byte(tc.in), docT)
	}
	// Root slices of documents with delegated fields.
	sliceT := reflect.TypeFor[optDelegateSlice]()
	checkOptimisticTarget(t, "sliceDoc", []byte("["+full+","+full+"]"), sliceT)
	checkOptimisticTarget(t, "sliceDocErr", []byte("["+full+",{\"id\":1,\"b64\":\"!\"}]"), sliceT)
	checkOptimisticTarget(t, "sliceDocNull", []byte("[null,"+full+"]"), sliceT)
}
