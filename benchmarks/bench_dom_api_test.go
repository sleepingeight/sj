package benchmarks

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// Port of benchmark/bench_dom_api.cpp.

func BenchmarkRecoverOneString(b *testing.B) {
	const text = `"one string"`
	padded := sj.Pad(text)
	var parser dom.Parser
	parser.Allocate(len(text), 0)
	doc, err := parser.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		v, err := doc.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkBytes = v
	}
}

func BenchmarkSerializeBigStringToString(b *testing.B) {
	content := make([]byte, 0, 100002)
	content = append(content, '"')
	for i := range 100000 {
		content = append(content, byte('0'+i%10))
	}
	content = append(content, '"')
	padded := sj.NewPaddedString(content)
	var parser dom.Parser
	doc, err := parser.ParsePadded([]byte(padded))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		serial, err := doc.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkBytes = serial
	}
}

func coreBenchNumbersScanSizeFlat(a dom.Array) ([]float64, int, error) {
	container := make([]float64, a.Len())
	it := a.Iterator()
	pos := 0
	for pos = range container {
		container[pos] = it.Current().MustFloat64()
		it = it.AdvanceFlat()
	}
	if it.Valid() {
		return nil, pos, fmt.Errorf("bad count: got %d, want %d", pos, len(container))
	}
	return container, len(container), nil
}

func coreBenchNumbersScanSizeGeneral(a dom.Array) ([]float64, int, error) {
	container := make([]float64, a.Len())
	it := a.Iterator()
	pos := 0
	for pos = range container {
		container[pos] = it.Current().MustFloat64()
		it = it.Advance()
	}
	if it.Valid() {
		return nil, pos, fmt.Errorf("bad count: got %d, want %d", pos, len(container))
	}
	return container, len(container), nil
}

func coreBenchNumbersScanSize(a dom.Array) ([]float64, int, error) {
	if a.IsFlat() {
		return coreBenchNumbersScanSizeFlat(a)
	}
	return coreBenchNumbersScanSizeGeneral(a)
}

func coreBenchNumbersScanSizeTypeFlat(a dom.Array) ([]float64, int, error) {
	container := make([]float64, a.Len())
	it := a.Iterator()
	pos := 0
	for pos = range container {
		e := it.Current()
		if e.Type() != dom.TypeNumber {
			return nil, pos, errors.New("found a node that is not a number")
		}
		container[pos] = e.MustFloat64()
		it = it.AdvanceFlat()
	}
	if it.Valid() {
		return nil, pos, fmt.Errorf("bad count: got %d, want %d", pos, len(container))
	}
	return container, len(container), nil
}

func coreBenchNumbersScanSizeTypeGeneral(a dom.Array) ([]float64, int, error) {
	container := make([]float64, a.Len())
	it := a.Iterator()
	pos := 0
	for pos = range container {
		e := it.Current()
		if e.Type() != dom.TypeNumber {
			return nil, pos, errors.New("found a node that is not a number")
		}
		container[pos] = e.MustFloat64()
		it = it.Advance()
	}
	if it.Valid() {
		return nil, pos, fmt.Errorf("bad count: got %d, want %d", pos, len(container))
	}
	return container, len(container), nil
}

func coreBenchNumbersScanSizeType(a dom.Array) ([]float64, int, error) {
	if a.IsFlat() {
		return coreBenchNumbersScanSizeTypeFlat(a)
	}
	return coreBenchNumbersScanSizeTypeGeneral(a)
}

func coreBenchNumbersScanAppendFlat(a dom.Array) ([]float64, int, error) {
	var container []float64
	pos := 0
	for it := a.Iterator(); it.Valid(); it = it.AdvanceFlat() {
		container = append(container, it.Current().MustFloat64())
		pos++
	}
	return container, pos, nil
}

func coreBenchNumbersScanAppendGeneral(a dom.Array) ([]float64, int, error) {
	var container []float64
	pos := 0
	for it := a.Iterator(); it.Valid(); it = it.Advance() {
		container = append(container, it.Current().MustFloat64())
		pos++
	}
	return container, pos, nil
}

