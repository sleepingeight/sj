//go:build oldport

// Package oldportbench compares sj with the old simdjson-go module.
// It lives behind the oldport build tag and is copied into a temporary
// module by benchmarks/run-oldport.sh, so the root module stays dependency free.
package oldportbench

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"

	old "github.com/simdjson/simdjson-go/simdjson"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/benchmarks/workload"
	"github.com/sleepingeight/sj/builder"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/fractured"
	"github.com/sleepingeight/sj/ondemand"
)

var (
	opSinkAny    any
	opSinkBytes  []byte
	opSinkString string
	opSinkUint64 uint64
	opSinkDOM    dom.Element
	opSinkOldDOM old.Element
	opSinkOD     *ondemand.Document
	opSinkOldOD  *old.Document
	opSinkError  error
	opSinkBool   bool
)

type opDataset struct {
	name string
	data []byte
}

func opDatasets() []opDataset {
	ints, _ := workload.Ints()
	floats, _ := workload.Floats()
	strs, _ := workload.Strings()
	escaped, _ := workload.Escaped()
	records, _ := workload.Records()
	feed, _ := workload.FeedJSON()
	return []opDataset{
		{name: "small", data: workload.Small()},
		{name: "ints", data: ints},
		{name: "floats", data: floats},
		{name: "strings", data: strs},
		{name: "escaped", data: escaped},
		{name: "records", data: records},
		{name: "feed", data: feed},
		{name: "nested", data: workload.Nested()},
	}
}

func opDatasetByName(name string) []byte {
	for _, ds := range opDatasets() {
		if ds.name == name {
			return ds.data
		}
	}
	panic("unknown dataset: " + name)
}

func opBenchDOMCurrentParse(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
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
		opSinkDOM = el
	}
}

func opBenchDOMOldParse(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.DOMParser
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
		opSinkOldDOM = el
	}
}

func opBenchDOMCurrentParseCopy(b *testing.B, data []byte) {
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
		opSinkDOM = el
	}
}

func opBenchDOMOldParseCopy(b *testing.B, data []byte) {
	b.Helper()
	var p old.DOMParser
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
		opSinkOldDOM = el
	}
}

