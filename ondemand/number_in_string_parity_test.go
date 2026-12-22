//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"errors"
	"io"
	"math"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_number_in_string_tests.cpp.
// C++ get_{int64,uint64,double}_in_string() map to Int64InString,
// Uint64InString and Float64InString. Go has no Float32-in-string getter.

const cryptoJSON = `
    {
        "ticker":{
            "base":"BTC",
            "target":"USD",
            "price":"443.7807865468",
            "volume":"31720.1493969300",
            "change":"Infinity",
            "markets":[
                {
                    "market":"bitfinex",
                    "price":"447.5000000000",
                    "volume":"10559.5293639000"
                },
                {
                    "market":"bitstamp",
                    "price":"448.5400000000",
                    "volume":"11628.2880079300"
                },
                {
                    "market":"btce",
                    "price":"432.8900000000",
                    "volume":"8561.0563600000"
                }
            ]
        },
        "timestamp":1399490941,
        "timestampstr":"1399490941"
    }
    `

func TestOnDemandNumberInStringDocumentParity(t *testing.T) {
	doc, _ := numberDoc(t, ` "-11232321" `)
	if got, err := doc.Int64InString(); err != nil || got != -11232321 {
		t.Fatalf("Int64InString = %d, %v", got, err)
	}

	doc, _ = numberDoc(t, ` "11232321" `)
	if got, err := doc.Uint64InString(); err != nil || got != 11232321 {
		t.Fatalf("Uint64InString = %d, %v", got, err)
	}

	doc, _ = numberDoc(t, ` "11232321.12" `)
	if got, err := doc.Float64InString(); err != nil || got != 11232321.12 {
		t.Fatalf("Float64InString = %v, %v", got, err)
	}
}

func TestOnDemandNumberInStringExtremeValuesParity(t *testing.T) {
	doc, _ := numberDoc(t, `"-9223372036854775808"`)
	if got, err := doc.Int64InString(); err != nil || got != math.MinInt64 {
		t.Fatalf("Int64InString = %d, %v", got, err)
	}

	doc, _ = numberDoc(t, `"-1000000000000000000"`)
	if got, err := doc.Int64InString(); err != nil || got != -1000000000000000000 {
		t.Fatalf("Int64InString = %d, %v", got, err)
	}

	doc, _ = numberDoc(t, `"18446744073709551615"`)
	if got, err := doc.Uint64InString(); err != nil || got != math.MaxUint64 {
		t.Fatalf("Uint64InString = %d, %v", got, err)
	}

	// C++ reports NUMBER_ERROR for a value past uint64; Go reports BIGINT_ERROR.
	doc, _ = numberDoc(t, `"184467440737095516150"`)
	if _, err := doc.Uint64InString(); sj.CodeOf(err) != sj.CodeBigint {
		t.Fatalf("overflow error = %v, want bigint", err)
	}
}

func TestOnDemandNumberInStringStreamsParity(t *testing.T) {
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(` 1 2 3 `))
	index := 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		index++
		got, err := doc.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if got != int64(index) {
			t.Fatalf("document %d = %d", index, got)
		}
	}
	if index != 3 {
		t.Fatalf("documents = %d, want 3", index)
	}

	p = new(ondemand.Parser)
	stream = p.IterateMany([]byte(` "1" "2" "3" `))
	index = 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		index++
		got, err := doc.Int64InString()
		if err != nil {
			t.Fatal(err)
		}
		if got != int64(index) {
			t.Fatalf("document %d in-string = %d", index, got)
		}
	}
	if index != 3 {
		t.Fatalf("documents = %d, want 3", index)
	}

	p = new(ondemand.Parser)
	stream = p.IterateMany([]byte(` ["1"] ["2"] ["3"] `))
	index = 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		index++
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		first, err := arr.At(0)
		if err != nil {
			t.Fatal(err)
		}
		got, err := first.Int64InString()
		if err != nil {
			t.Fatal(err)
		}
		if got != int64(index) {
			t.Fatalf("document %d array in-string = %d", index, got)
		}
	}
	if index != 3 {
		t.Fatalf("documents = %d, want 3", index)
	}
}

