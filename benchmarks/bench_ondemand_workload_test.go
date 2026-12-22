package benchmarks

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"math/rand"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Ports of the simdjson workload benchmarks under benchmark/. Shared
// generators are reused by the non-canonical micros.

func workloadBenchPad(raw []byte) []byte {
	return []byte(sj.NewPaddedString(raw))
}

const workloadBenchAccessorJSON = `{
  "name": "Alice",
  "age": 30,
  "email": "alice@example.com",
  "address": {
    "street": "123 Main St",
    "city": "Boston",
    "state": "MA",
    "zip": 12345,
    "coordinates": {
      "lat": 42.3601,
      "lon": -71.0589
    }
  },
  "scores": [95, 87, 92, 88, 91],
  "preferences": {
    "theme": "dark",
    "notifications": {
      "email": true,
      "push": false,
      "sms": true
    }
  }
}`

func BenchmarkAccessorSimpleRuntimeAtPathSimple(b *testing.B) {
	json := workloadBenchPad([]byte(workloadBenchAccessorJSON))
	var parser ondemand.Parser
	b.SetBytes(int64(len(workloadBenchAccessorJSON)))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		v, err := doc.AtPath(".name")
		if err != nil {
			b.Fatal(err)
		}
		s, err := v.String()
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkString = s
	}
}

func BenchmarkAccessorNestedRuntimeAtPathNested(b *testing.B) {
	json := workloadBenchPad([]byte(workloadBenchAccessorJSON))
	var parser ondemand.Parser
	b.SetBytes(int64(len(workloadBenchAccessorJSON)))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		v, err := doc.AtPath(".address.city")
		if err != nil {
			b.Fatal(err)
		}
		s, err := v.String()
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkString = s
	}
}

func BenchmarkAccessorDeepRuntimeAtPathDeep(b *testing.B) {
	json := workloadBenchPad([]byte(workloadBenchAccessorJSON))
	var parser ondemand.Parser
	b.SetBytes(int64(len(workloadBenchAccessorJSON)))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		v, err := doc.AtPath(".address.coordinates.lat")
		if err != nil {
			b.Fatal(err)
		}
		f, err := v.Float64()
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkFloat64 = f
	}
}

// --- benchmark/amazon_cellphones and benchmark/large_amazon_cellphones ---

type workloadBenchBrand struct {
	cumulativeRating float64
	reviewsCount     uint64
}

func workloadBenchAmazonDOM(b *testing.B, data []byte) {
	var parser dom.Parser
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		result := make(map[string]workloadBenchBrand)
		stream := parser.ParseMany(data)
		if _, err := stream.Next(); err != nil {
			b.Fatalf("skip header: %v", err)
		}
		for {
			doc, err := stream.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				b.Fatal(err)
			}
			brandEl, err := doc.At(1)
			if err != nil {
				b.Fatal(err)
			}
			key, err := brandEl.String()
			if err != nil {
				b.Fatal(err)
			}
			ratingEl, err := doc.At(5)
			if err != nil {
				b.Fatal(err)
			}
			rating, err := ratingEl.Float64()
			if err != nil {
				b.Fatal(err)
			}
			reviewsEl, err := doc.At(7)
			if err != nil {
				b.Fatal(err)
			}
			reviews, err := reviewsEl.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			entry, ok := result[key]
			if !ok {
				result[key] = workloadBenchBrand{
					cumulativeRating: rating * float64(reviews),
					reviewsCount:     reviews,
				}
			} else {
				entry.cumulativeRating += rating * float64(reviews)
				entry.reviewsCount += reviews
				result[key] = entry
			}
		}
		workloadBenchSinkUint64 = uint64(len(result))
	}
}

func workloadBenchAmazonOndemand(b *testing.B, data []byte) {
	var parser ondemand.Parser
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		result := make(map[string]workloadBenchBrand)
		stream := parser.IterateMany(data)
		if _, err := stream.Next(); err != nil {
			b.Fatalf("skip header: %v", err)
		}
		for {
			doc, err := stream.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				b.Fatal(err)
			}
			array, err := doc.Root().Array()
			if err != nil {
				b.Fatal(err)
			}
			var key string
			var rating float64
			var reviews uint64
			index := 0
			for {
				value, ok, err := array.Next()
				if err != nil {
					b.Fatal(err)
				}
				if !ok {
					break
				}
				switch index {
				case 1:
					key, err = value.String()
				case 5:
					rating, err = value.Float64()
				case 7:
					reviews, err = value.Uint64()
				}
				if err != nil {
					b.Fatal(err)
				}
				index++
			}
			entry, ok := result[key]
			if !ok {
				result[key] = workloadBenchBrand{
					cumulativeRating: rating * float64(reviews),
					reviewsCount:     reviews,
				}
			} else {
				entry.cumulativeRating += rating * float64(reviews)
				entry.reviewsCount += reviews
				result[key] = entry
			}
		}
		workloadBenchSinkUint64 = uint64(len(result))
	}
}

