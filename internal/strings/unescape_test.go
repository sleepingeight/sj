package strings_test

import (
	"encoding/json"
	"errors"
	stdstrings "strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func checkUnescapeError(t *testing.T, err error, wantCode sj.Code, wantOffset int64) {
	t.Helper()

	if sj.CodeOf(err) != wantCode {
		t.Fatalf("error = %v, want code %v", err, wantCode)
	}
	typed, ok := errors.AsType[*sjerr.Error](err)
	if !ok {
		t.Fatalf("error = %T, want *sjerr.Error", err)
	}
	if typed.Offset != wantOffset {
		t.Fatalf("offset = %d, want %d", typed.Offset, wantOffset)
	}
}

func TestUnescapeStringValidEscapes(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "plain", body: "plain", want: "plain"},
		{name: "empty", body: "", want: ""},
		{name: "escaped quote", body: `\"`, want: `"`},
		{name: "escaped backslash", body: `\\`, want: `\`},
		{name: "escaped slash", body: `\/`, want: `/`},
		{name: "backspace", body: `\b`, want: "\b"},
		{name: "formfeed", body: `\f`, want: "\f"},
		{name: "newline", body: `\n`, want: "\n"},
		{name: "carriage return", body: `\r`, want: "\r"},
		{name: "tab", body: `\t`, want: "\t"},
		{name: "ascii unicode", body: `\u0041`, want: "A"},
		{name: "two-byte unicode", body: `\u00e9`, want: "é"},
		{name: "three-byte unicode", body: `\u20ac`, want: "€"},
		{name: "surrogate pair", body: `\ud83d\ude00`, want: "😀"},
		{name: "supplementary rune", body: `\uD834\uDD1E`, want: "𝄞"},
		{name: "nul character", body: `\u0000`, want: "\x00"},
		{name: "adjacent unicode", body: `\u0041\u00e9\u20ac`, want: "Aé€"},
		{name: "utf8 passthrough", body: "é😀", want: "é😀"},
		{name: "mixed escapes", body: `a\n\t\u0041\\\"b`, want: "a\n\tA\\\"b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := []byte(`"` + tt.body + `"`)
			got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
			if err != nil {
				t.Fatalf("UnescapeString(%q) error = %v", token, err)
			}
			if string(got) != tt.want {
				t.Fatalf("UnescapeString(%q) = %q, want %q", token, got, tt.want)
			}
		})
	}
}

func TestUnescapeStringErrors(t *testing.T) {
	tests := []struct {
		name       string
		token      []byte
		wantCode   sj.Code
		wantOffset int64
	}{
		{
			name:       "invalid escape",
			token:      []byte(`"a\qz"`),
			wantCode:   sj.CodeString,
			wantOffset: 2,
		},
		{
			name:       "escape before closing quote",
			token:      []byte(`"\"`),
			wantCode:   sj.CodeString,
			wantOffset: 1,
		},
		{
			name:       "malformed hex",
			token:      []byte(`"\u000g"`),
			wantCode:   sj.CodeString,
			wantOffset: 1,
		},
		{
			name:       "truncated unicode escape",
			token:      []byte(`"\u00"`),
			wantCode:   sj.CodeString,
			wantOffset: 1,
		},
		{
			name:       "lone high surrogate",
			token:      []byte(`"\uD800"`),
			wantCode:   sj.CodeString,
			wantOffset: 7,
		},
		{
			name:       "lone low surrogate",
			token:      []byte(`"\uDC00"`),
			wantCode:   sj.CodeString,
			wantOffset: 7,
		},
		{
			name:       "high surrogate followed by non-surrogate",
			token:      []byte(`"\uD800\u0041"`),
			wantCode:   sj.CodeString,
			wantOffset: 7,
		},
		{
			name:       "high surrogate followed by high surrogate",
			token:      []byte(`"\uD800\uD800"`),
			wantCode:   sj.CodeString,
			wantOffset: 7,
		},
		{
			name:       "high surrogate followed by plain byte",
			token:      []byte(`"\uD800x"`),
			wantCode:   sj.CodeString,
			wantOffset: 7,
		},
		{
			name:       "unescaped control",
			token:      []byte("\"a\x01z\""),
			wantCode:   sj.CodeUnescapedChars,
			wantOffset: 2,
		},
		{
			name:       "raw newline in long string",
			token:      []byte(`"` + stdstrings.Repeat("a", 40) + "\x1f" + `"`),
			wantCode:   sj.CodeUnescapedChars,
			wantOffset: 41,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := sjstrings.UnescapeString(tt.token, 0, len(tt.token), nil)
			checkUnescapeError(t, err, tt.wantCode, tt.wantOffset)
		})
	}
}