func TestOnDemandNumberInStringArrayParity(t *testing.T) {
	doc, _ := numberDoc(t, `["1.2","2.3","-42.3","2.43442e3", "-1.234e3"]`)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	wantDoubles := []float64{1.2, 2.3, -42.3, 2434.42, -1234}
	i := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Float64InString()
		if err != nil {
			t.Fatal(err)
		}
		if got != wantDoubles[i] {
			t.Fatalf("double[%d] = %v, want %v", i, got, wantDoubles[i])
		}
		i++
	}
	if i != len(wantDoubles) {
		t.Fatalf("doubles = %d, want %d", i, len(wantDoubles))
	}

	const intArrayJSON = `["1", "2", "-3", "1000", "-7844", ` +
		`"-9223372036854775807", "9223372036854775807"]`
	doc, _ = numberDoc(t, intArrayJSON)
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	wantInts := []int64{1, 2, -3, 1000, -7844, -9223372036854775807, 9223372036854775807}
	i = 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Int64InString()
		if err != nil {
			t.Fatal(err)
		}
		if got != wantInts[i] {
			t.Fatalf("int[%d] = %d, want %d", i, got, wantInts[i])
		}
		i++
	}
	if i != len(wantInts) {
		t.Fatalf("ints = %d, want %d", i, len(wantInts))
	}

	const uintArrayJSON = `["1", "2", "24", "9000", "156934", ` +
		`"10588030077111859193", "18446744073709551615"]`
	doc, _ = numberDoc(t, uintArrayJSON)
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	wantUints := []uint64{1, 2, 24, 9000, 156934, 10588030077111859193, 18446744073709551615}
	i = 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.Uint64InString()
		if err != nil {
			t.Fatal(err)
		}
		if got != wantUints[i] {
			t.Fatalf("uint[%d] = %d, want %d", i, got, wantUints[i])
		}
		i++
	}
	if i != len(wantUints) {
		t.Fatalf("uints = %d, want %d", i, len(wantUints))
	}
}

func TestOnDemandNumberInStringObjectParity(t *testing.T) {
	const objectJSON = `{"a":"1.2", "b":"-2.342e2", "c":"22", "d":"-112358", ` +
		`"e":"1080", "f":"123456789", "g":"10588030077111859193"}`
	doc, _ := numberDoc(t, objectJSON)

	field, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Float64InString(); err != nil || got != 1.2 {
		t.Fatalf("a = %v, %v", got, err)
	}
	field, err = doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Float64InString(); err != nil || got != -234.2 {
		t.Fatalf("b = %v, %v", got, err)
	}
	field, err = doc.FindField("c")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Int64InString(); err != nil || got != 22 {
		t.Fatalf("c = %v, %v", got, err)
	}
	field, err = doc.FindField("d")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Int64InString(); err != nil || got != -112358 {
		t.Fatalf("d = %v, %v", got, err)
	}
	field, err = doc.FindField("e")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Uint64InString(); err != nil || got != 1080 {
		t.Fatalf("e = %v, %v", got, err)
	}
	field, err = doc.FindField("f")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Uint64InString(); err != nil || got != 123456789 {
		t.Fatalf("f = %v, %v", got, err)
	}
	field, err = doc.FindField("g")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Uint64InString(); err != nil || got != 10588030077111859193 {
		t.Fatalf("g = %v, %v", got, err)
	}
}

func TestOnDemandNumberInStringDocsParity(t *testing.T) {
	doc, _ := numberDoc(t, ` "-1.23e1" `)
	if got, err := doc.Float64InString(); err != nil || got != -12.3 {
		t.Fatalf("double = %v, %v", got, err)
	}
	doc, _ = numberDoc(t, ` "-243" `)
	if got, err := doc.Int64InString(); err != nil || got != -243 {
		t.Fatalf("int = %v, %v", got, err)
	}
	doc, _ = numberDoc(t, ` "212213" `)
	if got, err := doc.Uint64InString(); err != nil || got != 212213 {
		t.Fatalf("uint = %v, %v", got, err)
	}
}

func TestOnDemandNumberInStringErrorsParity(t *testing.T) {
	doc, _ := numberDoc(t, ` ["13.06.54", "1.0e", "2e3r4,,."]`)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"13.06.54", "1.0e", "2e3r4,,."}
	i := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if _, err := val.Float64InString(); sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("%q error = %v, want number", want[i], err)
		}
		// The failed parse leaves the value unread, so it is still a string.
		got, err := val.String()
		if err != nil || got != want[i] {
			t.Fatalf("string = %q, %v; want %q", got, err, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("values = %d, want %d", i, len(want))
	}

	doc, _ = numberDoc(t, ` ["e", "i", "pi", "one", "zero"]`)
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"e", "i", "pi", "one", "zero"}
	i = 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		// C++ reports INCORRECT_TYPE for non-numeric text; Go's in-string
		// scanner reports NUMBER_ERROR.
		if _, err := val.Float64InString(); sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("%q error = %v, want incorrect type", want[i], err)
		}
		got, err := val.String()
		if err != nil || got != want[i] {
			t.Fatalf("string = %q, %v; want %q", got, err, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("values = %d, want %d", i, len(want))
	}
}

