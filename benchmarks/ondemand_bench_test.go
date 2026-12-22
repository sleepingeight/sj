package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

func BenchmarkOnDemand(b *testing.B) {
	for _, ds := range allDatasets() {
		b.Run("Iterate/"+ds.name, func(b *testing.B) {
			benchODIterate(b, ds.data)
		})
		b.Run("Validate/"+ds.name, func(b *testing.B) {
			benchODValidate(b, ds.data)
		})
		b.Run("Walk/"+ds.name, func(b *testing.B) {
			benchODWalk(b, ds.data)
		})
	}
	b.Run("FieldAccess/feed", func(b *testing.B) {
		benchODFieldAccessFeed(b, datasetByName("feed"))
	})
	b.Run("FieldAccess/records", func(b *testing.B) {
		benchODFieldAccessRecords(b, datasetByName("records"))
	})
}

func benchODIterate(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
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
		sinkODDoc = doc
	}
}

func validateOD(p *ondemand.Parser, padded []byte) error {
	doc, err := p.IteratePadded(padded)
	if err != nil {
		return err
	}
	return doc.Validate()
}

func benchODValidate(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if err := validateOD(&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := validateOD(&p, padded)
		sinkErr = err
		if err != nil {
			b.Fatal(err)
		}
	}
}

func odWalkValue(v ondemand.Value, sum *uint64) error {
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
			if err := odWalkValue(child, sum); err != nil {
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
			if err := odWalkValue(field.Val, sum); err != nil {
				return err
			}
		}
	case ondemand.TypeNumber:
		num, err := v.Number()
		if err != nil {
			return err
		}
		switch num.Kind {
		case ondemand.NumInt64:
			*sum += uint64(num.I64)
		case ondemand.NumUint64:
			*sum += num.U64
		case ondemand.NumFloat64:
			*sum += uint64(num.F64)
		default:
			*sum++
		}
		return nil
	case ondemand.TypeString:
		s, err := v.StringBytes()
		if err != nil {
			return err
		}
		*sum += uint64(len(s))
		if len(s) > 0 {
			*sum += uint64(s[0])
		}
		return nil
	case ondemand.TypeBool:
		v, err := v.Bool()
		if err != nil {
			return err
		}
		if v {
			*sum++
		}
		return nil
	case ondemand.TypeNull:
		v, err := v.IsNull()
		if err != nil {
			return err
		}
		if !v {
			return nil
		}
		*sum++
		return nil
	case ondemand.TypeBigInt:
		*sum++
		return nil
	}
	return nil
}

func benchODWalk(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	var warm uint64
	if err := odWalkValue(doc.Root(), &warm); err != nil {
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
		if err := odWalkValue(doc.Root(), &sum); err != nil {
			b.Fatal(err)
		}
		sink = sum
	}
	sinkUint64 = sink
}

func consumeODFeed(p *ondemand.Parser, padded []byte) (uint64, error) {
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

func benchODFieldAccessFeed(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeODFeed(&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeODFeed(&p, padded)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}

func consumeODRecord(p *ondemand.Parser, padded []byte) (uint64, error) {
	doc, err := p.IteratePadded(padded)
	if err != nil {
		return 0, err
	}
	arr, err := doc.Root().Array()
	if err != nil {
		return 0, err
	}
	first, err := arr.At(0)
	if err != nil {
		return 0, err
	}
	obj, err := first.Object()
	if err != nil {
		return 0, err
	}
	idVal, err := obj.FindField("id")
	if err != nil {
		return 0, err
	}
	id, err := idVal.Uint64()
	if err != nil {
		return 0, err
	}
	nameVal, err := obj.FindField("name")
	if err != nil {
		return 0, err
	}
	name, err := nameVal.StringBytes()
	if err != nil {
		return 0, err
	}
	return id + uint64(len(name)), nil
}

func benchODFieldAccessRecords(b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := consumeODRecord(&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		got, err := consumeODRecord(&p, padded)
		if err != nil {
			b.Fatal(err)
		}
		sum += got
	}
	sinkUint64 = sum
}
