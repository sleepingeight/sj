package dom_test

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/basictests.cpp. C++-only parts (templates,
// implicit conversions, deprecated ParsedJson iterators, char8_t, prettify,
// implementation selection, and file-based examples whose data is not
// checked in) are recorded in the audit.

func TestDOMBasicIssue2213Parity(t *testing.T) {
	var p dom.Parser
	json := `[1,2,3,"4", {"a": 5}]`
	for i := range 15 {
		if _, err := p.Parse([]byte(json)); err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
	}
}

func TestDOMBasicBOMSkipParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte("\xef\xbb\xbf" + `{"score":0.8825149536132812}`))
	if err != nil {
		t.Fatal(err)
	}
	scoreEl, err := root.Get("score")
	if err != nil {
		t.Fatal(err)
	}
	score, err := scoreEl.Float64()
	if err != nil || score != 0.8825149536132812 {
		t.Fatalf("score = %v, %v", score, err)
	}
}

func TestDOMBasicIssue2017And2570Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{"score":0.8825149536132812}`))
	if err != nil {
		t.Fatal(err)
	}
	scoreEl, _ := root.Get("score")
	if score, err := scoreEl.Float64(); err != nil || score != 0.8825149536132812 {
		t.Fatalf("score = %v, %v", score, err)
	}

	root, err = p.Parse([]byte(`[44.411101, 8.908021]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{44.411101, 8.908021}
	for i, el := range arr.Elements() {
		if got := el.MustFloat64(); got != want[i] {
			t.Fatalf("element %d = %v, want %v", i, got, want[i])
		}
	}
}

func TestDOMBasicSmallIntegersParity(t *testing.T) {
	var p dom.Parser
	for m := 10; m < 20; m++ {
		for i := -1024; i < 1024; i++ {
			str := strconv.Itoa(i)
			el, err := p.Parse([]byte(str))
			if err != nil {
				t.Fatalf("%q: %v", str, err)
			}
			actual, err := el.Int64()
			if err != nil || actual != int64(i) {
				t.Fatalf("%q parsed to %d, %v; want %d", str, actual, err, i)
			}
		}
	}
}

func TestDOMBasicNinesParity(t *testing.T) {
	testingValues := []string{
		"9999999999999999999e0",
		"9999999999999999999.0",
		"9999999999999999999",
		"999999999999999999.9",
		"99999999999999999.99",
		"9999999999999999.999",
		"999999999999999.9999",
		"99999999999999.99999",
		"9999999999999.999999",
		"999999999999.9999999",
		"99999999999.99999999",
		"9999999999.999999999",
		"999999999.9999999999",
		"99999999.99999999999",
		"9999999.999999999999",
		"999999.9999999999999",
		"99999.99999999999999",
		"9999.999999999999999",
		"999.9999999999999999",
		"99.99999999999999999",
		"9.999999999999999999",
		"0.9999999999999999999",
		"0.09999999999999999999",
	}
	var p dom.Parser
	for _, input := range testingValues {
		want, err := strconv.ParseFloat(input, 64)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		el, err := p.Parse([]byte(input))
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		actual, err := el.Float64()
		if err != nil || actual != want {
			t.Fatalf("%q parsed to %v, %v; want %v", input, actual, err, want)
		}
	}
}

func TestDOMBasicPowersOfTwoParity(t *testing.T) {
	var p dom.Parser
	for i := -1075; i < 1024; i++ {
		expected := math.Ldexp(1, i)
		str := strconv.FormatFloat(expected, 'e', 16, 64)
		el, err := p.Parse([]byte(str))
		if err != nil {
			t.Fatalf("%q: %v", str, err)
		}
		actual, err := el.Float64()
		if err != nil {
			t.Fatalf("%q: %v", str, err)
		}
		if actual != expected {
			t.Fatalf("2^%d: %q parsed to %v, want %v", i, str, actual, expected)
		}
	}
}

