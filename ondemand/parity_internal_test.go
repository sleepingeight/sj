package ondemand

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/internal/number"
)

func canonicalParityNumber(token string) (string, bool) {
	data := []byte(token)
	_, num, err := number.ParseDOMNumber(data, 0, len(data))
	if err != nil {
		return "", false
	}
	switch num.Kind {
	case number.NumInt64:
		if num.I64 == 0 {
			return "0", true
		}
		return string(number.AppendIntDecimal(nil, num.I64)), true
	case number.NumUint64:
		if num.U64 == 0 {
			return "0", true
		}
		return string(number.AppendUintDecimal(nil, num.U64)), true
	case number.NumFloat64:
		if num.F64 == 0 {
			return "0", true
		}
		return string(number.AppendFloat64Decimal(nil, num.F64)), true
	default:
		return "", false
	}
}

func normalizeParityValue(value any) any {
	switch v := value.(type) {
	case json.Number:
		if canonical, ok := canonicalParityNumber(string(v)); ok {
			return "num:" + canonical
		}
		return "raw:" + string(v)
	case []any:
		for i := range v {
			v[i] = normalizeParityValue(v[i])
		}
		return v
	case map[string]any:
		for key, item := range v {
			v[key] = normalizeParityValue(item)
		}
		return v
	default:
		return value
	}
}

func decodeParityJSON(tb testing.TB, data []byte) any {
	tb.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		tb.Fatalf("decode %q: %v", data, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		tb.Fatalf("decode %q: trailing data (%v)", data, err)
	}
	return normalizeParityValue(value)
}

// checkOnDemandParseParity compares DOM parsing with On-Demand parsing plus
// validation on arbitrary input. On-Demand Validate checks number grammar but
// not integer/float range, so DOM NUMBER/BIGINT rejections are accepted when
// On-Demand validation succeeds. Successful documents must agree semantically
// after serializing both roots.
func checkOnDemandParseParity(tb testing.TB, input []byte) {
	tb.Helper()
	var domParser dom.Parser
	domElement, domErr := domParser.Parse(input)

	var parser Parser
	doc, odErr := parser.Iterate(input)
	if odErr == nil {
		odErr = doc.Validate()
	}
	if domErr == nil {
		if odErr != nil {
			tb.Fatalf("DOM accepted but On-Demand rejected input %q: %v", input, odErr)
		}
		domRaw, err := domElement.MarshalJSON()
		if err != nil {
			tb.Fatalf("DOM MarshalJSON(%q): %v", input, err)
		}
		odRaw, err := doc.RawJSON()
		if err != nil {
			tb.Fatalf("On-Demand RawJSON(%q): %v", input, err)
		}
		if !reflect.DeepEqual(decodeParityJSON(tb, domRaw), decodeParityJSON(tb, odRaw)) {
			tb.Fatalf("parsed values differ for %q: DOM=%s On-Demand=%s", input, domRaw, odRaw)
		}
		return
	}
	if odErr == nil {
		switch sj.CodeOf(domErr) {
		case sj.CodeBigint, sj.CodeNumber:
			return
		}
		tb.Fatalf("DOM rejected %q (%v) but On-Demand validation accepted", input, domErr)
	}
}

func TestOnDemandParseMatchesDOM(t *testing.T) {
	seeds := []string{
		`{"a":[1,2.5,true,null,"x\u00e9",{"b":[]}],"c":{},"d":"tail"}`,
		`[[[[1]]],{"k":"v","k2":[false]}]`,
		`"just a string"`,
		`12345`,
		`{"esc":"a\nb\"c\\dé"}`,
		`[]`,
		`{}`,
		`  {"a":1}  `,
		"\ufeff{\"a\":1}",
		`"a\u0000b"`,
		`-0.0`,
		`{"nested":{"a":[{"b":1}]}}`,
		`{"key":[{"k1":"v1"},{"k2":[true,false,null]}],"s":"str"}`,
		`false`,
		`null`,
		`[0,-0,1.5,-2.5e-3,1e10]`,
		`1.0700201102010001`,
	}
	replacements := []byte{'}', ']', ',', ':', '"', '\\', 'x', '0', ' ', 0x01, 0xff}
	for _, seed := range seeds {
		for i := 0; i <= len(seed); i++ {
			checkOnDemandParseParity(t, []byte(seed[:i]))
		}
		for i := range len(seed) {
			for _, repl := range replacements {
				mut := []byte(seed)
				mut[i] = repl
				checkOnDemandParseParity(t, mut)
			}
		}
	}
}

