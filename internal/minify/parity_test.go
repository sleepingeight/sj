package minify_test

import (
	"bytes"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/minify"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// minifyParityReference states the minify contract without a state machine:
// a quote is real when it is not escaped, meaning the run of backslashes
// directly before it is even, and a byte is dropped when it is JSON
// whitespace (space, tab, LF, CR) and the number of real quotes before it is
// even. The only error is an odd number of real quotes, and then the output
// length is zero.
func minifyString(src []byte) ([]byte, error) { return minify.Minify(nil, src) }

func minifyParityReference(in []byte) (out []byte, unclosed bool) {
	quotesBefore := 0
	for i, c := range in {
		run := 0
		for j := i - 1; j >= 0 && in[j] == '\\'; j-- {
			run++
		}
		realQuote := c == '"' && run%2 == 0
		isWS := c == ' ' || c == '\t' || c == '\n' || c == '\r'
		if !isWS || quotesBefore%2 != 0 {
			out = append(out, c)
		}
		if realQuote {
			quotesBefore++
		}
	}
	if quotesBefore%2 != 0 {
		return nil, true
	}
	return out, false
}

func checkMinifyParity(t *testing.T, in []byte) {
	t.Helper()
	want, wantUnclosed := minifyParityReference(in)
	got, err := minifyString(in)
	if wantUnclosed {
		if err == nil {
			t.Fatalf("Minify(%q) succeeded with %q, want unclosed string", in, got)
		}
		if sj.CodeOf(err) != sj.CodeUnclosedString {
			t.Fatalf("Minify(%q) error = %v, want CodeUnclosedString", in, err)
		}
		if len(got) != 0 {
			t.Fatalf("Minify(%q) on error = %q, want empty output", in, got)
		}
		return
	}
	if err != nil {
		t.Fatalf("Minify(%q) error = %v, want success", in, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Minify(%q) = %q, want %q", in, got, want)
	}
}

// The table cases cover raw-buffer minify behavior plus malformed-input
// cases where minify must not validate grammar.
func TestMinifyParityTable(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"whitespace_only", " \t\n\r ", ""},
		{"two_quotes", `""`, `""`},
		{"number", `3.41`, `3.41`},
		{
			name: "basic_object",
			in: `{ "foo" : 1, "bar" : [ 1, 2, 0.11111111111111113 ], ` +
				`"baz": { "a": 3.1415926535897936, "b": 2, "c": 3.141592653589794 } }`,
			want: `{"foo":1,"bar":[1,2,0.11111111111111113],` +
				`"baz":{"a":3.1415926535897936,"b":2,"c":3.141592653589794}}`,
		},
		{"array", `[ 1,    2,    3]`, `[1,2,3]`},
		{
			"object_string_spaces",
			`{ "foo   " : 1, "b  ar" : [ 1, 2, 3 ] }`,
			`{"foo   ":1,"b  ar":[1,2,3]}`,
		},
		{"unclosed_brackets_no_validation", `[ 1, 2`, `[1,2`},
		{"malformed_no_grammar", "  {{{ ]]] tru e 0123 \" x \" \"y\" ", `{{{]]]true0123" x ""y"`},
		{"adjacent_strings", `"a" "b"  "c"`, `"a""b""c"`},
		{"crlf_both_sides", "\"a\r\nb\" \r\n c", "\"a\r\nb\"c"},
		{"escaped_quote_inside", `"a\"b" c`, `"a\"b"c`},
		{"escaped_backslash_then_close_inside", `"a\\" b`, `"a\\"b`},
		{"three_backslashes_quote_inside", `"a\\\"b" c`, `"a\\\"b"c`},
		{"escaped_space_inside", `"a\ b"`, `"a\ b"`},
		// A backslash outside a string escapes the next byte, so the quote
		// does not open a string.
		{"escaped_quote_outside", `\"`, `\"`},
		{"escaped_quote_outside_space", `\" x`, `\"x`},
		{"three_backslashes_quote_outside", `\\\" x`, `\\\"x`},
		{"escaped_quote_then_real_pair_outside", `\""a"`, `\""a"`},
		{"escaped_whitespace_outside_dropped", `\ x`, `\x`},
		{"escaped_tab_outside_dropped", "\\\tx", `\x`},
		{"escaped_newline_outside_dropped", "\\\nx", `\x`},
		{"trailing_backslash_outside", `a\`, `a\`},
		{"only_backslashes", `\\\\`, `\\\\`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := minifyString([]byte(tc.in))
			if err != nil {
				t.Fatalf("Minify(%q) error = %v, want success", tc.in, err)
			}
			if string(got) != tc.want {
				t.Errorf("Minify(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMinifyParityUnclosed(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"single_quote", `"`},
		{"unclosed_word", `"abc`},
		{"unclosed_after_ws", "  \"abc  "},
		{"trailing_backslash_inside", `"a\`},
		{"quote_backslash", `"\`},
		{"even_run_quote_outside_opens", `\\" x`},
		{"four_backslashes_quote_outside_opens", `\\\\" x`},
		{"escaped_first_quote_second_opens", `\"a" b`},
		{"odd_run_quote_inside_escaped", `"a\\\"`},
		{"large_unclosed_64", `"` + strings.Repeat("a", 63)},
		{"large_unclosed_65", `"` + strings.Repeat("a", 64)},
		{"large_unclosed_1000", `"` + strings.Repeat("a", 999)},
		{"large_unclosed_after_escapes", `"` + strings.Repeat(`\n`, 200)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := minifyString([]byte(tc.in))
			if err == nil {
				t.Fatalf("Minify(%q) = %q, want unclosed string error", tc.in, got)
			}
			if sj.CodeOf(err) != sj.CodeUnclosedString {
				t.Errorf("Minify(%q) error = %v, want CodeUnclosedString", tc.in, err)
			}
			e, ok := errors.AsType[*sjerr.Error](err)
			if !ok || e.Offset != int64(len(tc.in)) {
				t.Errorf("Minify(%q) error = %v, want offset %d", tc.in, err, len(tc.in))
			}
			if len(got) != 0 {
				t.Errorf("Minify(%q) on error = %q, want empty output", tc.in, got)
			}
		})
	}
}

// Backslash runs before a quote: even runs leave the quote real,
// odd runs escape it. Checked both outside and inside a string.
func TestMinifyParityBackslashRuns(t *testing.T) {
	for n := 0; n <= 6; n++ {
		bs := strings.Repeat(`\`, n)
		// Outside: bs + `" x" y`. An even run opens at the first quote and
		// closes at the second. An odd run escapes the first quote, so the
		// second quote opens an unclosed string.
		checkMinifyParity(t, []byte(bs+`" x" y`))
		// Inside: `"` + bs + `" x`. An even run closes the string. An odd
		// run escapes the quote and leaves it unclosed.
		checkMinifyParity(t, []byte(`"`+bs+`" x`))
	}
}

// Buffers of only backslashes, and a quoted
// run of spaces, at every length up to 1024 must succeed.
func TestMinifyParityLengths(t *testing.T) {
	for i := range 1024 {
		in := []byte(strings.Repeat(`\`, i))
		got, err := minifyString(in)
		if err != nil {
			t.Fatalf("all backslashes len %d: error = %v", i, err)
		}
		if !bytes.Equal(got, in) {
			t.Fatalf("all backslashes len %d: got %q, want identity", i, got)
		}
	}
	for i := 2; i < 1024; i++ {
		in := []byte(`"` + strings.Repeat(" ", i-2) + `"`)
		got, err := minifyString(in)
		if err != nil {
			t.Fatalf("quoted spaces len %d: error = %v", i, err)
		}
		if !bytes.Equal(got, in) {
			t.Fatalf("quoted spaces len %d: got %q, want identity", i, got)
		}
	}
}

// Special bytes at every offset across the 8-byte fast path and
// the 64-byte block boundary.
func TestMinifyParityBoundaries(t *testing.T) {
	for k := 0; k <= 130; k++ {
		a := strings.Repeat("a", k)
		got, err := minifyString([]byte(a + `\" x`))
		if err != nil || string(got) != a+`\"x` {
			t.Fatalf(
				"offset %d outside escaped quote: got %q err=%v, want %q",
				k,
				got,
				err,
				a+`\"x`,
			)
		}
		checkMinifyParity(t, []byte(a+`\\" x`))
		checkMinifyParity(t, []byte(`"`+a+`\" b" c`))
		sp := strings.Repeat(" ", k)
		got, err = minifyString([]byte(`"` + sp + `" x`))
		if err != nil || string(got) != `"`+sp+`"x` {
			t.Fatalf("offset %d quoted spaces: got %q err=%v", k, got, err)
		}
		checkMinifyParity(t, []byte(`"`+a+`\`))
	}
}

// Every byte value, outside and inside a string. Only space, tab,
// LF, and CR are dropped, and only outside. Nothing else is
// validated, so control bytes and invalid UTF-8 pass through.
func TestMinifyParityAllBytes(t *testing.T) {
	for b := range 256 {
		c := byte(b)
		checkMinifyParity(t, []byte{'a', c, 'b'})
		checkMinifyParity(t, []byte{'"', 'a', c, 'b', '"'})
	}
}

func TestMinifyParityBytesExplicit(t *testing.T) {
	controls := []byte{'a', 0x00, 0x01, 0x0b, 0x0c, 0x1f, ' ', 'b'}
	wantControls := []byte{'a', 0x00, 0x01, 0x0b, 0x0c, 0x1f, 'b'}
	got, err := minifyString(controls)
	if err != nil || !bytes.Equal(got, wantControls) {
		t.Errorf("controls outside: got % x err=%v, want % x", got, err, wantControls)
	}
	inside := []byte{'"', 'a', 0x00, 0x01, 0x0b, 0x0c, 0x1f, '\t', '\n', '\r', ' ', 'b', '"'}
	got, err = minifyString(inside)
	if err != nil || !bytes.Equal(got, inside) {
		t.Errorf("controls inside: got % x err=%v, want identity", got, err)
	}
	invalid := []byte{0xff, 0xfe, ' ', 0xc3, '(', ' '}
	got, err = minifyString(invalid)
	wantInvalid := []byte{0xff, 0xfe, 0xc3, '('}
	if err != nil || !bytes.Equal(got, wantInvalid) {
		t.Errorf("invalid UTF-8 outside: got % x err=%v, want % x", got, err, wantInvalid)
	}
	invalidIn := []byte{'"', 0xff, 0xfe, 0x80, '"', ' '}
	got, err = minifyString(invalidIn)
	wantInvalidIn := []byte{'"', 0xff, 0xfe, 0x80, '"'}
	if err != nil || !bytes.Equal(got, wantInvalidIn) {
		t.Errorf("invalid UTF-8 inside: got % x err=%v, want % x", got, err, wantInvalidIn)
	}
	bom := []byte{0xef, 0xbb, 0xbf, ' ', '{', ' ', '}'}
	got, err = minifyString(bom)
	wantBOM := []byte{0xef, 0xbb, 0xbf, '{', '}'}
	if err != nil || !bytes.Equal(got, wantBOM) {
		t.Errorf("BOM: got % x err=%v, want % x", got, err, wantBOM)
	}
	utf8 := []byte("\"caf\xc3\xa9 \xe4\xb8\xad\" x")
	got, err = minifyString(utf8)
	wantUTF8 := []byte("\"caf\xc3\xa9 \xe4\xb8\xad\"x")
	if err != nil || !bytes.Equal(got, wantUTF8) {
		t.Errorf("valid UTF-8: got %q err=%v, want %q", got, err, wantUTF8)
	}
}

// Exhaustive small inputs over the bytes that drive the state
// machine, checked against minifyParityReference.
func TestMinifyParityExhaustiveSmall(t *testing.T) {
	alphabet := []byte{'a', ' ', '"', '\\', '\t'}
	var rec func(prefix []byte, depth int)
	rec = func(prefix []byte, depth int) {
		checkMinifyParity(t, append([]byte(nil), prefix...))
		if depth == 0 {
			return
		}
		for _, c := range alphabet {
			rec(append(prefix, c), depth-1)
		}
	}
	rec(nil, 7)
}

func TestMinifyParityDstReuse(t *testing.T) {
	dst := []byte("0123456789")
	out, err := minify.Minify(dst, []byte(" 1 2 "))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "12" {
		t.Errorf("Minify with dst = %q, want %q", out, "12")
	}
	if len(out) == 0 || &out[0] != &dst[0] {
		t.Errorf("Minify did not reuse dst backing array")
	}
	dst2 := []byte("0123456789")
	out, err = minify.Minify(dst2, []byte(`"ab`))
	if err == nil {
		t.Fatalf("Minify unclosed with dst succeeded with %q", out)
	}
	if len(out) != 0 {
		t.Errorf("Minify unclosed with dst = %q, want empty output", out)
	}
}

func FuzzMinify(f *testing.F) {
	f.Add([]byte(`{ "foo" : 1, "bar" : [ 1, 2, 3 ] }`))
	f.Add([]byte(`"a\"b" c`))
	f.Add([]byte{'"', 'a', '\\', 0x01, 'b', '"'})
	f.Add([]byte(`\" x`))
	f.Add([]byte(`"unclosed`))
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 4096 {
			t.Skip()
		}
		checkMinifyParity(t, input)
	})
}

func TestMinifyDoesNotModifySource(t *testing.T) {
	src := []byte(` { "alpha" : [ 1, 2, "x y" ] } `)
	original := append([]byte(nil), src...)
	dst := make([]byte, 0, len(src))

	out, err := minify.Minify(dst, src)
	if err != nil {
		t.Fatalf("Minify error = %v", err)
	}
	if string(out) != `{"alpha":[1,2,"x y"]}` {
		t.Fatalf("Minify = %q", out)
	}
	if !bytes.Equal(src, original) {
		t.Fatalf("Minify modified src: got %q, want %q", src, original)
	}
}

func TestMinifyParityMultiBlockRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(0x4d1f))
	alphabet := []byte("ab \t\n\r{}[],:\"\\0123\x00\x1f")
	for range 800 {
		n := 64 + rng.Intn(400)
		in := make([]byte, n)
		for i := range in {
			in[i] = alphabet[rng.Intn(len(alphabet))]
		}
		checkMinifyParity(t, in)
	}
}
