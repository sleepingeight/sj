package dom_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/numberparsingcheck.cpp: every number token in
// the corpus must agree with the C library number parser (strconv here).
// Callbacks in C++ fire during stage 2; the Go port checks each token of every
// UTF-8 valid corpus file on its own, which covers the same tokens.

// scanNumberTokens calls fn for every number-like token outside strings.
func scanNumberTokens(src []byte, fn func(token string)) {
	inString, escaped := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if c != '-' && (c < '0' || c > '9') {
			continue
		}
		j := i
		if src[j] == '-' {
			j++
		}
		for j < len(src) && src[j] >= '0' && src[j] <= '9' {
			j++
		}
		if j < len(src) && src[j] == '.' {
			j++
			for j < len(src) && src[j] >= '0' && src[j] <= '9' {
				j++
			}
		}
		if j < len(src) && (src[j] == 'e' || src[j] == 'E') {
			j++
			if j < len(src) && (src[j] == '+' || src[j] == '-') {
				j++
			}
			for j < len(src) && src[j] >= '0' && src[j] <= '9' {
				j++
			}
		}
		fn(string(src[i:j]))
		i = j - 1
	}
}

func TestDOMCorpusNumberParsingParity(t *testing.T) {
	var p dom.Parser
	checked := 0
	for _, path := range corpusFiles(t, corpusDir) {
		if !strings.HasSuffix(path, ".json") {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !sj.ValidateUTF8(data) {
			continue
		}
		name := filepath.Base(path)
		scanNumberTokens(data, func(token string) {
			el, err := p.Parse([]byte(token))
			if err != nil {
				return // the parser did not produce a number
			}
			checked++
			isFloat := strings.ContainsAny(token, ".eE")
			if isFloat {
				got, err := el.Float64()
				if err != nil {
					t.Errorf("%s: %q parsed but Float64 failed: %v", name, token, err)
					return
				}
				want, perr := strconv.ParseFloat(token, 64)
				if perr != nil && !errors.Is(perr, strconv.ErrRange) {
					t.Errorf("%s: parser accepted %q but strtod rejects it (%v)", name, token, perr)
					return
				}
				if math.IsInf(want, 0) || math.IsInf(got, 0) {
					if math.IsInf(want, 0) != math.IsInf(got, 0) {
						t.Errorf("%s: %q parsed to %v, strtod gives %v", name, token, got, want)
					}
					return
				}
				if got != want {
					t.Errorf("%s: %q parsed to %v, strtod gives %v", name, token, got, want)
				}
				return
			}
			if strings.HasPrefix(token, "-") {
				got, err := el.Int64()
				want, perr := strconv.ParseInt(token, 10, 64)
				if perr != nil {
					return
				}
				if err != nil || got != want {
					t.Errorf("%s: %q parsed to %v, %v; strtoll gives %v",
						name, token, got, err, want)
				}
				return
			}
			got, err := el.Uint64()
			want, perr := strconv.ParseUint(token, 10, 64)
			if perr != nil {
				return
			}
			if err != nil || got != want {
				t.Errorf("%s: %q parsed to %v, %v; strtoull gives %v", name, token, got, err, want)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no numbers checked")
	}
}