func TestDOMBasicPowersOfTenParity(t *testing.T) {
	var p dom.Parser
	for i := -1000; i <= 308; i++ {
		for _, sign := range []string{"", "-"} {
			str := sign + "1e" + strconv.Itoa(i)
			expected, _ := strconv.ParseFloat(str, 64)
			el, err := p.Parse([]byte(str))
			if err != nil {
				t.Fatalf("%q: %v", str, err)
			}
			actual, err := el.Float64()
			if err != nil {
				t.Fatalf("%q: %v", str, err)
			}
			if actual != expected || (actual == 0 && 1/actual != 1/expected) {
				t.Fatalf("%q parsed to %v, want %v", str, actual, expected)
			}
		}
	}
}

func TestDOMBasicTruncatedBorderlineParity(t *testing.T) {
	input := "9007199254740993.0" + strings.Repeat("0", 1000)
	var p dom.Parser
	el, err := p.Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if got := el.MustFloat64(); got != 9007199254740992 {
		t.Fatalf("parsed %v, want 9007199254740992", got)
	}
}

func TestDOMBasicGroundTruthParity(t *testing.T) {
	table := []struct {
		input string
		want  string
	}{
		{
			input: `9355950000000000000.00000000000000000000000000000000001844674407` +
				`3709551616000001844674407370955161618446744073709551614073709551` +
				`6161844674407370955161600018446744073709551616600000184467440737` +
				`0955161618446744073709551614073709551616184467440737095516160001` +
				`8446744073709551616018446744073709556744516161844674407370955161` +
				`4073709551616184467440737095516160001844674407370955161601844674` +
				`4073709551611616000184467440737095001844674407370955161600184467` +
				`4407370955161600184467440737095511681644674407370955161600018440` +
				`7370955161601844674407370955161618446744073709551616000184467440` +
				`7536910751601611616000184467440737095001844674407370955161600184` +
				`4674407370955161600184467440737095516161844674407370955161600018` +
				`4495516161844674407370955161600018446744075369107516001844674407` +
				`3709`,
			want: `0x1.03ae05e8fca1cp+63`,
		},
		{`2.2250738585072013e-308`, `0x1p-1022`},
		{`-92666518056446206563E3`, `-0x1.39f764644154dp+76`},
		{`-92666518056446206563E3`, `-0x1.39f764644154dp+76`},
		{`-42823146028335318693e-128`, `-0x1.0176daa6cdaafp-360`},
		{`90054602635948575728E72`, `0x1.61ab4ea9cb6c3p+305`},
		{
			input: `1.00000000000000188558920870223463870174566020691753515394643550` +
				`6630705583683732219725697611446036056356923748302461342010637220` +
				`58e-309`,
			want: `0x0.0b8157268fdafp-1022`,
		},
		{`0e9999999999999999999999999999`, `0x0p+0`},
		{`-2402844368454405395.2`, `-0x1.0ac4f1c7422e7p+61`},
	}
	var p dom.Parser
	for _, tc := range table {
		want, err := strconv.ParseFloat(tc.want, 64)
		if err != nil {
			t.Fatalf("%q: %v", tc.want, err)
		}
		el, err := p.Parse([]byte(tc.input))
		if err != nil {
			t.Fatalf("%q: %v", tc.input, err)
		}
		got, err := el.Float64()
		if err != nil || got != want {
			t.Fatalf("%q parsed to %v, %v; want %v", tc.input, got, err, want)
		}
	}
}

