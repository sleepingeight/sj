package dom

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestIndexedStreamSplitDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(9137))
	atoms := []string{`{"a":1}`, `[true,{"b":"x"}]`, `{"s":"quoted } text"}`, `[1,2,3]`}
	for trial := range 5000 {
		var input []byte
		count := rng.Intn(8)
		for i := range count {
			if i != 0 {
				input = append(input, ' ', '\n')
			}
			input = append(input, atoms[rng.Intn(len(atoms))]...)
		}
		if len(input) == 0 {
			continue
		}
		if trial%11 == 0 && trial%7 != 0 {
			input = append([]byte(`{}`), input...)
		}
		if trial%7 == 0 {
			input = append([]byte("\xef\xbb\xbf"), input...)
		}
		oldDocs, oldStarts := splitWhitespaceDocuments(input, nil)
		oldDocs, oldStarts, oldTruncated, oldIndexes := truncateWhitespaceTail(
			input,
			oldDocs,
			oldStarts,
			nil,
		)
		got, ok := splitIndexedContainerStream(input, nil, nil)
		if !ok {
			t.Fatalf("valid container stream fell back: %q", input)
		}
		if !reflect.DeepEqual(got.Documents, oldDocs) ||
			!reflect.DeepEqual(got.Starts, oldStarts) ||
			got.TruncatedBytes != oldTruncated ||
			!reflect.DeepEqual(got.Indexes, oldIndexes) {
			t.Fatalf(
				"input=%q: got docs=%q starts=%v truncated=%d indexes=%v, "+
					"want docs=%q starts=%v truncated=%d indexes=%v",
				input,
				got.Documents,
				got.Starts,
				got.TruncatedBytes,
				got.Indexes,
				oldDocs,
				oldStarts,
				oldTruncated,
				oldIndexes,
			)
		}
	}
}

func TestIndexedStreamMalformedDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(51723))
	alphabet := []byte("{}[],:\"\\truefalsnul0123 \n\t\r\x00\x01")
	for range 10000 {
		input := make([]byte, rng.Intn(96))
		for i := range input {
			input[i] = alphabet[rng.Intn(len(alphabet))]
		}
		oldDocs, oldStarts := splitWhitespaceDocuments(input, nil)
		oldDocs, oldStarts, oldTruncated, oldIndexes := truncateWhitespaceTail(
			input,
			oldDocs,
			oldStarts,
			nil,
		)
		got, ok := splitIndexedContainerStream(input, nil, nil)
		if !ok {
			continue
		}
		if !reflect.DeepEqual(got.Documents, oldDocs) ||
			!reflect.DeepEqual(got.Starts, oldStarts) ||
			got.TruncatedBytes != oldTruncated ||
			!reflect.DeepEqual(got.Indexes, oldIndexes) {
			t.Fatalf(
				"input=%q: got docs=%q starts=%v truncated=%d indexes=%v, "+
					"want docs=%q starts=%v truncated=%d indexes=%v",
				input,
				got.Documents,
				got.Starts,
				got.TruncatedBytes,
				got.Indexes,
				oldDocs,
				oldStarts,
				oldTruncated,
				oldIndexes,
			)
		}
	}
}