func TestUnescapeStringTruncatedUnicodeTightCapacity(t *testing.T) {
	for _, body := range []string{`\u`, `\u0`, `\u00`, `\u000`} {
		t.Run(body, func(t *testing.T) {
			token := []byte(`"` + body + `"`)
			dst := make([]byte, 0, len(body))

			_, err := sjstrings.UnescapeString(token, 0, len(token), dst)
			checkUnescapeError(t, err, sj.CodeString, 1)
		})
	}
}

func TestUnescapeStringReturnsDecodedPrefixOnError(t *testing.T) {
	t.Run("control byte", func(t *testing.T) {
		token := []byte("\"hello\x01world\"")
		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		checkUnescapeError(t, err, sj.CodeUnescapedChars, 6)
		if string(got) != "hello" {
			t.Fatalf("prefix = %q, want %q", got, "hello")
		}
	})

	t.Run("malformed escape", func(t *testing.T) {
		token := []byte(`"pre\n\q"`)
		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		checkUnescapeError(t, err, sj.CodeString, 6)
		if string(got) != "pre\n" {
			t.Fatalf("prefix = %q, want %q", got, "pre\n")
		}
	})
}

func TestUnescapeStringAroundChunkBoundaries(t *testing.T) {
	pieces := []struct {
		name    string
		encoded string
		decoded string
	}{
		{name: "plain", encoded: "p", decoded: "p"},
		{name: "newline", encoded: `\n`, decoded: "\n"},
		{name: "escaped quote", encoded: `\"`, decoded: `"`},
		{name: "unicode", encoded: `\u0041`, decoded: "A"},
		{name: "surrogate pair", encoded: `\ud83d\ude00`, decoded: "😀"},
	}
	for prefixLen := range 80 {
		prefix := stdstrings.Repeat("a", prefixLen)
		suffix := stdstrings.Repeat("z", 17)
		for _, piece := range pieces {
			token := []byte(`"` + prefix + piece.encoded + suffix + `"`)
			got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
			want := prefix + piece.decoded + suffix
			if err != nil || string(got) != want {
				t.Fatalf("prefix=%d case=%s: got %q err=%v, want %q",
					prefixLen, piece.name, got, err, want)
			}
		}
	}
}

func TestUnescapeStringControlOffsetsAcrossChunks(t *testing.T) {
	for prefixLen := range 80 {
		token := []byte(`"` + stdstrings.Repeat("a", prefixLen) + "\x01" + `z"`)
		_, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		checkUnescapeError(t, err, sj.CodeUnescapedChars, int64(prefixLen+1))
	}
}