func BenchmarkAmazonCellphonesSimdjsonDomUNTHREADED(b *testing.B) {
	ps := loadPadded(b, "amazon_cellphones.ndjson")
	workloadBenchAmazonDOM(b, ps.Bytes())
}

func BenchmarkAmazonCellphonesSimdjsonOndemandUNTHREADED(b *testing.B) {
	ps := loadPadded(b, "amazon_cellphones.ndjson")
	workloadBenchAmazonOndemand(b, ps.Bytes())
}

var workloadBenchLargeAmazonData []byte

func workloadBenchGetLargeAmazonData(b *testing.B) []byte {
	b.Helper()
	if workloadBenchLargeAmazonData != nil {
		return workloadBenchLargeAmazonData
	}
	ps := loadPadded(b, "amazon_cellphones.ndjson")
	answer := append([]byte(nil), ps.Bytes()...)
	firstLine := bytes.IndexByte(answer, '\n')
	if firstLine < 0 {
		b.Fatal("amazon_cellphones.ndjson has no header line")
	}
	lineCopy := append([]byte(nil), answer[firstLine+1:]...)
	const target = 10 * 1024 * 1024
	for len(answer) < target {
		answer = append(answer, lineCopy...)
	}
	workloadBenchLargeAmazonData = answer
	return answer
}

func BenchmarkLargeAmazonCellphonesSimdjsonDomUNTHREADED(b *testing.B) {
	data := workloadBenchGetLargeAmazonData(b)
	workloadBenchAmazonDOM(b, data)
}

func BenchmarkLargeAmazonCellphonesSimdjsonOndemandUNTHREADED(b *testing.B) {
	data := workloadBenchGetLargeAmazonData(b)
	workloadBenchAmazonOndemand(b, data)
}

// --- benchmark/distinct_user_id ---

func workloadBenchDistinctDOM(b *testing.B, json []byte, pointer bool) {
	var parser dom.Parser
	results := make([]uint64, 0, 256)
	b.SetBytes(int64(len(json) - sj.Padding))
	b.ReportAllocs()
	var iterErr error
	var iterResults *[]uint64
	callback := func(_ int, tweetEl dom.Element) bool {
		if pointer {
			idEl, err := tweetEl.AtPointer("/user/id")
			if err != nil {
				iterErr = err
				return false
			}
			id, err := idEl.Uint64()
			if err != nil {
				iterErr = err
				return false
			}
			*iterResults = append(*iterResults, id)
			retweetEl, err := tweetEl.AtPointer("/retweeted_status/user/id")
			if err != nil {
				if sj.CodeOf(err) != sj.CodeNoSuchField {
					iterErr = err
					return false
				}
				return true
			}
			retweetID, err := retweetEl.Uint64()
			if err != nil {
				iterErr = err
				return false
			}
			*iterResults = append(*iterResults, retweetID)
			return true
		}
		tweet, err := tweetEl.Object()
		if err != nil {
			iterErr = err
			return false
		}
		userEl, err := tweet.Get("user")
		if err != nil {
			iterErr = err
			return false
		}
		user, err := userEl.Object()
		if err != nil {
			iterErr = err
			return false
		}
		idEl, err := user.Get("id")
		if err != nil {
			iterErr = err
			return false
		}
		id, err := idEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		*iterResults = append(*iterResults, id)
		retweetEl, err := tweet.Get("retweeted_status")
		if err != nil {
			if sj.CodeOf(err) != sj.CodeNoSuchField {
				iterErr = err
				return false
			}
			return true
		}
		retweet, err := retweetEl.Object()
		if err != nil {
			iterErr = err
			return false
		}
		ruserEl, err := retweet.Get("user")
		if err != nil {
			iterErr = err
			return false
		}
		ruser, err := ruserEl.Object()
		if err != nil {
			iterErr = err
			return false
		}
		ridEl, err := ruser.Get("id")
		if err != nil {
			iterErr = err
			return false
		}
		rid, err := ridEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		*iterResults = append(*iterResults, rid)
		return true
	}
	iterResults = &results
	for b.Loop() {
		results = results[:0]
		iterErr = nil
		root, err := parser.ParsePadded(json)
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
		statuses.Range(callback)
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		workloadBenchSinkAny = results
	}
}

