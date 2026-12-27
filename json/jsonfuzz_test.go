package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	jsonfuzz "github.com/probelabs/json-fuzz"

	sjjson "github.com/sleepingeight/sj/json"
)

// ---- structure-aware fuzz adapter -----------------------------------------

// fzAdapter adapts the sj json facade to jsonfuzz.ParserTarget. Get decodes
// data into RawMessage trees, so returned scalar tokens keep their exact input
// spelling. String values come back without quotes. This is the raw-token
// convention that jsonfuzz.ParseStringDiff documents.
type fzAdapter struct{}

var (
	_ jsonfuzz.ParserTarget    = fzAdapter{}
	_ jsonfuzz.NumberParser    = fzAdapter{}
	_ jsonfuzz.StringParser    = fzAdapter{}
	_ jsonfuzz.BooleanParser   = fzAdapter{}
	_ jsonfuzz.IteratingParser = fzAdapter{}
	_ jsonfuzz.AliasingParser  = fzAdapter{}
)

// Get walks path through data and returns the raw value bytes, the type, and
// the value-end offset. The function removes the quote pair around a String
// value only. Containers and other scalars come back verbatim.
func (fzAdapter) Get(data []byte, path ...string) ([]byte, jsonfuzz.DataType, int, error) {
	var root sjjson.RawMessage
	if err := sjjson.Unmarshal(data, &root); err != nil {
		return nil, jsonfuzz.Unknown, -1, err
	}
	cur := bytes.TrimSpace(root)
	for _, comp := range path {
		cur = bytes.TrimSpace(cur)
		if len(cur) == 0 {
			return nil, jsonfuzz.NotExist, -1, fmt.Errorf("empty path node %q", comp)
		}
		switch cur[0] {
		case '{':
			var obj map[string]sjjson.RawMessage
			if err := sjjson.Unmarshal(cur, &obj); err != nil {
				return nil, jsonfuzz.Unknown, -1, err
			}
			next, ok := obj[comp]
			if !ok {
				return nil, jsonfuzz.NotExist, -1, fmt.Errorf("key not found: %q", comp)
			}
			cur = bytes.TrimSpace(next)
		case '[':
			idx, ok := fzArrayIndex(comp)
			if !ok {
				return nil, jsonfuzz.NotExist, -1,
					fmt.Errorf("cannot index array with %q", comp)
			}
			var arr []sjjson.RawMessage
			if err := sjjson.Unmarshal(cur, &arr); err != nil {
				return nil, jsonfuzz.Unknown, -1, err
			}
			if idx < 0 || idx >= len(arr) {
				return nil, jsonfuzz.NotExist, -1,
					fmt.Errorf("index out of range: %q", comp)
			}
			cur = bytes.TrimSpace(arr[idx])
		default:
			return nil, jsonfuzz.NotExist, -1,
				fmt.Errorf("cannot descend into scalar with %q", comp)
		}
	}
	token := bytes.TrimSpace(cur)
	dt, payload := fzClassify(token)
	offset := len(data)
	if idx := bytes.Index(data, token); idx >= 0 {
		offset = idx + len(token)
	}
	return payload, dt, offset, nil
}

// fzArrayIndex accepts both "[N]" and plain-integer array path components.
func fzArrayIndex(comp string) (int, bool) {
	if len(comp) >= 3 && comp[0] == '[' && comp[len(comp)-1] == ']' {
		comp = comp[1 : len(comp)-1]
	}
	if comp == "" {
		return 0, false
	}
	for i := 0; i < len(comp); i++ {
		if comp[i] < '0' || comp[i] > '9' {
			if i == 0 && comp[0] == '-' && len(comp) > 1 {
				continue
			}
			return 0, false
		}
	}
	idx, err := strconv.Atoi(comp)
	if err != nil {
		return 0, false
	}
	return idx, true
}

// fzClassify classifies a trimmed JSON value token. For strings, the returned
// payload removes the quotes around the token but keeps escape sequences
// verbatim.
func fzClassify(token []byte) (jsonfuzz.DataType, []byte) {
	if len(token) == 0 {
		return jsonfuzz.Unknown, token
	}
	switch token[0] {
	case '{':
		return jsonfuzz.Object, token
	case '[':
		return jsonfuzz.Array, token
	case '"':
		if len(token) >= 2 && token[len(token)-1] == '"' {
			return jsonfuzz.String, token[1 : len(token)-1]
		}
		return jsonfuzz.String, token
	case 't', 'f':
		return jsonfuzz.Boolean, token
	case 'n':
		return jsonfuzz.Null, token
	default:
		return jsonfuzz.Number, token
	}
}

