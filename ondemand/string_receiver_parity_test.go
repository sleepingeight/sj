//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_string_receiver_tests.cpp. The
// C++ std::string receiver overload and the string_view overload map to Go's
// String (owned) and StringBytes (borrowed): both must return the same content
// or the same error. The allow_replacement flag and std::string capacity
// behavior have no Go equivalent.

// sampleText avoids repeating patterns so a copy from the wrong offset shows.
func sampleText(length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var b strings.Builder
	b.Grow(length)
	for i := range length {
		b.WriteByte(alphabet[i%len(alphabet)])
	}
	return b.String()
}

// stringTestContents mirrors test_strings() in the C++ test, without quotes.
func stringTestContents() []string {
	var contents []string
	for length := 0; length <= 80; length++ {
		contents = append(contents, sampleText(length))
	}
	escapes := []string{`\n`, `\"`, `\\`, `\/`, `\u00e9`, `\ud83d\ude00`}
	lengths := []int{0, 1, 14, 15, 16, 21, 22, 23, 31, 32, 33, 63, 64, 100}
	for _, escape := range escapes {
		for _, length := range lengths {
			contents = append(contents, escape+sampleText(length))
			contents = append(contents, sampleText(length/2)+escape+sampleText(length-length/2))
			contents = append(contents, sampleText(length)+escape)
		}
	}
	for length := 12; length <= 24; length++ {
		contents = append(contents, sampleText(length)+"\xc3\xa9")         // U+00E9, 2 bytes
		contents = append(contents, sampleText(length)+"\xf0\x9f\x98\x80") // U+1F600, 4 bytes
	}
	contents = append(contents, `\q`, `abc\x`, `\ud83d`, `abc\ude00def`, sampleText(30)+`\ud83d`)
	return contents
}

func sameStringResult(
	t *testing.T, jsonString, got string, gotErr error, gotBytes []byte, gotBytesErr error,
) {
	t.Helper()
	if sj.CodeOf(gotErr) != sj.CodeOf(gotBytesErr) {
		t.Fatalf("%s: String error %v, StringBytes error %v", jsonString, gotErr, gotBytesErr)
	}
	if gotErr == nil && got != string(gotBytes) {
		t.Fatalf("%s: String = %q, StringBytes = %q", jsonString, got, gotBytes)
	}
}

func checkArrayStringParity(t *testing.T, jsonString string) {
	t.Helper()
	doc, _ := numberDoc(t, "["+jsonString+"]")
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	val, ok, err := arr.Next()
	if err != nil || !ok {
		t.Fatalf("%s array Next = %v, %v", jsonString, ok, err)
	}
	got, gotErr := val.String()

	doc, _ = numberDoc(t, "["+jsonString+"]")
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	val, ok, err = arr.Next()
	if err != nil || !ok {
		t.Fatalf("%s array Next = %v, %v", jsonString, ok, err)
	}
	gotBytes, gotBytesErr := val.StringBytes()
	sameStringResult(t, jsonString, got, gotErr, gotBytes, gotBytesErr)

	// get<std::string>() has a Go equivalent in Get[string].
	doc, _ = numberDoc(t, "["+jsonString+"]")
	arr, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	val, ok, err = arr.Next()
	if err != nil || !ok {
		t.Fatalf("%s array Next = %v, %v", jsonString, ok, err)
	}
	decoded, decodeErr := ondemand.Get[string](val)
	if sj.CodeOf(decodeErr) != sj.CodeOf(gotErr) {
		t.Fatalf("%s: Get[string] error %v, String error %v", jsonString, decodeErr, gotErr)
	}
	if decodeErr == nil && decoded != got {
		t.Fatalf("%s: Get[string] = %q, String = %q", jsonString, decoded, got)
	}
}

func checkObjectKeyParity(t *testing.T, jsonString string) {
	t.Helper()
	doc, _ := numberDoc(t, "{"+jsonString+":0}")
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("%s object Next = %v, %v", jsonString, ok, err)
	}
	got, gotErr := field.UnescapedKey()

	doc, _ = numberDoc(t, "{"+jsonString+":0}")
	obj, err = doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err = obj.Next()
	if err != nil || !ok {
		t.Fatalf("%s object Next = %v, %v", jsonString, ok, err)
	}
	gotBytes, gotBytesErr := field.UnescapedKeyBytes()
	sameStringResult(t, jsonString, got, gotErr, gotBytes, gotBytesErr)
}

func checkRootStringParity(t *testing.T, jsonString string) {
	t.Helper()
	doc, _ := numberDoc(t, jsonString)
	got, gotErr := doc.String()

	doc, _ = numberDoc(t, jsonString)
	gotBytes, gotBytesErr := doc.Root().StringBytes()
	sameStringResult(t, jsonString, got, gotErr, gotBytes, gotBytesErr)
}

func TestOnDemandStringReceiverSameAsStringBytesParity(t *testing.T) {
	for _, content := range stringTestContents() {
		jsonString := `"` + content + `"`
		checkArrayStringParity(t, jsonString)
		checkObjectKeyParity(t, jsonString)
		checkRootStringParity(t, jsonString)
	}
}

func TestOnDemandStringReceiverReusedDocumentParity(t *testing.T) {
	// Each string replaces the previous result, whether it is longer or shorter.
	json := `["` + strings.Repeat("x", 100) + `", "short", "` + sampleText(40) +
		`", "with \"escapes\"", ""]`
	want := []string{strings.Repeat("x", 100), "short", sampleText(40), `with "escapes"`, ""}

	doc, _ := numberDoc(t, json)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if index >= len(want) {
			t.Fatalf("more values than expected")
		}
		got, err := val.String()
		if err != nil || got != want[index] {
			t.Fatalf("value %d = %q, %v; want %q", index, got, err, want[index])
		}
		index++
	}
	if index != len(want) {
		t.Fatalf("values = %d, want %d", index, len(want))
	}
}

func TestOnDemandStringReceiverEarlierStringsStayValidParity(t *testing.T) {
	// A string from String() stays valid after later values are read.
	doc, _ := numberDoc(t, `["first\nview", "with \"escape\"", "plain", "x"]`)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	first := ""
	isFirst := true
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got, err := val.String()
		if err != nil {
			t.Fatal(err)
		}
		if isFirst {
			first = got
			isFirst = false
		}
	}
	if first != "first\nview" {
		t.Fatalf("first = %q, want %q", first, "first\nview")
	}
}
