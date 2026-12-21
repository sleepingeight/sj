package dom

import (
	"io"
	"math/rand"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj"
)

// TestWhitespaceTruncationParts checks splitStreamParts truncation behavior:
// a trailing incomplete container or unclosed string yields no document and
// counts as truncated bytes, while partial scalars at EOF and
// balanced-but-invalid documents are kept.
func TestWhitespaceTruncationParts(t *testing.T) {
	bom := "\xef\xbb\xbf"
	tests := []struct {
		name      string
		input     string
		documents []string
		starts    []int
		truncated int
	}{
		{"empty", "", nil, nil, 0},
		{"whitespace only", "   ", nil, nil, 0},
		{"bom only", bom, nil, nil, 0},
		{"bom then whitespace", bom + " \r\n\t", nil, nil, 0},
		{"truncated container", `[1,2,3]  {"1":1} [1,2  `,
			[]string{`[1,2,3]`, `{"1":1}`}, []int{0, 9}, 6},
		{"truncated container no trailing space", `[1,2,3] {"1":1} [1,2`,
			[]string{`[1,2,3]`, `{"1":1}`}, []int{0, 8}, 4},
		{"truncated object", `{"a":1} {"b":2} {"c":`,
			[]string{`{"a":1}`, `{"b":2}`}, []int{0, 8}, 5},
		{"unclosed string tail", `[1] {"a":1} "intentionally unclosed string  `,
			[]string{`[1]`, `{"a":1}`}, []int{0, 4}, 32},
		{"unclosed string in object", `[1] {"a":1} {"key":"intentionally unclosed string  `,
			[]string{`[1]`, `{"a":1}`}, []int{0, 4}, 39},
		{"single open brace", `{`, nil, nil, 1},
		{"single incomplete array", `[1,2`, nil, nil, 4},
		{"single unclosed string", `"abc`, nil, nil, 4},
		{"open brace after doc", `{} {`, []string{`{}`}, []int{0}, 1},
		{"unclosed string after doc", `{} "abc`, []string{`{}`}, []int{0}, 4},
		{"escaped quote unclosed", `{} "a\"`, []string{`{}`}, []int{0}, 4},
		{"leading spaces incomplete", `  [1,2  `, nil, nil, 6},
		{"bom then truncated", bom + `[1] {`, []string{bom + `[1]`}, []int{0}, 1},
		{"extra closer drops stream", `[1] ]`, nil, nil, 5},
		{"extra closer object", `{} ]`, nil, nil, 4},
		{"extra closer trailing space", `{} ] `, nil, nil, 5},
		{"extra closer middle kept", `[1] ] [2]`,
			[]string{`[1]`, `]`, `[2]`}, []int{0, 4, 6}, 0},
		{"partial atom kept", `{} tru`, []string{`{}`, `tru`}, []int{0, 3}, 0},
		{"partial atom single", `tru`, []string{`tru`}, []int{0}, 0},
		{"complete atom eof", `{} true`, []string{`{}`, `true`}, []int{0, 3}, 0},
		{"complete number eof", `{} 12`, []string{`{}`, `12`}, []int{0, 3}, 0},
		{"numbers eof no trailing ws", `1 2 34`,
			[]string{`1`, `2`, `34`}, []int{0, 2, 4}, 0},
		{"junk number kept", `{} 12x`, []string{`{}`, `12x`}, []int{0, 3}, 0},
		{"partial exponent kept", `{} 1e`, []string{`{}`, `1e`}, []int{0, 3}, 0},
		{"lone minus kept", `{} -`, []string{`{}`, `-`}, []int{0, 3}, 0},
		{"junk identifier kept", `{} xyz`, []string{`{}`, `xyz`}, []int{0, 3}, 0},
		{"comma junk kept", `{} ,`, []string{`{}`, `,`}, []int{0, 3}, 0},
		{"colon junk kept", `{} :`, []string{`{}`, `:`}, []int{0, 3}, 0},
		{"adjacent scalar container", `12[1]`,
			[]string{`12`, `[1]`}, []int{0, 2}, 0},
		{"adjacent scalar truncated container", `12[1,2`,
			[]string{`12`}, []int{0}, 4},
		{"adjacent container scalar", `[1]2`,
			[]string{`[1]`, `2`}, []int{0, 3}, 0},
		{"closed invalid kept", `{} [1,]`,
			[]string{`{}`, `[1,]`}, []int{0, 3}, 0},
		{"unbalanced joined kept whole", `[1,2 [3]`,
			[]string{`[1,2 [3]`}, []int{0}, 0},
		{"complete docs", `[1,2,3]  {"1":1,"2":3,"4":4} [1,2]  `,
			[]string{`[1,2,3]`, `{"1":1,"2":3,"4":4}`, `[1,2]`}, []int{0, 9, 29}, 0},
		{"number then string one token", `123"a"`,
			[]string{`123"a"`}, []int{0}, 0},
		{"junk adjacent after container", `{}x`,
			[]string{`{}`, `x`}, []int{0, 2}, 0},
		{"invalid utf8 junk kept", "{} \xff",
			[]string{`{}`, "\xff"}, []int{0, 3}, 0},
		{"complete string doc", `{} "abc" `,
			[]string{`{}`, `"abc"`}, []int{0, 3}, 0},
		{"leading whitespace", " \t {}\r\n",
			[]string{`{}`}, []int{3}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := splitStreamParts([]byte(tt.input), WhitespaceDelimited)
			got := make([]string, len(parts.documents))
			for i, doc := range parts.documents {
				got[i] = string(doc)
			}
			if len(parts.documents) == 0 && len(tt.documents) == 0 {
				// Both empty: lengths must match even if nil differs.
			} else if !reflect.DeepEqual(got, tt.documents) {
				t.Fatalf("documents=%q, want %q", got, tt.documents)
			}
			if len(parts.starts) != len(tt.starts) ||
				(len(tt.starts) > 0 && !reflect.DeepEqual(parts.starts, tt.starts)) {
				t.Fatalf("starts=%v, want %v", parts.starts, tt.starts)
			}
			if parts.truncatedBytes != tt.truncated {
				t.Fatalf("truncatedBytes=%d, want %d", parts.truncatedBytes, tt.truncated)
			}
			if tt.truncated > 0 || len(parts.documents) == 0 {
				var dom Parser
				domStream := dom.ParseMany([]byte(tt.input))
				for range parts.documents {
					if _, err := domStream.Next(); err != nil {
						t.Fatalf("DOM Next: %v", err)
					}
				}
				if _, err := domStream.Next(); err != io.EOF {
					t.Fatalf("DOM end: %v", err)
				}
				if got := domStream.TruncatedBytes(); got != tt.truncated {
					t.Fatalf("DOM truncated bytes=%d, want %d", got, tt.truncated)
				}
			}
		})
	}
}