func TestOnDemandNumberInStringNotAStringParity(t *testing.T) {
	doc, _ := numberDoc(t, ` [512, -512, 5.12, [12,3], [-12,3], {"1":2}, true, null] `)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if _, err := val.Uint64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("element %d Uint64InString error = %v", count, err)
		}
		if _, err := val.Int64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("element %d Int64InString error = %v", count, err)
		}
		if _, err := val.Float64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("element %d Float64InString error = %v", count, err)
		}
		count++
	}
	if count != 8 {
		t.Fatalf("elements = %d, want 8", count)
	}

	for _, text := range []string{"512", "-512", "5.12"} {
		doc, _ := numberDoc(t, text)
		if _, err := doc.Uint64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("%s Uint64InString error = %v", text, err)
		}
		doc, _ = numberDoc(t, text)
		if _, err := doc.Int64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("%s Int64InString error = %v", text, err)
		}
		doc, _ = numberDoc(t, text)
		if _, err := doc.Float64InString(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("%s Float64InString error = %v", text, err)
		}
	}
}

func TestOnDemandNumberInStringJSONPointerParity(t *testing.T) {
	doc, _ := numberDoc(t, ` ["12.34", { "a":["3","5.6"], "b":{"c":"1.23e1"} }, ["1", "3.5"] ]`)
	pointers := []string{"/0", "/1/a/1", "/1/b/c", "/2/0", "/2/1"}
	want := []float64{12.34, 5.6, 12.3, 1, 3.5}
	for i, pointer := range pointers {
		val, err := doc.AtPointer(pointer)
		if err != nil {
			t.Fatalf("%s: %v", pointer, err)
		}
		got, err := val.Float64InString()
		if err != nil {
			t.Fatalf("%s: %v", pointer, err)
		}
		if got != want[i] {
			t.Fatalf("%s = %v, want %v", pointer, got, want[i])
		}
	}
}

func TestOnDemandNumberInStringCryptoParity(t *testing.T) {
	doc, _ := numberDoc(t, cryptoJSON)
	val, err := doc.AtPointer("/timestampstr")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := val.Uint64InString(); err != nil || got != 1399490941 {
		t.Fatalf("timestampstr = %d, %v", got, err)
	}

	doc, _ = numberDoc(t, cryptoJSON)
	ticker, err := doc.FindField("ticker")
	if err != nil {
		t.Fatal(err)
	}
	marketsValue, err := ticker.FindField("markets")
	if err != nil {
		t.Fatal(err)
	}
	markets, err := marketsValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	wantMarkets := []string{"bitfinex", "bitstamp", "btce"}
	wantPrices := []float64{447.5, 448.54, 432.89}
	wantVolumes := []float64{10559.5293639, 11628.28800793, 8561.05636}
	i := 0
	for {
		val, ok, err := markets.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		market, err := val.FindField("market")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := market.String(); err != nil || got != wantMarkets[i] {
			t.Fatalf("market[%d] = %q, %v", i, got, err)
		}
		price, err := val.FindField("price")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := price.Float64InString(); err != nil || got != wantPrices[i] {
			t.Fatalf("price[%d] = %v, %v", i, got, err)
		}
		volume, err := val.FindField("volume")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := volume.Float64InString(); err != nil || got != wantVolumes[i] {
			t.Fatalf("volume[%d] = %v, %v", i, got, err)
		}
		i++
	}
	if i != 3 {
		t.Fatalf("markets = %d, want 3", i)
	}

	// "Infinity" is a plain string. C++ without SIMDJSON_ENABLE_NAN_INF rejects
	// get_double_in_string with INCORRECT_TYPE; Go's scanner reports NUMBER_ERROR.
	doc, _ = numberDoc(t, cryptoJSON)
	ticker, err = doc.FindField("ticker")
	if err != nil {
		t.Fatal(err)
	}
	change, err := ticker.FindField("change")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := change.String(); err != nil || got != "Infinity" {
		t.Fatalf("change = %q, %v", got, err)
	}

	doc, _ = numberDoc(t, cryptoJSON)
	ticker, err = doc.FindField("ticker")
	if err != nil {
		t.Fatal(err)
	}
	change, err = ticker.FindField("change")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := change.Float64InString(); sj.CodeOf(err) != sj.CodeNumber {
		t.Fatalf("change Float64InString error = %v, want number", err)
	}
}