func workloadBenchDistinctOndemand(b *testing.B, json []byte, pointer bool) {
	var parser ondemand.Parser
	results := make([]uint64, 0, 256)
	b.SetBytes(int64(len(json) - sj.Padding))
	b.ReportAllocs()
	for b.Loop() {
		results = results[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		statusesVal, err := doc.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			tweetVal, ok, err := statuses.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			tweet, err := tweetVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			var userID uint64
			var retweetID uint64
			haveRetweet := false
			if pointer {
				idVal, err := tweet.AtPointer("/user/id")
				if err != nil {
					b.Fatal(err)
				}
				userID, err = idVal.Uint64()
				if err != nil {
					b.Fatal(err)
				}
				retweetVal, err := tweet.AtPointer("/retweeted_status/user/id")
				if err != nil {
					if sj.CodeOf(err) != sj.CodeNoSuchField {
						b.Fatal(err)
					}
				} else {
					retweetID, err = retweetVal.Uint64()
					if err != nil {
						b.Fatal(err)
					}
					haveRetweet = true
				}
			} else {
				userVal, err := tweet.FindField("user")
				if err != nil {
					b.Fatal(err)
				}
				user, err := userVal.Object()
				if err != nil {
					b.Fatal(err)
				}
				idVal, err := user.FindField("id")
				if err != nil {
					b.Fatal(err)
				}
				userID, err = idVal.Uint64()
				if err != nil {
					b.Fatal(err)
				}
				retweetVal, err := tweet.FindField("retweeted_status")
				if err != nil {
					if sj.CodeOf(err) != sj.CodeNoSuchField {
						b.Fatal(err)
					}
				} else {
					retweet, err := retweetVal.Object()
					if err != nil {
						b.Fatal(err)
					}
					ruserVal, err := retweet.FindField("user")
					if err != nil {
						b.Fatal(err)
					}
					ruser, err := ruserVal.Object()
					if err != nil {
						b.Fatal(err)
					}
					ridVal, err := ruser.FindField("id")
					if err != nil {
						b.Fatal(err)
					}
					retweetID, err = ridVal.Uint64()
					if err != nil {
						b.Fatal(err)
					}
					haveRetweet = true
				}
			}
			results = append(results, userID)
			if haveRetweet {
				results = append(results, retweetID)
			}
		}
		workloadBenchSinkAny = results
	}
}

func BenchmarkDistinctUserIdSimdjsonDom(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	workloadBenchDistinctDOM(b, []byte(ps), false)
}

func BenchmarkDistinctUserIdSimdjsonDomJsonPointer(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	workloadBenchDistinctDOM(b, []byte(ps), true)
}

func BenchmarkDistinctUserIdSimdjsonOndemand(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	workloadBenchDistinctOndemand(b, []byte(ps), false)
}

func BenchmarkDistinctUserIdSimdjsonOndemandJsonPointer(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	workloadBenchDistinctOndemand(b, []byte(ps), true)
}

// --- benchmark/find_tweet ---

const workloadBenchFindTweetID = uint64(505874901689851904)

func BenchmarkFindTweetSimdjsonDom(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser dom.Parser
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		root, err := parser.ParsePadded(json)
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
		found := false
		var iterErr error
		statuses.Range(func(_ int, tweetEl dom.Element) bool {
			idEl, err := tweetEl.Get("id")
			if err != nil {
				iterErr = err
				return false
			}
			id, err := idEl.Uint64()
			if err != nil {
				iterErr = err
				return false
			}
			if id == workloadBenchFindTweetID {
				textEl, err := tweetEl.Get("text")
				if err != nil {
					iterErr = err
					return false
				}
				text, err := textEl.String()
				if err != nil {
					iterErr = err
					return false
				}
				workloadBenchSinkString = text
				found = true
				return false
			}
			return true
		})
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		if !found {
			b.Fatal("tweet not found")
		}
	}
}