func coreBenchNumbersScanAppend(a dom.Array) ([]float64, int, error) {
	if a.IsFlat() {
		return coreBenchNumbersScanAppendFlat(a)
	}
	return coreBenchNumbersScanAppendGeneral(a)
}

func coreBenchNumbersScanAppendTypeFlat(a dom.Array) ([]float64, int, error) {
	var container []float64
	pos := 0
	for it := a.Iterator(); it.Valid(); it = it.AdvanceFlat() {
		e := it.Current()
		if e.Type() != dom.TypeNumber {
			return nil, pos, errors.New("found a node that is not a number")
		}
		container = append(container, e.MustFloat64())
		pos++
	}
	return container, pos, nil
}

func coreBenchNumbersScanAppendTypeGeneral(a dom.Array) ([]float64, int, error) {
	var container []float64
	pos := 0
	for it := a.Iterator(); it.Valid(); it = it.Advance() {
		e := it.Current()
		if e.Type() != dom.TypeNumber {
			return nil, pos, errors.New("found a node that is not a number")
		}
		container = append(container, e.MustFloat64())
		pos++
	}
	return container, pos, nil
}

func coreBenchNumbersScanAppendType(a dom.Array) ([]float64, int, error) {
	if a.IsFlat() {
		return coreBenchNumbersScanAppendTypeFlat(a)
	}
	return coreBenchNumbersScanAppendTypeGeneral(a)
}

func coreBenchScanNumbers(a dom.Array, sizePrealloc, checkType bool) ([]float64, int, error) {
	if sizePrealloc {
		if checkType {
			return coreBenchNumbersScanSizeType(a)
		}
		return coreBenchNumbersScanSize(a)
	}
	if checkType {
		return coreBenchNumbersScanAppendType(a)
	}
	return coreBenchNumbersScanAppend(a)
}

func coreBenchRunNumbersScan(b *testing.B, path string, sizePrealloc, checkType, loadEach bool) {
	b.Helper()
	var parser dom.Parser
	var arr dom.Array
	if !loadEach {
		ps, err := sj.LoadPaddedString(path)
		if err != nil {
			b.Fatal(err)
		}
		root, err := parser.ParsePadded([]byte(ps))
		if err != nil {
			b.Fatal(err)
		}
		arr, err = root.Array()
		if err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		a := arr
		if loadEach {
			root, err := parser.Load(path)
			if err != nil {
				b.Fatal(err)
			}
			a, err = root.Array()
			if err != nil {
				b.Fatal(err)
			}
		}
		container, pos, scanErr := coreBenchScanNumbers(a, sizePrealloc, checkType)
		if scanErr != nil {
			b.Fatal(scanErr)
		}
		if sizePrealloc && pos != len(container) {
			b.Fatalf("bad count: got %d, want %d", pos, len(container))
		}
		coreBenchSinkFloats = container
	}
}

func BenchmarkNumbersScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), false, false, false)
}

func BenchmarkNumbersSizeScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), true, false, false)
}

func BenchmarkNumbersTypeScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), false, true, false)
}

func BenchmarkNumbersTypeSizeScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), true, true, false)
}

func BenchmarkNumbersLoadScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), false, false, true)
}

func BenchmarkNumbersLoadSizeScan(b *testing.B) {
	coreBenchRunNumbersScan(b, fixturePath(b, "numbers.json"), true, false, true)
}

func BenchmarkErrorCodeTwitterCount(b *testing.B) {
	path := fixturePath(b, "twitter.json")
	var parser dom.Parser
	doc, err := parser.Load(path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		meta, err := doc.Get("search_metadata")
		if err != nil {
			b.Fatal(err)
		}
		countEl, err := meta.Get("count")
		if err != nil {
			b.Fatal(err)
		}
		value, err := countEl.Uint64()
		if err != nil {
			b.Fatal(err)
		}
		if value != 100 {
			b.Fatalf("count=%d, want 100", value)
		}
	}
}

