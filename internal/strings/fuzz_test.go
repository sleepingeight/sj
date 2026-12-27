package strings_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	stdutf8 "unicode/utf8"

	"github.com/sleepingeight/sj"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// validStringTokenBody reports whether body can be the content between two
// quotes of a single JSON string token that passed the scanner. The body has
// no unescaped quote and no escape without a terminator at the end. Control
// bytes are possible here, so the decoder error path runs.
func validStringTokenBody(body []byte) bool {
	escaped := false
	for _, c := range body {
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			return false
		}
	}
	return !escaped
}

func FuzzUnescapeString(f *testing.F) {
	seeds := [][]byte{
		{},
		[]byte("plain"),
		[]byte(`a\"b\\c\n\t\r\b\f\/`),
		[]byte(`\u0041\u00e9\u20ac`),
		[]byte(`\ud83d\ude00`),
		[]byte(`\uD800`),
		[]byte(`\uDC00`),
		[]byte(`a\qz`),
		[]byte(`abc\u00`),
		[]byte("a\x01z"),
		append(bytes.Repeat([]byte("a"), 40), 0x1f),
		[]byte(strings.Repeat("`", 70) + `\n`),
		[]byte("\xc3\xa9\xf0\x9f\x98\x80"),
		[]byte("\xff\xfe"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 2048 {
			t.Skip()
		}
		token := make([]byte, 0, len(body)+2)
		token = append(token, '"')
		token = append(token, body...)
		token = append(token, '"')
		escapesValidBody := validStringTokenBody(body)

		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		if err != nil {
			var sjErr *sj.Error
			if !errors.As(err, &sjErr) {
				t.Fatalf("UnescapeString(%q) error type %T", token, err)
			}
			code := sj.CodeOf(err)
			if code != sj.CodeString && code != sj.CodeUnescapedChars {
				t.Fatalf("UnescapeString(%q) code=%v", token, code)
			}
			if sjErr.Offset < 1 || sjErr.Offset >= int64(len(token)) {
				t.Fatalf("UnescapeString(%q) offset=%d out of token", token, sjErr.Offset)
			}
			return
		}
		if len(got) > len(body) {
			t.Fatalf("UnescapeString(%q) expanded %d bytes to %d", token, len(body), len(got))
		}
		if !escapesValidBody {
			return
		}
		prefixed := append([]byte("pre:"), make([]byte, 0, 8)...)
		gotPrefixed, perr := sjstrings.UnescapeString(token, 0, len(token), prefixed)
		if perr != nil {
			t.Fatalf("UnescapeString(%q) prefixed error %v", token, perr)
		}
		if string(gotPrefixed) != "pre:"+string(got) {
			t.Fatalf("prefixed decode %q, want %q", gotPrefixed, "pre:"+string(got))
		}
		if !stdutf8.Valid(token) {
			return
		}
		var want string
		if jerr := json.Unmarshal(token, &want); jerr != nil {
			t.Fatalf("encoding/json rejected accepted token %q: %v", token, jerr)
		}
		if string(got) != want {
			t.Fatalf("UnescapeString(%q) = %q, want %q", token, got, want)
		}
	})
}