func BenchmarkFindTweetSimdjsonOndemand(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser ondemand.Parser
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		statusesVal, err := doc.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		found := false
		for {
			tweetVal, ok, err := statuses.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			tweet, err := tweetVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			idVal, err := tweet.FindField("id")
			if err != nil {
				b.Fatal(err)
			}
			id, err := idVal.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			if id == workloadBenchFindTweetID {
				textVal, err := tweet.FindField("text")
				if err != nil {
					b.Fatal(err)
				}
				text, err := textVal.String()
				if err != nil {
					b.Fatal(err)
				}
				workloadBenchSinkString = text
				found = true
				break
			}
		}
		if !found {
			b.Fatal("tweet not found")
		}
	}
}

// --- benchmark/json2msgpack ---

type workloadBenchMsgpackWriter struct {
	buf []byte
}

func (w *workloadBenchMsgpackWriter) writeByte(v byte) {
	w.buf = append(w.buf, v)
}

func (w *workloadBenchMsgpackWriter) writeDouble(v float64) {
	w.buf = append(w.buf, 0xcb)
	w.buf = binary.LittleEndian.AppendUint64(w.buf, math.Float64bits(v))
}

func (w *workloadBenchMsgpackWriter) writeString(v string) {
	w.buf = append(w.buf, 0xdb)
	w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(len(v)))
	w.buf = append(w.buf, v...)
}

func (w *workloadBenchMsgpackWriter) writeBytes(v []byte) {
	w.buf = append(w.buf, 0xdb)
	w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(len(v)))
	w.buf = append(w.buf, v...)
}

func (w *workloadBenchMsgpackWriter) skipUint32() int {
	location := len(w.buf)
	w.buf = append(w.buf, 0, 0, 0, 0)
	return location
}

func (w *workloadBenchMsgpackWriter) writeUint32At(v uint32, location int) {
	binary.LittleEndian.PutUint32(w.buf[location:location+4], v)
}

func (w *workloadBenchMsgpackWriter) domValue(e dom.Element) error {
	switch e.Type() {
	case dom.TypeArray:
		array, err := e.Array()
		if err != nil {
			return err
		}
		w.writeByte(0xdd)
		location := w.skipUint32()
		var count uint32
		var childErr error
		array.Range(func(_ int, child dom.Element) bool {
			if err := w.domValue(child); err != nil {
				childErr = err
				return false
			}
			count++
			return true
		})
		if childErr != nil {
			return childErr
		}
		w.writeUint32At(count, location)
	case dom.TypeObject:
		object, err := e.Object()
		if err != nil {
			return err
		}
		w.writeByte(0xdf)
		location := w.skipUint32()
		var count uint32
		var childErr error
		object.Range(func(key string, value dom.Element) bool {
			w.writeString(key)
			if err := w.domValue(value); err != nil {
				childErr = err
				return false
			}
			count++
			return true
		})
		if childErr != nil {
			return childErr
		}
		w.writeUint32At(count, location)
	case dom.TypeNumber:
		v, err := e.Float64()
		if err != nil {
			return err
		}
		w.writeDouble(v)
	case dom.TypeString:
		v, err := e.String()
		if err != nil {
			return err
		}
		w.writeString(v)
	case dom.TypeBool:
		v, err := e.Bool()
		if err != nil {
			return err
		}
		if v {
			w.writeByte(0xc3)
		} else {
			w.writeByte(0xc2)
		}
	case dom.TypeNull:
		w.writeByte(0xc0)
	}
	return nil
}

func (w *workloadBenchMsgpackWriter) ondemandValue(v ondemand.Value) error {
	typ, err := v.Type()
	if err != nil {
		return err
	}
	switch typ {
	case ondemand.TypeArray:
		array, err := v.Array()
		if err != nil {
			return err
		}
		w.writeByte(0xdd)
		location := w.skipUint32()
		var count uint32
		for {
			child, ok, err := array.Next()
			if err != nil {
				return err
			}
			if !ok {
				break
			}
			if err := w.ondemandValue(child); err != nil {
				return err
			}
			count++
		}
		w.writeUint32At(count, location)
	case ondemand.TypeObject:
		object, err := v.Object()
		if err != nil {
			return err
		}
		w.writeByte(0xdf)
		location := w.skipUint32()
		var count uint32
		for {
			field, ok, err := object.Next()
			if err != nil {
				return err
			}
			if !ok {
				break
			}
			key, err := field.UnescapedKeyBytes()
			if err != nil {
				return err
			}
			w.writeBytes(key)
			if err := w.ondemandValue(field.Value()); err != nil {
				return err
			}
			count++
		}
		w.writeUint32At(count, location)
	case ondemand.TypeNumber:
		value, err := v.Float64()
		if err != nil {
			return err
		}
		w.writeDouble(value)
	case ondemand.TypeString:
		value, err := v.StringBytes()
		if err != nil {
			return err
		}
		w.writeBytes(value)
	case ondemand.TypeBool:
		value, err := v.Bool()
		if err != nil {
			return err
		}
		if value {
			w.writeByte(0xc3)
		} else {
			w.writeByte(0xc2)
		}
	case ondemand.TypeNull:
		isNull, err := v.IsNull()
		if err != nil {
			return err
		}
		if isNull {
			w.writeByte(0xc0)
		}
	}
	return nil
}

