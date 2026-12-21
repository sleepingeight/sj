package dom

import (
	"reflect"
	"testing"
)

func FuzzCombinedStreamSplit(f *testing.F) {
	for _, input := range []string{
		`{}{} [1,{"text":"quoted } brace"}]`,
		"\xef\xbb\xbf \n{\"x\":1} [2]",
		`{} {"tail":"unterminated`,
		`{"x":12"a"} []`,
		`[1] ] [2]`,
		`{} [1,2`,
		`[1,2 [3]`,
		`{0{}}`,
		`12[1]`,
		"{} {\"text\":\"a\x01b\"}",
	} {
		f.Add([]byte(input))
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 4096 {
			return
		}
		docs, starts := splitWhitespaceDocuments(input, nil)
		docs, starts, truncated, indexes := truncateWhitespaceTail(input, docs, starts, nil)
		got := splitStreamParts(input, WhitespaceDelimited)
		if len(got.documents) != len(docs) || len(got.starts) != len(starts) ||
			got.truncatedBytes != truncated || len(got.indexes) != len(indexes) {
			t.Fatalf(
				"input=%q: docs=%q starts=%v truncated=%d indexes=%v, "+
					"want docs=%q starts=%v truncated=%d indexes=%v",
				input,
				got.documents,
				got.starts,
				got.truncatedBytes,
				got.indexes,
				docs,
				starts,
				truncated,
				indexes,
			)
		}
		if len(docs) > 0 &&
			(!reflect.DeepEqual(got.documents, docs) || !reflect.DeepEqual(got.starts, starts)) {
			t.Fatalf("input=%q: document boundaries differ", input)
		}
		if len(indexes) > 0 && !reflect.DeepEqual(got.indexes, indexes) {
			t.Fatalf("input=%q: indexes=%v, want %v", input, got.indexes, indexes)
		}
	})
}