func opCurrentDOMWalk(el dom.Element, sum *uint64) error {
	switch el.Type() {
	case dom.TypeArray:
		arr, err := el.Array()
		if err != nil {
			return err
		}
		it := arr.Iterator()
		if arr.IsFlat() {
			for it.Valid() {
				if err := opCurrentDOMWalk(it.Current(), sum); err != nil {
					return err
				}
				it = it.AdvanceFlat()
			}
			return nil
		}
		for it.Valid() {
			if err := opCurrentDOMWalk(it.Current(), sum); err != nil {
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
			if err := opCurrentDOMWalk(val, sum); err != nil {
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
	case dom.TypeString:
		v, err := el.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
		if len(v) > 0 {
			*sum += uint64(v[0])
		}
	case dom.TypeBool:
		v, err := el.Bool()
		if err != nil {
			return err
		}
		if v {
			*sum++
		}
	case dom.TypeNull:
		*sum++
	case dom.TypeBigInt:
		v, err := el.BigInt()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
	}
	return nil
}

func opOldDOMWalk(el old.Element, sum *uint64) error {
	switch el.Type() {
	case old.TypeArray:
		arr, err := el.Array()
		if err != nil {
			return err
		}
		it := arr.Iterator()
		if arr.IsFlat() {
			for it.Valid() {
				if err := opOldDOMWalk(it.Current(), sum); err != nil {
					return err
				}
				it = it.AdvanceFlat()
			}
			return nil
		}
		for it.Valid() {
			if err := opOldDOMWalk(it.Current(), sum); err != nil {
				return err
			}
			it = it.Advance()
		}
		return nil
	case old.TypeObject:
		obj, err := el.Object()
		if err != nil {
			return err
		}
		var walkErr error
		obj.Range(func(key string, val old.Element) bool {
			*sum += uint64(len(key))
			if err := opOldDOMWalk(val, sum); err != nil {
				walkErr = err
				return false
			}
			return true
		})
		return walkErr
	case old.TypeNumber:
		v, err := el.Float64()
		if err != nil {
			return err
		}
		*sum += uint64(v)
	case old.TypeString:
		v, err := el.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
		if len(v) > 0 {
			*sum += uint64(v[0])
		}
	case old.TypeBool:
		v, err := el.Bool()
		if err != nil {
			return err
		}
		if v {
			*sum++
		}
	case old.TypeNull:
		*sum++
	case old.TypeBigInt:
		v, err := el.BigInt()
		if err != nil {
			return err
		}
		*sum += uint64(len(v))
	}
	return nil
}

func opBenchDOMCurrentWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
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
		if err := opCurrentDOMWalk(el, &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	opSinkUint64 = sink
}

func opBenchDOMOldWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.DOMParser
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
		if err := opOldDOMWalk(el, &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	opSinkUint64 = sink
}

func opBenchDOMCurrentSerialize(b *testing.B, data []byte) {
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
	opSinkBytes = sink
}

func opBenchDOMOldSerialize(b *testing.B, data []byte) {
	b.Helper()
	var p old.DOMParser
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
	opSinkBytes = sink
}

func opBenchDOMCurrentFieldAccess(b *testing.B, data []byte) {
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
	opSinkUint64 = sum
}

func opBenchDOMOldFieldAccess(b *testing.B, data []byte) {
	b.Helper()
	var p old.DOMParser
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
	opSinkUint64 = sum
}

func BenchmarkDOMCompare(b *testing.B) {
	datasets := opDatasets()
	b.Run("Parse", func(b *testing.B) {
		for _, ds := range datasets {
			ds := ds
			b.Run("Current/"+ds.name, func(b *testing.B) {
				opBenchDOMCurrentParse(b, ds.data)
			})
			b.Run("Old/"+ds.name, func(b *testing.B) {
				opBenchDOMOldParse(b, ds.data)
			})
		}
	})
	b.Run("ParseCopy", func(b *testing.B) {
		for _, name := range []string{"small", "records", "feed"} {
			name := name
			data := opDatasetByName(name)
			b.Run("Current/"+name, func(b *testing.B) {
				opBenchDOMCurrentParseCopy(b, data)
			})
			b.Run("Old/"+name, func(b *testing.B) {
				opBenchDOMOldParseCopy(b, data)
			})
		}
	})
	b.Run("Walk", func(b *testing.B) {
		for _, name := range []string{"ints", "records", "feed", "nested", "escaped"} {
			name := name
			data := opDatasetByName(name)
			b.Run("Current/"+name, func(b *testing.B) {
				opBenchDOMCurrentWalk(b, data)
			})
			b.Run("Old/"+name, func(b *testing.B) {
				opBenchDOMOldWalk(b, data)
			})
		}
	})
	b.Run("Serialize", func(b *testing.B) {
		for _, name := range []string{"records", "feed"} {
			name := name
			data := opDatasetByName(name)
			b.Run("Current/"+name, func(b *testing.B) {
				opBenchDOMCurrentSerialize(b, data)
			})
			b.Run("Old/"+name, func(b *testing.B) {
				opBenchDOMOldSerialize(b, data)
			})
		}
	})
	b.Run("FieldAccess/feed", func(b *testing.B) {
		data := opDatasetByName("feed")
		b.Run("Current", func(b *testing.B) {
			opBenchDOMCurrentFieldAccess(b, data)
		})
		b.Run("Old", func(b *testing.B) {
			opBenchDOMOldFieldAccess(b, data)
		})
	})
}

func opBenchODCurrentIterate(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := p.IteratePadded(padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		opSinkOD = doc
	}
}

func opBenchODOldIterate(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.Parser
	p.Allocate(len(data), 0)
	if _, err := p.IteratePadded(padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		opSinkOldOD = doc
	}
}

func opBenchODCurrentValidate(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		err = doc.Validate()
		opSinkError = err
		if err != nil {
			b.Fatal(err)
		}
	}
}

func opBenchODOldValidate(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		err = doc.Validate()
		opSinkError = err
		if err != nil {
			b.Fatal(err)
		}
	}
}

func opCurrentODWalk(v ondemand.Value, sum *uint64) error {
	typ, err := v.Type()
	if err != nil {
		return err
	}
	switch typ {
	case ondemand.TypeArray:
		arr, err := v.Array()
		if err != nil {
			return err
		}
		for {
			child, ok, err := arr.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			if err := opCurrentODWalk(child, sum); err != nil {
				return err
			}
		}
	case ondemand.TypeObject:
		obj, err := v.Object()
		if err != nil {
			return err
		}
		for {
			field, ok, err := obj.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			key, err := field.UnescapedKeyBytes()
			if err != nil {
				return err
			}
			*sum += uint64(len(key))
			if err := opCurrentODWalk(field.Val, sum); err != nil {
				return err
			}
		}
	case ondemand.TypeNumber:
		num, err := v.Number()
		if err != nil {
			return err
		}
		*sum += uint64(num.Float64())
	case ondemand.TypeString:
		s, err := v.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(s))
	case ondemand.TypeBool:
		b, err := v.Bool()
		if err != nil {
			return err
		}
		if b {
			*sum++
		}
	case ondemand.TypeNull:
		*sum++
	case ondemand.TypeBigInt:
		*sum++
	}
	return nil
}

