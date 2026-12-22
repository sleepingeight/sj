package dom_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/stringparsingcheck.cpp: compare the DOM string
// decoder against an independent, deliberately lenient reference decoder on
// every string token of the corpus.

func readHex(p string, pos int) (uint32, int, bool) {
	if pos+4 > len(p) {
		return 0, pos, false
	}
	var v uint32
	for i := range 4 {
		c := p[pos+i]
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 + uint32(c-'0')
		case c >= 'a' && c <= 'f':
			v = v<<4 + uint32(c-'a'+10)
		case c >= 'A' && c <= 'F':
			v = v<<4 + uint32(c-'A'+10)
		default:
			return 0, pos, false
		}
	}
	return v, pos + 4, true
}

func writeUTF8(codepoint uint32, out []byte) []byte {
	switch {
	case codepoint < 0x80:
		return append(out, byte(codepoint))
	case codepoint < 0x800:
		return append(out, byte(0xc0|codepoint>>6), byte(0x80|codepoint&0x3f))
	case codepoint < 0x10000:
		return append(out,
			byte(0xe0|codepoint>>12),
			byte(0x80|(codepoint>>6)&0x3f),
			byte(0x80|codepoint&0x3f),
		)
	default:
		return append(out,
			byte(0xf0|codepoint>>18),
			byte(0x80|(codepoint>>12)&0x3f),
			byte(0x80|(codepoint>>6)&0x3f),
			byte(0x80|codepoint&0x3f),
		)
	}
}

// referenceParseString is the port of the borrowed reference parser.
func referenceParseString(p string) (string, bool) {
	if len(p) == 0 || p[0] != '"' {
		return "", false
	}
	pos := 1
	out := make([]byte, 0, len(p))
	for {
		if pos >= len(p) {
			return "", false
		}
		c := p[pos]
		if c < 0x20 {
			return "", false // unescaped
		}
		switch c {
		case '"':
			return string(out), true
		case '\\':
			pos++
			if pos >= len(p) {
				return "", false
			}
			switch p[pos] {
			case '"', '\\', '/':
				out = append(out, p[pos])
				pos++
			case 'b':
				out = append(out, '\b')
				pos++
			case 'f':
				out = append(out, '\f')
				pos++
			case 'n':
				out = append(out, '\n')
				pos++
			case 'r':
				out = append(out, '\r')
				pos++
			case 't':
				out = append(out, '\t')
				pos++
			case 'u':
				pos++
				u, next, ok := readHex(p, pos)
				if !ok {
					return "", false
				}
				pos = next
				if u >= 0xd800 && u <= 0xdbff {
					if pos+1 >= len(p) || p[pos] != '\\' || p[pos+1] != 'u' {
						return "", false
					}
					pos += 2
					v, next, ok := readHex(p, pos)
					if !ok {
						return "", false
					}
					pos = next
					if v < 0xdc00 || v > 0xdfff {
						return "", false
					}
					u = 0x10000 + ((u - 0xd800) << 10) | (v - 0xdc00)
				}
				out = writeUTF8(u, out)
			default:
				return "", false
			}
		default:
			// validate UTF-8, leniently, like the reference parser
			c0 := p[pos]
			switch {
			case c0 < 128:
				out = append(out, c0)
				pos++
			case c0 < 224:
				if pos+1 >= len(p) || p[pos+1] < 128 || p[pos+1] >= 192 {
					return "", false
				}
				out = append(out, c0, p[pos+1])
				pos += 2
			case c0 < 240:
				if pos+2 >= len(p) ||
					p[pos+1] < 128 || p[pos+1] >= 192 ||
					p[pos+2] < 128 || p[pos+2] >= 192 {
					return "", false
				}
				out = append(out, c0, p[pos+1], p[pos+2])
				pos += 3
			case c0 < 248:
				if pos+3 >= len(p) ||
					p[pos+1] < 128 || p[pos+1] >= 192 ||
					p[pos+2] < 128 || p[pos+2] >= 192 ||
					p[pos+3] < 128 || p[pos+3] >= 192 {
					return "", false
				}
				out = append(out, c0, p[pos+1], p[pos+2], p[pos+3])
				pos += 4
			default:
				return "", false
			}
		}
	}
}

// scanStringTokens calls fn for every double-quoted token, including keys.
func scanStringTokens(src []byte, fn func(token string)) {
	for i := 0; i < len(src); i++ {
		if src[i] != '"' {
			continue
		}
		j := i + 1
		escaped := false
		for ; j < len(src); j++ {
			c := src[j]
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				j++
				break
			}
		}
		fn(string(src[i:j]))
		i = j - 1
	}
}

func TestDOMCorpusStringParsingParity(t *testing.T) {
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
		// Stage 1 validates UTF-8 before stage 2 decodes strings, so files
		// with invalid raw UTF-8 never reach the string callbacks.
		if !sj.ValidateUTF8(data) {
			continue
		}
		name := filepath.Base(path)
		scanStringTokens(data, func(token string) {
			checked++
			want, refOK := referenceParseString(token)
			el, err := p.Parse([]byte(token))
			if refOK {
				if err != nil {
					t.Errorf("%s: reference accepts %q but parser rejects it: %v", name, token, err)
					return
				}
				got, err := el.String()
				if err != nil || got != want {
					t.Errorf("%s: %q parsed to %q, %v; reference gives %q",
						name, token, got, err, want)
				}
				return
			}
			if err == nil {
				got, _ := el.String()
				t.Errorf("%s: parser accepts %q as %q but reference rejects it", name, token, got)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no strings checked")
	}
}