// ParseInt parses an integral JSON number through the facade.
func (fzAdapter) ParseInt(token []byte) (int64, error) {
	var v int64
	if err := sjjson.Unmarshal(token, &v); err != nil {
		return 0, err
	}
	return v, nil
}

// ParseFloat parses a JSON number into float64 through the facade.
func (fzAdapter) ParseFloat(token []byte) (float64, error) {
	var v float64
	if err := sjjson.Unmarshal(token, &v); err != nil {
		return 0, err
	}
	return v, nil
}

// ParseString unescapes a raw string token, which is the bytes between quotes.
func (fzAdapter) ParseString(raw []byte) (string, error) {
	quoted := make([]byte, 0, len(raw)+2)
	quoted = append(quoted, '"')
	quoted = append(quoted, raw...)
	quoted = append(quoted, '"')
	var s string
	err := sjjson.Unmarshal(quoted, &s)
	return s, err
}

// ParseBoolean parses a JSON true/false token.
func (fzAdapter) ParseBoolean(token []byte) (bool, error) {
	var b bool
	err := sjjson.Unmarshal(token, &b)
	return b, err
}

// AliasesInput reports that decoded values do not alias the input buffer.
func (fzAdapter) AliasesInput() bool { return false }

// ArrayEach calls cb for each element of the array at path.
func (e fzAdapter) ArrayEach(
	data []byte,
	cb func(value []byte, dataType jsonfuzz.DataType, offset int, err error),
	path ...string,
) ([]byte, error) {
	val, dt, _, err := e.Get(data, path...)
	if err != nil {
		return nil, err
	}
	if dt != jsonfuzz.Array {
		return val, nil
	}
	var arr []sjjson.RawMessage
	if err := sjjson.Unmarshal(val, &arr); err != nil {
		return nil, err
	}
	for _, elem := range arr {
		token := bytes.TrimSpace(elem)
		edt, payload := fzClassify(token)
		off := len(data)
		if idx := bytes.Index(data, token); idx >= 0 {
			off = idx + len(token)
		}
		cb(payload, edt, off, nil)
	}
	return val, nil
}

// ObjectEach scans the object at path in document order with
// sjjson.Decoder.Token. It keeps duplicate keys and source order.
func (e fzAdapter) ObjectEach(
	data []byte,
	cb func(key, value []byte, dataType jsonfuzz.DataType, offset int) error,
	path ...string,
) error {
	val, dt, base, err := e.Get(data, path...)
	if err != nil {
		return err
	}
	if dt != jsonfuzz.Object {
		return nil
	}
	dec := sjjson.NewDecoder(bytes.NewReader(val))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(sjjson.Delim); !ok || d != '{' {
		return fmt.Errorf("expected object start, got %v", tok)
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected object key, got %v", keyTok)
		}
		var raw sjjson.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		token := bytes.TrimSpace(raw)
		vdt, payload := fzClassify(token)
		off := base
		if idx := bytes.Index(data, token); idx >= 0 {
			off = idx + len(token)
		}
		if err := cb([]byte(key), payload, vdt, off); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	return nil
}

// ---- documented divergences ------------------------------------------------