func FuzzOnDemandParseParity(f *testing.F) {
	for _, seed := range []string{
		`{"a":1}`,
		`[1,2,3]`,
		`"x"`,
		`-0.0`,
		"\ufeff{\"a\":[]}",
		`{"x":}`,
		`{"a":[1,2,{"b":"x\u00e9"}]}`,
		`[1,]`,
		`18446744073709551616`,
		`1e+1111`,
		`1.0700201102010001`,
		"\xff",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		checkOnDemandParseParity(t, input)
	})
}

func collectDOMOrder(element dom.Element, path string, out *[]string) {
	switch element.Type() {
	case dom.TypeObject:
		object, err := element.Object()
		if err != nil {
			*out = append(*out, path+"!object:"+err.Error())
			return
		}
		object.Range(func(key string, value dom.Element) bool {
			childPath := path + "." + key
			*out = append(*out, childPath+":key")
			collectDOMOrder(value, childPath, out)
			return true
		})
	case dom.TypeArray:
		array, err := element.Array()
		if err != nil {
			*out = append(*out, path+"!array:"+err.Error())
			return
		}
		array.Range(func(index int, value dom.Element) bool {
			childPath := path + "[" + strconv.Itoa(index) + "]"
			*out = append(*out, childPath+":index")
			collectDOMOrder(value, childPath, out)
			return true
		})
	default:
		raw, err := element.MarshalJSON()
		if err != nil {
			*out = append(*out, path+"!scalar:"+err.Error())
			return
		}
		*out = append(*out, path+"="+string(raw))
	}
}

func collectOnDemandOrder(value Value, path string, out *[]string) error {
	typ, err := value.Type()
	if err != nil {
		return err
	}
	switch typ {
	case TypeObject:
		object, err := value.Object()
		if err != nil {
			return err
		}
		var walkErr error
		rangeErr := object.Range(func(field Field) bool {
			key, err := field.UnescapedKey()
			if err != nil {
				walkErr = err
				return false
			}
			childPath := path + "." + key
			*out = append(*out, childPath+":key")
			if err := collectOnDemandOrder(field.Value(), childPath, out); err != nil {
				walkErr = err
				return false
			}
			return true
		})
		if walkErr != nil {
			return walkErr
		}
		return rangeErr
	case TypeArray:
		array, err := value.Array()
		if err != nil {
			return err
		}
		var walkErr error
		index := 0
		rangeErr := array.Range(func(element Value) bool {
			childPath := path + "[" + strconv.Itoa(index) + "]"
			*out = append(*out, childPath+":index")
			index++
			if err := collectOnDemandOrder(element, childPath, out); err != nil {
				walkErr = err
				return false
			}
			return true
		})
		if walkErr != nil {
			return walkErr
		}
		return rangeErr
	default:
		raw, err := value.RawJSON()
		if err != nil {
			return err
		}
		*out = append(*out, path+"="+string(raw))
		return nil
	}
}

func TestOnDemandTraversalOrderMatchesDOM(t *testing.T) {
	inputs := []string{
		`{"z":1,"a":{"m":[true,null,"s"],"b":2},"y":[{"k1":3,"k2":4},[]],"b":false}`,
		`[{"c":[1,2],"a":3},[[],{"o":{"p":4}}],"tail"]`,
	}
	for _, input := range inputs {
		var domParser dom.Parser
		domRoot, err := domParser.Parse([]byte(input))
		if err != nil {
			t.Fatalf("DOM Parse(%q): %v", input, err)
		}
		var domOrder []string
		collectDOMOrder(domRoot, "$", &domOrder)

		var parser Parser
		doc, err := parser.Iterate([]byte(input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", input, err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("Validate(%q): %v", input, err)
		}
		var odOrder []string
		if err := collectOnDemandOrder(doc.Root(), "$", &odOrder); err != nil {
			t.Fatalf("On-Demand walk(%q): %v", input, err)
		}
		if !reflect.DeepEqual(domOrder, odOrder) {
			t.Fatalf("order differs for %q\nDOM: %s\nOn-Demand: %s",
				input, strings.Join(domOrder, " "), strings.Join(odOrder, " "))
		}
	}
}