func TestDOMBasicSpecificNumberTestsParity(t *testing.T) {
	table := []struct {
		input string
		want  string
	}{
		{`-1e-999`, `-0.0`},
		{`-2402844368454405395.2`, `-2402844368454405395.2`},
		{`4503599627370496.5`, `4503599627370496.5`},
		{`4503599627475352.5`, `4503599627475352.5`},
		{`4503599627475353.5`, `4503599627475353.5`},
		{`2251799813685248.25`, `2251799813685248.25`},
		{`1125899906842624.125`, `1125899906842624.125`},
		{`1125899906842901.875`, `1125899906842901.875`},
		{`2251799813685803.75`, `2251799813685803.75`},
		{`4503599627370497.5`, `4503599627370497.5`},
		{`45035996.273704995`, `45035996.273704995`},
		{`45035996.273704985`, `45035996.273704985`},
		{
			input: `0.00000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000044501477170` +
				`1440227211481959341826395186963909270329129604685221944964444404` +
				`2153891033059047816270175828298317826079242213740172877389189291` +
				`0553144148156412434867599762821265346585071045737627442980259622` +
				`4490290377969811444461457051026631151003182879495279596682360399` +
				`8647925096578034214163701381261333311989876551545144031526125381` +
				`3266652951306000184917766328660755595837392240989947807556594098` +
				`1010216121988146052587425791790000716759993441450860872056815779` +
				`1543592301891033496486942061405218289243144579760516365090360651` +
				`4140377217442262561590244668525767372446430075513332450079650686` +
				`7194913776884780053099639677097589658441378944337966219939673169` +
				`3628045708486661320679701772891608002069867940855134372886767540` +
				`9720757232455434770912461317493580281734466552734375`,
			want: `0.00000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000044501477170` +
				`1440227211481959341826395186963909270329129604685221944964444404` +
				`2153891033059047816270175828298317826079242213740172877389189291` +
				`0553144148156412434867599762821265346585071045737627442980259622` +
				`4490290377969811444461457051026631151003182879495279596682360399` +
				`8647925096578034214163701381261333311989876551545144031526125381` +
				`3266652951306000184917766328660755595837392240989947807556594098` +
				`1010216121988146052587425791790000716759993441450860872056815779` +
				`1543592301891033496486942061405218289243144579760516365090360651` +
				`4140377217442262561590244668525767372446430075513332450079650686` +
				`7194913776884780053099639677097589658441378944337966219939673169` +
				`3628045708486661320679701772891608002069867940855134372886767540` +
				`9720757232455434770912461317493580281734466552734375`,
		},
		{
			input: `0.00000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000022250738585` +
				`0720088902458687608585988765042311224095946549352480256244000922` +
				`8235695178775888803759155264230978095043431208587738715835729182` +
				`1993020294379224223559819827501242041788969571311791082261043971` +
				`9796040004548973919380791989360815256131133761498420432717510336` +
				`2739154978273159414382813627511383860409424946494228631669542910` +
				`5080201815926642134996606517803095075913058719846423906068637102` +
				`0051087232827846788436319445158661350412234790147923695852083215` +
				`9762106637540161373658304419360371477835530668283453563400507407` +
				`3040135602968046375918583163124224521599262546494300836851861719` +
				`4224176464551371354201322170313704965832101546540680353974179060` +
				`2258950302350193751977303094576317321085250729930508976158251915` +
				`9720757232455434770912461317493580281734466552734375`,
			want: `0.00000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000000000000000` +
				`0000000000000000000000000000000000000000000000000000022250738585` +
				`0720088902458687608585988765042311224095946549352480256244000922` +
				`8235695178775888803759155264230978095043431208587738715835729182` +
				`1993020294379224223559819827501242041788969571311791082261043971` +
				`9796040004548973919380791989360815256131133761498420432717510336` +
				`2739154978273159414382813627511383860409424946494228631669542910` +
				`5080201815926642134996606517803095075913058719846423906068637102` +
				`0051087232827846788436319445158661350412234790147923695852083215` +
				`9762106637540161373658304419360371477835530668283453563400507407` +
				`3040135602968046375918583163124224521599262546494300836851861719` +
				`4224176464551371354201322170313704965832101546540680353974179060` +
				`2258950302350193751977303094576317321085250729930508976158251915` +
				`9720757232455434770912461317493580281734466552734375`,
		},
	}
	var p dom.Parser
	for _, tc := range table {
		want, err := strconv.ParseFloat(tc.want, 64)
		if err != nil {
			t.Fatalf("%q: %v", tc.want, err)
		}
		el, err := p.Parse([]byte(tc.input))
		if err != nil {
			t.Fatalf("%q: %v", tc.input, err)
		}
		got, err := el.Float64()
		if err != nil {
			t.Fatalf("%q: %v", tc.input, err)
		}
		if math.Signbit(got) != math.Signbit(want) {
			t.Fatalf("%q parsed to %v, want sign of %v", tc.input, got, want)
		}
		if got != want {
			t.Fatalf("%q parsed to %v, want %v", tc.input, got, want)
		}
	}
}