// fzHasBOM reports whether data begins with a UTF-8 byte-order mark.
func fzHasBOM(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

// fzDocumentedDivergence reports whether data falls under a divergence listed
// in the json package documentation. The facade rejects invalid UTF-8, where
// encoding/json replaces it. The facade also rejects a BOM. Numbers outside
// the float64 range make Unmarshal into any fail, although the document is
// syntactically valid. Lone surrogate escapes are not divergent: both
// packages accept them and decode them to U+FFFD.
func fzDocumentedDivergence(data []byte) bool {
	if !utf8.Valid(data) || fzHasBOM(data) {
		return true
	}
	if !stdjson.Valid(data) {
		return false
	}
	// A valid document that encoding/json cannot unmarshal into any is the
	// float64-range case when the decode with Number succeeds. Gate B in the
	// json-fuzz encodingjson template treats this case as documented.
	var v any
	if stdjson.Unmarshal(data, &v) == nil {
		return false
	}
	dec := stdjson.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var nv any
	return dec.Decode(&nv) == nil
}

// fzCheckValidUnmarshalDifferential compares Valid and Unmarshal into any
// against encoding/json. It allows only documented divergences.
func fzCheckValidUnmarshalDifferential(t *testing.T, data []byte) {
	t.Helper()
	sjValid, stdValid := sjjson.Valid(data), stdjson.Valid(data)
	if sjValid != stdValid && !fzDocumentedDivergence(data) {
		t.Errorf("Valid mismatch: sj=%v encoding/json=%v data=%s",
			sjValid, stdValid, jsonfuzz.TruncateForMsg(data))
	}
	if sjValid && !stdValid && !fzDocumentedDivergence(data) {
		t.Errorf("sj Valid accepted input encoding/json rejects: data=%s",
			jsonfuzz.TruncateForMsg(data))
	}
	var sv, tv any
	sjErr := sjjson.Unmarshal(data, &sv)
	stdErr := stdjson.Unmarshal(data, &tv)
	if fzDocumentedDivergence(data) {
		if sjErr == nil && stdErr != nil {
			t.Errorf("sj Unmarshal accepted documented-divergent input where "+
				"encoding/json failed: sj=%v std=%v data=%s",
				sjErr, stdErr, jsonfuzz.TruncateForMsg(data))
		}
		return
	}
	if (sjErr == nil) != (stdErr == nil) {
		t.Errorf("Unmarshal error disagreement: sj=%v encoding/json=%v data=%s",
			sjErr, stdErr, jsonfuzz.TruncateForMsg(data))
		return
	}
	if sjErr == nil && !reflect.DeepEqual(sv, tv) {
		t.Errorf("Unmarshal value mismatch: sj=%#v encoding/json=%#v data=%s",
			sv, tv, jsonfuzz.TruncateForMsg(data))
	}
}

// fzValidButUnmarshalFailedIsDocumented reports whether a failure of Unmarshal
// into any on a Valid document is the documented float64 range limit. The
// function never tolerates depth errors or other errors.
func fzValidButUnmarshalFailedIsDocumented(data []byte) bool {
	var stdV any
	if stdjson.Unmarshal(data, &stdV) == nil {
		return false
	}
	dec := sjjson.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return false
	}
	return fzContainsOutOfFloat64RangeNumber(v)
}

// fzContainsOutOfFloat64RangeNumber walks a value decoded with UseNumber and
// looks for a number whose text overflows or underflows the float64 range.
func fzContainsOutOfFloat64RangeNumber(v any) bool {
	switch x := v.(type) {
	case sjjson.Number:
		_, err := strconv.ParseFloat(string(x), 64)
		return errors.Is(err, strconv.ErrRange)
	case []any:
		return slices.ContainsFunc(x, fzContainsOutOfFloat64RangeNumber)
	case map[string]any:
		for _, elem := range x {
			if fzContainsOutOfFloat64RangeNumber(elem) {
				return true
			}
		}
	}
	return false
}

// ---- facade gate list (A-I) -----------------------------------------------

// fzSample struct is one of the decode targets that the facade gate
// exercises.
type fzSample struct {
	A int            `json:"a"`
	B string         `json:"b"`
	C []int          `json:"c"`
	D map[string]any `json:"d"`
	E bool           `json:"e"`
	F float64        `json:"f"`
	G sjjson.Number  `json:"g"`
}

// fzTransformBudget bounds the total wall time of Compact, Indent, and
// HTMLEscape on one input. Gate H uses this budget.
const fzTransformBudget = 5 * time.Second

// fzMaxNestingDepth returns the deepest container depth in data and ignores
// brackets inside strings. Gate D uses it to assert that the code rejects
// inputs past the 10000-level limit cleanly.
func fzMaxNestingDepth(data []byte) int {
	depth, maxDepth := 0, 0
	inString, escaped := false, false
	for _, c := range data {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
			if depth > maxDepth {
				maxDepth = depth
			}
		case '}', ']':
			if depth > 0 {
				depth--
			}
		}
	}
	return maxDepth
}

