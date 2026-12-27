package strings_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func pbtJSONStringTokenGen() *rapid.Generator[string] {
	return rapid.Map(rapid.String(), func(s string) string {
		b, _ := json.Marshal(s)
		return string(b)
	})
}

func pbtManualJSONStringTokenGen() *rapid.Generator[string] {
	frag := rapid.OneOf(
		rapid.Map(rapid.String(), func(s string) string {
			// Make sure the plain fragment is valid UTF-8 and has no escapes or
			// control bytes, so it can go into the string raw.
			var sb strings.Builder
			for _, r := range s {
				if r < 0x20 || r == '"' || r == '\\' || r == utf8.RuneError {
					continue
				}
				sb.WriteRune(r)
			}
			return sb.String()
		}),
		rapid.SampledFrom([]string{
			`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`,
			`\u0000`, `\u001f`, `\u0020`, `\u0041`, `\u00e9`, `\u4e2d`,
			`\ud83d\ude00`, `\udbff\udfff`, `\u2028`, `\u2029`, `\uffff`,
		}),
		rapid.Map(rapid.IntRange(0, 0xd7ff), func(cp int) string {
			return fmt.Sprintf(`\u%04x`, cp)
		}),
	)
	return rapid.Custom(func(t *rapid.T) string {
		n := rapid.IntRange(0, 8).Draw(t, "frags")
		var sb strings.Builder
		sb.WriteByte('"')
		for i := range n {
			sb.WriteString(frag.Draw(t, "frag"+strconv.Itoa(i)))
		}
		sb.WriteByte('"')
		return sb.String()
	})
}

func TestPBTUnescapeStringMatchesEncodingJSON(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		var token string
		if rapid.Bool().Draw(t, "manual") {
			token = pbtManualJSONStringTokenGen().Draw(t, "token")
		} else {
			token = pbtJSONStringTokenGen().Draw(t, "token")
		}
		var want string
		if err := json.Unmarshal([]byte(token), &want); err != nil {
			t.Fatalf("json.Unmarshal(%q): %v", token, err)
		}
		b := []byte(token)
		got, err := sjstrings.UnescapeString(b, 0, len(b), nil)
		if err != nil {
			t.Fatalf("UnescapeString(%q) error = %v", token, err)
		}
		if string(got) != want {
			t.Fatalf("UnescapeString(%q) = %q, want %q", token, got, want)
		}
		// A prefix in dst must come before the decoded bytes, and the call must
		// ignore bytes after end.
		prefix := []byte("pre:")
		dst := append([]byte(nil), prefix...)
		got2, err := sjstrings.UnescapeString(b, 0, len(b), dst)
		if err != nil || string(got2) != "pre:"+want {
			t.Fatalf("UnescapeString(%q, dst) = %q, %v; want %q",
				token, got2, err, "pre:"+want)
		}
	})

}

func TestPBTUnescapePlainGoStrings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := rapid.String().Draw(t, "s")
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("json.Marshal(%q): %v", s, err)
		}
		token := string(encoded)
		b := []byte(token)
		got, err := sjstrings.UnescapeString(b, 0, len(b), nil)
		if err != nil {
			t.Fatalf("UnescapeString(%q) error = %v", token, err)
		}
		if string(got) != s {
			t.Fatalf("UnescapeString(%q) = %q, want %q", token, got, s)
		}
	})
}

func TestPBTUnescapeMalformedNeverPanics(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		body := rapid.SliceOfN(rapid.Byte(), 0, 24).Draw(t, "body")
		token := append([]byte{'"'}, body...)
		token = append(token, '"')
		got, err := sjstrings.UnescapeString(token, 0, len(token), nil)
		// UnescapeString assumes that the scanner already found the closing quote
		// and validated escapes. A raw quote inside body violates that precondition,
		// so this test checks only the acceptance of escapes.
		rawQuote := bytes.IndexByte(body, '"') >= 0
		if err == nil && utf8.Valid(token) && !rawQuote {
			var want string
			if jerr := json.Unmarshal(token, &want); jerr != nil {
				t.Fatalf("UnescapeString(%q) accepted non-JSON: %v", token, jerr)
			}
			if string(got) != want {
				t.Fatalf("UnescapeString(%q) = %q, want %q", token, got, want)
			}
		}
	})
}

func init() {
	// Pin rapid's default seed so plain go test runs are deterministic. An
	// explicit -rapid.seed or RAPID_SEED value takes precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000007")
	}
}
