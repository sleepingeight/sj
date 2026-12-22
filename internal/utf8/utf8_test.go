package utf8_test

import (
	"bytes"
	"math/rand"
	"testing"
	stdutf8 "unicode/utf8"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func TestValidUTF8Differential(t *testing.T) {
	check := func(b []byte) {
		t.Helper()
		if got, want := sjutf8.Valid(b), stdutf8.Valid(b); got != want {
			t.Fatalf("Valid(%q) = %v, want %v", b, got, want)
		}
		if got, want := sjutf8.ValidString(string(b)), stdutf8.Valid(b); got != want {
			t.Fatalf("ValidString(%q) = %v, want %v", b, got, want)
		}
		for _, n := range []int{0, len(b) / 2, len(b)} {
			if got, want := sjutf8.ValidPrefix(b, n), stdutf8.Valid(b[:n]); got != want {
				t.Fatalf("ValidPrefix(%q, %d) = %v, want %v", b, n, got, want)
			}
		}
	}

	// Structured valid and invalid sequences, including UTF-8 edge cases.
	cases := [][]byte{
		{},
		{0},
		[]byte("hello"),
		[]byte("hello\xff"),
		{0xc3, 0xa9},
		{0xc3},
		{0xa9},
		{0xc0, 0x80},
		{0xc1, 0xbf},
		{0xe0, 0x80, 0x80},
		{0xe0, 0xa0, 0x80},
		{0xed, 0xa0, 0x80},
		{0xed, 0x9f, 0xbf},
		{0xf0, 0x80, 0x80, 0x80},
		{0xf0, 0x90, 0x80, 0x80},
		{0xf4, 0x8f, 0xbf, 0xbf},
		{0xf4, 0x90, 0x80, 0x80},
		{0xf5, 0x80, 0x80, 0x80},
		{0xff},
		{0xfe},
		{0x80},
		{0xbf, 0xbf},
	}
	for _, tc := range cases {
		check(tc)
	}

	// Sweep multi-byte runes and truncations across 64-byte boundaries.
	for _, n := range []int{63, 64, 65, 127, 128, 129, 192, 255, 256, 1000} {
		for _, r := range []rune{'é', '€', '😀', 'a', 0xfffd} {
			for off := 60; off < 68 && off < n; off++ {
				b := make([]byte, n)
				for i := range b {
					b[i] = 'x'
				}
				use := stdutf8.AppendRune(b[:off], r)
				for len(use) < n {
					use = append(use, 'y')
				}
				check(use[:n])

				for cut := off; cut < n-maxRuneLen-1; cut++ {
					check(use[:cut])
				}

				bad := make([]byte, n)
				for i := range bad {
					bad[i] = 'x'
				}
				bad[off] = 0xe2
				check(bad)
			}
		}
	}

	// Random byte soup and valid-rune soup at varied lengths.
	rng := rand.New(rand.NewSource(7))
	for range 4000 {
		n := rng.Intn(600)
		var b []byte
		switch rng.Intn(3) {
		case 0:
			b = make([]byte, n)
			for i := range b {
				b[i] = byte(rng.Intn(256))
			}
		case 1:
			b = make([]byte, n)
			for i := range b {
				if rng.Intn(4) == 0 {
					b[i] = byte(0x80 + rng.Intn(0x80))
				} else {
					b[i] = byte('a' + rng.Intn(26))
				}
			}
		default:
			b = make([]byte, 0, n)
			for len(b) < n {
				b = stdutf8.AppendRune(b, rune(0xa0+rng.Intn(0x10000)))
			}
			b = b[:n]
		}
		check(b)
	}
}

// maxRuneLen bounds the truncation sweep above.
const maxRuneLen = 4

func TestValidUTF8AutobahnAndPuzzler(t *testing.T) {
	good := [][]byte{
		[]byte("a"),
		{0xc3, 0xb1},
		{0xe2, 0x82, 0xa1},
		{0xf0, 0x90, 0x8c, 0xbc},
		{0xc2, 0x80},
		{0xf0, 0x90, 0x80, 0x80},
		{0xee, 0x80, 0x80},
		{0xef, 0xbb, 0xbf},
	}
	for i, s := range good {
		if !sjutf8.Valid(s) {
			t.Errorf("goodsequences[%d] = % x rejected", i, s)
		}
	}

	bad := [][]byte{
		{0xc3, 0x28},
		{0xa0, 0xa1},
		{0xe2, 0x28, 0xa1},
		{0xe2, 0x82, 0x28},
		{0xf0, 0x28, 0x8c, 0xbc},
		{0xf0, 0x90, 0x28, 0xbc},
		{0xf0, 0x28, 0x8c, 0x28},
		{0xc0, 0x9f},
		{0xf5, 0xff, 0xff, 0xff},
		{0xed, 0xa0, 0x81},
		{0xf8, 0x90, 0x80, 0x80, 0x80},
		[]byte("123456789012345\xed"),
		[]byte("123456789012345\xf1"),
		[]byte("123456789012345\xc2"),
		{0xc2, 0x7f},
		{0xce},
		{0xce, 0xba, 0xe1},
		{0xce, 0xba, 0xe1, 0xbd},
		{0xce, 0xba, 0xe1, 0xbd, 0xb9, 0xcf},
		{0xce, 0xba, 0xe1, 0xbd, 0xb9, 0xcf, 0x83, 0xce},
		{0xce, 0xba, 0xe1, 0xbd, 0xb9, 0xcf, 0x83, 0xce, 0xbc, 0xce},
		{0xdf},
		{0xef, 0xbf},
		{0x80},
		{0x91, 0x85, 0x95, 0x9e},
		{0x6c, 0x02, 0x8e, 0x18},
	}
	for i, s := range bad {
		if sjutf8.Valid(s) {
			t.Errorf("badsequences[%d] = % x accepted", i, s)
		}
	}

	// This 64-byte puzzler vector must be rejected by the validator.
	bad64 := make([]byte, 64)
	bad64[13] = 0x1c
	bad64[30] = 0x80
	if sjutf8.Valid(bad64) {
		t.Error("64-byte puzzler vector accepted")
	}

	// Mutate valid sequences and require parity with the standard validator.
	rng := uint64(0x12345678)
	next := func() uint32 {
		rng = rng*6364136223846793005 + 1442695040888963407
		return uint32(rng >> 33)
	}
	for trial := range 200 {
		n := int(next() % 128)
		b := make([]byte, 0, n)
		for len(b) < n {
			var r rune
			switch next() % 4 {
			case 0:
				r = rune(1 + next()%0x7f)
			case 1:
				r = rune(0x80 + next()%0x780)
			case 2:
				r = rune(0x800 + next()%0xf000)
			default:
				r = rune(0x10000 + next()%0x100000)
			}
			if r >= 0xd800 && r <= 0xdfff {
				r = 'x'
			}
			b = stdutf8.AppendRune(b, r)
		}
		b = b[:n]
		for flip := range 100 {
			pos := int(next() % uint32(len(b)+1))
			bit := byte(1 << (next() % 8))
			if pos == len(b) {
				b = append(b, bit)
				pos = len(b) - 1
			}
			old := b[pos]
			b[pos] = old ^ bit
			if got, want := sjutf8.Valid(b), stdutf8.Valid(b); got != want {
				t.Fatalf("mutation trial=%d flip=%d pos=%d byte=%02x: got %v want %v input=% x",
					trial, flip, pos, b[pos], got, want, b)
			}
			b[pos] = old
		}
	}
}

func TestValidPrefixBounds(t *testing.T) {
	data := []byte("hello")
	if sjutf8.ValidPrefix(data, -1) {
		t.Error("ValidPrefix negative length = true, want false")
	}
	if sjutf8.ValidPrefix(data, len(data)+1) {
		t.Error("ValidPrefix oversized length = true, want false")
	}
}

func TestValidWithIncompleteTail(t *testing.T) {
	tests := []struct {
		name        string
		input       []byte
		n           int
		stringStart int
		want        bool
	}{
		{
			name:        "complete valid string",
			input:       []byte(`"hello"`),
			n:           7,
			stringStart: 0,
			want:        true,
		},
		{
			name:        "truncated two-byte tail",
			input:       []byte("\"caf\xc3"),
			n:           5,
			stringStart: 0,
			want:        true,
		},
		{
			name:        "truncated three-byte tail",
			input:       []byte("\"x\xe2\x82"),
			n:           4,
			stringStart: 0,
			want:        true,
		},
		{
			name:        "truncated four-byte tail",
			input:       []byte("\"x\xf0\x90\x8c"),
			n:           5,
			stringStart: 0,
			want:        true,
		},
		{
			name:        "invalid complete sequence",
			input:       []byte("\"x\xc3("),
			n:           4,
			stringStart: 0,
			want:        false,
		},
		{
			name:        "invalid prefix before string",
			input:       []byte("\xff\"x"),
			n:           3,
			stringStart: 1,
			want:        false,
		},
		{
			name:        "empty unclosed string",
			input:       []byte(`"`),
			n:           1,
			stringStart: 0,
			want:        true,
		},
		{
			name:        "missing opening quote",
			input:       []byte("xhello"),
			n:           6,
			stringStart: 1,
			want:        false,
		},
		{
			name:        "negative length",
			input:       []byte(`"x"`),
			n:           -1,
			stringStart: 0,
			want:        false,
		},
		{
			name:        "negative string start",
			input:       []byte(`"x"`),
			n:           3,
			stringStart: -1,
			want:        false,
		},
		{
			name:        "string start at or past length",
			input:       []byte(`"x"`),
			n:           2,
			stringStart: 2,
			want:        false,
		},
		{
			name:        "oversized length",
			input:       []byte(`"x"`),
			n:           4,
			stringStart: 0,
			want:        false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sjutf8.ValidWithIncompleteTail(
				tt.input,
				tt.n,
				tt.stringStart,
			); got != tt.want {
				t.Errorf("ValidWithIncompleteTail(%q, %d, %d) = %v, want %v",
					tt.input, tt.n, tt.stringStart, got, tt.want)
			}
		})
	}
}