// fzRunFacadeGates runs gates A-I against the sj json facade for one input.
func fzRunFacadeGates(t *testing.T, data []byte) {
	t.Helper()
	gates := jsonfuzz.NewGates(t, data, nil)
	valid := sjjson.Valid(data)

	// --- Gate A/B: no panic, Valid <-> Unmarshal consistency, targets ---
	gates.NoPanic(func() {
		fzCheckValidUnmarshalDifferential(t, data)
		var v any
		unErr := sjjson.Unmarshal(data, &v)
		if valid && unErr != nil {
			if !fzValidButUnmarshalFailedIsDocumented(data) {
				t.Errorf("Gate B: Valid==true but Unmarshal failed: err=%v data=%s",
					unErr, jsonfuzz.TruncateForMsg(data))
			}
		}
		if unErr == nil && !valid {
			t.Errorf("Gate B: Valid==false but Unmarshal succeeded: data=%s",
				jsonfuzz.TruncateForMsg(data))
		}
		// Gate D: the code must reject documents nested past 10000 levels
		// cleanly. No panic and no stack overflow may occur, and Valid must
		// agree.
		if fzMaxNestingDepth(data) > 10000 {
			if valid {
				t.Errorf("Gate D: Valid accepted input deeper than 10000 levels: data=%s",
					jsonfuzz.TruncateForMsg(data))
			}
			if unErr == nil {
				t.Errorf("Gate D: Unmarshal accepted input deeper than 10000 levels: data=%s",
					jsonfuzz.TruncateForMsg(data))
			}
		}

		var m map[string]any
		var arr []any
		var sample fzSample
		var num sjjson.Number
		var i64 int64
		var f64 float64
		var b bool
		var s string
		_ = sjjson.Unmarshal(data, &m)
		_ = sjjson.Unmarshal(data, &arr)
		_ = sjjson.Unmarshal(data, &sample)
		_ = sjjson.Unmarshal(data, &num)
		_ = sjjson.Unmarshal(data, &i64)
		_ = sjjson.Unmarshal(data, &f64)
		_ = sjjson.Unmarshal(data, &b)
		_ = sjjson.Unmarshal(data, &s)
	})

	// --- Determinism of decode and encode on the same input ---
	gates.Determinism(func() ([]byte, error) {
		var v any
		if err := sjjson.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return sjjson.Marshal(v)
	})

	// --- Gate C: Unmarshal -> Marshal -> Unmarshal round-trip ---
	gates.NoPanic(func() {
		if !valid {
			return
		}
		var v1 any
		if err := sjjson.Unmarshal(data, &v1); err == nil {
			b1, err := sjjson.Marshal(v1)
			if err != nil {
				t.Errorf("Gate C: Marshal failed: err=%v data=%s",
					err, jsonfuzz.TruncateForMsg(data))
			} else {
				var v2 any
				if err := sjjson.Unmarshal(b1, &v2); err != nil {
					t.Errorf("Gate C: second Unmarshal failed: err=%v out=%s",
						err, jsonfuzz.TruncateForMsg(b1))
				} else if !reflect.DeepEqual(v1, v2) {
					t.Errorf("Gate C: round-trip mismatch:\n v1=%#v\n v2=%#v\n data=%s",
						v1, v2, jsonfuzz.TruncateForMsg(data))
				}
			}
		}

		dec1 := sjjson.NewDecoder(bytes.NewReader(data))
		dec1.UseNumber()
		var n1 any
		if err := dec1.Decode(&n1); err == nil {
			b3, err := sjjson.Marshal(n1)
			if err != nil {
				t.Errorf("Gate C: Marshal of UseNumber value failed: err=%v data=%s",
					err, jsonfuzz.TruncateForMsg(data))
			} else {
				dec2 := sjjson.NewDecoder(bytes.NewReader(b3))
				dec2.UseNumber()
				var n2 any
				if err := dec2.Decode(&n2); err != nil {
					t.Errorf("Gate C: second UseNumber decode failed: err=%v out=%s",
						err, jsonfuzz.TruncateForMsg(b3))
				} else if !reflect.DeepEqual(n1, n2) {
					t.Errorf("Gate C: Number round-trip mismatch:\n n1=%#v\n n2=%#v\n data=%s",
						n1, n2, jsonfuzz.TruncateForMsg(data))
				}
			}
		}
	})

	// --- Gate E: streaming Decoder compared with Unmarshal, plus Encoder
	// round-trip ---
	gates.NoPanic(func() {
		var decV, unV any
		decErr := sjjson.NewDecoder(bytes.NewReader(data)).Decode(&decV)
		unErr := sjjson.Unmarshal(data, &unV)
		if decErr == nil && unErr == nil {
			if !reflect.DeepEqual(decV, unV) {
				t.Errorf("Gate E: Decoder and Unmarshal differ:\n dec=%#v\n un=%#v\ndata=%s",
					decV, unV, jsonfuzz.TruncateForMsg(data))
			}
		} else if (decErr == nil) != (unErr == nil) && valid {
			t.Errorf("Gate E: on valid JSON Decoder/Unmarshal disagree: "+
				"decErr=%v unErr=%v data=%s",
				decErr, unErr, jsonfuzz.TruncateForMsg(data))
		}
		if unErr != nil {
			return
		}
		var buf bytes.Buffer
		if err := sjjson.NewEncoder(&buf).Encode(unV); err != nil {
			t.Errorf("Gate E: Encoder.Encode failed: err=%v data=%s",
				err, jsonfuzz.TruncateForMsg(data))
			return
		}
		var rt any
		if err := sjjson.NewDecoder(bytes.NewReader(buf.Bytes())).Decode(&rt); err != nil {
			t.Errorf("Gate E: Decoder.Decode of Encoder output failed: err=%v out=%s",
				err, jsonfuzz.TruncateForMsg(buf.Bytes()))
			return
		}
		if !reflect.DeepEqual(rt, unV) {
			t.Errorf("Gate E: Encoder round-trip mismatch:\n got=%#v\n want=%#v",
				rt, unV)
		}
		mb, merr := sjjson.Marshal(unV)
		if merr != nil {
			t.Errorf("Gate E: Marshal failed: err=%v", merr)
		} else if !bytes.Equal(bytes.TrimSuffix(buf.Bytes(), []byte("\n")), mb) {
			t.Errorf("Gate E: Encoder and Marshal outputs differ: enc=%s marshal=%s",
				jsonfuzz.TruncateForMsg(buf.Bytes()), jsonfuzz.TruncateForMsg(mb))
		}
	})

	// --- Gate F/H: transforms never panic and stay budget-bounded ---
	gates.NoPanic(func() {
		var dst bytes.Buffer
		start := time.Now()
		_ = sjjson.Compact(&dst, data)
		dst.Reset()
		_ = sjjson.Indent(&dst, data, "", "  ")
		dst.Reset()
		sjjson.HTMLEscape(&dst, data)
		if elapsed := time.Since(start); elapsed > fzTransformBudget {
			t.Errorf("Gate H: Compact/Indent/HTMLEscape took %v (budget %v) data=%s",
				elapsed, fzTransformBudget, jsonfuzz.TruncateForMsg(data))
		}
	})

	// --- Gate I: Marshal determinism ---
	gates.NoPanic(func() {
		if !valid {
			return
		}
		dec := sjjson.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Errorf("Gate I: UseNumber decode failed on valid input: err=%v data=%s",
				err, jsonfuzz.TruncateForMsg(data))
			return
		}
		b1, e1 := sjjson.Marshal(v)
		b2, e2 := sjjson.Marshal(v)
		if (e1 == nil) != (e2 == nil) {
			t.Errorf("Gate I: Marshal error presence changed: e1=%v e2=%v data=%s",
				e1, e2, jsonfuzz.TruncateForMsg(data))
			return
		}
		if !bytes.Equal(b1, b2) {
			t.Errorf("Gate I: Marshal non-deterministic: b1=%s b2=%s data=%s",
				jsonfuzz.TruncateForMsg(b1), jsonfuzz.TruncateForMsg(b2),
				jsonfuzz.TruncateForMsg(data))
		}
	})
}