func TestUnescapeStringOrdersChunkEvents(t *testing.T) {
	t.Run("control before backslash", func(t *testing.T) {
		content := []byte(stdstrings.Repeat("p", 40))
		content[7] = 0x02
		content[23] = '\\'
		content[24] = 'n'
		token := append(append([]byte{'"'}, content...), '"')

		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		checkUnescapeError(t, err, sj.CodeUnescapedChars, 8)
		if string(got) != stdstrings.Repeat("p", 7) {
			t.Fatalf("prefix = %q, want seven plain bytes", got)
		}
	})

	t.Run("backslash before control", func(t *testing.T) {
		content := []byte(stdstrings.Repeat("p", 40))
		content[5] = '\\'
		content[6] = 't'
		content[24] = 0x03
		token := append(append([]byte{'"'}, content...), '"')

		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		checkUnescapeError(t, err, sj.CodeUnescapedChars, 25)
		want := stdstrings.Repeat("p", 5) + "\t" + stdstrings.Repeat("p", 17)
		if string(got) != want {
			t.Fatalf("prefix = %q, want %q", got, want)
		}
	})
}

func TestUnescapeStringMatchesEncodingJSON(t *testing.T) {
	validSuffixes := []string{
		`"`,
		`\n"`,
		`\"tail"`,
		`\\tail"`,
		`\u0061"`,
		`\uD834\uDD1E"`,
		`\t\n\r\b\f\/"`,
	}
	for n := range 81 {
		prefix := stdstrings.Repeat("a", n)
		for _, suffix := range validSuffixes {
			token := []byte(`"` + prefix + suffix)
			var want string
			if err := json.Unmarshal(token, &want); err != nil {
				t.Fatal(err)
			}

			dst := []byte("prefix")
			got, err := sjstrings.UnescapeString(token, 0, len(token), dst)
			if err != nil || string(got) != "prefix"+want {
				t.Fatalf("n=%d suffix=%q: got %q err=%v, want %q",
					n, suffix, got, err, "prefix"+want)
			}
		}

		invalidSuffixes := []struct {
			suffix string
			code   sj.Code
		}{
			{suffix: `\q"`, code: sj.CodeString},
			{suffix: `\u000g"`, code: sj.CodeString},
			{suffix: `\uD800"`, code: sj.CodeString},
			{suffix: `\uDC00"`, code: sj.CodeString},
			{suffix: "\x01\"", code: sj.CodeUnescapedChars},
		}
		for _, tc := range invalidSuffixes {
			token := []byte(`"` + prefix + tc.suffix)
			_, err := sjstrings.UnescapeString(token, 0, len(token), nil)
			if sj.CodeOf(err) != tc.code {
				t.Fatalf("n=%d suffix=%q: error = %v, want code %v",
					n, tc.suffix, err, tc.code)
			}
		}
	}
}

func TestUnescapeStringIgnoresBytesAfterEnd(t *testing.T) {
	for _, fill := range []byte{'"', '\\', 0, 0x01, 0xff} {
		for _, n := range []int{0, 1, 7, 8, 15, 16, 29, 30, 31, 32, 33, 63, 64, 65} {
			token := []byte{'"'}
			token = append(token, []byte(stdstrings.Repeat("q", n))...)
			token = append(token, '"')
			end := len(token)
			token = append(token, []byte(stdstrings.Repeat(string(fill), 96))...)

			got, err := sjstrings.UnescapeString(token, 0, end, nil)
			if err != nil || string(got) != stdstrings.Repeat("q", n) {
				t.Fatalf("fill=%#x content=%d: got %q err=%v", fill, n, got, err)
			}
		}
	}
}

func TestUnescapeStringExactUnpaddedBounds(t *testing.T) {
	for _, contentLen := range []int{0, 1, 7, 8, 29, 30, 31, 32, 33, 63, 64, 65, 127} {
		token := make([]byte, contentLen+2)
		token[0], token[len(token)-1] = '"', '"'
		for i := 1; i < len(token)-1; i++ {
			token[i] = 'u'
		}
		exact := make([]byte, len(token))
		copy(exact, token)

		got, err := sjstrings.UnescapeString(exact, 0, len(exact), nil)
		if err != nil || string(got) != stdstrings.Repeat("u", contentLen) {
			t.Fatalf("content=%d: got %q err=%v", contentLen, got, err)
		}
	}
}