func BenchmarkErrorCodeTwitterDefaultProfile(b *testing.B) {
	path := fixturePath(b, "twitter.json")
	var parser dom.Parser
	doc, err := parser.Load(path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		defaultUsers := make(map[string]struct{})
		statusesEl, err := doc.Get("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesEl.Array()
		if err != nil {
			b.Fatal(err)
		}
		var walkErr error
		statuses.Range(func(_ int, tweet dom.Element) bool {
			userEl, err := tweet.Get("user")
			if err != nil {
				walkErr = err
				return false
			}
			user, err := userEl.Object()
			if err != nil {
				walkErr = err
				return false
			}
			defaultEl, err := user.Get("default_profile")
			if err != nil {
				walkErr = err
				return false
			}
			defaultProfile, err := defaultEl.Bool()
			if err != nil {
				walkErr = err
				return false
			}
			if defaultProfile {
				screenEl, err := user.Get("screen_name")
				if err != nil {
					walkErr = err
					return false
				}
				screenName, err := screenEl.String()
				if err != nil {
					walkErr = err
					return false
				}
				defaultUsers[screenName] = struct{}{}
			}
			return true
		})
		if walkErr != nil {
			b.Fatal(walkErr)
		}
		if len(defaultUsers) != 86 {
			b.Fatalf("default users=%d, want 86", len(defaultUsers))
		}
	}
}

func BenchmarkErrorCodeTwitterImageSizes(b *testing.B) {
	path := fixturePath(b, "twitter.json")
	var parser dom.Parser
	doc, err := parser.Load(path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		imageSizes := make(map[[2]uint64]struct{})
		statusesEl, err := doc.Get("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesEl.Array()
		if err != nil {
			b.Fatal(err)
		}
		var walkErr error
		statuses.Range(func(_ int, tweet dom.Element) bool {
			entitiesEl, err := tweet.Get("entities")
			if err != nil {
				return true
			}
			mediaEl, err := entitiesEl.Get("media")
			if err != nil {
				return true
			}
			media, err := mediaEl.Array()
			if err != nil {
				return true
			}
			media.Range(func(_ int, image dom.Element) bool {
				sizesEl, err := image.Get("sizes")
				if err != nil {
					walkErr = err
					return false
				}
				sizes, err := sizesEl.Object()
				if err != nil {
					walkErr = err
					return false
				}
				sizes.Range(func(_ string, size dom.Element) bool {
					wEl, err := size.Get("w")
					if err != nil {
						walkErr = err
						return false
					}
					width, err := wEl.Uint64()
					if err != nil {
						walkErr = err
						return false
					}
					hEl, err := size.Get("h")
					if err != nil {
						walkErr = err
						return false
					}
					height, err := hEl.Uint64()
					if err != nil {
						walkErr = err
						return false
					}
					imageSizes[[2]uint64{width, height}] = struct{}{}
					return true
				})
				return walkErr == nil
			})
			return walkErr == nil
		})
		if walkErr != nil {
			b.Fatal(walkErr)
		}
		if len(imageSizes) != 15 {
			b.Fatalf("image sizes=%d, want 15", len(imageSizes))
		}
	}
}

func BenchmarkParseSurrogatePairs(b *testing.B) {
	const surrogatePair = `\uD834\uDD1E`
	data := `"` + surrogatePair + surrogatePair + surrogatePair + surrogatePair +
		surrogatePair + surrogatePair + surrogatePair + surrogatePair +
		surrogatePair + surrogatePair + `"`
	padded := sj.Pad(data)
	var parser dom.Parser
	parser.Allocate(len(data), 0)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		doc, err := parser.ParsePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkElement = doc
	}
}

// C++ bench_dom_api.cpp: serialize_twitter and serialize_twitter_to_string
// both serialize the parsed Twitter DOM via simdjson::minify / to_string.
func serializeBenchTwitter(b *testing.B) {
	b.Helper()
	padded := sj.Pad(string(loadTwitter(b)))
	var p dom.Parser
	el, err := p.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := el.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkBytes = out
	}
}

func BenchmarkSerializeTwitter(b *testing.B) {
	serializeBenchTwitter(b)
}

func BenchmarkSerializeTwitterToString(b *testing.B) {
	serializeBenchTwitter(b)
}