// ---- native fuzz targets ---------------------------------------------------

// FuzzJSONFuzzStructureAware runs the json-fuzz structure-aware target gates.
func FuzzJSONFuzzStructureAware(f *testing.F) {
	jsonfuzz.AddCorpus(f)
	f.Fuzz(func(t *testing.T, data []byte, path []byte) {
		jsonfuzz.RunStructureAware(t, data, path, fzAdapter{})
	})
}

// FuzzJSONFuzzFacadeGates runs gates A-I against the facade on each input.
func FuzzJSONFuzzFacadeGates(f *testing.F) {
	jsonfuzz.AddCorpusDataOnly(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		fzRunFacadeGates(t, data)
	})
}

// ---- deterministic regression tests ---------------------------------------

// TestJSONFuzzFacadeGatesOnCorpus runs gates A-I over every json-fuzz corpus
// seed, so plain go test exercises them without -fuzz.
func TestJSONFuzzFacadeGatesOnCorpus(t *testing.T) {
	for i, seed := range jsonfuzz.EncodingJSONSeeds() {
		t.Run(fmt.Sprintf("encoding_seed_%02d", i), func(t *testing.T) {
			fzRunFacadeGates(t, seed)
		})
	}
	for i, seed := range jsonfuzz.StructureAwareSeeds() {
		t.Run(fmt.Sprintf("structure_seed_%02d", i), func(t *testing.T) {
			fzRunFacadeGates(t, seed.Data)
		})
	}
	for i, seed := range jsonfuzz.PathMutationSeeds() {
		t.Run(fmt.Sprintf("path_seed_%02d", i), func(t *testing.T) {
			fzRunFacadeGates(t, seed.Data)
		})
	}
}

