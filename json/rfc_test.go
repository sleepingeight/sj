package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

// rfcCase is one raw file from the JSONTestSuite corpus.
type rfcCase struct {
	name string
	data []byte
	kind byte // 'y', 'n', or 'i'
}

const rfcCorpusDir = "testdata/JSONTestSuite"

// loadRFC8259Corpus reads every .json file in the JSONTestSuite directory. It
// fails if the set does not contain the expected 318 files.
func loadRFC8259Corpus(t *testing.T) []rfcCase {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(rfcCorpusDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 318 {
		t.Fatalf("JSONTestSuite corpus has %d files, want 318", len(paths))
	}
	sort.Strings(paths)
	out := make([]rfcCase, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(path)
		out = append(out, rfcCase{name: name, data: data, kind: name[0]})
	}
	return out
}

// rfcInvalidUTF8Exceptions lists the JSONTestSuite n_ files where SJ is
// stricter than encoding/json, as section 8.1 of RFC 8259 specifies. Each file
// contains invalid UTF-8 inside a string. SJ rejects the document in Valid and
// in Unmarshal into any and RawMessage. encoding/json accepts the document and
// substitutes U+FFFD when it unquotes a string.
var rfcInvalidUTF8Exceptions = map[string]bool{
	"n_string_UTF-8_invalid_sequence.json":         true,
	"n_string_UTF8_surrogate_U+D800.json":          true,
	"n_string_invalid_utf-8.json":                  true,
	"n_string_iso_latin_1.json":                    true,
	"n_string_lone_utf8_continuation_byte.json":    true,
	"n_string_not_in_unicode_range.json":           true,
	"n_string_overlong_sequence_2_bytes.json":      true,
	"n_string_overlong_sequence_6_bytes.json":      true,
	"n_string_overlong_sequence_6_bytes_null.json": true,
	"n_string_truncated-utf-8.json":                true,
}

// rfcEqualJSON compares two decoded JSON values and treats NaN as equal to
// NaN. JSON input cannot produce NaN, but the helper keeps arbitrary float
// values safe and normalizes numeric equality through float64 comparison.
func rfcEqualJSON(a, b any) bool {
	if af, aok := a.(float64); aok {
		bf, bok := b.(float64)
		if !bok {
			return false
		}
		if math.IsNaN(af) && math.IsNaN(bf) {
			return true
		}
		return af == bf
	}
	switch av := a.(type) {
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !rfcEqualJSON(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			w, ok := bv[k]
			if !ok || !rfcEqualJSON(v, w) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// TestRFC8259JSONTestSuite checks the JSONTestSuite verdicts. Valid and
// Unmarshal into json.RawMessage must accept y_ files. Valid and Unmarshal into
// json.RawMessage and any must reject n_ files. i_ files have no verdict, but
// Valid must agree with Unmarshal into json.RawMessage. For every file, Valid
// must agree with Unmarshal success. The exception is a y_ document whose
// number literal overflows float64. For that document, Unmarshal into any
// fails with a number-out-of-range error, exactly as encoding/json does.
func TestRFC8259JSONTestSuite(t *testing.T) {
	cases := loadRFC8259Corpus(t)
	var yCount, nCount, iCount int
	var yOverflow []string
	for _, tc := range cases {
		data := tc.data
		valid := sjjson.Valid(data)
		var raw sjjson.RawMessage
		rawErr := sjjson.Unmarshal(data, &raw)
		var anyVal any
		anyErr := sjjson.Unmarshal(data, &anyVal)

		// Valid always agrees with Unmarshal into RawMessage.
		if valid != (rawErr == nil) {
			t.Errorf("%s: Valid=%v, Unmarshal(RawMessage) err=%v", tc.name, valid, rawErr)
		}
		// Invalid documents fail every target.
		if !valid && anyErr == nil {
			t.Errorf("%s: Valid=false but Unmarshal(any) succeeded with %#v", tc.name, anyVal)
		}

		switch tc.kind {
		case 'y':
			yCount++
			if !valid {
				t.Errorf("%s: Valid=false, want true", tc.name)
			}
			if rawErr != nil {
				t.Errorf("%s: Unmarshal(RawMessage) err=%v, want nil", tc.name, rawErr)
			}
			if anyErr != nil {
				// The only allowed y_ failure is a float64 overflow in a
				// number. encoding/json also reports that error when it decodes
				// into an interface value.
				var stdAny any
				stdErr := stdjson.Unmarshal(data, &stdAny)
				if stdErr == nil {
					t.Errorf("%s: Unmarshal(any) err=%v, encoding/json ok", tc.name, anyErr)
				}
				yOverflow = append(yOverflow, fmt.Sprintf("%s (%v)", tc.name, anyErr))
			}
		case 'n':
			nCount++
			if valid {
				t.Errorf("%s: Valid=true, want false", tc.name)
			}
			if rawErr == nil {
				t.Errorf("%s: Unmarshal(RawMessage) succeeded, want error", tc.name)
			}
			if anyErr == nil {
				t.Errorf("%s: Unmarshal(any) succeeded, want error", tc.name)
			}
		case 'i':
			iCount++
			// No verdict: only the Valid and RawMessage consistency asserted
			// above applies. Log the classification for visibility.
			t.Logf("%s: Valid=%v anyErr=%v", tc.name, valid, anyErr)
		default:
			t.Fatalf("%s: unknown corpus prefix %q", tc.name, tc.kind)
		}
	}
	if yCount != 103 || nCount != 201 || iCount != 14 {
		t.Fatalf("corpus counts y=%d n=%d i=%d, want y=103 n=201 i=14",
			yCount, nCount, iCount)
	}
	t.Logf("y float64-overflow numbers rejected into any (same as encoding/json): %v",
		yOverflow)
}

// TestEncodingJSONParityRFC compares SJ with encoding/json on every
// JSONTestSuite file for Unmarshal into any, Unmarshal into RawMessage, and
// Valid. The only allowed differences are the ten invalid UTF-8 n_ files,
// where SJ is stricter than encoding/json, as section 8.1 of RFC 8259
// specifies.
func TestEncodingJSONParityRFC(t *testing.T) {
	cases := loadRFC8259Corpus(t)
	seenExceptions := map[string]bool{}
	var mismatches int

	for _, tc := range cases {
		data := tc.data
		exception := rfcInvalidUTF8Exceptions[tc.name]

		// Unmarshal into any: error presence and decoded value parity.
		var sjAny, stdAny any
		sjErr := sjjson.Unmarshal(data, &sjAny)
		stdErr := stdjson.Unmarshal(data, &stdAny)
		switch {
		case (sjErr == nil) != (stdErr == nil):
			if exception && sjErr != nil && stdErr == nil {
				seenExceptions[tc.name] = true
			} else {
				mismatches++
				t.Errorf("%s: Unmarshal(any) err: sj=%v, std=%v", tc.name, sjErr, stdErr)
			}
		case sjErr == nil && !rfcEqualJSON(sjAny, stdAny):
			mismatches++
			t.Errorf("%s: Unmarshal(any): sj=%#v, std=%#v", tc.name, sjAny, stdAny)
		}

		// Unmarshal into RawMessage: error presence and byte parity.
		var sjRaw, stdRaw sjjson.RawMessage
		sjRawErr := sjjson.Unmarshal(data, &sjRaw)
		stdRawErr := stdjson.Unmarshal(data, &stdRaw)
		switch {
		case (sjRawErr == nil) != (stdRawErr == nil):
			if exception && sjRawErr != nil && stdRawErr == nil {
				seenExceptions[tc.name] = true
			} else {
				mismatches++
				t.Errorf("%s: Unmarshal(RawMessage) err: sj=%v, std=%v",
					tc.name, sjRawErr, stdRawErr)
			}
		case sjRawErr == nil && !bytes.Equal(sjRaw, stdRaw):
			mismatches++
			t.Errorf("%s: Unmarshal(RawMessage): sj=%q, std=%q", tc.name, sjRaw, stdRaw)
		}

		// Valid parity.
		sjValid, stdValid := sjjson.Valid(data), stdjson.Valid(data)
		if sjValid != stdValid {
			if exception && !sjValid && stdValid {
				seenExceptions[tc.name] = true
			} else {
				mismatches++
				t.Errorf("%s: Valid: sj=%v, std=%v", tc.name, sjValid, stdValid)
			}
		}
	}
	if len(seenExceptions) != len(rfcInvalidUTF8Exceptions) {
		for name := range rfcInvalidUTF8Exceptions {
			if !seenExceptions[name] {
				t.Errorf("documented exception %s did not differ from encoding/json", name)
			}
		}
		t.Errorf("observed %d documented exceptions, want %d",
			len(seenExceptions), len(rfcInvalidUTF8Exceptions))
	}
	if mismatches != 0 {
		t.Fatalf("%d unexpected encoding/json parity mismatches", mismatches)
	}
}

// TestRFCCompatTrailingChars ports Sonic's TestUnmarshalWithTrailingChars:
// Unmarshal into json.RawMessage must agree with encoding/json on whether
// characters after the value are an error.
func TestRFCCompatTrailingChars(t *testing.T) {
	inputs := []struct {
		src string
		ok  bool
	}{
		{"123", true},
		{"123 ", true},
		{"{} [] ", false},
		{"{} [ ", false},
		{"[],", false},
		{"[]null", false},
		{"false null", false},
	}
	for _, tc := range inputs {
		var sjMsg, stdMsg sjjson.RawMessage
		sjErr := sjjson.Unmarshal([]byte(tc.src), &sjMsg)
		stdErr := stdjson.Unmarshal([]byte(tc.src), &stdMsg)
		if (sjErr == nil) != tc.ok || (stdErr == nil) != tc.ok {
			t.Errorf("%q: sj err=%v, std err=%v, want ok=%v", tc.src, sjErr, stdErr, tc.ok)
		}
		if (sjErr == nil) != (stdErr == nil) {
			t.Errorf("%q: error parity mismatch: sj=%v, std=%v", tc.src, sjErr, stdErr)
		}
		if sjErr == nil && !bytes.Equal(sjMsg, stdMsg) {
			t.Errorf("%q: RawMessage sj=%q, std=%q", tc.src, sjMsg, stdMsg)
		}
		sjvalid := sjjson.Valid([]byte(tc.src))
		stdvalid := stdjson.Valid([]byte(tc.src))
		if sjvalid != stdvalid {
			t.Errorf("%q: Valid sj=%v std=%v", tc.src, sjvalid, stdvalid)
		}
	}
}

// TestRFCCompatUnescapedCharInString ports Sonic's TestUnescapedCharInString.
// Unescaped control bytes U+0000 through U+001F in a string are invalid JSON.
// Both SJ and encoding/json reject them, but the default mode of Sonic accepted
// them.
func TestRFCCompatUnescapedCharInString(t *testing.T) {
	for c := range 0x20 {
		data := []byte{'"', byte(c), '"'}
		var sjStr, stdStr string
		sjErr := sjjson.Unmarshal(data, &sjStr)
		stdErr := stdjson.Unmarshal(data, &stdStr)
		if sjErr == nil {
			t.Errorf("Unmarshal(%q): sj accepted control char, value %q", data, sjStr)
		}
		if stdErr == nil {
			t.Errorf("Unmarshal(%q): encoding/json accepted control char, value %q", data, stdStr)
		}
		if sjStr != "" || stdStr != "" {
			t.Errorf("Unmarshal(%q): partial values sj=%q std=%q, want empty", data, sjStr, stdStr)
		}
	}
}

// TestRFCCompatUnmarshalStd ports Sonic's TestCompatUnmarshalStd. It checks
// baseline Unmarshal, UseNumber, and DisallowUnknownFields parity with
// encoding/json.
func TestRFCCompatUnmarshalStd(t *testing.T) {
	data := []byte(`{"a":1.00000001E-10}`)
	var sjObj = map[string]any{}
	var stdObj = map[string]any{}
	sjErr := sjjson.Unmarshal(data, &sjObj)
	stdErr := stdjson.Unmarshal(data, &stdObj)
	if sjErr != nil || stdErr != nil {
		t.Fatalf("Unmarshal float: sj=%v std=%v", sjErr, stdErr)
	}
	if !rfcEqualJSON(sjObj, stdObj) {
		t.Fatalf("Unmarshal float: sj=%#v std=%#v", sjObj, stdObj)
	}
	// The decoded values must not alias the input buffer.
	data[2] = '0'
	if !rfcEqualJSON(sjObj, stdObj) {
		t.Fatalf("decoded object changed after input mutation: sj=%#v std=%#v", sjObj, stdObj)
	}

	// UseNumber through Decoder.
	data = []byte(`{"a":1}`)
	var sjNum, stdNum = map[string]any{}, map[string]any{}
	sjDec := sjjson.NewDecoder(bytes.NewBuffer(data))
	sjDec.UseNumber()
	stdDec := stdjson.NewDecoder(bytes.NewBuffer(data))
	stdDec.UseNumber()
	sjErr = sjDec.Decode(&sjNum)
	stdErr = stdDec.Decode(&stdNum)
	if (sjErr == nil) != (stdErr == nil) {
		t.Fatalf("UseNumber Decode: sj=%v std=%v", sjErr, stdErr)
	}
	if sjNum["a"].(sjjson.Number) != "1" || stdNum["a"].(stdjson.Number) != "1" {
		t.Fatalf("UseNumber values: sj=%T %v std=%T %v",
			sjNum["a"], sjNum["a"], stdNum["a"], stdNum["a"])
	}

	// DisallowUnknownFields into a struct with Number fields.
	data = []byte(`{"A":"1", "C":-1, "B":1}`)
	var sjStruct struct {
		A sjjson.Number
		B sjjson.Number
	}
	var stdStruct struct {
		A stdjson.Number
		B stdjson.Number
	}
	sjDec = sjjson.NewDecoder(bytes.NewBuffer(data))
	sjDec.UseNumber()
	sjDec.DisallowUnknownFields()
	stdDec = stdjson.NewDecoder(bytes.NewBuffer(data))
	stdDec.UseNumber()
	stdDec.DisallowUnknownFields()
	sjErr = sjDec.Decode(&sjStruct)
	stdErr = stdDec.Decode(&stdStruct)
	if (sjErr == nil) != (stdErr == nil) {
		t.Fatalf("DisallowUnknownFields: sj=%v std=%v", sjErr, stdErr)
	}
	if !strings.Contains(sjErr.Error(), "C") || !strings.Contains(stdErr.Error(), "C") {
		t.Fatalf("DisallowUnknownFields errors: sj=%v std=%v, want unknown field C", sjErr, stdErr)
	}
	if sjStruct.A != sjjson.Number(stdStruct.A) || sjStruct.B != sjjson.Number(stdStruct.B) {
		t.Fatalf("DisallowUnknownFields fields: sj=%q/%q std=%q/%q",
			sjStruct.A, sjStruct.B, stdStruct.A, stdStruct.B)
	}
}

// TestRFCCompatMarshalStd ports Sonic's TestCompatMarshalStd. The encoder
// compacts RawMessage values and HTML-escapes them as encoding/json does.
// Malformed RawMessage bytes report a MarshalerError, as encoding/json does.
func TestRFCCompatMarshalStd(t *testing.T) {
	type rawCase struct {
		obj     map[string]any
		wantErr bool
	}
	cases := []rawCase{
		{obj: map[string]any{
			"c": sjjson.RawMessage(` [ "<&>" ] `),
			"b": sjjson.RawMessage(` [ ] `),
		}},
		{obj: map[string]any{"a": sjjson.RawMessage(` [} `)}, wantErr: true},
		{obj: map[string]any{"a": sjjson.RawMessage(`1`)}},
	}
	for i, tc := range cases {
		sjOut, sjErr := sjjson.Marshal(tc.obj)
		stdOut, stdErr := stdjson.Marshal(tc.obj)
		if tc.wantErr {
			if sjErr == nil {
				t.Fatalf(
					"case %d: sj Marshal = %q, nil, want error for invalid RawMessage",
					i,
					sjOut,
				)
			}
			if stdErr == nil {
				t.Fatalf("case %d: std Marshal err=nil, want error for invalid RawMessage", i)
			}
			if len(sjOut) != 0 {
				t.Fatalf("case %d: sj Marshal returned %q with error", i, sjOut)
			}
			var sjME, stdME *stdjson.MarshalerError
			if !errors.As(sjErr, &sjME) {
				t.Fatalf("case %d: sj Marshal err = %T %v, want MarshalerError", i, sjErr, sjErr)
			}
			if !errors.As(stdErr, &stdME) {
				t.Fatalf("case %d: std Marshal err = %T %v, want MarshalerError", i, stdErr, stdErr)
			}
			if sjME.Err.Error() != stdME.Err.Error() {
				t.Fatalf("case %d: MarshalerError inner sj=%q std=%q", i, sjME.Err, stdME.Err)
			}
			continue
		}
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("case %d: Marshal err sj=%v std=%v", i, sjErr, stdErr)
		}
		var sjBack, stdBack any
		if err := stdjson.Unmarshal(sjOut, &sjBack); err != nil {
			t.Fatalf("case %d: sj output %q is invalid JSON: %v", i, sjOut, err)
		}
		if err := stdjson.Unmarshal(stdOut, &stdBack); err != nil {
			t.Fatalf("case %d: std output %q is invalid JSON: %v", i, stdOut, err)
		}
		if !reflect.DeepEqual(sjBack, stdBack) {
			t.Fatalf("case %d: decoded output sj=%#v std=%#v", i, sjBack, stdBack)
		}
		if !bytes.Equal(sjOut, stdOut) {
			t.Fatalf("case %d: Marshal = %q, want %q", i, sjOut, stdOut)
		}
	}

	// MarshalIndent with a RawMessage number matches stdlib exactly.
	obj := map[string]any{"a": sjjson.RawMessage(`1`)}
	sjOut, sjErr := sjjson.MarshalIndent(obj, "xxxx", "  ")
	stdOut, stdErr := stdjson.MarshalIndent(obj, "xxxx", "  ")
	if sjErr != nil || stdErr != nil || !bytes.Equal(sjOut, stdOut) {
		t.Fatalf("MarshalIndent = %q,%v want %q,%v", sjOut, sjErr, stdOut, stdErr)
	}
}

// TestRFCChunkedDecoderParity streams every valid JSONTestSuite y_ file
// through both decoders in tiny chunks. It exercises chunk boundaries for
// escapes, surrogate pairs, and UTF-8. A decode of a y_ file into any may fail
// only when a number overflows float64, which encoding/json also reports.
func TestRFCChunkedDecoderParity(t *testing.T) {
	cases := loadRFC8259Corpus(t)
	checked := 0
	for _, tc := range cases {
		if tc.kind != 'y' {
			continue
		}
		checked++
		t.Run(tc.name, func(t *testing.T) {
			r1 := &rfcChunkReader{data: tc.data}
			r2 := &rfcChunkReader{data: tc.data}
			sjDec := sjjson.NewDecoder(r1)
			stdDec := stdjson.NewDecoder(r2)
			var sjVal, stdVal any
			sjErr := sjDec.Decode(&sjVal)
			stdErr := stdDec.Decode(&stdVal)
			if (sjErr == nil) != (stdErr == nil) {
				t.Fatalf("Decode err: sj=%v std=%v", sjErr, stdErr)
			}
			if sjErr != nil {
				return // float64 overflow into any, same as encoding/json
			}
			if !rfcEqualJSON(sjVal, stdVal) {
				t.Fatalf("Decode value: sj=%#v std=%#v", sjVal, stdVal)
			}
			if sjDec.InputOffset() != stdDec.InputOffset() {
				t.Fatalf("InputOffset: sj=%d std=%d",
					sjDec.InputOffset(), stdDec.InputOffset())
			}
			// A single value consumes the whole file. The next Decode must
			// return io.EOF for both decoders.
			if err := sjDec.Decode(&sjVal); !errors.Is(err, io.EOF) {
				t.Fatalf("sj second Decode err=%v, want io.EOF", err)
			}
			if err := stdDec.Decode(&stdVal); !errors.Is(err, io.EOF) {
				t.Fatalf("std second Decode err=%v, want io.EOF", err)
			}
		})
	}
	if checked != 103 {
		t.Fatalf("checked %d y_ files, want 103", checked)
	}
}

// rfcChunkReader yields one byte per Read call. This makes the streaming
// decoders handle chunk boundaries.
type rfcChunkReader struct {
	data []byte
	off  int
}

func (r *rfcChunkReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.data[r.off]
	r.off++
	return 1, nil
}