func TestWhitespaceScratchReuse(t *testing.T) {
	rng := rand.New(rand.NewSource(781))
	alphabet := []byte("{}[],:\"\\truefalsnul0123 \n\t")
	var scratch []uint32
	var startScratch []int
	for range 10000 {
		input := make([]byte, rng.Intn(160))
		for i := range input {
			input[i] = alphabet[rng.Intn(len(alphabet))]
		}
		wantIndexes, wantQuote := whitespaceStructuralIndexesScalar(input, nil)
		gotIndexes, gotQuote := whitespaceStructuralIndexes(input, nil)
		if (len(gotIndexes) != 0 || len(wantIndexes) != 0) &&
			!reflect.DeepEqual(gotIndexes, wantIndexes) ||
			gotQuote != wantQuote {
			t.Fatalf(
				"input=%q: indexes=%v quote=%d, want %v quote=%d",
				input,
				gotIndexes,
				gotQuote,
				wantIndexes,
				wantQuote,
			)
		}
		want := splitStreamParts(input, WhitespaceDelimited)
		got := splitStreamPartsReuse(input, WhitespaceDelimited, scratch, startScratch)
		scratch = got.indexes
		startScratch = got.starts
		if got.truncatedBytes != want.truncatedBytes || len(got.documents) != len(want.documents) {
			t.Fatalf(
				"input=%q: reused docs=%d truncated=%d, fresh docs=%d truncated=%d",
				input,
				len(got.documents),
				got.truncatedBytes,
				len(want.documents),
				want.truncatedBytes,
			)
		}
		for i := range want.documents {
			if string(got.documents[i]) != string(want.documents[i]) ||
				got.starts[i] != want.starts[i] {
				t.Fatalf("input=%q: document %d differs", input, i)
			}
		}
	}
}

func FuzzWhitespaceStructuralIndexes(f *testing.F) {
	f.Add([]byte(`{"x":1} {"tail":"unfinished`))
	f.Add([]byte(`123"a"`))
	f.Add([]byte("\xef\xbb\xbf[1] {"))
	f.Fuzz(func(t *testing.T, input []byte) {
		want, wantQuote := whitespaceStructuralIndexesScalar(input, nil)
		got, gotQuote := whitespaceStructuralIndexes(input, nil)
		if ((len(got) != 0 || len(want) != 0) && !reflect.DeepEqual(got, want)) ||
			gotQuote != wantQuote {
			t.Fatalf(
				"input=%q: indexes=%v quote=%d, want %v quote=%d",
				input,
				got,
				gotQuote,
				want,
				wantQuote,
			)
		}
	})
}