func TestDOMBasicSimpleOverflowsParity(t *testing.T) {
	cases := []struct {
		input string
		want  sj.Code
	}{
		{`[f]`, sj.CodeFAtom},
		{`[t]`, sj.CodeTAtom},
		{`[n]`, sj.CodeNAtom},
		{`[-]`, sj.CodeNumber},
		{`{"a":f}`, sj.CodeFAtom},
		{`{"a":t}`, sj.CodeTAtom},
		{`{"a":n}`, sj.CodeNAtom},
		{`{"a":-}`, sj.CodeNumber},
	}
	var p dom.Parser
	for _, tc := range cases {
		_, err := p.Parse([]byte(tc.input))
		if got := sj.CodeOf(err); got != tc.want {
			t.Errorf("%s error = %v, want %v", tc.input, err, tc.want)
		}
	}
}

func TestDOMBasicValidateUTF8Parity(t *testing.T) {
	// issue1187: U+FFFF encoded with four bytes is invalid.
	if sj.ValidateUTF8String("\xf0\x8f\xbf\xbf") {
		t.Fatal("accepted invalid 4-byte U+FFFF")
	}
	var p dom.Parser
	if _, err := p.Parse([]byte(`{"joe":"` + "\xf0\x8f\xbf\xbf" + `"}`)); err == nil {
		t.Fatal("parsed a document with invalid UTF-8")
	}
	// test_range
	for length := 0; length <= 128; length++ {
		source := make([]byte, length)
		for i := range source {
			source[i] = ' '
		}
		if !sj.ValidateUTF8(source) {
			t.Fatalf("rejected %d spaces", length)
		}
	}
	// test_bad_validate
	if sj.ValidateUTF8([]byte{0x80, 0x81}) {
		t.Fatal("accepted lone continuation bytes")
	}
	// test_issue1169
	source := make([]byte, 64)
	for i := range source {
		source[i] = ' '
	}
	for idx := range 64 {
		source[idx] = 255
		if sj.ValidateUTF8(source) {
			t.Fatalf("accepted 0xFF at %d", idx)
		}
		source[idx] = 0
	}
	// test_issue1169_long
	for length := 1; length <= 128; length++ {
		source := make([]byte, length)
		for i := range source {
			source[i] = ' '
		}
		source[length-1] = 255
		if sj.ValidateUTF8(source) {
			t.Fatalf("accepted trailing 0xFF at length %d", length)
		}
	}
	// test_validate
	if !sj.ValidateUTF8String(
		`{ "foo" : 1, "bar" : [ 1, 2, 3 ], ` +
			`"baz": { "a": 1, "b": 2, "c": 3 } }`,
	) {
		t.Fatal("rejected valid JSON text")
	}
}

func checkMinification(t *testing.T, input, expected string) {
	t.Helper()
	dst := make([]byte, len(input))
	out, err := sj.Minify(dst, []byte(input))
	if err != nil {
		t.Fatalf("Minify(%q): %v", input, err)
	}
	want, err := sj.MinifyString([]byte(expected))
	if err != nil {
		t.Fatalf("MinifyString(%q): %v", expected, err)
	}
	if string(out) != string(want) {
		t.Fatalf("Minify(%q) = %q, want %q", input, out, want)
	}
}