func TestUnescapeStringReusesDestinationCapacity(t *testing.T) {
	token := []byte(`"abc\n\u0041def"`)
	backing := make([]byte, 4, 128)
	copy(backing, "keep")
	dst := backing[:4]
	for i := 4; i < cap(backing); i++ {
		backing[:cap(backing)][i] = 0x7e
	}

	got, err := sjstrings.UnescapeString(token, 0, len(token), dst)
	if err != nil {
		t.Fatalf("UnescapeString error = %v", err)
	}
	if string(got) != "keepabc\nAdef" {
		t.Fatalf("result = %q, want %q", got, "keepabc\nAdef")
	}
	if string(got[:4]) != "keep" {
		t.Fatal("UnescapeString changed the pre-existing destination prefix")
	}
}

var _unescapeSink []byte
var _unescapeErrorSink error

func TestUnescapeStringLongUnicodeRunGrowth(t *testing.T) {
	surrogatePairs := stdstrings.Repeat(`\uD83D\uDE00`, 32)
	manySurrogates := stdstrings.Repeat("😀", 32)
	tests := []struct {
		name   string
		body   string
		prefix string
		want   string
		dstCap int
	}{
		{
			name:   "nil destination",
			body:   surrogatePairs,
			want:   manySurrogates,
			dstCap: -1,
		},
		{
			name:   "tight capacity with surrogate pairs",
			body:   surrogatePairs,
			want:   manySurrogates,
			dstCap: 4,
		},
		{
			name:   "small capacity with surrogate pairs",
			body:   surrogatePairs,
			want:   manySurrogates,
			dstCap: 32,
		},
		{
			name:   "mixed bmp run and surrogate pair",
			body:   stdstrings.Repeat(`\u0041`, 17) + `\uD83D\uDE00`,
			want:   stdstrings.Repeat("A", 17) + "😀",
			dstCap: 4,
		},
		{
			name:   "surrogate pair followed by bmp run",
			body:   `\uD83D\uDE00` + stdstrings.Repeat(`\u0041`, 20),
			want:   "😀" + stdstrings.Repeat("A", 20),
			dstCap: 4,
		},
		{
			name:   "existing prefix and small capacity",
			body:   surrogatePairs,
			prefix: "pre",
			want:   manySurrogates,
			dstCap: 4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := []byte(`"` + tt.body + `"`)
			var dst []byte
			if tt.dstCap >= 0 {
				dst = make([]byte, 0, tt.dstCap)
			}
			dst = append(dst, tt.prefix...)

			got, err := sjstrings.UnescapeString(token, 0, len(token), dst)
			if err != nil {
				t.Fatalf("UnescapeString error = %v", err)
			}
			want := tt.prefix + tt.want
			if string(got) != want {
				t.Fatalf("result = %q, want %q", got, want)
			}
		})
	}
}

func TestUnescapeStringAllocations(t *testing.T) {
	tests := []struct {
		name  string
		token []byte
	}{
		{
			name:  "plain",
			token: []byte(`"` + stdstrings.Repeat("plain", 20) + `"`),
		},
		{
			name:  "escaped",
			token: []byte(`"a\nb\tc\"d\\e"`),
		},
		{
			name:  "unicode",
			token: []byte(`"\u0041\u00e9\u20ac\ud83d\ude00"`),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scratch := make([]byte, 0, 256)
			allocs := testing.AllocsPerRun(100, func() {
				_unescapeSink, _unescapeErrorSink = sjstrings.UnescapeString(
					tt.token, 0, len(tt.token), scratch[:0],
				)
			})
			if allocs != 0 {
				t.Fatalf("UnescapeString allocations = %.2f, want 0", allocs)
			}
			if _unescapeErrorSink != nil {
				t.Fatalf("UnescapeString error = %v", _unescapeErrorSink)
			}
		})
	}
}