func BenchmarkJson2msgpackSimdjsonDom(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser dom.Parser
	var writer workloadBenchMsgpackWriter
	writer.buf = make([]byte, 0, len(json)*4+1024)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		writer.buf = writer.buf[:0]
		root, err := parser.ParsePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		if err := writer.domValue(root); err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkBytes = writer.buf
	}
}

func BenchmarkJson2msgpackSimdjsonOndemand(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser ondemand.Parser
	var writer workloadBenchMsgpackWriter
	writer.buf = make([]byte, 0, len(json)*4+1024)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		writer.buf = writer.buf[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		if err := writer.ondemandValue(doc.Root()); err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkBytes = writer.buf
	}
}

// --- benchmark/kostya ---

type workloadBenchPoint struct {
	x float64
	y float64
	z float64
}

var workloadBenchKostyaJSON sj.PaddedString

func workloadBenchGetKostyaJSON() sj.PaddedString {
	if workloadBenchKostyaJSON != nil {
		return workloadBenchKostyaJSON
	}
	const count = 524288
	rng := rand.New(rand.NewSource(20240601))
	buf := make([]byte, 0, count*230+128)
	buf = append(buf, "{\n    \"coordinates\": [\n"...)
	for i := range count {
		if i > 0 {
			buf = append(buf, ",\n"...)
		}
		buf = append(buf, "        {\n            \"x\": "...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, ",\n            \"y\": "...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, ",\n            \"z\": "...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, ",\n            \"name\": \""...)
		for range 6 {
			buf = append(buf, byte('a'+rng.Intn(26)))
		}
		buf = append(buf, ' ')
		buf = strconv.AppendInt(buf, int64(rng.Intn(10000)), 10)
		buf = append(
			buf,
			"\",\n            \"opts\": {\n                \"1\": [\n                    1,\n"...)
		buf = append(
			buf,
			"                    true\n                ]\n            }\n        }"...)
	}
	buf = append(buf, "\n    ],\n    \"info\": \"some info\"\n}\n"...)
	workloadBenchKostyaJSON = sj.NewPaddedString(buf)
	return workloadBenchKostyaJSON
}

func BenchmarkKostyaSimdjsonDom(b *testing.B) {
	ps := workloadBenchGetKostyaJSON()
	json := []byte(ps)
	var parser dom.Parser
	results := make([]workloadBenchPoint, 0, 524288)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	var iterErr error
	callback := func(_ int, pointEl dom.Element) bool {
		xEl, err := pointEl.Get("x")
		if err != nil {
			iterErr = err
			return false
		}
		x, err := xEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		yEl, err := pointEl.Get("y")
		if err != nil {
			iterErr = err
			return false
		}
		y, err := yEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		zEl, err := pointEl.Get("z")
		if err != nil {
			iterErr = err
			return false
		}
		z, err := zEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		return true
	}
	for b.Loop() {
		results = results[:0]
		iterErr = nil
		root, err := parser.ParsePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coordsEl, err := root.Get("coordinates")
		if err != nil {
			b.Fatal(err)
		}
		coords, err := coordsEl.Array()
		if err != nil {
			b.Fatal(err)
		}
		coords.Range(callback)
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		workloadBenchSinkAny = results
	}
}

