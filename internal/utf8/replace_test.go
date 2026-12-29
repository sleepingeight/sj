package utf8_test

import (
	"bytes"
	"math/rand"
	"testing"
	stdutf8 "unicode/utf8"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// replaceInvalidRef is a direct reference for sjutf8.AppendReplaceInvalid.
func replaceInvalidRef(src []byte) []byte {
	var out []byte
	for i := 0; i < len(src); {
		r, size := stdutf8.DecodeRune(src[i:])
		if r == stdutf8.RuneError && size == 1 {
			out = append(out, 0xef, 0xbf, 0xbd)
			i++
			continue
		}
		out = append(out, src[i:i+size]...)
		i += size
	}
	return out
}

func TestReplaceInvalidTable(t *testing.T) {
	cases := [][]byte{
		nil,
		[]byte(""),
		[]byte("plain ascii"),
		[]byte("héllo wörld"),
		[]byte("日本語"),
		[]byte("\uFFFD"),
		[]byte("a\xffb"),
		[]byte("a\xff\xfeb"),
		[]byte("a\xed\xa0\x80b"),
		[]byte("a\xe2\x82b"),
		[]byte("a\xc3\x28b"),
		[]byte("\x80"),
		[]byte("\xc0\x80"),
		[]byte("\xf5\x80\x80\x80"),
		[]byte("\xf0\x90\x80"),
		[]byte("mixed \xc3\xa9 \xff \xe2\x82\xac \xfe tail"),
		[]byte("\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff"),
	}
	for _, in := range cases {
		want := replaceInvalidRef(in)
		got := sjutf8.AppendReplaceInvalid(nil, in)
		if !bytes.Equal(got, want) {
			t.Fatalf("AppendReplaceInvalid(%q) = %q, want %q", in, got, want)
		}
		if prefix := []byte("pre:"); !bytes.Equal(
			sjutf8.AppendReplaceInvalid(prefix, in), append(prefix, want...)) {
			t.Fatalf("AppendReplaceInvalid with prefix failed for %q", in)
		}
		// ReplaceInvalid returns the original string when it is valid.
		s := string(in)
		rs := sjutf8.ReplaceInvalid(s)
		if !bytes.Equal([]byte(rs), want) {
			t.Fatalf("ReplaceInvalid(%q) = %q, want %q", s, rs, want)
		}
		if stdutf8.Valid(in) && rs != s {
			t.Fatalf("ReplaceInvalid copied valid string %q", s)
		}
		if sjutf8.ValidString(s) != stdutf8.Valid(in) {
			t.Fatalf("ValidString(%q) = %v, want %v", s, sjutf8.ValidString(s), stdutf8.Valid(in))
		}
	}
}

func TestReplaceInvalidRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []byte{
		0x00, 0x41, 0x7f, 0x80, 0xbf, 0xc0, 0xc2, 0xdf,
		0xe0, 0xe2, 0xed, 0xef, 0xf0, 0xf4, 0xf5, 0xff,
	}
	for range 20000 {
		n := rng.Intn(24)
		b := make([]byte, n)
		for i := range b {
			if rng.Intn(3) == 0 {
				b[i] = alphabet[rng.Intn(len(alphabet))]
			} else {
				b[i] = byte(rng.Intn(256))
			}
		}
		want := replaceInvalidRef(b)
		if got := sjutf8.AppendReplaceInvalid(nil, b); !bytes.Equal(got, want) {
			t.Fatalf("AppendReplaceInvalid(% x) = % x, want % x", b, got, want)
		}
		if got := sjutf8.ValidString(string(b)); got != stdutf8.Valid(b) {
			t.Fatalf("ValidString(% x) = %v, want %v", b, got, stdutf8.Valid(b))
		}
		if got := sjutf8.ReplaceInvalid(string(b)); got != string(want) {
			t.Fatalf("ReplaceInvalid(% x) = % x, want % x", b, got, want)
		}
	}
}
