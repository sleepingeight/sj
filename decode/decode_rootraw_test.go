package decode_test

import (
	"bytes"
	"testing"

	"github.com/sleepingeight/sj/decode"
)

type rootRawCapture struct {
	got []byte
}

func (c *rootRawCapture) UnmarshalJSON(b []byte) error {
	c.got = append([]byte(nil), b...)
	return nil
}

func TestUnmarshalJSONRootRawHookBounds(t *testing.T) {
	inputs := []struct {
		in   string
		want string
	}{
		{`{"a":1}`, `{"a":1}`},
		{`  [1, 2, 3]  `, `[1, 2, 3]`},
		{`	"hello" `, `"hello"`},
		{`12345`, `12345`},
		{` -12.5e3 `, `-12.5e3`},
		{`true`, `true`},
		{` null `, `null`},
	}
	for _, tc := range inputs {
		var c rootRawCapture
		if err := decode.UnmarshalJSON([]byte(tc.in), &c); err != nil {
			t.Fatalf("UnmarshalJSON(%q): %v", tc.in, err)
		}
		if string(c.got) != tc.want {
			t.Fatalf("UnmarshalJSON(%q) hook got %q, want %q", tc.in, c.got, tc.want)
		}
	}
}

func TestUnmarshalJSONRootRawMessageCopy(t *testing.T) {
	in := []byte(`  {"a":1}  `)
	var m decode.RawMessage
	if err := decode.UnmarshalJSON(in, &m); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if string(m) != `{"a":1}` {
		t.Fatalf("RawMessage got %q", m)
	}
	copy(in, "          ")
	if string(m) != `{"a":1}` {
		t.Fatalf("RawMessage aliased input: %q", m)
	}
	var s decode.RawString
	if err := decode.UnmarshalJSON([]byte(` "abc" `), &s); err != nil {
		t.Fatalf("UnmarshalJSON RawString: %v", err)
	}
	if !bytes.Equal(s, []byte(`"abc"`)) {
		t.Fatalf("RawString got %q", s)
	}
	if err := decode.UnmarshalJSON([]byte(`null`), &s); err == nil {
		t.Fatal("RawString accepted null")
	}
}

func TestUnmarshalJSONRootRawInvalid(t *testing.T) {
	for _, in := range []string{
		`{"a":}`, `[1,]`, `tru`, `"unterminated`, `1 2`, ``,
		"\xef\xbb\xbf{\"k\":true}",
	} {
		var c rootRawCapture
		c.got = []byte("sentinel")
		if err := decode.UnmarshalJSON([]byte(in), &c); err == nil {
			t.Fatalf("UnmarshalJSON(%q) succeeded", in)
		}
		if string(c.got) != "sentinel" {
			t.Fatalf("UnmarshalJSON(%q) invoked hook with %q", in, c.got)
		}
	}
}