var _validSink bool

func TestUTF8Allocations(t *testing.T) {
	data := []byte("plain ascii café")
	text := string(data)
	closed := []byte(`"ok"`)

	tests := []struct {
		name string
		run  func()
	}{
		{
			name: "Valid",
			run:  func() { _validSink = sjutf8.Valid(data) },
		},
		{
			name: "ValidString",
			run:  func() { _validSink = sjutf8.ValidString(text) },
		},
		{
			name: "ValidPrefix",
			run:  func() { _validSink = sjutf8.ValidPrefix(data, len(data)) },
		},
		{
			name: "ValidWithIncompleteTail",
			run: func() {
				_validSink = sjutf8.ValidWithIncompleteTail(closed, len(closed), 0)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := testing.AllocsPerRun(100, tt.run); got != 0 {
				t.Errorf("allocations = %.2f, want 0", got)
			}
		})
	}
}

func TestValidUTF8LongASCIIBlocks(t *testing.T) {
	check := func(b []byte) {
		t.Helper()
		if got, want := sjutf8.Valid(b), stdutf8.Valid(b); got != want {
			t.Fatalf("Valid(len=%d) = %v, want %v", len(b), got, want)
		}
		for _, n := range []int{0, len(b) / 2, len(b)} {
			if got, want := sjutf8.ValidPrefix(b, n), stdutf8.Valid(b[:n]); got != want {
				t.Fatalf("ValidPrefix(len=%d,n=%d) = %v, want %v", len(b), n, got, want)
			}
		}
	}
	for _, n := range []int{257, 300, 513, 768, 1024} {
		prefix := bytes.Repeat([]byte("a"), n)
		check(prefix)
		for _, pos := range []int{0, 1, 255, 256, n / 2, n - 2, n - 1} {
			for _, bad := range [][]byte{{0xff}, {0x80}, {0xe2}, {0xe2, 0x82}, {0xc3, 0x28}} {
				b := append(append([]byte(nil), prefix[:pos]...), bad...)
				b = append(b, prefix[pos:]...)
				check(b)
			}
		}
		valid := append([]byte(nil), prefix...)
		valid = stdutf8.AppendRune(valid, '😀')
		valid = append(valid, bytes.Repeat([]byte("b"), 70)...)
		check(valid)
	}
}
