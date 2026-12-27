package encode

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// TestWriteStringLongPlainPath checks the inline plain-string path against
// encoding/json. The cases use strings longer than 32 bytes and escape bytes
// at each position around the fast-path length boundaries.
func TestWriteStringLongPlainPath(t *testing.T) {
	cases := []string{
		`"`, `\`, "\x00", "\x1f", "\n",
	}
	for _, l := range []int{32, 33, 40, 64, 65, 79, 80, 96, 97, 120} {
		cases = append(cases, strings.Repeat("a", l))
		for _, esc := range []string{`"`, `\`, "\x01", "\n"} {
			for pos := range l {
				b := []byte(strings.Repeat("b", l))
				copy(b[pos:], esc)
				cases = append(cases, string(b))
			}
		}
	}
	for _, s := range cases {
		var o marshalOut
		o.escapeHTML = true
		o.buf = make([]byte, 0, len(s)+64)
		o.writeString(s)
		if o.err != nil {
			t.Fatalf("writeString(%q): %v", s, o.err)
		}
		var jb bytes.Buffer
		enc := json.NewEncoder(&jb)
		if err := enc.Encode(s); err != nil {
			t.Fatalf("encoding/json.Encode(%q): %v", s, err)
		}
		want := string(bytes.TrimSuffix(jb.Bytes(), []byte("\n")))
		if got := string(o.buf); got != want {
			t.Fatalf("writeString(%q) = %q, want %q", s, got, want)
		}
	}
}