func TestDOMBasicMinifyParity(t *testing.T) {
	checkMinification(t, "", "")
	checkMinification(t, `""`, `""`)
	checkMinification(t, `3.41`, `3.41`)
	checkMinification(t,
		`{ "foo" : 1, "bar" : [ 1, 2, 0.11111111111111113 ], `+
			`"baz": { "a": 3.1415926535897936, "b": 2, "c": 3.141592653589794 } }`,
		`{"foo":1,"bar":[1,2,0.11111111111111113],`+
			`"baz":{"a":3.1415926535897936,"b":2,"c":3.141592653589794}}`)
	checkMinification(t, `[ 1,    2,    3]`, `[1,2,3]`)
	checkMinification(t,
		`{ "foo   " : 1, "b  ar" : [ 1, 2, 3 ], "baz": { "a": 1, "b": 2, "c": 3 } }`,
		`{"foo   ":1,"b  ar":[1,2,3],"baz":{"a":1,"b":2,"c":3}}`)

	// Buffer-overflow probes: all-backslash and a quoted run of spaces.
	for i := range 1024 {
		bogus := make([]byte, i)
		output := make([]byte, i)
		for j := range bogus {
			bogus[j] = '\\'
		}
		if _, err := sj.Minify(output, bogus); err != nil {
			t.Fatalf("all backslashes length %d: %v", i, err)
		}
	}
	for i := 2; i < 1024; i++ {
		bogus := make([]byte, i)
		output := make([]byte, i)
		for j := range bogus {
			bogus[j] = ' '
		}
		bogus[0] = '"'
		bogus[i-1] = '"'
		if _, err := sj.Minify(output, bogus); err != nil {
			t.Fatalf("quoted spaces length %d: %v", i, err)
		}
	}
	// A single quote is an unclosed string.
	if _, err := sj.MinifyString([]byte(`"`)); sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("single quote error = %v", err)
	}
}

