package ondemand_test

import (
	stdjson "encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

func readOnDemandFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func validateOnDemandFixture(t *testing.T, name string, data []byte) {
	t.Helper()
	var parser ondemand.Parser
	doc, err := parser.Iterate(data)
	if err != nil {
		t.Fatalf("%s: On-Demand iterate failed: %v", name, err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("%s: On-Demand validate failed: %v", name, err)
	}
	raw, err := doc.RawJSON()
	if err != nil {
		t.Fatalf("%s: RawJSON failed: %v", name, err)
	}
	if !stdjson.Valid(raw) {
		t.Fatalf("%s: RawJSON is not valid JSON: %q", name, raw)
	}
}

func TestOnDemandJSONCheckerPass(t *testing.T) {
	files, err := filepath.Glob("../testdata/corpus/jsonchecker/pass*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("pass corpus missing: files=%d err=%v", len(files), err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			validateOnDemandFixture(t, name, readOnDemandFixture(t, file))
		})
	}
}

func TestOnDemandJSONCheckerFail(t *testing.T) {
	files, err := filepath.Glob("../testdata/corpus/jsonchecker/fail*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("fail corpus missing: files=%d err=%v", len(files), err)
	}
	// C++ validate() accepts a finite big integer token even though DOM
	// rejects it as outside 64-bit integers. It rejects float overflow
	// (fail60/fail73) as NUMBER_ERROR, which Validate now matches.
	finiteBigInt := map[string]bool{
		"fail41_toolarge.json": true,
	}
	checked := 0
	for _, file := range files {
		name := filepath.Base(file)
		if strings.Contains(name, "_EXCLUDE") {
			continue
		}
		checked++
		t.Run(name, func(t *testing.T) {
			data := readOnDemandFixture(t, file)
			var parser ondemand.Parser
			doc, err := parser.Iterate(data)
			if err != nil {
				if finiteBigInt[name] {
					t.Fatalf("%s: big-int fixture failed at iterate: %v", name, err)
				}
				return
			}
			err = doc.Validate()
			if finiteBigInt[name] {
				if err != nil {
					t.Fatalf("%s: expected finite big-int acceptance, got %v", name, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("%s: On-Demand validation unexpectedly succeeded", name)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no fail fixtures checked")
	}
}

func TestOnDemandMinefield(t *testing.T) {
	ys, err := filepath.Glob("../testdata/corpus/jsonchecker/minefield/y_*.json")
	if err != nil || len(ys) == 0 {
		t.Fatalf("minefield pass corpus missing: files=%d err=%v", len(ys), err)
	}
	ns, err := filepath.Glob("../testdata/corpus/jsonchecker/minefield/n_*.json")
	if err != nil || len(ns) == 0 {
		t.Fatalf("minefield fail corpus missing: files=%d err=%v", len(ns), err)
	}
	for _, file := range ys {
		name := filepath.Base(file)
		t.Run("y/"+name, func(t *testing.T) {
			validateOnDemandFixture(t, name, readOnDemandFixture(t, file))
		})
	}
	for _, file := range ns {
		name := filepath.Base(file)
		t.Run("n/"+name, func(t *testing.T) {
			data := readOnDemandFixture(t, file)
			var parser ondemand.Parser
			doc, err := parser.Iterate(data)
			if err == nil {
				err = doc.Validate()
			}
			if err == nil {
				t.Fatalf("%s: On-Demand validation unexpectedly succeeded", name)
			}
		})
	}
}

func TestOnDemandStreamCorpus(t *testing.T) {
	var files []string
	for _, pattern := range []string{
		"../testdata/corpus/jsonchecker/pass*.json",
		"../testdata/corpus/jsonchecker/minefield/y_*.json",
	} {
		matches, err := filepath.Glob(pattern)
		if err != nil || len(matches) == 0 {
			t.Fatalf("pattern %s: files=%d err=%v", pattern, len(matches), err)
		}
		files = append(files, matches...)
	}
	var base []byte
	for _, file := range files {
		data := readOnDemandFixture(t, file)
		base = append(base, data...)
		base = append(base, '\n')
	}
	// The trailing whitespace pushes the input above LazyStreamThreshold so
	// the same corpus also exercises the lazy chunk stream path.
	if len(base) >= 4096 {
		t.Fatalf("base corpus length %d already lazy-sized; adjust test", len(base))
	}
	for _, tc := range []struct {
		name    string
		padSize int
	}{
		{"eager", 0},
		{"lazy", 4096 - len(base) + 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := append(append([]byte(nil), base...),
				strings.Repeat(" ", tc.padSize)...)
			var parser ondemand.Parser
			stream := parser.IterateMany(input)
			seen := 0
			for {
				doc, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("stream document %d (%s): %v", seen, filepath.Base(files[seen]), err)
				}
				if err := doc.Validate(); err != nil {
					t.Fatalf("stream document %d (%s) validate: %v",
						seen, filepath.Base(files[seen]), err)
				}
				seen++
			}
			if seen != len(files) {
				t.Fatalf("stream documents=%d, want %d", seen, len(files))
			}
			if stream.TruncatedBytes() != 0 {
				t.Fatalf("stream truncated bytes=%d, want 0", stream.TruncatedBytes())
			}
			if stream.CurrentIndex() != len(input) {
				t.Fatalf("stream EOF index=%d, want %d", stream.CurrentIndex(), len(input))
			}
		})
	}
}
