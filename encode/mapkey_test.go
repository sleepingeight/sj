package encode

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestMapKeyWriterMatchesEncodingJSON checks the single-write map key path
// against the key encoding of encoding/json. The cases use lengths 0 to 40
// and plain, escaped, quoted, control, and non-ASCII bytes. Single-entry
// maps fix the order.
func TestMapKeyWriterMatchesEncodingJSON(t *testing.T) {
	var keys []string
	for l := 0; l <= 40; l++ {
		keys = append(keys, strings.Repeat("a", l))
		keys = append(keys, strings.Repeat("b", l)+`"`+strings.Repeat("c", l))
	}
	keys = append(keys,
		"", "k", `a\b`, "\x00\x01\x1f", "\u007f", "é", "日本", "€𝄞",
		"tab\there", "new\nline", strings.Repeat("x", 33), strings.Repeat(`\"`, 12),
	)
	r := rand.New(rand.NewSource(1))
	for range 200 {
		n := r.Intn(40)
		var sb strings.Builder
		for range n {
			switch r.Intn(6) {
			case 0:
				sb.WriteByte(byte(r.Intn(0x20)))
			case 1:
				sb.WriteByte('"')
			case 2:
				sb.WriteByte('\\')
			case 3:
				sb.WriteByte(byte(0x80 + r.Intn(0x80)))
			default:
				sb.WriteByte(byte(' ' + r.Intn(0x5f)))
			}
		}
		keys = append(keys, sb.String())
	}

	for _, k := range keys {
		if !utf8.ValidString(k) {
			// Marshal preserves invalid UTF-8 bytes; encoding/json replaces them.
			continue
		}
		for _, first := range []bool{true, false} {
			var o marshalOut
			o.escapeHTML = true
			o.buf = make([]byte, 0, 256)
			o.writeMapKey(k, first)
			o.writeByte('1')
			o.writeByte('}')
			got := string(o.buf)
			var jb bytes.Buffer
			enc := json.NewEncoder(&jb)
			if err := enc.Encode(map[string]int{k: 1}); err != nil {
				t.Fatalf("encoding/json.Encode: %v", err)
			}
			want := bytes.TrimSuffix(jb.Bytes(), []byte("\n"))
			w := string(want[1:])
			if !first {
				w = "," + w
			}
			if got != w {
				t.Fatalf("writeMapKey(%q, %v) = %q, want %q", k, first, got, w)
			}
		}
	}
}

// TestMapKeyWritersU2028 checks writeMapKeyHot and writeMapKey on keys that
// hold U+2028 or U+2029 at every offset. The lengths include values around the
// short word probes. The hot writer may decline a key, and writeMapKey must then
// produce the escaped key.
func TestMapKeyWritersU2028(t *testing.T) {
	var keys []string
	for _, sep := range []string{"\u2028", "\u2029"} {
		for l := 3; l <= 40; l++ {
			for pos := 0; pos+3 <= l; pos++ {
				b := []byte(strings.Repeat("a", l))
				copy(b[pos:], sep)
				keys = append(keys, string(b))
			}
		}
		keys = append(keys, "a"+sep, sep+"b")
	}
	for _, k := range keys {
		want := stdJSONString(t, k, true) + ":"
		for _, first := range []bool{true, false} {
			w := want
			if !first {
				w = "," + w
			}
			var hot marshalOut
			hot.escapeHTML = true
			hot.buf = make([]byte, 0, 128)
			if hot.writeMapKeyHot(k, first) {
				if string(hot.buf) != w {
					t.Fatalf("writeMapKeyHot(%q, %v) = %q, want %q",
						k, first, hot.buf, w)
				}
				continue
			}
			var slow marshalOut
			slow.escapeHTML = true
			slow.buf = make([]byte, 0, 128)
			slow.writeMapKey(k, first)
			if string(slow.buf) != w {
				t.Fatalf("writeMapKey(%q, %v) = %q, want %q",
					k, first, slow.buf, w)
			}
		}
	}
}