func TestDOMBasicTypeMatrixParity(t *testing.T) {
	const allTypesJSON = `{
      "array": [],
      "object": {},
      "string": "foo",
      "0": 0,
      "1": 1,
      "-1": -1,
      "9223372036854775807": 9223372036854775807,
      "-9223372036854775808": -9223372036854775808,
      "9223372036854775808": 9223372036854775808,
      "18446744073709551615": 18446744073709551615,
      "0.0": 0.0,
      "0.1": 0.1,
      "1e0": 1e0,
      "1e100": 1e100,
      "true": true,
      "false": false,
      "null": null
    }`
	var p dom.Parser
	root, err := p.Parse([]byte(allTypesJSON))
	if err != nil {
		t.Fatal(err)
	}
	key := func(k string) dom.Element {
		el, err := root.Get(k)
		if err != nil {
			t.Fatalf("Get(%q): %v", k, err)
		}
		return el
	}
	wantCode := func(name string, err error, want sj.Code) {
		t.Helper()
		if got := sj.CodeOf(err); got != want {
			t.Errorf("%s error = %v, want code %v", name, err, want)
		}
	}
	wantOK := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s error = %v", name, err)
		}
	}

	el := key("array")
	if el.Type() != dom.TypeArray || el.IsNull() {
		t.Fatalf("array type = %v", el.Type())
	}
	_, err = el.Array()
	wantOK("array.Array", err)
	_, err = el.Object()
	wantCode("array.Object", err, sj.CodeIncorrectType)
	_, err = el.String()
	wantCode("array.String", err, sj.CodeIncorrectType)
	_, err = el.Int64()
	wantCode("array.Int64", err, sj.CodeIncorrectType)
	_, err = el.Uint64()
	wantCode("array.Uint64", err, sj.CodeIncorrectType)
	_, err = el.Float64()
	wantCode("array.Float64", err, sj.CodeIncorrectType)
	_, err = el.Bool()
	wantCode("array.Bool", err, sj.CodeIncorrectType)

	el = key("object")
	if el.Type() != dom.TypeObject {
		t.Fatalf("object type = %v", el.Type())
	}
	_, err = el.Object()
	wantOK("object.Object", err)
	_, err = el.Array()
	wantCode("object.Array", err, sj.CodeIncorrectType)

	el = key("string")
	if el.Type() != dom.TypeString {
		t.Fatalf("string type = %v", el.Type())
	}
	if s, err := el.String(); err != nil || s != "foo" {
		t.Fatalf("string = %q, %v", s, err)
	}
	_, err = el.Int64()
	wantCode("string.Int64", err, sj.CodeIncorrectType)

	intCases := []struct {
		key     string
		want    int64
		wantU64 bool
	}{
		{"0", 0, true},
		{"1", 1, true},
		{"-1", -1, false},
		{"9223372036854775807", math.MaxInt64, true},
		{"-9223372036854775808", math.MinInt64, false},
	}
	for _, tc := range intCases {
		el := key(tc.key)
		if got, err := el.Int64(); err != nil || got != tc.want {
			t.Errorf("%s.Int64 = %d, %v; want %d", tc.key, got, err, tc.want)
		}
		if tc.wantU64 {
			if got, err := el.Uint64(); err != nil || got != uint64(tc.want) {
				t.Errorf("%s.Uint64 = %d, %v", tc.key, got, err)
			}
		} else {
			_, err := el.Uint64()
			wantCode(tc.key+".Uint64", err, sj.CodeNumberOutOfRange)
		}
		if got, err := el.Float64(); err != nil || got != float64(tc.want) {
			t.Errorf("%s.Float64 = %v, %v", tc.key, got, err)
		}
		_, err := el.Bool()
		wantCode(tc.key+".Bool", err, sj.CodeIncorrectType)
	}
	uintCases := []struct {
		key  string
		want uint64
	}{
		{"9223372036854775808", 9223372036854775808},
		{"18446744073709551615", math.MaxUint64},
	}
	for _, tc := range uintCases {
		el := key(tc.key)
		if got, err := el.Uint64(); err != nil || got != tc.want {
			t.Errorf("%s.Uint64 = %d, %v; want %d", tc.key, got, err, tc.want)
		}
		_, err := el.Int64()
		wantCode(tc.key+".Int64", err, sj.CodeNumberOutOfRange)
		if got, err := el.Float64(); err != nil || got != float64(tc.want) {
			t.Errorf("%s.Float64 = %v, %v", tc.key, got, err)
		}
	}
	for _, tc := range []struct {
		key  string
		want float64
	}{
		{"0.0", 0.0},
		{"0.1", 0.1},
		{"1e0", 1},
		{"1e100", 1e100},
	} {
		el := key(tc.key)
		if got, err := el.Float64(); err != nil || got != tc.want {
			t.Errorf("%s.Float64 = %v, %v; want %v", tc.key, got, err, tc.want)
		}
		// C++ reports INCORRECT_TYPE for an integer cast of a DOUBLE.
		_, err := el.Int64()
		wantCode(tc.key+".Int64", err, sj.CodeIncorrectType)
		_, err = el.Uint64()
		wantCode(tc.key+".Uint64", err, sj.CodeIncorrectType)
	}
	for _, tc := range []struct {
		key  string
		want bool
	}{
		{"true", true},
		{"false", false},
	} {
		el := key(tc.key)
		if got, err := el.Bool(); err != nil || got != tc.want {
			t.Errorf("%s.Bool = %v, %v", tc.key, got, err)
		}
	}

	el = key("null")
	if el.Type() != dom.TypeNull || !el.IsNull() {
		t.Fatalf("null type = %v isNull = %v", el.Type(), el.IsNull())
	}
	for name, call := range map[string]func() error{
		"array":   func() error { _, err := el.Array(); return err },
		"object":  func() error { _, err := el.Object(); return err },
		"string":  func() error { _, err := el.String(); return err },
		"int64":   func() error { _, err := el.Int64(); return err },
		"uint64":  func() error { _, err := el.Uint64(); return err },
		"float64": func() error { _, err := el.Float64(); return err },
		"bool":    func() error { _, err := el.Bool(); return err },
	} {
		wantCode("null."+name, call(), sj.CodeIncorrectType)
	}
}

