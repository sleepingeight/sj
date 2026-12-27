package encode

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// refHasU2028 is the byte-wise reference for a U+2028 or U+2029 start in b.
func refHasU2028(b []byte) bool {
	for i := 0; i+2 < len(b); i++ {
		if b[i] == 0xe2 && b[i+1] == 0x80 && (b[i+2] == 0xa8 || b[i+2] == 0xa9) {
			return true
		}
	}
	return false
}

func span8Of(b []byte) bool {
	l0 := number.LoadLittle32(unsafe.Pointer(&b[0]))
	l1 := number.LoadLittle32(unsafe.Pointer(&b[len(b)-4]))
	return hasU2028Span8(l0, l1, len(b))
}

func span16Of(b []byte) bool {
	p := unsafe.Pointer(&b[0])
	w0 := number.LoadLittle64(p)
	w1 := number.LoadLittle64(unsafe.Add(p, len(b)-8))
	return hasU2028Span16(w0, w1, len(b))
}

func span24Of(b []byte) bool {
	p := unsafe.Pointer(&b[0])
	w0 := number.LoadLittle64(p)
	w1 := number.LoadLittle64(unsafe.Add(p, 8))
	w2 := number.LoadLittle64(unsafe.Add(p, len(b)-8))
	return hasU2028Span24(w0, w1, w2, len(b))
}

func span32Of(b []byte) bool {
	p := unsafe.Pointer(&b[0])
	w0 := number.LoadLittle64(p)
	w1 := number.LoadLittle64(unsafe.Add(p, 8))
	w2 := number.LoadLittle64(unsafe.Add(p, len(b)-16))
	w3 := number.LoadLittle64(unsafe.Add(p, len(b)-8))
	return hasU2028Span32(w0, w1, w2, w3, len(b))
}

func TestU2028SpanHelpers(t *testing.T) {
	seqs := []string{"\u2028", "\u2029"}
	check := func(name string, b []byte, got bool) {
		t.Helper()
		if want := refHasU2028(b); got != want {
			t.Fatalf("%s(%d bytes) = %v, want %v; bytes %x", name, len(b), got, want, b)
		}
	}
	for n := 4; n <= 32; n++ {
		base := []byte(strings.Repeat("a", n))
		for _, seq := range seqs {
			for pos := 0; pos+3 <= n; pos++ {
				b := append([]byte(nil), base...)
				copy(b[pos:], seq)
				switch {
				case n <= 8:
					check("span8", b, span8Of(b))
				case n <= 16:
					check("span16", b, span16Of(b))
				case n <= 24:
					check("span24", b, span24Of(b))
					check("span32", b, span32Of(b))
				default:
					check("span32", b, span32Of(b))
				}
			}
			// Sequences of E2 bytes and truncated sequences must not match.
			for _, fill := range []string{"\u20ac", "\u2026", "\u2192", "\ue200", "\u2027"} {
				f := []byte(strings.Repeat(fill, n/3+2))
				f = f[:n]
				for pos := 0; pos+1 < n; pos++ {
					b := append([]byte(nil), f...)
					copy(b[pos:], seq[:2])
					switch {
					case n <= 8:
						check("span8", b, span8Of(b))
					case n <= 16:
						check("span16", b, span16Of(b))
					case n <= 24:
						check("span24", b, span24Of(b))
						check("span32", b, span32Of(b))
					default:
						check("span32", b, span32Of(b))
					}
				}
			}
		}
	}
}

func TestJSONStringBoundarySpans(t *testing.T) {
	for n := 0; n <= 130; n++ {
		for _, seq := range []string{"\u2028", "\u2029"} {
			for pos := 0; pos+3 <= n; pos++ {
				if n > 40 && pos > 4 && pos < n-7 && pos%17 != 0 {
					continue
				}
				var b []byte
				if pos > 0 {
					b = append(b, []byte(strings.Repeat("a", pos))...)
				}
				b = append(b, seq...)
				if n-pos-3 > 0 {
					b = append(b, []byte(strings.Repeat("b", n-pos-3))...)
				}
				s := string(b)
				for _, html := range []bool{true, false} {
					var o marshalOut
					o.escapeHTML = html
					o.buf = make([]byte, 0, n+64)
					o.writeString(s)
					if o.err != nil {
						t.Fatal(o.err)
					}
					want := refJSONStringBytes(s, html)
					if got := string(o.buf); got != want {
						t.Fatalf("writeString(len=%d, html=%v) = %q, want %q", n, html, got, want)
					}
					// The same text as a map key takes the key writers.
					var ok marshalOut
					ok.escapeHTML = html
					ok.buf = make([]byte, 0, n+64)
					ok.writeMapKey(s, true)
					if ok.err != nil {
						t.Fatal(ok.err)
					}
					if got := string(ok.buf); got != want+":" {
						t.Fatalf(
							"writeMapKey(len=%d, html=%v) = %q, want %q",
							n,
							html,
							got,
							want+":",
						)
					}
					if len(s) <= 16 {
						var oh marshalOut
						oh.escapeHTML = html
						oh.buf = make([]byte, 0, n+64)
						if oh.writeMapKeyHot(s, true) {
							if got := string(oh.buf); got != want+":" {
								t.Fatalf(
									"writeMapKeyHot(len=%d, html=%v) = %q, want %q",
									n,
									html,
									got,
									want+":",
								)
							}
						} else {
							var of marshalOut
							of.escapeHTML = html
							of.buf = make([]byte, 0, n+64)
							of.writeMapKey(s, true)
							if got := string(of.buf); got != want+":" {
								t.Fatalf("writeMapKey fallback(len=%d, html=%v) = %q, want %q",
									n, html, got, want+":")
							}
						}
					}
					if n <= 32 {
						base := make([]byte, n+2)
						end := appendStringPlainAt(unsafe.Pointer(&base[0]), 0, s)
						if end >= 0 && string(base[:end]) != want {
							t.Fatalf(
								"appendStringPlainAt(len=%d) = %q, want %q",
								n,
								base[:end],
								want,
							)
						}
						base2 := make([]byte, n+2)
						p := unsafe.Pointer(&base2[0])
						if writePlainQuoted(p, unsafe.Pointer(unsafe.StringData(s)), n) &&
							string(base2) != want {
							t.Fatalf("writePlainQuoted(len=%d) = %q, want %q", n, base2, want)
						}
					}
				}
			}
		}
	}
}