// TestWriteStringLongUnicode checks the long-string fast path against
// encoding/json for non-ASCII text. The cases put U+2028 and U+2029 at each
// position around the 32-byte block boundaries and the tail that overlaps a
// block.
func TestWriteStringLongUnicode(t *testing.T) {
	var cases []string
	for _, l := range []int{33, 40, 63, 64, 65, 95, 96, 97, 128, 150} {
		cases = append(cases, strings.Repeat("é", l/2)+strings.Repeat("a", l%2))
		cases = append(cases, strings.Repeat("中", l/3)+strings.Repeat("a", l%3))
	}

	// U+2028 and U+2029 go at each position of a 97- and 150-byte string.
	// Thus each sequence crosses a 32-byte block boundary or the tail at
	// least once.
	for _, l := range []int{97, 150} {
		for pos := 0; pos+3 <= l; pos++ {
			for _, sep := range []string{"\u2028", "\u2029"} {
				b := []byte(strings.Repeat("a", l))
				copy(b[pos:], sep)
				cases = append(cases, string(b))
			}
			// This case sets 0xE2 bytes that do not start U+2028 or U+2029.
			b := []byte(strings.Repeat("a", l))
			b[pos] = 0xe2
			if pos+1 < l {
				b[pos+1] = 0x80
			}
			if pos+2 < l {
				b[pos+2] = 0xaa
			}
			cases = append(cases, string(b))
		}
	}

	// This case inserts U+2028 and U+2029 at each rune boundary of a non-ASCII
	// string with a length of 33 to 70. Thus each sequence crosses a 32-byte
	// block edge or the tail that overlaps a block. Every byte around them
	// stays above 0x80. These bytes exercise the branch that skips ASCII
	// escape probes.
	for l := 33; l <= 70; l++ {
		var base string
		if l%2 == 0 {
			base = strings.Repeat("é", l/2)
		} else {
			base = "中" + strings.Repeat("é", (l-3)/2)
		}
		for p := range base {
			for _, sep := range []string{"\u2028", "\u2029"} {
				cases = append(cases, base[:p]+sep+base[p:])
			}
		}
	}

	// This case puts escapes and non-ASCII text around the boundaries.
	for _, l := range []int{97, 150} {
		for _, sep := range []string{"\"", "\\", "<", ">", "&", "\n", "\u2028"} {
			for _, pos := range []int{0, 15, 31, 32, 33, 63, 64, 65, l - 8, l - 3, l - 1} {
				if pos < 0 || pos+len(sep) > l {
					continue
				}
				b := []byte(strings.Repeat("a", l))
				copy(b[pos:], sep)
				cases = append(cases, string(b))
			}
		}
	}

	// This case uses non-ASCII text that contains 0xE2 0x80 pairs which are
	// not U+2028 or U+2029. It inserts escapes at rune boundaries around the
	// 32-byte block edges and the tail.
	const enDash = "\u2013"
	unit := enDash + "é"
	for _, l := range []int{97, 150} {
		base := strings.Repeat(unit, (l-3)/len(unit))
		for _, esc := range []string{`"`, `\`, "<", ">", "&", "\n", "\u2028", "\u2029"} {
			for cut := range len(base)/len(unit) + 1 {
				p := cut * len(unit)
				if p != 0 && p != len(base) && p != 32 && p != 64 && p != 96 {
					continue
				}
				cases = append(cases, base[:p]+esc+base[p:])
			}
		}
	}

	for _, escapeHTML := range []bool{true, false} {
		for _, s := range cases {
			var o marshalOut
			o.escapeHTML = escapeHTML
			o.buf = make([]byte, 0, len(s)+64)
			o.writeString(s)
			if o.err != nil {
				t.Fatalf("writeString(%q): %v", s, o.err)
			}
			var jb bytes.Buffer
			enc := json.NewEncoder(&jb)
			enc.SetEscapeHTML(escapeHTML)
			if err := enc.Encode(s); err != nil {
				t.Fatalf("encoding/json.Encode(%q): %v", s, err)
			}
			want := string(bytes.TrimSuffix(jb.Bytes(), []byte("\n")))
			if got := string(o.buf); got != want {
				t.Fatalf("writeString(%q, escapeHTML=%v) = %q, want %q",
					s, escapeHTML, got, want)
			}
		}
	}
}

// TestWriteStringLongUnicodeWithEscapes checks long strings that are mostly
// non-ASCII. A few ASCII escape bytes go in a 32-byte block whose other words
// are non-ASCII. The cases try each lane of the block.
func TestWriteStringLongUnicodeWithEscapes(t *testing.T) {
	fill := []string{
		strings.Repeat("中", 60),
		strings.Repeat("é", 90),
		strings.Repeat("أ", 60),
		strings.Repeat("中", 10) + "a" + strings.Repeat("中", 50),
	}
	escs := []string{"\t", "\n", `"`, `\\`, "<", ">", "&", "\x00", "\x1f"}
	for _, base := range fill {
		for p := range base {
			pos := p
			for _, esc := range escs {
				b := base[:pos] + esc + base[pos:]
				for _, escapeHTML := range []bool{true, false} {
					var o marshalOut
					o.escapeHTML = escapeHTML
					o.buf = make([]byte, 0, len(b)+64)
					o.writeString(b)
					if o.err != nil {
						t.Fatalf("writeString(%q): %v", b, o.err)
					}
					var jb bytes.Buffer
					enc := json.NewEncoder(&jb)
					enc.SetEscapeHTML(escapeHTML)
					if err := enc.Encode(b); err != nil {
						t.Fatalf("encoding/json.Encode(%q): %v", b, err)
					}
					want := string(bytes.TrimSuffix(jb.Bytes(), []byte("\n")))
					if got := string(o.buf); got != want {
						t.Fatalf("writeString(%q, escapeHTML=%v) = %q, want %q",
							b, escapeHTML, got, want)
					}
				}
			}
		}
	}
}

// TestWriteStringLongUnicodeGrowth checks the same fast path when the output
// buffer starts too small and must grow.
func TestWriteStringLongUnicodeGrowth(t *testing.T) {
	for _, s := range []string{
		strings.Repeat("é", 100),
		strings.Repeat("中", 60) + "\u2028",
		strings.Repeat("a", 140) + `"<&>`,
	} {
		var o marshalOut
		o.escapeHTML = true
		o.buf = make([]byte, 0, 16)
		o.writeString(s)
		if o.err != nil {
			t.Fatalf("writeString(%q): %v", s, o.err)
		}
		var jb bytes.Buffer
		if err := json.NewEncoder(&jb).Encode(s); err != nil {
			t.Fatalf("encoding/json.Encode(%q): %v", s, err)
		}
		want := string(bytes.TrimSuffix(jb.Bytes(), []byte("\n")))
		if got := string(o.buf); got != want {
			t.Fatalf("writeString(%q) = %q, want %q", s, got, want)
		}
	}
}

// TestWriteStringLongDenseEscapes checks long strings with many escapes in a
// row and with escapes across the buffer. The cases use several initial
// capacities. Thus the in-place writer grows before, between, and after
// escapes.
func TestWriteStringLongDenseEscapes(t *testing.T) {
	var cases []string
	for _, l := range []int{33, 64, 120, 150} {
		cases = append(cases,
			strings.Repeat("\n", l),
			strings.Repeat(`"`, l),
			strings.Repeat("<", l),
			strings.Repeat("\u2028", l/3),
			strings.Repeat("ab\n", l/3),
			strings.Repeat("中\n", l/3),
			strings.Repeat("é\u2028", l/4),
			strings.Repeat("a", l/2)+strings.Repeat("\x01", l/4)+strings.Repeat("é", l/4),
			"\n"+strings.Repeat("a", l-2)+"\n",
		)
	}
	for _, escapeHTML := range []bool{true, false} {
		for _, s := range cases {
			for _, capHint := range []int{0, 8, 24, len(s) + 2, len(s) + 64} {
				var o marshalOut
				o.escapeHTML = escapeHTML
				o.buf = make([]byte, 0, capHint)
				o.writeString(s)
				if o.err != nil {
					t.Fatalf("writeString(%q): %v", s, o.err)
				}
				var jb bytes.Buffer
				enc := json.NewEncoder(&jb)
				enc.SetEscapeHTML(escapeHTML)
				if err := enc.Encode(s); err != nil {
					t.Fatalf("encoding/json.Encode(%q): %v", s, err)
				}
				want := string(bytes.TrimSuffix(jb.Bytes(), []byte("\n")))
				if got := string(o.buf); got != want {
					t.Fatalf("writeString(%q, escapeHTML=%v, cap=%d) = %q, want %q",
						s, escapeHTML, capHint, got, want)
				}
			}
		}
	}
}