func opOldODWalk(v old.Value, sum *uint64) error {
	typ, err := v.Type()
	if err != nil {
		return err
	}
	switch typ {
	case old.TypeArray:
		arr, err := v.Array()
		if err != nil {
			return err
		}
		for {
			child, ok, err := arr.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			if err := opOldODWalk(child, sum); err != nil {
				return err
			}
		}
	case old.TypeObject:
		obj, err := v.Object()
		if err != nil {
			return err
		}
		for {
			field, ok, err := obj.Next()
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			key, err := field.UnescapedKeyBytes()
			if err != nil {
				return err
			}
			*sum += uint64(len(key))
			if err := opOldODWalk(field.Val, sum); err != nil {
				return err
			}
		}
	case old.TypeNumber:
		num, err := v.Number()
		if err != nil {
			return err
		}
		*sum += uint64(num.Float64())
	case old.TypeString:
		s, err := v.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(s))
	case old.TypeBool:
		b, err := v.Bool()
		if err != nil {
			return err
		}
		if b {
			*sum++
		}
	case old.TypeNull:
		*sum++
	case old.TypeBigInt:
		*sum++
	}
	return nil
}

func opBenchODCurrentWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	var warm uint64
	if err := opCurrentODWalk(doc.Root(), &warm); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink uint64
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		var sum uint64
		if err := opCurrentODWalk(doc.Root(), &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	opSinkUint64 = sink
}

func opBenchODOldWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	var warm uint64
	if err := opOldODWalk(doc.Root(), &warm); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink uint64
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		var sum uint64
		if err := opOldODWalk(doc.Root(), &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	opSinkUint64 = sink
}

func opConsumeCurrentODFeed(p *ondemand.Parser, padded []byte) (uint64, error) {
	doc, err := p.IteratePadded(padded)
	if err != nil {
		return 0, err
	}
	statusesVal, err := doc.FindField("statuses")
	if err != nil {
		return 0, err
	}
	statuses, err := statusesVal.Array()
	if err != nil {
		return 0, err
	}
	statusVal, ok, err := statuses.Next()
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	status, err := statusVal.Object()
	if err != nil {
		return 0, err
	}
	textVal, err := status.FindField("text")
	if err != nil {
		return 0, err
	}
	text, err := textVal.StringBytes()
	if err != nil {
		return 0, err
	}
	userVal, err := status.FindField("user")
	if err != nil {
		return 0, err
	}
	user, err := userVal.Object()
	if err != nil {
		return 0, err
	}
	screenVal, err := user.FindField("screen_name")
	if err != nil {
		return 0, err
	}
	screen, err := screenVal.StringBytes()
	if err != nil {
		return 0, err
	}
	return uint64(len(text)) + uint64(len(screen)), nil
}

