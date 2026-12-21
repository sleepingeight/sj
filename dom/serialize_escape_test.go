package dom

import (
	"bytes"
	"math/rand"
	"testing"
)

func refAppendJSONString(dst []byte, s []byte) []byte {
	dst = append(dst, '"')
	for _, c := range s {
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			if c < 0x20 {
				dst = append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
			} else {
				dst = append(dst, c)
			}
		}
	}
	return append(dst, '"')
}

func TestAppendJSONStringDifferential(t *testing.T) {
	check := func(s []byte) {
		t.Helper()
		got := appendJSONString(nil, s)
		want := refAppendJSONString(nil, s)
		if !bytes.Equal(got, want) {
			t.Fatalf("appendJSONString(%q) = %q, want %q", s, got, want)
		}
		// Also with a reused non-empty destination.
		got2 := appendJSONString([]byte("pre"), s)
		want2 := append(append([]byte(nil), "pre"...), want...)
		if !bytes.Equal(got2, want2) {
			t.Fatalf("appendJSONString with prefix (%q) = %q, want %q", s, got2, want2)
		}
	}
	// Every single byte.
	for v := range 256 {
		check([]byte{byte(v)})
	}
	// All byte values in sequence, lengths around word boundaries.
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	for n := range len(all) {
		check(all[:n])
	}
	// Special byte at every position in plain filler.
	for n := 0; n <= 40; n++ {
		base := bytes.Repeat([]byte{'a'}, n)
		check(base)
		for pos := 0; pos < n; pos++ {
			for _, sp := range []byte{'"', '\\', '\n', '\r', '\t', '\b', '\f', 0x00, 0x01, 0x1F} {
				b := append([]byte(nil), base...)
				b[pos] = sp
				check(b)
			}
		}
	}
	rng := rand.New(rand.NewSource(9))
	for range 2000 {
		n := rng.Intn(200)
		b := make([]byte, n)
		for i := range b {
			if rng.Intn(3) == 0 {
				b[i] = byte(rng.Intn(256))
			} else {
				b[i] = byte('a' + rng.Intn(26))
			}
		}
		check(b)
	}
}

func refAppendJSONStringArray(dst []byte, values []string) []byte {
	dst = append(dst, '[')
	for i, s := range values {
		if i != 0 {
			dst = append(dst, ',')
		}
		dst = refAppendJSONString(dst, []byte(s))
	}
	return append(dst, ']')
}

func TestAppendJSONStringStringDifferential(t *testing.T) {
	check := func(s []byte) {
		t.Helper()
		got := appendJSONStringString(nil, string(s))
		want := refAppendJSONString(nil, s)
		if !bytes.Equal(got, want) {
			t.Fatalf("appendJSONStringString(%q) = %q, want %q", s, got, want)
		}
		got2 := appendJSONStringString([]byte("pre"), string(s))
		want2 := append(append([]byte(nil), "pre"...), want...)
		if !bytes.Equal(got2, want2) {
			t.Fatalf("appendJSONStringString with prefix (%q) = %q, want %q", s, got2, want2)
		}
	}
	for n := 0; n <= 72; n++ {
		base := bytes.Repeat([]byte{'a'}, n)
		check(base)
		if n > 0 {
			for _, pos := range []int{0, n / 2, n - 1} {
				spaces := []byte{'"', '\\', '\n', '\r', '\t', '\b', '\f', 0x00, 0x01, 0x1F}
				for _, sp := range spaces {
					b := append([]byte(nil), base...)
					b[pos] = sp
					check(b)
				}
			}
		}
	}
	// Escapes in every position of a long string exercise the tail path.
	for n := 33; n <= 64; n++ {
		for pos := 0; pos < n; pos++ {
			b := bytes.Repeat([]byte{'b'}, n)
			b[pos] = '"'
			check(b)
		}
	}
}

func TestAppendJSONStringArrayDifferential(t *testing.T) {
	check := func(values []string) {
		t.Helper()
		want := refAppendJSONStringArray(nil, values)
		got, ok := appendJSONStringArray(nil, values)
		if !ok || !bytes.Equal(got, want) {
			t.Fatalf("appendJSONStringArray(%q) = %q, %v, want %q", values, got, ok, want)
		}
		got2, ok := appendJSONStringArray([]byte("pre"), values)
		want2 := append(append([]byte(nil), "pre"...), want...)
		if !ok || !bytes.Equal(got2, want2) {
			t.Fatalf(
				"appendJSONStringArray with prefix (%q) = %q, %v, want %q",
				values,
				got2,
				ok,
				want2,
			)
		}
	}
	check(nil)
	check([]string{})
	check([]string{""})
	check([]string{"", "", ""})
	// Every short length as an all-short array.
	for n := 0; n <= 32; n++ {
		check([]string{string(bytes.Repeat([]byte{'s'}, n))})
	}
	// Escapes across all short lengths, including the all-short scalar
	// paths and arrays that exceed the reserved expansion allowance.
	for n := 1; n <= 32; n++ {
		for _, sp := range []byte{'"', '\\', '\n', '\r', '\t', '\b', '\f', 0x00, 0x01, 0x1F} {
			for _, pos := range []int{0, n / 2, n - 1} {
				b := bytes.Repeat([]byte{'c'}, n)
				b[pos] = sp
				check([]string{string(b)})
			}
		}
	}
	dense := make([]string, 100)
	for i := range dense {
		dense[i] = string(bytes.Repeat([]byte{0x01}, 32))
	}
	check(dense)
	// All-long arrays: plain, then one escaped element at each position so
	// the assembly writer falls back after partial output.
	for _, n := range []int{33, 40, 47, 48, 49, 63, 64, 65, 80, 96, 100} {
		plain := string(bytes.Repeat([]byte{'l'}, n))
		check([]string{plain})
		check([]string{plain, plain, plain})
		for _, pos := range []int{0, 1, 15, 16, 17, n - 17, n - 16, n - 2, n - 1} {
			if pos < 0 || pos >= n {
				continue
			}
			b := bytes.Repeat([]byte{'l'}, n)
			for _, sp := range []byte{'"', '\\', '\n', 0x00, 0x1F} {
				b[pos] = sp
				check([]string{plain, string(b), plain})
			}
		}
	}
	rng := rand.New(rand.NewSource(17))
	for trial := range 500 {
		count := rng.Intn(12)
		values := make([]string, count)
		longOnly := count > 0 && trial%3 == 0
		for i := range values {
			var n int
			if longOnly {
				n = 33 + rng.Intn(80)
			} else {
				n = rng.Intn(110)
			}
			b := make([]byte, n)
			for j := range b {
				if rng.Intn(5) == 0 {
					b[j] = byte(rng.Intn(256))
				} else {
					b[j] = byte('a' + rng.Intn(26))
				}
			}
			values[i] = string(b)
		}
		check(values)
	}
}