// TestJSONFuzzStructureAwareOnCorpus runs the structure-aware target gates
// over every (data, path) seed pair.
func TestJSONFuzzStructureAwareOnCorpus(t *testing.T) {
	for i, seed := range jsonfuzz.StructureAwareSeeds() {
		t.Run(fmt.Sprintf("structure_seed_%02d", i), func(t *testing.T) {
			jsonfuzz.RunStructureAware(t, seed.Data, seed.Path, fzAdapter{})
		})
	}
	for i, seed := range jsonfuzz.PathMutationSeeds() {
		t.Run(fmt.Sprintf("path_seed_%02d", i), func(t *testing.T) {
			jsonfuzz.RunStructureAware(t, seed.Data, seed.Path, fzAdapter{})
		})
	}
}

// TestJSONFuzzFacadeGatesOnGeneratedMutations generates documents with the
// json-fuzz grammar, applies every mutation operator, and runs gates A-I on
// each result.
func TestJSONFuzzFacadeGatesOnGeneratedMutations(t *testing.T) {
	const docs = 2000
	r := rand.New(rand.NewSource(0x534A465A))
	for i := range docs {
		doc := jsonfuzz.GenJSON(r)
		fzRunFacadeGates(t, doc)
		for opIdx, op := range jsonfuzz.MutationOps {
			mutated := op(r, doc)
			if t.Failed() {
				t.Fatalf("gate failure at doc %d operator %d", i, opIdx)
			}
			fzRunFacadeGates(t, mutated)
			if t.Failed() {
				t.Fatalf("gate failure at doc %d operator %d input=%s",
					i, opIdx, jsonfuzz.TruncateForMsg(mutated))
			}
		}
	}
}

// TestJSONFuzzFacadeDeepNesting checks gate D. Deep input must never panic.
// The code must reject input deeper than the documented 10000-level limit.
// It must decode input at or below that limit when the document is complete.
func TestJSONFuzzFacadeDeepNesting(t *testing.T) {
	depths := []int{100, 1024, 1025, 5000, 9999, 10000, 10001, 100000}
	for _, depth := range depths {
		for _, closed := range []bool{true, false} {
			shape := "open"
			if closed {
				shape = "closed"
			}
			t.Run(fmt.Sprintf("depth_%d_%s", depth, shape), func(t *testing.T) {
				data := jsonfuzz.GenDeepNesting(depth, closed)
				gates := jsonfuzz.NewGates(t, data, nil)
				var err error
				gates.NoPanic(func() {
					var v any
					err = sjjson.Unmarshal(data, &v)
				})
				gates.NoPanic(func() {
					var v any
					_ = sjjson.NewDecoder(bytes.NewReader(data)).Decode(&v)
				})
				if closed && depth <= 10000 && err != nil {
					t.Errorf("Unmarshal rejected valid depth %d: %v", depth, err)
				}
				if (!closed || depth > 10000) && err == nil {
					t.Errorf("Unmarshal accepted %s depth %d", shape, depth)
				}
				if depth > 10000 && sjjson.Valid(data) {
					t.Errorf("Valid accepted depth %d above limit", depth)
				}
			})
		}
	}
}