func BenchmarkKostyaSimdjsonOndemand(b *testing.B) {
	ps := workloadBenchGetKostyaJSON()
	json := []byte(ps)
	var parser ondemand.Parser
	results := make([]workloadBenchPoint, 0, 524288)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		results = results[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coordsVal, err := doc.FindField("coordinates")
		if err != nil {
			b.Fatal(err)
		}
		coords, err := coordsVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			pointVal, ok, err := coords.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			point, err := pointVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			xVal, err := point.FindField("x")
			if err != nil {
				b.Fatal(err)
			}
			x, err := xVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			yVal, err := point.FindField("y")
			if err != nil {
				b.Fatal(err)
			}
			y, err := yVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			zVal, err := point.FindField("z")
			if err != nil {
				b.Fatal(err)
			}
			z, err := zVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		}
		workloadBenchSinkAny = results
	}
}

// --- benchmark/large_random ---

var workloadBenchLargeRandomJSON sj.PaddedString

func workloadBenchGetLargeRandomJSON() sj.PaddedString {
	if workloadBenchLargeRandomJSON != nil {
		return workloadBenchLargeRandomJSON
	}
	const count = 1000000
	rng := rand.New(rand.NewSource(20240602))
	buf := make([]byte, 0, count*70+64)
	buf = append(buf, "[\n"...)
	for i := range count {
		if i > 0 {
			buf = append(buf, ",\n"...)
		}
		buf = append(buf, "{ \"x\":"...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, ",  \"y\":"...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, ", \"z\":"...)
		buf = strconv.AppendFloat(buf, rng.Float64(), 'g', 6, 64)
		buf = append(buf, " }"...)
	}
	buf = append(buf, "\n]\n"...)
	workloadBenchLargeRandomJSON = sj.NewPaddedString(buf)
	return workloadBenchLargeRandomJSON
}

func BenchmarkLargeRandomSimdjsonDom(b *testing.B) {
	ps := workloadBenchGetLargeRandomJSON()
	json := []byte(ps)
	var parser dom.Parser
	results := make([]workloadBenchPoint, 0, 1000000)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	var iterErr error
	callback := func(_ int, pointEl dom.Element) bool {
		xEl, err := pointEl.Get("x")
		if err != nil {
			iterErr = err
			return false
		}
		x, err := xEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		yEl, err := pointEl.Get("y")
		if err != nil {
			iterErr = err
			return false
		}
		y, err := yEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		zEl, err := pointEl.Get("z")
		if err != nil {
			iterErr = err
			return false
		}
		z, err := zEl.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		return true
	}
	for b.Loop() {
		results = results[:0]
		iterErr = nil
		root, err := parser.ParsePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coords, err := root.Array()
		if err != nil {
			b.Fatal(err)
		}
		coords.Range(callback)
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		workloadBenchSinkAny = results
	}
}

func BenchmarkLargeRandomSimdjsonOndemand(b *testing.B) {
	ps := workloadBenchGetLargeRandomJSON()
	json := []byte(ps)
	var parser ondemand.Parser
	results := make([]workloadBenchPoint, 0, 1000000)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		results = results[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coordsVal, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			pointVal, ok, err := coordsVal.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			coord, err := pointVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			xVal, err := coord.FindField("x")
			if err != nil {
				b.Fatal(err)
			}
			x, err := xVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			yVal, err := coord.FindField("y")
			if err != nil {
				b.Fatal(err)
			}
			y, err := yVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			zVal, err := coord.FindField("z")
			if err != nil {
				b.Fatal(err)
			}
			z, err := zVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		}
		workloadBenchSinkAny = results
	}
}

// --- benchmark/partial_tweets ---

type workloadBenchTweet struct {
	createdAt       string
	id              uint64
	text            string
	inReplyToStatus uint64
	userID          uint64
	screenName      string
	retweetCount    uint64
	favoriteCount   uint64
}

type workloadBenchTweetView struct {
	createdAt       []byte
	id              uint64
	text            []byte
	inReplyToStatus uint64
	userID          uint64
	screenName      []byte
	retweetCount    uint64
	favoriteCount   uint64
}