func TestUnescapeStringNilDestinationAllocations(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("race detector adds allocation overhead")
	}
	tests := []struct {
		name       string
		token      []byte
		wantAllocs float64
	}{
		{name: "empty", token: []byte(`""`), wantAllocs: 0},
		{
			name:       "plain",
			token:      []byte(`"` + stdstrings.Repeat("plain", 60) + `"`),
			wantAllocs: 1,
		},
		{
			name:       "escaped",
			token:      []byte(`"` + stdstrings.Repeat(`\n`, 60) + `"`),
			wantAllocs: 1,
		},
		{
			name:       "unicode",
			token:      []byte(`"` + stdstrings.Repeat(`\u0041`, 60) + `"`),
			wantAllocs: 1,
		},
		{
			name:       "surrogate pairs",
			token:      []byte(`"` + stdstrings.Repeat(`\uD83D\uDE00`, 32) + `"`),
			wantAllocs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() {
				_unescapeSink, _unescapeErrorSink = sjstrings.UnescapeString(
					tt.token, 0, len(tt.token), nil,
				)
			})
			if allocs != tt.wantAllocs {
				t.Fatalf("UnescapeString allocations = %.2f, want %.0f",
					allocs, tt.wantAllocs)
			}
			if _unescapeErrorSink != nil {
				t.Fatalf("UnescapeString error = %v", _unescapeErrorSink)
			}
		})
	}
}

func TestSimpleEscapeResultEveryByte(t *testing.T) {
	want := map[byte]byte{
		'"':  '"',
		'\\': '\\',
		'/':  '/',
		'b':  '\b',
		'f':  '\f',
		'n':  '\n',
		'r':  '\r',
		't':  '\t',
	}
	for value := range 256 {
		got, ok := sjstrings.SimpleEscapeResult(byte(value))
		wantByte, wantOK := want[byte(value)]
		if ok != wantOK || (ok && got != wantByte) {
			t.Fatalf("SimpleEscapeResult(%#02x) = %#02x, %v, want %#02x, %v",
				value, got, ok, wantByte, wantOK)
		}
	}
}

func TestParseUnicodeEscape(t *testing.T) {
	tests := []struct {
		name       string
		input      []byte
		last       int
		wantValue  int
		wantNext   int
		wantCode   sj.Code
		wantOffset int64
	}{
		{
			name:      "ascii",
			input:     []byte(`\u0041`),
			last:      6,
			wantValue: 0x41,
			wantNext:  6,
		},
		{
			name:      "mixed-case hex",
			input:     []byte(`\u00aF`),
			last:      6,
			wantValue: 0xAF,
			wantNext:  6,
		},
		{
			name:      "surrogate value",
			input:     []byte(`\uD800`),
			last:      6,
			wantValue: 0xD800,
			wantNext:  6,
		},
		{
			name:       "invalid digit",
			input:      []byte(`\u00g0`),
			last:       6,
			wantCode:   sj.CodeString,
			wantOffset: 0,
		},
		{
			name:       "truncated input",
			input:      []byte(`\u00`),
			last:       4,
			wantCode:   sj.CodeString,
			wantOffset: 0,
		},
		{
			name:       "last bound before escape end",
			input:      []byte(`\u0041"`),
			last:       4,
			wantCode:   sj.CodeString,
			wantOffset: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, next, err := sjstrings.ParseUnicodeEscape(tt.input, 0, tt.last)
			if tt.wantCode == sj.CodeOK {
				if err != nil {
					t.Fatalf("ParseUnicodeEscape error = %v", err)
				}
				if value != tt.wantValue || next != tt.wantNext {
					t.Fatalf("ParseUnicodeEscape = %#x, %d, want %#x, %d",
						value, next, tt.wantValue, tt.wantNext)
				}
				return
			}
			checkUnescapeError(t, err, tt.wantCode, tt.wantOffset)
		})
	}
}
