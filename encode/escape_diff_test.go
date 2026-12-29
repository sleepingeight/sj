package encode

import (
	"bytes"
	stdjson "encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
	"unsafe"
)

func unsafePointerOf(b []byte) unsafe.Pointer { return unsafe.Pointer(unsafe.SliceData(b)) }

// stdJSONString returns the quoted JSON string encoding/json produces for s
// with the requested value of escapeHTML.
func stdJSONString(t testing.TB, s string, escapeHTML bool) string {
	t.Helper()
	var b bytes.Buffer
	enc := stdjson.NewEncoder(&b)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(s); err != nil {
		t.Fatalf("encoding/json.Encode(%q): %v", s, err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// escapeDiffStrings builds strings that exercise every string writer. It
// covers short and long lengths, escapes at every position, and word
// boundaries. It also includes U+2028 and U+2029, E2-heavy text without line
// separators, and the ^|~ bytes that are not escapes.
func escapeDiffStrings() []string {
	base := []string{
		"", "a", "ab", "abc", "abcd", "abcde", "abcdef", "abcdefg", "abcdefgh",
		"abcdefghi", "abcdefghijklmnop", "abcdefghijklmnopq", "abcdefghijklmnopqrstuvwx",
		"abcdefghijklmnopqrstuvwxyz012345",
	}
	specials := []string{
		`"`, `\`, "\n", "\r", "\t", "\b", "\f", "\x00", "\x01", "\x1f",
		"<", ">", "&", "\u2028", "\u2029", "^", "|", "~",
		"€", "…", "–", "→", "∂", "अ", "é", "漢",
	}
	out := append([]string{}, base...)
	add := func(s string) {
		if utf8.ValidString(s) {
			out = append(out, s)
		}
	}
	lengths := []int{
		1, 2, 3, 4, 7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 47, 48, 63, 64, 65,
		95, 96, 97, 130,
	}
	for _, l := range lengths {
		plain := strings.Repeat("a", l)
		out = append(out, plain)
		for _, sp := range specials {
			add(sp + plain)
			add(plain + sp)
			for _, pos := range []int{0, 1, l / 2, l - 1} {
				if pos < 0 {
					continue
				}
				b := []byte(plain)
				copy(b[pos:], sp)
				add(string(b))
			}
		}
	}
	// U+2028 and U+2029 across every 8-byte word boundary up to 40.
	for _, l := range []int{8, 16, 17, 24, 32, 33, 40, 64} {
		for pos := 5; pos <= 9 && pos+3 <= l; pos++ {
			b := []byte(strings.Repeat("b", l))
			copy(b[pos:], "\u2028")
			out = append(out, string(b))
			b = []byte(strings.Repeat("b", l))
			copy(b[pos:], "\u2029")
			out = append(out, string(b))
		}
	}
	// U+2028, U+2029 and ASCII escapes at two bytes before every 8-byte word
	// boundary, so the prefix resume of writeString must recheck them, and at
	// tight capacities where the caller has no spare room.
	for _, l := range []int{33, 34, 35, 40, 41, 48, 63, 64, 65, 96} {
		for b := 32; b+8 <= l; b += 8 {
			for _, sp := range []string{"\u2028", "\u2029", "\"", "<", "\x01"} {
				for _, pos := range []int{b - 2, b - 1, b} {
					raw := []byte(strings.Repeat("c", l))
					copy(raw[pos:], sp)
					out = append(out, string(raw))
				}
			}
		}
		raw := []byte(strings.Repeat("d", l))
		copy(raw[l-9:], "\u2028")
		copy(raw[1:], "\x01")
		out = append(out, string(raw))
	}
	// A U+2028 sequence inside the word before an ASCII escape that stops the
	// scan, so resuming the slow path from two bytes back would miss it.
	for _, l := range []int{40, 64, 72, 104} {
		for _, stop := range []int{33, 40, 64, 72} {
			if stop >= l {
				continue
			}
			for _, sp := range []string{"\u2028", "\u2029"} {
				for _, at := range []int{stop - 8, stop - 5, stop - 3} {
					if at < 0 {
						continue
					}
					raw := []byte(strings.Repeat("e", l))
					copy(raw[at:], sp)
					copy(raw[stop:], "\x01")
					out = append(out, string(raw))
				}
			}
		}
	}
	// E2-heavy text that holds no U+2028 or U+2029.
	e2 := strings.Repeat("€…→∂–", 12)
	add(e2)
	add(e2 + "<")
	add(e2 + "\u2028")
	add("a" + e2 + "\u2029")
	// Mixed hazards in one long string.
	out = append(out, "plain <tag> & \"quote\" \\ back\nslash \u2028 \u2029 ^|~ "+
		strings.Repeat("z", 50))
	out = append(out, strings.Repeat("x", 20)+"<>&"+strings.Repeat("y", 20)+"\u2028\u2029")
	return out
}

func TestJSONStringDifferential(t *testing.T) {
	strs := escapeDiffStrings()
	for _, html := range []bool{true, false} {
		for _, s := range strs {
			want := stdJSONString(t, s, html)
			check := func(name, got string) {
				t.Helper()
				if got != want {
					t.Fatalf("%s(html=%v, %q) = %q, want %q", name, html, s, got, want)
				}
			}
			check("appendJSONString", string(appendJSONString(nil, []byte(s), html)))
			// Also grow from a nonempty prefix with tight capacity.
			got := appendJSONString([]byte("pre:"), []byte(s), html)
			check("appendJSONStringPrefix", string(got[len("pre:"):]))
			check("appendJSONStringString", string(appendJSONStringString(nil, s, html)))
			if len(s) > 16 {
				check("appendJSONStringStringBig", string(appendJSONStringStringBig(nil, s, html)))
				check("appendJSONStringLong", string(appendJSONStringLong(nil, []byte(s), html)))
			} else {
				check("appendJSONStringEscapedShort",
					string(appendJSONStringEscapedShort(nil, []byte(s), html)))
			}

			var o marshalOut
			o.escapeHTML = html
			o.buf = make([]byte, 0, len(s)+64)
			o.writeString(s)
			if o.err != nil {
				t.Fatalf("writeString(%q): %v", s, o.err)
			}
			check("writeString", string(o.buf))

			// Exact capacity: the reserved room ends right after the closing quote.
			var ot marshalOut
			ot.escapeHTML = html
			ot.buf = make([]byte, 0, len(s)+2)
			ot.writeString(s)
			if ot.err != nil {
				t.Fatalf("writeString tight(%q): %v", s, ot.err)
			}
			check("writeStringTight", string(ot.buf))

			var ob marshalOut
			ob.escapeHTML = html
			ob.buf = make([]byte, 0, 4)
			ob.writeJSONBytes([]byte(s))
			if ob.err != nil {
				t.Fatalf("writeJSONBytes(%q): %v", s, ob.err)
			}
			check("writeJSONBytes", string(ob.buf))
		}
	}
}

func TestJSONStringArrayDifferential(t *testing.T) {
	strs := escapeDiffStrings()
	for _, html := range []bool{true, false} {
		for _, stride := range []int{1, 3, 7, 11} {
			for start := range stride {
				var vals []string
				for i := start; i < len(strs); i += stride {
					vals = append(vals, strs[i])
				}
				want := "[" + func() string {
					parts := make([]string, len(vals))
					for i, s := range vals {
						parts[i] = stdJSONString(t, s, html)
					}
					return strings.Join(parts, ",")
				}() + "]"
				got, ok := appendJSONStringArray(nil, vals, html)
				if !ok {
					t.Fatalf("appendJSONStringArray stride=%d start=%d returned !ok", stride, start)
				}
				if string(got) != want {
					t.Fatalf("appendJSONStringArray(html=%v, stride=%d, start=%d) "+
						"len=%d differs\n got=%q\nwant=%q",
						html, stride, start, len(vals), string(got), want)
				}
			}
		}
	}
}

// TestEscapeWordExact checks the boolean word predicate against a scalar
// reference for every byte, every byte pair, and selected triples.
func TestEscapeWordExact(t *testing.T) {
	scalar := func(c byte) bool {
		return c < 0x20 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&'
	}
	for c := range 256 {
		bc := byte(c)
		w := uint64(bc) * swarOnes
		if (hasEscapeWord(w) != 0) != scalar(bc) {
			t.Fatalf("hasEscapeWord(%#02x repeated) = %v, want %v",
				bc, hasEscapeWord(w) != 0, scalar(bc))
		}
		m := asciiEscapeMaskWord(w)
		var want uint64
		if scalar(bc) {
			want = swarHighs
		}
		if m != want {
			t.Fatalf("asciiEscapeMaskWord(%#02x repeated) = %#x, want %#x", bc, m, want)
		}
		em := escapeMaskWord(w)
		wantEscape := want
		if bc >= 0x80 {
			wantEscape = swarHighs
		}
		if em != wantEscape {
			t.Fatalf("escapeMaskWord(%#02x repeated) = %#x, want %#x", bc, em, wantEscape)
		}
	}
	filler := uint64('a') * swarOnes
	for a := range 256 {
		for b := range 256 {
			want := scalar(byte(a)) || scalar(byte(b))
			// Place the pair in every adjacent pair of lanes. Fill the other lanes with a
			// plain byte.
			for lane := range 7 {
				shift := 8 * lane
				ww := filler &^ (uint64(0xff)<<shift | uint64(0xff)<<(shift+8))
				ww |= uint64(a)<<shift | uint64(b)<<(shift+8)
				if (hasEscapeWord(ww) != 0) != want {
					t.Fatalf("hasEscapeWord(pair %#02x,%#02x lane %d) = %v, want %v",
						a, b, lane, hasEscapeWord(ww) != 0, want)
				}
			}
		}
	}
	// Selected triples around boundary values of the bit tricks.
	vals := []byte{
		0x00, 0x01, 0x1e, 0x1f, ' ', '!', '"', '#', '%', '&', '\'', ';', '<', '=', '>', '?',
		'\\', '^', '|', '~', 0x7f, 0x80, 0xa0, 0xe2, 0xff,
	}
	for _, a := range vals {
		for _, b := range vals {
			for _, c := range vals {
				w := (uint64(a) | uint64(b)<<8 | uint64(c)<<16) | (filler &^ 0xffffff)
				want := scalar(a) || scalar(b) || scalar(c)
				if (hasEscapeWord(w) != 0) != want {
					t.Fatalf("hasEscapeWord(triple %#02x,%#02x,%#02x) = %v, want %v",
						a, b, c, hasEscapeWord(w) != 0, want)
				}
				m := asciiEscapeMaskWord(w)
				var wantMask uint64
				if scalar(a) {
					wantMask |= 0x80
				}
				if scalar(b) {
					wantMask |= 0x8000
				}
				if scalar(c) {
					wantMask |= 0x800000
				}
				if m != wantMask {
					t.Fatalf("asciiEscapeMaskWord(triple %#02x,%#02x,%#02x) = %#x, want %#x",
						a, b, c, m, wantMask)
				}
			}
		}
	}
}

func TestU2028HelpersBoundary(t *testing.T) {
	long := []byte(strings.Repeat("a", 64))
	for _, seq := range []string{"\u2028", "\u2029"} {
		for pos := 0; pos+3 <= len(long); pos++ {
			b := append([]byte(nil), long...)
			copy(b[pos:], seq)
			srcSlice := b
			srcp := unsafePointerOf(srcSlice)
			if !hasU2028Bytes(srcp, len(b)) {
				t.Fatalf("hasU2028Bytes missed %q at %d", seq, pos)
			}
			if plainBytesScalar(srcp, len(b)) {
				t.Fatalf("plainBytesScalar accepted %q at %d", seq, pos)
			}
			// Same sequence placed inside a longer string of E2-heavy bytes.
			e := []byte(strings.Repeat("€", pos+8))
			e = append(e, b[pos:pos+3]...)
			e = append(e, []byte(strings.Repeat("…", 4))...)
			if !hasU2028Bytes(unsafePointerOf(e), len(e)) {
				t.Fatalf("hasU2028Bytes missed %q in E2 context at %d", seq, pos)
			}
		}
	}
	// E2 bytes that never form U+2028 or U+2029.
	for _, s := range []string{
		strings.Repeat("€", 100),
		strings.Repeat("…", 100),
		strings.Repeat("→", 100),
		strings.Repeat("\ue200", 100),
	} {
		b := []byte(s)
		if hasU2028Bytes(unsafePointerOf(b), len(b)) {
			t.Fatalf("hasU2028Bytes false positive on %q", s)
		}
		if !plainBytesScalar(unsafePointerOf(b), len(b)) {
			t.Fatalf("plainBytesScalar false positive on %q", s)
		}
	}
	// The code must not read past the end of the buffer. A truncated sequence
	// is invalid UTF-8, so plainBytesScalar rejects it as string content.
	trunc := [][]byte{{0xe2}, {0xe2, 0x80}, {'a', 0xe2}, {'a', 'a', 0xe2, 0x80}}
	for _, b := range trunc {
		if hasU2028Bytes(unsafePointerOf(b), len(b)) {
			t.Fatalf("hasU2028Bytes reported truncated %q", b)
		}
		if plainBytesScalar(unsafePointerOf(b), len(b)) {
			t.Fatalf("plainBytesScalar accepted invalid UTF-8 %q", b)
		}
	}
}

// refJSONStringBytes is the byte-wise reference for sj's JSON string encoding.
// It matches encoding/json: it applies the escape rules and replaces each
// invalid UTF-8 byte with U+FFFD.
func refJSONStringBytes(s string, escapeHTML bool) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '<', '>', '&':
			if escapeHTML {
				const hex = "0123456789abcdef"
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			} else {
				b.WriteByte(c)
			}
		default:
			switch {
			case c < 0x20:
				const hex = "0123456789abcdef"
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			case c >= 0x80:
				r, size := utf8.DecodeRuneInString(s[i:])
				switch {
				case r == utf8.RuneError && size == 1:
					b.WriteString("\ufffd")
				case r == '\u2028':
					b.WriteString(`\u2028`)
					i += size - 1
				case r == '\u2029':
					b.WriteString(`\u2029`)
					i += size - 1
				default:
					b.WriteString(s[i : i+size])
					i += size - 1
				}
			default:
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func TestJSONStringInvalidUTF8Differential(t *testing.T) {
	var strs []string
	// All single bytes, plus each byte embedded in plain text of several lengths.
	for c := range 256 {
		s := string([]byte{byte(c)})
		strs = append(strs, s, "abc"+s+"xyz", "0123456789abcdef"+s)
		if c == 0xe2 {
			tails := [][]byte{{0x80}, {0x80, 0xa8}, {0x80, 0xa9}, {0x80, 0xa7}, {0x81, 0xa8}}
			for _, tail := range tails {
				b := append([]byte{}, tail...)
				strs = append(
					strs,
					"abcdefghijklmnop"+string(append([]byte{0xe2}, b...)),
					string(append([]byte{0xe2}, b...))+"abcdefghijklmnop",
					strings.Repeat(
						"q",
						30,
					)+string(
						append([]byte{0xe2}, b...),
					)+strings.Repeat(
						"r",
						30,
					),
				)
			}
		}
	}
	// Truncated and malformed sequences around U+2028 bytes.
	strs = append(strs,
		"\xe2\x80", "\xe2\x80\xa8", "\xe2\x80\xa9", "\xe2\x80\xa8\xe2",
		"\xe2\x80\xa8\xe2\x80", "\x80\xe2\x80\xa8",
		strings.Repeat("\xff", 40)+"\u2028"+strings.Repeat("\xfe", 40),
	)
	for _, html := range []bool{true, false} {
		for _, s := range strs {
			want := refJSONStringBytes(s, html)
			check := func(name, got string) {
				t.Helper()
				if got != want {
					t.Fatalf("%s(html=%v, %q) = %q, want %q", name, html, s, got, want)
				}
			}
			check("appendJSONString", string(appendJSONString(nil, []byte(s), html)))
			check("appendJSONStringString", string(appendJSONStringString(nil, s, html)))
			var o marshalOut
			o.escapeHTML = html
			o.buf = make([]byte, 0, len(s)+32)
			o.writeString(s)
			if o.err != nil {
				t.Fatalf("writeString(%q): %v", s, o.err)
			}
			check("writeString", string(o.buf))
		}
	}
}