func BenchmarkPartialTweetsSimdjsonDom(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser dom.Parser
	results := make([]workloadBenchTweet, 0, 100)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	var iterErr error
	callback := func(_ int, tweetEl dom.Element) bool {
		createdEl, err := tweetEl.Get("created_at")
		if err != nil {
			iterErr = err
			return false
		}
		createdAt, err := createdEl.String()
		if err != nil {
			iterErr = err
			return false
		}
		idEl, err := tweetEl.Get("id")
		if err != nil {
			iterErr = err
			return false
		}
		id, err := idEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		textEl, err := tweetEl.Get("text")
		if err != nil {
			iterErr = err
			return false
		}
		text, err := textEl.String()
		if err != nil {
			iterErr = err
			return false
		}
		replyEl, err := tweetEl.Get("in_reply_to_status_id")
		if err != nil {
			iterErr = err
			return false
		}
		var reply uint64
		if !replyEl.IsNull() {
			reply, err = replyEl.Uint64()
			if err != nil {
				iterErr = err
				return false
			}
		}
		userEl, err := tweetEl.Get("user")
		if err != nil {
			iterErr = err
			return false
		}
		user, err := userEl.Object()
		if err != nil {
			iterErr = err
			return false
		}
		uidEl, err := user.Get("id")
		if err != nil {
			iterErr = err
			return false
		}
		uid, err := uidEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		screenEl, err := user.Get("screen_name")
		if err != nil {
			iterErr = err
			return false
		}
		screen, err := screenEl.String()
		if err != nil {
			iterErr = err
			return false
		}
		rtEl, err := tweetEl.Get("retweet_count")
		if err != nil {
			iterErr = err
			return false
		}
		rt, err := rtEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		favEl, err := tweetEl.Get("favorite_count")
		if err != nil {
			iterErr = err
			return false
		}
		fav, err := favEl.Uint64()
		if err != nil {
			iterErr = err
			return false
		}
		results = append(results, workloadBenchTweet{
			createdAt:       createdAt,
			id:              id,
			text:            text,
			inReplyToStatus: reply,
			userID:          uid,
			screenName:      screen,
			retweetCount:    rt,
			favoriteCount:   fav,
		})
		return true
	}
	for b.Loop() {
		results = results[:0]
		iterErr = nil
		root, err := parser.ParsePadded(json)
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
		statuses.Range(callback)
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		workloadBenchSinkAny = results
	}
}

func BenchmarkPartialTweetsSimdjsonOndemand(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser ondemand.Parser
	results := make([]workloadBenchTweetView, 0, 100)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		results = results[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		statusesVal, err := doc.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			tweetVal, ok, err := statuses.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			tweet, err := tweetVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			createdVal, err := tweet.FindField("created_at")
			if err != nil {
				b.Fatal(err)
			}
			createdAt, err := createdVal.StringBytes()
			if err != nil {
				b.Fatal(err)
			}
			idVal, err := tweet.FindField("id")
			if err != nil {
				b.Fatal(err)
			}
			id, err := idVal.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			textVal, err := tweet.FindField("text")
			if err != nil {
				b.Fatal(err)
			}
			text, err := textVal.StringBytes()
			if err != nil {
				b.Fatal(err)
			}
			replyVal, err := tweet.FindField("in_reply_to_status_id")
			if err != nil {
				b.Fatal(err)
			}
			var reply uint64
			isNull, err := replyVal.IsNull()
			if err != nil {
				b.Fatal(err)
			}
			if !isNull {
				reply, err = replyVal.Uint64()
				if err != nil {
					b.Fatal(err)
				}
			}
			userVal, err := tweet.FindField("user")
			if err != nil {
				b.Fatal(err)
			}
			user, err := userVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			uidVal, err := user.FindField("id")
			if err != nil {
				b.Fatal(err)
			}
			uid, err := uidVal.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			screenVal, err := user.FindField("screen_name")
			if err != nil {
				b.Fatal(err)
			}
			screen, err := screenVal.StringBytes()
			if err != nil {
				b.Fatal(err)
			}
			rtVal, err := tweet.FindField("retweet_count")
			if err != nil {
				b.Fatal(err)
			}
			rt, err := rtVal.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			favVal, err := tweet.FindField("favorite_count")
			if err != nil {
				b.Fatal(err)
			}
			fav, err := favVal.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			results = append(results, workloadBenchTweetView{
				createdAt:       createdAt,
				id:              id,
				text:            text,
				inReplyToStatus: reply,
				userID:          uid,
				screenName:      screen,
				retweetCount:    rt,
				favoriteCount:   fav,
			})
		}
		workloadBenchSinkAny = results
	}
}

// --- benchmark/top_tweet ---

type workloadBenchTopTweetResult struct {
	retweetCount int64
	screenName   string
	text         string
}

type workloadBenchTopTweetView struct {
	retweetCount int64
	screenName   []byte
	text         []byte
}

const workloadBenchTopTweetMaxRetweetCount = int64(60)