// TestJSONFuzzFacadeTransformDoSBudget checks gate H: Compact, Indent, and
// HTMLEscape stay within a wall-clock budget on deeply nested input.
func TestJSONFuzzFacadeTransformDoSBudget(t *testing.T) {
	const budget = 10 * time.Second
	for _, depth := range []int{1000, 10000} {
		for _, shape := range []string{"open", "closed"} {
			t.Run(fmt.Sprintf("depth_%d_%s", depth, shape), func(t *testing.T) {
				data := jsonfuzz.GenDeepNesting(depth, shape == "closed")
				for _, op := range []string{"Compact", "Indent", "HTMLEscape"} {
					t.Run(op, func(t *testing.T) {
						done := make(chan struct{})
						start := time.Now()
						go func() {
							defer close(done)
							defer func() {
								if r := recover(); r != nil {
									t.Errorf("panic in %s on depth %d: %v", op, depth, r)
								}
							}()
							var dst bytes.Buffer
							switch op {
							case "Compact":
								_ = sjjson.Compact(&dst, data)
							case "Indent":
								_ = sjjson.Indent(&dst, data, "", "  ")
							case "HTMLEscape":
								sjjson.HTMLEscape(&dst, data)
							}
						}()
						select {
						case <-done:
							if elapsed := time.Since(start); elapsed > budget {
								t.Errorf("%s took %v (budget %v)", op, elapsed, budget)
							}
						case <-time.After(budget):
							t.Fatalf("%s hung longer than %v", op, budget)
						}
					})
				}
			})
		}
	}
}

// TestJSONFuzzAdapterGetSpotChecks checks path traversal, the string payload
// convention, offset bounds, iteration, and whether values alias the input
// buffer on representative inputs.
func TestJSONFuzzAdapterGetSpotChecks(t *testing.T) {
	adapter := fzAdapter{}
	data := []byte(`{"a":[10,{"b":"x\ny"}],"":{"z":true},"n":null}`)
	cases := []struct {
		path    []string
		want    string
		wantDT  jsonfuzz.DataType
		wantErr bool
	}{
		{[]string{"a"}, `[10,{"b":"x\ny"}]`, jsonfuzz.Array, false},
		{[]string{"a", "[0]"}, `10`, jsonfuzz.Number, false},
		{[]string{"a", "1", "b"}, `x\ny`, jsonfuzz.String, false},
		{[]string{""}, `{"z":true}`, jsonfuzz.Object, false},
		{[]string{"n"}, `null`, jsonfuzz.Null, false},
		{[]string{"missing"}, ``, jsonfuzz.NotExist, true},
		{[]string{"a", "[99]"}, ``, jsonfuzz.NotExist, true},
		{[]string{"a", "[-1]"}, ``, jsonfuzz.NotExist, true},
		{[]string{"a", "[]"}, ``, jsonfuzz.NotExist, true},
		{[]string{"a", "[0]", "x"}, ``, jsonfuzz.NotExist, true},
	}
	for _, tc := range cases {
		got, dt, off, err := adapter.Get(data, tc.path...)
		if (err != nil) != tc.wantErr {
			t.Errorf("Get(%v) err = %v, wantErr %v", tc.path, err, tc.wantErr)
		}
		if string(got) != tc.want || dt != tc.wantDT {
			t.Errorf("Get(%v) = %q, %v; want %q, %v", tc.path, got, dt, tc.want, tc.wantDT)
		}
		if off < -1 || off > len(data) {
			t.Errorf("Get(%v) offset = %d, out of bounds [%d]", tc.path, off, len(data))
		}
	}
	var keys []string
	if err := adapter.ObjectEach(data, func(
		key, _ []byte, _ jsonfuzz.DataType, off int,
	) error {
		keys = append(keys, string(key))
		if off < 0 || off > len(data) {
			t.Errorf("ObjectEach offset = %d, out of bounds", off)
		}
		return nil
	}); err != nil {
		t.Fatalf("ObjectEach: %v", err)
	}
	if strings.Join(keys, ",") != "a,,n" {
		t.Errorf("ObjectEach keys = %v, want [a \"\" n]", keys)
	}
	var arrVals []string
	if _, err := adapter.ArrayEach(data, func(
		value []byte, dt jsonfuzz.DataType, off int, err error,
	) {
		if err != nil {
			t.Errorf("ArrayEach callback err: %v", err)
		}
		if off < 0 || off > len(data) {
			t.Errorf("ArrayEach offset = %d, out of bounds", off)
		}
		arrVals = append(arrVals, string(value)+":"+strconv.Itoa(int(dt)))
	}, "a"); err != nil {
		t.Fatalf("ArrayEach: %v", err)
	}
	if len(arrVals) != 2 {
		t.Errorf("ArrayEach values = %v, want 2 elements", arrVals)
	}
	if adapter.AliasesInput() {
		t.Error("AliasesInput() = true, want false")
	}
}