func opConsumeOldODFeed(p *old.Parser, padded []byte) (uint64, error) {
	doc, err := p.IteratePadded(padded)
	if err != nil {
		return 0, err
	}
	statusesVal, err := doc.FindField("statuses")
	if err != nil {
		return 0, err
	}
	statuses, err := statusesVal.Array()
	if err != nil {
		return 0, err
	}
	statusVal, ok, err := statuses.Next()
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	status, err := statusVal.Object()
	if err != nil {
		return 0, err
	}
	textVal, err := status.FindField("text")
	if err != nil {
		return 0, err
	}
	text, err := textVal.StringBytes()
	if err != nil {
		return 0, err
	}
	userVal, err := status.FindField("user")
	if err != nil {
		return 0, err
	}
	user, err := userVal.Object()
	if err != nil {
		return 0, err
	}
	screenVal, err := user.FindField("screen_name")
	if err != nil {
		return 0, err
	}
	screen, err := screenVal.StringBytes()
	if err != nil {
		return 0, err
	}
	return uint64(len(text)) + uint64(len(screen)), nil
}

func opBenchODCurrentFieldAccess(b *testing.B, data []byte) {
	b.Helper()
	padded := sj.Pad(string(data))
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := opConsumeCurrentODFeed(&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := opConsumeCurrentODFeed(&p, padded)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	opSinkUint64 = sum
}

func opBenchODOldFieldAccess(b *testing.B, data []byte) {
	b.Helper()
	padded := old.Pad(string(data))
	var p old.Parser
	p.Allocate(len(data), 0)
	if _, err := opConsumeOldODFeed(&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := opConsumeOldODFeed(&p, padded)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	opSinkUint64 = sum
}

func BenchmarkOnDemandCompare(b *testing.B) {
	datasets := opDatasets()
	b.Run("Iterate", func(b *testing.B) {
		for _, ds := range datasets {
			ds := ds
			b.Run("Current/"+ds.name, func(b *testing.B) {
				opBenchODCurrentIterate(b, ds.data)
			})
			b.Run("Old/"+ds.name, func(b *testing.B) {
				opBenchODOldIterate(b, ds.data)
			})
		}
	})
	b.Run("Validate", func(b *testing.B) {
		for _, ds := range datasets {
			ds := ds
			b.Run("Current/"+ds.name, func(b *testing.B) {
				opBenchODCurrentValidate(b, ds.data)
			})
			b.Run("Old/"+ds.name, func(b *testing.B) {
				opBenchODOldValidate(b, ds.data)
			})
		}
	})
	b.Run("Walk", func(b *testing.B) {
		for _, name := range []string{"records", "feed", "nested", "escaped"} {
			name := name
			data := opDatasetByName(name)
			b.Run("Current/"+name, func(b *testing.B) {
				opBenchODCurrentWalk(b, data)
			})
			b.Run("Old/"+name, func(b *testing.B) {
				opBenchODOldWalk(b, data)
			})
		}
	})
	b.Run("FieldAccess/feed", func(b *testing.B) {
		data := opDatasetByName("feed")
		b.Run("Current", func(b *testing.B) {
			opBenchODCurrentFieldAccess(b, data)
		})
		b.Run("Old", func(b *testing.B) {
			opBenchODOldFieldAccess(b, data)
		})
	})
}

func opBenchFromCurrent[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		v, err := ondemand.From[T](data)
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	opSinkAny = sink
}

func opBenchFromOld[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		v, err := old.From[T](data)
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	opSinkAny = sink
}

func opBenchUnmarshalCurrent[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		var out T
		if err := ondemand.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	opSinkAny = sink
}

func opBenchUnmarshalOld[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		var out T
		if err := old.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	opSinkAny = sink
}

func opBenchStdUnmarshal[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		var out T
		if err := json.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	opSinkAny = sink
}

func BenchmarkTypedCompare(b *testing.B) {
	ints, _ := workload.Ints()
	floats, _ := workload.Floats()
	strs, _ := workload.Strings()
	records, _ := workload.Records()
	feed, _ := workload.FeedJSON()
	b.Run("From", func(b *testing.B) {
		b.Run("Current/ints", func(b *testing.B) {
			opBenchFromCurrent[[]int64](b, ints)
		})
		b.Run("Old/ints", func(b *testing.B) { opBenchFromOld[[]int64](b, ints) })
		b.Run("EncodingJSON/ints", func(b *testing.B) {
			opBenchStdUnmarshal[[]int64](b, ints)
		})
		b.Run("Current/floats", func(b *testing.B) {
			opBenchFromCurrent[[]float64](b, floats)
		})
		b.Run("Old/floats", func(b *testing.B) { opBenchFromOld[[]float64](b, floats) })
		b.Run("EncodingJSON/floats", func(b *testing.B) {
			opBenchStdUnmarshal[[]float64](b, floats)
		})
		b.Run("Current/strings", func(b *testing.B) {
			opBenchFromCurrent[[]string](b, strs)
		})
		b.Run("Old/strings", func(b *testing.B) { opBenchFromOld[[]string](b, strs) })
		b.Run("EncodingJSON/strings", func(b *testing.B) {
			opBenchStdUnmarshal[[]string](b, strs)
		})
		b.Run("Current/records", func(b *testing.B) {
			opBenchFromCurrent[[]workload.Record](b, records)
		})
		b.Run("Old/records", func(b *testing.B) {
			opBenchFromOld[[]workload.Record](b, records)
		})
		b.Run("EncodingJSON/records", func(b *testing.B) {
			opBenchStdUnmarshal[[]workload.Record](b, records)
		})
		b.Run("Current/feed", func(b *testing.B) {
			opBenchFromCurrent[workload.Feed](b, feed)
		})
		b.Run("Old/feed", func(b *testing.B) {
			opBenchFromOld[workload.Feed](b, feed)
		})
		b.Run("EncodingJSON/feed", func(b *testing.B) {
			opBenchStdUnmarshal[workload.Feed](b, feed)
		})
	})
	b.Run("Unmarshal", func(b *testing.B) {
		b.Run("Current/ints", func(b *testing.B) {
			opBenchUnmarshalCurrent[[]int64](b, ints)
		})
		b.Run("Old/ints", func(b *testing.B) {
			opBenchUnmarshalOld[[]int64](b, ints)
		})
		b.Run("EncodingJSON/ints", func(b *testing.B) {
			opBenchStdUnmarshal[[]int64](b, ints)
		})
		b.Run("Current/floats", func(b *testing.B) {
			opBenchUnmarshalCurrent[[]float64](b, floats)
		})
		b.Run("Old/floats", func(b *testing.B) {
			opBenchUnmarshalOld[[]float64](b, floats)
		})
		b.Run("EncodingJSON/floats", func(b *testing.B) {
			opBenchStdUnmarshal[[]float64](b, floats)
		})
		b.Run("Current/strings", func(b *testing.B) {
			opBenchUnmarshalCurrent[[]string](b, strs)
		})
		b.Run("Old/strings", func(b *testing.B) {
			opBenchUnmarshalOld[[]string](b, strs)
		})
		b.Run("EncodingJSON/strings", func(b *testing.B) {
			opBenchStdUnmarshal[[]string](b, strs)
		})
		b.Run("Current/records", func(b *testing.B) {
			opBenchUnmarshalCurrent[[]workload.Record](b, records)
		})
		b.Run("Old/records", func(b *testing.B) {
			opBenchUnmarshalOld[[]workload.Record](b, records)
		})
		b.Run("EncodingJSON/records", func(b *testing.B) {
			opBenchStdUnmarshal[[]workload.Record](b, records)
		})
		b.Run("Current/feed", func(b *testing.B) {
			opBenchUnmarshalCurrent[workload.Feed](b, feed)
		})
		b.Run("Old/feed", func(b *testing.B) {
			opBenchUnmarshalOld[workload.Feed](b, feed)
		})
		b.Run("EncodingJSON/feed", func(b *testing.B) {
			opBenchStdUnmarshal[workload.Feed](b, feed)
		})
	})
}

func opBuildCurrentRecords(bld *builder.Builder, records []workload.Record) ([]byte, error) {
	bld.Reset()
	bld.StartArray()
	for i := range records {
		rec := &records[i]
		bld.StartObject()
		bld.Key("id").AppendInt64(rec.ID)
		bld.Key("name").AppendString(rec.Name)
		bld.Key("score").AppendFloat64(rec.Score)
		bld.Key("active").AppendBool(rec.Active)
		bld.Key("tags").AppendStrings(rec.Tags)
		bld.Key("group").AppendString(rec.Group)
		bld.EndObject()
	}
	bld.EndArray()
	return bld.Bytes()
}

func opBuildOldRecords(bld *old.Builder, records []workload.Record) ([]byte, error) {
	bld.Reset()
	bld.StartArray()
	for i := range records {
		rec := &records[i]
		bld.StartObject()
		bld.Key("id").AppendInt64(rec.ID)
		bld.Key("name").AppendString(rec.Name)
		bld.Key("score").AppendFloat64(rec.Score)
		bld.Key("active").AppendBool(rec.Active)
		bld.Key("tags").AppendStrings(rec.Tags)
		bld.Key("group").AppendString(rec.Group)
		bld.EndObject()
	}
	bld.EndArray()
	return bld.Bytes()
}

func BenchmarkBuilderCompare(b *testing.B) {
	_, records := workload.Records()
	out, err := json.Marshal(records)
	if err != nil {
		b.Fatal(err)
	}
	outLen := len(out)
	b.Run("Manual/Current", func(b *testing.B) {
		var bld builder.Builder
		warm, err := opBuildCurrentRecords(&bld, records)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(warm)))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := opBuildCurrentRecords(&bld, records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("Manual/Old", func(b *testing.B) {
		var bld old.Builder
		warm, err := opBuildOldRecords(&bld, records)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(warm)))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := opBuildOldRecords(&bld, records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("Marshal/Current", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.Marshal(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("Marshal/Old", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := old.Marshal(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("ToJSON/Current", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := builder.ToJSON(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("ToJSON/Old", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := old.ToJSON(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
	b.Run("EncodingJSON/Marshal", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(outLen))
		b.ResetTimer()
		var sink []byte
		for i := 0; i < b.N; i++ {
			out, err := json.Marshal(records)
			if err != nil {
				b.Fatal(err)
			}
			sink = out
		}
		opSinkBytes = sink
	})
}

func BenchmarkFracturedCompare(b *testing.B) {
	for _, name := range []string{"records", "feed"} {
		name := name
		data := opDatasetByName(name)
		input := string(data)
		out := fractured.JSONString(input)
		b.Run("JSONString/Current/"+name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(out)))
			b.ResetTimer()
			var sink string
			for i := 0; i < b.N; i++ {
				sink = fractured.JSONString(input)
			}
			opSinkString = sink
		})
		oldOut := old.FracturedJSONString(input)
		b.Run("JSONString/Old/"+name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(oldOut)))
			b.ResetTimer()
			var sink string
			for i := 0; i < b.N; i++ {
				sink = old.FracturedJSONString(input)
			}
			opSinkString = sink
		})
	}
}

func opConsumeCurrentDOMStream(p *dom.Parser, data []byte) (uint64, error) {
	stream := p.ParseManyWithFormat(data, dom.NewlineDelimited)
	var sum uint64
	for {
		el, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idEl, err := el.Get("id")
		if err != nil {
			return 0, err
		}
		id, err := idEl.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func opConsumeOldDOMStream(p *old.DOMParser, data []byte) (uint64, error) {
	stream := p.ParseManyWithFormat(data, old.NewlineDelimited)
	var sum uint64
	for {
		el, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idEl, err := el.Get("id")
		if err != nil {
			return 0, err
		}
		id, err := idEl.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func opConsumeCurrentODStream(p *ondemand.Parser, data []byte) (uint64, error) {
	stream := p.IterateManyWithFormat(data, ondemand.NewlineDelimited)
	var sum uint64
	for {
		doc, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idVal, err := doc.FindField("id")
		if err != nil {
			return 0, err
		}
		id, err := idVal.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func opConsumeOldODStream(p *old.Parser, data []byte) (uint64, error) {
	stream := p.IterateManyWithFormat(data, old.NewlineDelimited)
	var sum uint64
	for {
		doc, err := stream.Next()
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		idVal, err := doc.FindField("id")
		if err != nil {
			return 0, err
		}
		id, err := idVal.Uint64()
		if err != nil {
			return 0, err
		}
		sum += id
	}
}

func opConsumeStdStream(data []byte) (uint64, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var sum uint64
	for {
		var rec struct {
			ID int64 `json:"id"`
		}
		err := dec.Decode(&rec)
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return 0, err
		}
		sum += uint64(rec.ID)
	}
}

func BenchmarkStreamCompare(b *testing.B) {
	data, _ := workload.NDJSON()
	b.Run("DOM/Current", func(b *testing.B) {
		var p dom.Parser
		p.Allocate(len(data), 0)
		if _, err := opConsumeCurrentDOMStream(&p, data); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		b.ResetTimer()
		var sum uint64
		for i := 0; i < b.N; i++ {
			got, err := opConsumeCurrentDOMStream(&p, data)
			if err != nil {
				b.Fatal(err)
			}
			sum += got
		}
		opSinkUint64 = sum
	})
	b.Run("DOM/Old", func(b *testing.B) {
		var p old.DOMParser
		p.Allocate(len(data), 0)
		if _, err := opConsumeOldDOMStream(&p, data); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		b.ResetTimer()
		var sum uint64
		for i := 0; i < b.N; i++ {
			got, err := opConsumeOldDOMStream(&p, data)
			if err != nil {
				b.Fatal(err)
			}
			sum += got
		}
		opSinkUint64 = sum
	})
	b.Run("OnDemand/Current", func(b *testing.B) {
		var p ondemand.Parser
		p.Allocate(len(data), 0)
		if _, err := opConsumeCurrentODStream(&p, data); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		b.ResetTimer()
		var sum uint64
		for i := 0; i < b.N; i++ {
			got, err := opConsumeCurrentODStream(&p, data)
			if err != nil {
				b.Fatal(err)
			}
			sum += got
		}
		opSinkUint64 = sum
	})
	b.Run("OnDemand/Old", func(b *testing.B) {
		var p old.Parser
		p.Allocate(len(data), 0)
		if _, err := opConsumeOldODStream(&p, data); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		b.ResetTimer()
		var sum uint64
		for i := 0; i < b.N; i++ {
			got, err := opConsumeOldODStream(&p, data)
			if err != nil {
				b.Fatal(err)
			}
			sum += got
		}
		opSinkUint64 = sum
	})
	b.Run("EncodingJSON", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		b.ResetTimer()
		var sum uint64
		for i := 0; i < b.N; i++ {
			got, err := opConsumeStdStream(data)
			if err != nil {
				b.Fatal(err)
			}
			sum += got
		}
		opSinkUint64 = sum
	})
}

func opBenchMinifyCurrent(b *testing.B, data []byte) {
	b.Helper()
	dst := make([]byte, len(data))
	if _, err := sj.Minify(dst, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := sj.Minify(dst, data)
		if err != nil {
			b.Fatal(err)
		}
		opSinkBytes = out
	}
}

func opBenchMinifyOld(b *testing.B, data []byte) {
	b.Helper()
	dst := make([]byte, len(data))
	if _, err := old.Minify(dst, data); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := old.Minify(dst, data)
		if err != nil {
			b.Fatal(err)
		}
		opSinkBytes = out
	}
}

func opBenchValidateUTF8Current(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok := sj.ValidateUTF8(data)
		opSinkBool = ok
		if !ok {
			b.Fatal("invalid UTF-8")
		}
	}
}

func opBenchValidateUTF8Old(b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok := old.ValidateUTF8(data)
		opSinkBool = ok
		if !ok {
			b.Fatal("invalid UTF-8")
		}
	}
}

func BenchmarkCoreCompare(b *testing.B) {
	for _, name := range []string{"records", "feed"} {
		name := name
		data := opDatasetByName(name)
		b.Run("Minify/Current/"+name, func(b *testing.B) {
			opBenchMinifyCurrent(b, data)
		})
		b.Run("Minify/Old/"+name, func(b *testing.B) {
			opBenchMinifyOld(b, data)
		})
	}
	for _, name := range []string{"strings", "feed"} {
		name := name
		data := opDatasetByName(name)
		b.Run("ValidateUTF8/Current/"+name, func(b *testing.B) {
			opBenchValidateUTF8Current(b, data)
		})
		b.Run("ValidateUTF8/Old/"+name, func(b *testing.B) {
			opBenchValidateUTF8Old(b, data)
		})
	}
}
