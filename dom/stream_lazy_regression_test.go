package dom_test

import (
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

func TestLazyWhitespaceTrailingClosers(t *testing.T) {
	doc := `{"a":1} `
	for _, closer := range []string{"]", "}", "] ]"} {
		input := []byte(strings.Repeat(doc, 536) + closer)
		var p dom.Parser
		stream := p.ParseMany(input)
		count := 0
		for {
			el, err := stream.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("closer %q doc %d: %v", closer, count, err)
			}
			raw, err := el.MarshalJSON()
			if err != nil || string(raw) != `{"a":1}` {
				t.Fatalf("closer %q doc %d=%q, %v", closer, count, raw, err)
			}
			count++
		}
		var ref dom.Parser
		refStream := ref.ParseMany(append([]byte("\xef\xbb\xbf"), input...))
		refCount := 0
		for {
			if _, err := refStream.Next(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("reference closer %q: %v", closer, err)
			}
			refCount++
		}
		if count != refCount {
			t.Fatalf("closer %q count=%d, reference=%d", closer, count, refCount)
		}
		if stream.TruncatedBytes() != refStream.TruncatedBytes() {
			t.Fatalf("closer %q truncated=%d, reference=%d",
				closer, stream.TruncatedBytes(), refStream.TruncatedBytes())
		}
	}
}
