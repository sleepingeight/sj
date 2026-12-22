package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj/dom"
)

func BenchmarkDOM(b *testing.B) {
	for _, ds := range allDatasets() {
		b.Run("Parse/"+ds.name, func(b *testing.B) {
			benchDOMParsePadded(b, ds.data)
		})
	}
	for _, name := range []string{"small", "records", "feed"} {
		data := datasetByName(name)
		b.Run("ParseCopy/"+name, func(b *testing.B) {
			benchDOMParseCopy(b, data)
		})
	}
	for _, ds := range allDatasets() {
		if ds.name == "small" {
			continue
		}
		ds := ds
		b.Run("Walk/"+ds.name, func(b *testing.B) {
			benchDOMWalk(b, ds.data)
		})
	}
	for _, name := range []string{"records", "feed"} {
		data := datasetByName(name)
		b.Run("Serialize/"+name, func(b *testing.B) {
			benchDOMSerialize(b, data)
		})
		b.Run("ParseSerialize/"+name, func(b *testing.B) {
			benchDOMParseSerialize(b, data)
		})
	}
	b.Run("RandomAccess/records", func(b *testing.B) {
		benchDOMRandomAccessRecords(b, datasetByName("records"))
	})
	b.Run("FieldAccess/feed", func(b *testing.B) {
		benchDOMFieldAccessFeed(b, datasetByName("feed"))
	})
}

func benchDOMParsePadded(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := p.ParsePadded(padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		el, err := p.ParsePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}

func benchDOMParseCopy(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := p.Parse(data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		el, err := p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}

func domWalkElement(el dom.Element, sum *uint64) error {
	switch el.Type() {
	case dom.TypeArray:
		arr, err := el.Array()
		if err != nil {
			return err
		}
		it := arr.Iterator()
		if arr.IsFlat() {
			for it.Valid() {
				if err := domWalkElement(it.Current(), sum); err != nil {
					return err
				}
				it = it.AdvanceFlat()
			}
			return nil
		}
		for it.Valid() {
			if err := domWalkElement(it.Current(), sum); err != nil {
				return err
			}
			it = it.Advance()
		}
		return nil
	case dom.TypeObject:
		obj, err := el.Object()
		if err != nil {
			return err
		}
		var walkErr error
		obj.Range(func(key string, val dom.Element) bool {
			*sum += uint64(len(key))
			if err := domWalkElement(val, sum); err != nil {
				walkErr = err
				return false
			}
			return true
		})
		return walkErr
	case dom.TypeNumber:
		v, err := el.Float64()
		if err != nil {
			return err
		}
		*sum += uint64(v)
		return nil
	case dom.TypeString:
		v, err := el.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
		if len(v) > 0 {
			*sum += uint64(v[0])
		}
		return nil
	case dom.TypeBool:
		v, err := el.Bool()
		if err != nil {
			return err
		}
		if v {
			*sum++
		}
		return nil
	case dom.TypeNull:
		*sum++
		return nil
	case dom.TypeBigInt:
		v, err := el.BigInt()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
		return nil
	}
	return nil
}

func benchDOMWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p dom.Parser
	p.Allocate(len(data), 0)
	if _, err := p.ParsePadded(padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink uint64
	for i := 0; i < b.N; i++ {
		el, err := p.ParsePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		var sum uint64
		if err := domWalkElement(el, &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	sinkUint64 = sink
}

func benchDOMSerialize(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	root, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	out, err := root.MarshalJSON()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(out)))
	b.ResetTimer()
	var sink []byte
	for i := 0; i < b.N; i++ {
		out, err := root.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	sinkBytes = sink
}

func benchDOMParseSerialize(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p dom.Parser
	p.Allocate(len(data), 0)
	root, err := p.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := root.MarshalJSON(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink []byte
	for i := 0; i < b.N; i++ {
		root, err := p.ParsePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		out, err := root.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	sinkBytes = sink
}

func benchDOMRandomAccessRecords(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	root, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		b.Fatal(err)
	}
	if arr.Len() == 0 {
		b.Fatal("empty records array")
	}
	if _, err := arr.At(0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		el, err := arr.At(i % arr.Len())
		if err != nil {
			b.Fatal(err)
		}
		obj, err := el.Object()
		if err != nil {
			b.Fatal(err)
		}
		idEl, err := obj.Get("id")
		if err != nil {
			b.Fatal(err)
		}
		id, err := idEl.Uint64()
		if err != nil {
			b.Fatal(err)
		}
		nameEl, err := obj.Get("name")
		if err != nil {
			b.Fatal(err)
		}
		name, err := nameEl.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		sum += id + uint64(len(name))
	}
	sinkUint64 = sum
}

func benchDOMFieldAccessFeed(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	root, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	statusesEl, err := root.Get("statuses")
	if err != nil {
		b.Fatal(err)
	}
	statuses, err := statusesEl.Array()
	if err != nil {
		b.Fatal(err)
	}
	if statuses.Len() == 0 {
		b.Fatal("empty statuses array")
	}
	if _, err := statuses.At(0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		el, err := statuses.At(i % statuses.Len())
		if err != nil {
			b.Fatal(err)
		}
		obj, err := el.Object()
		if err != nil {
			b.Fatal(err)
		}
		textEl, err := obj.Get("text")
		if err != nil {
			b.Fatal(err)
		}
		text, err := textEl.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		userEl, err := obj.Get("user")
		if err != nil {
			b.Fatal(err)
		}
		user, err := userEl.Object()
		if err != nil {
			b.Fatal(err)
		}
		screenEl, err := user.Get("screen_name")
		if err != nil {
			b.Fatal(err)
		}
		screen, err := screenEl.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		sum += uint64(len(text)) + uint64(len(screen))
	}
	sinkUint64 = sum
}