func TestDOMBasicSerializationParity(t *testing.T) {
	const document = `{ "foo" : 1, "bar" : [ 1, 2, 0.11111111111111113 ], ` +
		`"baz": { "a": 3.1415926535897936, "b": 2, "c": 3.141592653589794 } }`
	const minified = `{"foo":1,"bar":[1,2,0.11111111111111113],` +
		`"baz":{"a":3.1415926535897936,"b":2,"c":3.141592653589794}}`
	var p dom.Parser
	root, err := p.Parse([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, root); got != minified {
		t.Fatalf("root = %s, want %s", got, minified)
	}
	foo, err := root.Get("foo")
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, foo); got != "1" {
		t.Fatalf("foo = %s", got)
	}
	barEl, _ := root.Get("bar")
	bar, err := barEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, bar.Element()); got != "[1,2,0.11111111111111113]" {
		t.Fatalf("bar = %s", got)
	}
	bazEl, _ := root.Get("baz")
	baz, err := bazEl.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, baz.Element()); got !=
		`{"a":3.1415926535897936,"b":2,"c":3.141592653589794}` {
		t.Fatalf("baz = %s", got)
	}

	// to_string_tests::print_to_string_large_int
	large, err := p.Parse([]byte("-922337203685477580"))
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, large); got != "-922337203685477580" {
		t.Fatalf("large int = %s", got)
	}
	// A lone string and a number keep their exact spelling.
	emptyString, err := p.Parse([]byte(`""`))
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, emptyString); got != `""` {
		t.Fatalf("empty string = %s", got)
	}
	number, err := p.Parse([]byte("3.41"))
	if err != nil {
		t.Fatal(err)
	}
	if got := compactJSON(t, number); got != "3.41" {
		t.Fatalf("number = %s", got)
	}
}

func TestDOMBasicParserEntryPointsParity(t *testing.T) {
	var p dom.Parser
	// parser_parse
	root, err := p.Parse([]byte("[1,2,3]"))
	if err != nil || !root.IsArray() {
		t.Fatalf("parse = %v, %v", root, err)
	}
	// parser_parse_many
	stream := p.ParseMany([]byte("[1,2,3]\n[4,5,6]"))
	count := 0
	for {
		el, err := stream.Next()
		if err != nil {
			break
		}
		if _, err := el.Array(); err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("parse many count = %d, want 2", count)
	}
	// parser_parse_many_empty
	stream = p.ParseMany(nil)
	count = 0
	for {
		if _, err := stream.Next(); err != nil {
			break
		}
		count++
	}
	if count != 0 {
		t.Fatalf("empty parse many count = %d, want 0", count)
	}
	// parser_parse_many_empty_batches
	const batchSize = 128
	emptyBatches := make([]byte, batchSize*16)
	for i := range emptyBatches {
		emptyBatches[i] = ' '
	}
	copy(emptyBatches[batchSize*3+2:], "1")
	copy(emptyBatches[batchSize*10+4:], "2")
	copy(emptyBatches[batchSize*11+6:], "3")
	stream = p.ParseManyWithBatchSize(emptyBatches, batchSize*16)
	var values []uint64
	for {
		el, err := stream.Next()
		if err != nil {
			break
		}
		v, err := el.Uint64()
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, v)
	}
	if len(values) != 3 || values[0] != 1 || values[1] != 2 || values[2] != 3 {
		t.Fatalf("empty batches values = %v", values)
	}

	// parser_load_empty
	path := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Load(path); sj.CodeOf(err) != sj.CodeEmpty {
		t.Fatalf("load empty error = %v, want empty", err)
	}
}