func BenchmarkTopTweetSimdjsonDom(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser dom.Parser
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		result := workloadBenchTopTweetResult{retweetCount: -1}
		var topTweet dom.Element
		root, err := parser.ParsePadded(json)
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
		var iterErr error
		statuses.Range(func(_ int, tweetEl dom.Element) bool {
			rcEl, err := tweetEl.Get("retweet_count")
			if err != nil {
				iterErr = err
				return false
			}
			retweetCount, err := rcEl.Int64()
			if err != nil {
				iterErr = err
				return false
			}
			if retweetCount <= workloadBenchTopTweetMaxRetweetCount &&
				retweetCount >= result.retweetCount {
				result.retweetCount = retweetCount
				topTweet = tweetEl
			}
			return true
		})
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		if result.retweetCount == -1 {
			b.Fatal("top tweet not found")
		}
		textEl, err := topTweet.Get("text")
		if err != nil {
			b.Fatal(err)
		}
		result.text, err = textEl.String()
		if err != nil {
			b.Fatal(err)
		}
		userEl, err := topTweet.Get("user")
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
		result.screenName, err = screenEl.String()
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkAny = result
	}
}

func BenchmarkTopTweetSimdjsonOndemand(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser ondemand.Parser
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		result := workloadBenchTopTweetView{retweetCount: -1}
		var screenNameVal, textVal ondemand.Value
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		statusesVal, err := doc.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			tweetVal, ok, err := statuses.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			tweet, err := tweetVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			tweetText, err := tweet.FindField("text")
			if err != nil {
				b.Fatal(err)
			}
			userVal, err := tweet.FindField("user")
			if err != nil {
				b.Fatal(err)
			}
			user, err := userVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			tweetScreenName, err := user.FindField("screen_name")
			if err != nil {
				b.Fatal(err)
			}
			retweetVal, err := tweet.FindField("retweet_count")
			if err != nil {
				b.Fatal(err)
			}
			retweetCount, err := retweetVal.Int64()
			if err != nil {
				b.Fatal(err)
			}
			if retweetCount <= workloadBenchTopTweetMaxRetweetCount &&
				retweetCount >= result.retweetCount {
				result.retweetCount = retweetCount
				textVal = tweetText
				screenNameVal = tweetScreenName
			}
		}
		if result.retweetCount == -1 {
			b.Fatal("top tweet not found")
		}
		// Iteration advanced past the saved values, so rewind before reading.
		if err := screenNameVal.Rewind(); err != nil {
			b.Fatal(err)
		}
		result.screenName, err = screenNameVal.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		if err := textVal.Rewind(); err != nil {
			b.Fatal(err)
		}
		result.text, err = textVal.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		workloadBenchSinkAny = result
	}
}

func BenchmarkTopTweetSimdjsonOndemandForwardOnly(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	json := []byte(ps)
	var parser ondemand.Parser
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		result := workloadBenchTopTweetView{retweetCount: -1}
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		statusesVal, err := doc.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		statuses, err := statusesVal.Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			tweetVal, ok, err := statuses.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			tweet, err := tweetVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			tweetText, err := tweet.FindField("text")
			if err != nil {
				b.Fatal(err)
			}
			userVal, err := tweet.FindField("user")
			if err != nil {
				b.Fatal(err)
			}
			user, err := userVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			tweetScreenName, err := user.FindField("screen_name")
			if err != nil {
				b.Fatal(err)
			}
			retweetVal, err := tweet.FindField("retweet_count")
			if err != nil {
				b.Fatal(err)
			}
			retweetCount, err := retweetVal.Int64()
			if err != nil {
				b.Fatal(err)
			}
			if retweetCount <= workloadBenchTopTweetMaxRetweetCount &&
				retweetCount >= result.retweetCount {
				result.retweetCount = retweetCount
				// Materialize now, rewinding the cursor to each saved value.
				if err := tweetText.Rewind(); err != nil {
					b.Fatal(err)
				}
				result.text, err = tweetText.StringBytes()
				if err != nil {
					b.Fatal(err)
				}
				if err := tweetScreenName.Rewind(); err != nil {
					b.Fatal(err)
				}
				result.screenName, err = tweetScreenName.StringBytes()
				if err != nil {
					b.Fatal(err)
				}
			}
		}
		if result.retweetCount == -1 {
			b.Fatal("top tweet not found")
		}
		workloadBenchSinkAny = result
	}
}