// TestWhitespaceTruncationExplicitFormatsUntouched pins that truncation
// metadata applies only to WhitespaceDelimited: explicit-separator
// formats keep their documents and report zero truncated bytes here.
func TestWhitespaceTruncationExplicitFormatsUntouched(t *testing.T) {
	parts := splitStreamParts([]byte(`{"a":1},[1,2`), CommaDelimited)
	if parts.truncatedBytes != 0 {
		t.Fatalf("truncatedBytes=%d, want 0", parts.truncatedBytes)
	}
	if len(parts.documents) != 2 {
		t.Fatalf(
			"documents=%d, want 2 (incomplete tail kept for comma format)",
			len(parts.documents),
		)
	}
}

// TestDOMParseManyTruncatedTail checks the stream-visible behavior:
// complete documents are yielded, the incomplete tail produces no
// document and no error, and the stream then reports EOF.
func TestDOMParseManyTruncatedTail(t *testing.T) {
	var p Parser
	stream := p.ParseMany([]byte(`[1,2,3]  {"1":1} [1,2  `))
	for i := range 2 {
		if _, err := stream.Next(); err != nil {
			t.Fatalf("document %d: %v", i, err)
		}
	}
	if _, err := stream.Next(); err != io.EOF {
		t.Fatalf("after complete documents err=%v, want io.EOF (truncated tail dropped)", err)
	}

	unclosed := p.ParseMany([]byte(`[1] {"a":1} "intentionally unclosed string  `))
	for i := range 2 {
		if _, err := unclosed.Next(); err != nil {
			t.Fatalf("unclosed-string document %d: %v", i, err)
		}
	}
	if _, err := unclosed.Next(); err != io.EOF {
		t.Fatalf("unclosed-string tail err=%v, want io.EOF", err)
	}
}

// TestWhitespacePartialScalarStillErrors pins the negative case: a
// partial atom at EOF is a complete (kept) document for truncation
// purposes, so the parser error is still reported on that document.
func TestWhitespacePartialScalarStillErrors(t *testing.T) {
	var p Parser
	stream := p.ParseMany([]byte(`{} tru`))
	if _, err := stream.Next(); err != nil {
		t.Fatalf("first document: %v", err)
	}
	if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeTAtom {
		t.Fatalf("partial atom err=%v, want CodeTAtom", err)
	}
}

func TestExplicitStreamSplitForms(t *testing.T) {
	tests := []struct {
		name   string
		format StreamFormat
		input  string
		want   []string
	}{
		{
			name:   "newline keeps raw newline inside string",
			format: NewlineDelimited,
			input:  "\"bad\nstring\"\n{\"ok\":1}",
			want:   []string{"\"bad\nstring\"", `{"ok":1}`},
		},
		{
			name:   "newline nested container and BOM",
			format: NewlineDelimited,
			input:  "\xef\xbb\xbf{\"a\":[1,2]}\n{\"b\":{\"c\":true}}",
			want:   []string{`{"a":[1,2]}`, `{"b":{"c":true}}`},
		},
		{
			name:   "comma nested containers and strings",
			format: CommaDelimited,
			input:  `{"a":[1,2]}, "x,y", {"b":{"c":3}}`,
			want:   []string{`{"a":[1,2]}`, `"x,y"`, `{"b":{"c":3}}`},
		},
		{
			name:   "sequence delimiter inside string splits",
			format: JSONSequence,
			input:  "\x1e\"a\x1eb\"\x1e{\"ok\":1}\n",
			want:   []string{`"a`, `b"`, `{"ok":1}`},
		},
		{
			name:   "sequence empty records skipped",
			format: JSONSequence,
			input:  "\x1e\n\x1e\x1e \t\n\x1e1\x1e",
			want:   []string{"1"},
		},
		{
			name:   "array malformed framing kept whole",
			format: CommaDelimitedArray,
			input:  `  [1,2  `,
			want:   []string{`  [1,2  `},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := splitStreamParts([]byte(tt.input), tt.format)
			got := make([]string, len(parts.documents))
			for i, doc := range parts.documents {
				got[i] = string(doc)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("documents = %q, want %q", got, tt.want)
			}
			if parts.truncatedBytes != 0 {
				t.Fatalf("truncatedBytes = %d, want 0", parts.truncatedBytes)
			}
		})
	}
}
