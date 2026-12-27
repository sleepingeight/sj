package encode

import (
	"bytes"
	"encoding/json/jsontext"
	"strings"
	"testing"
)

type badRawMarshaler struct{}

func (badRawMarshaler) MarshalJSON() ([]byte, error) { return []byte("{bad"), nil }

type badRawPtrMarshaler struct{}

func (*badRawPtrMarshaler) MarshalJSON() ([]byte, error) { return []byte("{bad"), nil }

type validRawMarshaler struct{}

func (validRawMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(` { "v" : "<&>", "n" : [ 1 , 2 ] } `), nil
}

func TestMarshalRejectsInvalidRawJSON(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantMsg string
	}{
		{"bad key", `{bad`, "invalid character 'b' looking for beginning of object key string"},
		{"empty", ``, "unexpected end of JSON input"},
		{"trailing", `{"a": 1} trailing`, "invalid character 't' after top-level value"},
		{"array mismatch", ` [} `, "invalid character '}' looking for beginning of value"},
		{"short literal", `tru`, "unexpected end of JSON input"},
		{"missing value", `{"a":}`, "invalid character '}' looking for beginning of value"},
		{"unterminated string", `"unterminated`, "unexpected end of JSON input"},
		{"bad escape", `{"a":"\q"}`, "invalid character 'q' in string escape code"},
		{"bad number", `{"a":1.}`, "invalid character '}' after decimal point in numeric literal"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Marshal(RawMessage(tc.raw))
			if err == nil {
				t.Fatalf("Marshal(RawMessage(%q)) = %q, nil, want error", tc.raw, got)
			}
			if len(got) != 0 {
				t.Fatalf("Marshal(RawMessage(%q)) returned %q with error", tc.raw, got)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("Marshal(RawMessage(%q)) error = %q, want substring %q",
					tc.raw, err, tc.wantMsg)
			}
		})
	}
}

func TestMarshalRejectsInvalidRawSources(t *testing.T) {
	// RawString.
	if got, err := Marshal(RawString(`{bad`)); err == nil || len(got) != 0 {
		t.Fatalf("Marshal(RawString({bad)) = %q, %v, want error", got, err)
	}
	if got, err := Marshal(RawString(`"unterminated`)); err == nil || len(got) != 0 {
		t.Fatalf("Marshal(RawString(unterminated)) = %q, %v, want error", got, err)
	}

	// MarshalJSON hooks that return invalid JSON.
	if got, err := Marshal(badRawMarshaler{}); err == nil || len(got) != 0 {
		t.Fatalf("Marshal(badRawMarshaler) = %q, %v, want error", got, err)
	}
	if got, err := Marshal(&badRawPtrMarshaler{}); err == nil || len(got) != 0 {
		t.Fatalf("Marshal(*badRawPtrMarshaler) = %q, %v, want error", got, err)
	}

	// jsontext.Value.
	if got, err := Marshal(jsontext.Value(`{bad`)); err == nil || len(got) != 0 {
		t.Fatalf("Marshal(jsontext.Value({bad)) = %q, %v, want error", got, err)
	}

	// Nested in a struct, map, and slice.
	if got, err := Marshal(struct {
		R RawMessage `json:"r"`
	}{RawMessage(`{bad`)}); err == nil || len(got) != 0 {
		t.Fatalf("nested struct raw = %q, %v, want error", got, err)
	}
	if got, err := Marshal(
		map[string]RawMessage{"a": RawMessage(`{bad`)},
	); err == nil ||
		len(got) != 0 {
		t.Fatalf("nested map raw = %q, %v, want error", got, err)
	}
	if got, err := Marshal(
		[]RawMessage{RawMessage(` { "ok" : true } `), RawMessage(`{bad`)},
	); err == nil ||
		len(got) != 0 {
		t.Fatalf("nested slice raw = %q, %v, want error", got, err)
	}

	// A quoted `,string` field whose hook returns invalid JSON.
	if got, err := Marshal(struct {
		B badRawMarshaler `json:",string"` //nolint:staticcheck
	}{badRawMarshaler{}}); err == nil || len(got) != 0 {
		t.Fatalf("quoted invalid raw hook = %q, %v, want error", got, err)
	}
}

func TestMarshalEmptyAndNilRawMessage(t *testing.T) {
	var nilRaw RawMessage
	if got, err := Marshal(nilRaw); err != nil || string(got) != "null" {
		t.Fatalf("Marshal(nil RawMessage) = %q, %v, want \"null\", nil", got, err)
	}
	for _, raw := range []RawMessage{RawMessage(""), {}} {
		got, err := Marshal(raw)
		if err == nil || len(got) != 0 {
			t.Fatalf("Marshal(empty RawMessage) = %q, %v, want error", got, err)
		}
		if !strings.Contains(err.Error(), "unexpected end of JSON input") {
			t.Fatalf("Marshal(empty RawMessage) error = %q, want unexpected end", err)
		}
	}
}

func TestMarshalValidRawJSONCompactsAndEscapes(t *testing.T) {
	raw := RawMessage(` { "v" : "<&>", "n" : [ 1 , 2 ] } `)
	want := `{"v":"\u003c\u0026\u003e","n":[1,2]}`
	got, err := Marshal(raw)
	if err != nil {
		t.Fatalf("Marshal(valid raw) error = %v", err)
	}
	if string(got) != want {
		t.Fatalf("Marshal(valid raw) = %q, want %q", got, want)
	}

	rs, err := Marshal(RawString(` "<&>" `))
	if err != nil {
		t.Fatalf("Marshal(valid RawString) error = %v", err)
	}
	if string(rs) != `"\u003c\u0026\u003e"` {
		t.Fatalf("Marshal(valid RawString) = %q", rs)
	}

	hook, err := Marshal(validRawMarshaler{})
	if err != nil {
		t.Fatalf("Marshal(valid raw hook) error = %v", err)
	}
	if string(hook) != want {
		t.Fatalf("Marshal(valid raw hook) = %q, want %q", hook, want)
	}

	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(raw); err != nil {
		t.Fatalf("Encode(valid raw, escapeHTML=false) error = %v", err)
	}
	if wantNoEscape := `{"v":"<&>","n":[1,2]}`; buf.String() != wantNoEscape {
		t.Fatalf("Encode(valid raw, escapeHTML=false) = %q, want %q", buf.String(), wantNoEscape)
	}
}
