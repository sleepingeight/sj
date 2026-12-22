// Package workload provides deterministic JSON inputs and Go target types
// shared by the sj benchmark suite and the optional old-port comparison.
// Returned slices are cached and read-only.
package workload

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	// IntCount is the integer array length.
	IntCount = 16384
	// FloatCount is the float array length.
	FloatCount = 12000
	// StringCount is the string array length.
	StringCount = 2048
	// EscapedCount is the escaped string array length.
	EscapedCount = 1024
	// RecordCount is the record array length.
	RecordCount = 1500
	// FeedStatusCount is the feed status array length.
	FeedStatusCount = 600
	// NestedCount is the nested value array length.
	NestedCount = 1200
	// NDJSONRecordCount is the NDJSON document count.
	NDJSONRecordCount = 1200
)

// SmallNested is the nested object in the small workload.
type SmallNested struct {
	A bool `json:"a"`
}

// SmallDoc is the typed target for the small workload.
type SmallDoc struct {
	Name   string      `json:"name"`
	Values []int64     `json:"values"`
	Nested SmallNested `json:"nested"`
	F      float64     `json:"f"`
}

// Record is one generated record in the records and NDJSON workloads.
type Record struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Score  float64  `json:"score"`
	Active bool     `json:"active"`
	Tags   []string `json:"tags"`
	Group  string   `json:"group"`
}

// User is the author object in the feed workload.
type User struct {
	ID         int64  `json:"id"`
	ScreenName string `json:"screen_name"`
	Verified   bool   `json:"verified"`
	Followers  int64  `json:"followers"`
}

// Entities holds the feed entity arrays.
type Entities struct {
	Hashtags []string `json:"hashtags"`
	Urls     []string `json:"urls"`
}

// Status is one generated status in the feed workload.
type Status struct {
	ID            int64    `json:"id"`
	Text          string   `json:"text"`
	CreatedAt     string   `json:"created_at"`
	RetweetCount  int64    `json:"retweet_count"`
	FavoriteCount int64    `json:"favorite_count"`
	User          User     `json:"user"`
	Entities      Entities `json:"entities"`
}

// Feed is the typed target for the feed workload.
type Feed struct {
	Count    int64    `json:"count"`
	Query    string   `json:"query"`
	Statuses []Status `json:"statuses"`
}

// Document is one corpus file.
type Document struct {
	Name string
	Data []byte
}

type rng struct {
	state uint64
}

func newRNG(seed uint64) rng {
	return rng{state: seed}
}

func (r *rng) next() uint64 {
	// SplitMix64 is deterministic and independent of the Go version.
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) intn(n int) int {
	return int(r.next() % uint64(n))
}

func appendJSONString(dst []byte, s string) []byte {
	const hex = "0123456789abcdef"
	dst = append(dst, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		default:
			if c < 0x20 {
				dst = append(dst, '\\', 'u', '0', '0', hex[c>>4], hex[c&0x0f])
			} else {
				dst = append(dst, c)
			}
		}
	}
	return append(dst, '"')
}

func appendBool(dst []byte, v bool) []byte {
	if v {
		return append(dst, "true"...)
	}
	return append(dst, "false"...)
}

func appendStringArray(dst []byte, values []string) []byte {
	dst = append(dst, '[')
	for i, value := range values {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = appendJSONString(dst, value)
	}
	return append(dst, ']')
}

var (
	smallOnce sync.Once
	smallJSON []byte

	intsOnce   sync.Once
	intsJSON   []byte
	intsValues []int64

	floatsOnce  sync.Once
	floatsJSON  []byte
	floatValues []float64

	stringsOnce  sync.Once
	stringsJSON  []byte
	stringValues []string

	escapedOnce   sync.Once
	escapedJSON   []byte
	escapedValues []string

	recordsOnce  sync.Once
	recordsJSON  []byte
	recordValues []Record

	feedOnce  sync.Once
	feedJSON  []byte
	feedValue Feed

	nestedOnce sync.Once
	nestedJSON []byte

	ndjsonOnce   sync.Once
	ndjsonJSON   []byte
	ndjsonValues []Record

	malformedLargeOnce sync.Once
	malformedLargeJSON []byte
)

// Small returns a single small object.
func Small() []byte {
	smallOnce.Do(func() {
		smallJSON = []byte(
			`{"name":"example","values":[1,2,3,4,5],` +
				`"nested":{"a":true,"b":null},"f":3.14}`,
		)
	})
	return smallJSON
}

// Ints returns an array of signed integers and its typed value.
func Ints() ([]byte, []int64) {
	intsOnce.Do(func() {
		r := newRNG(1)
		values := make([]int64, IntCount)
		buf := make([]byte, 0, IntCount*9+2)
		buf = append(buf, '[')
		for i := range values {
			v := int64(r.next()%2000001) - 1000000
			values[i] = v
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = appendInt(buf, v)
		}
		buf = append(buf, ']')
		intsJSON = buf
		intsValues = values
	})
	return intsJSON, intsValues
}

func appendInt(dst []byte, v int64) []byte {
	if v < 0 {
		dst = append(dst, '-')
		return appendUint(dst, uint64(-(v+1))+1)
	}
	return appendUint(dst, uint64(v))
}

func appendUint(dst []byte, v uint64) []byte {
	var tmp [20]byte
	i := len(tmp)
	if v == 0 {
		return append(dst, '0')
	}
	for v > 0 {
		i--
		tmp[i] = byte('0' + v%10)
		v /= 10
	}
	return append(dst, tmp[i:]...)
}

// Floats returns an array of floating-point numbers and its typed value.
func Floats() ([]byte, []float64) {
	floatsOnce.Do(func() {
		r := newRNG(2)
		values := make([]float64, FloatCount)
		buf := make([]byte, 0, FloatCount*16)
		buf = append(buf, '[')
		for i := range values {
			whole := int64(r.next()%2000001) - 1000000
			frac := int64(r.next() % 1000)
			v := float64(whole) + float64(frac)/1000
			values[i] = v
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = appendFloat(buf, v)
		}
		buf = append(buf, ']')
		floatsJSON = buf
		floatValues = values
	})
	return floatsJSON, floatValues
}

func appendFloat(dst []byte, v float64) []byte {
	return strconv.AppendFloat(dst, v, 'g', -1, 64)
}

// Strings returns an array of plain and Unicode strings and its typed value.
func Strings() ([]byte, []string) {
	stringsOnce.Do(func() {
		r := newRNG(3)
		words := []string{
			"alpha", "beta", "gamma", "delta", "json", "parser",
			"caf\u00e9", "na\u00efve", "\u6771\u4eac", "M\u00fcnchen",
			"S\u00e3o", "\U0001F680rocket",
		}
		values := make([]string, StringCount)
		buf := make([]byte, 0, StringCount*40)
		buf = append(buf, '[')
		for i := range values {
			w0 := words[r.intn(len(words))]
			w1 := words[r.intn(len(words))]
			w2 := words[r.intn(len(words))]
			s := w0 + " " + w1 + "-" + w2 + " " + itoa(i)
			values[i] = s
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = appendJSONString(buf, s)
		}
		buf = append(buf, ']')
		stringsJSON = buf
		stringValues = values
	})
	return stringsJSON, stringValues
}

func itoa(v int) string {
	var tmp [20]byte
	i := len(tmp)
	if v == 0 {
		return "0"
	}
	for v > 0 {
		i--
		tmp[i] = byte('0' + v%10)
		v /= 10
	}
	return string(tmp[i:])
}

// Escaped returns an array of densely escaped strings and its typed value.
func Escaped() ([]byte, []string) {
	escapedOnce.Do(func() {
		values := make([]string, EscapedCount)
		buf := make([]byte, 0, EscapedCount*90)
		buf = append(buf, '[')
		const tokenPrefix = `"escaped \n\t\"quoted\" \\ slash \u00e9 \uD83D\uDE00 `
		const valuePrefix = "escaped \n\t\"quoted\" \\ slash \u00e9 \U0001F600 "
		for i := range values {
			suffix := itoa(i)
			values[i] = valuePrefix + suffix
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = append(buf, tokenPrefix...)
			buf = append(buf, suffix...)
			buf = append(buf, '"')
		}
		buf = append(buf, ']')
		escapedJSON = buf
		escapedValues = values
	})
	return escapedJSON, escapedValues
}

func recordName(i int) string {
	names := []string{
		"alice", "bob", "carol", "dave", "erin", "frank",
		"grace", "heidi", "ivan", "judy", "caf\u00e9", "\u6771\u4eac",
	}
	return names[i%len(names)]
}

func generateRecords(count int, seed uint64) ([]Record, []byte) {
	r := newRNG(seed)
	tags := []string{"go", "json", "simd", "bench", "parser", "data", "api", "fast"}
	groups := []string{"alpha", "beta", "gamma", "delta"}
	records := make([]Record, count)
	buf := make([]byte, 0, count*180+2)
	buf = append(buf, '[')
	for i := range records {
		tagCount := 1 + r.intn(3)
		rtags := make([]string, tagCount)
		for j := range rtags {
			rtags[j] = tags[(i+j*3)%len(tags)]
		}
		rec := Record{
			ID:     100000 + int64(i)*37 + int64(r.intn(97)),
			Name:   recordName(i) + "-" + itoa(i%997),
			Score:  float64(r.intn(100000)) / 100,
			Active: r.intn(2) == 0,
			Tags:   rtags,
			Group:  groups[r.intn(len(groups))],
		}
		records[i] = rec
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = appendRecord(buf, &rec)
	}
	buf = append(buf, ']')
	return records, buf
}

func appendRecord(dst []byte, rec *Record) []byte {
	dst = append(dst, `{"id":`...)
	dst = appendInt(dst, rec.ID)
	dst = append(dst, `,"name":`...)
	dst = appendJSONString(dst, rec.Name)
	dst = append(dst, `,"score":`...)
	dst = appendFloat(dst, rec.Score)
	dst = append(dst, `,"active":`...)
	dst = appendBool(dst, rec.Active)
	dst = append(dst, `,"tags":`...)
	dst = appendStringArray(dst, rec.Tags)
	dst = append(dst, `,"group":`...)
	dst = appendJSONString(dst, rec.Group)
	return append(dst, '}')
}

// Records returns an array of record objects and its typed value.
func Records() ([]byte, []Record) {
	recordsOnce.Do(func() {
		recordValues, recordsJSON = generateRecords(RecordCount, 4)
	})
	return recordsJSON, recordValues
}

func generateFeed(count int) (Feed, []byte) {
	r := newRNG(5)
	hashtagPool := []string{"go", "json", "simd", "bench", "parser", "data"}
	feed := Feed{
		Count:    int64(count),
		Query:    "benchmark",
		Statuses: make([]Status, count),
	}
	buf := make([]byte, 0, count*380)
	buf = append(buf, `{"count":`...)
	buf = appendInt(buf, int64(count))
	buf = append(buf, `,"query":"benchmark","statuses":[`...)
	for i := range feed.Statuses {
		screen := "user_" + itoa(i%257)
		text := "status " + itoa(i) + " from " + screen
		switch i % 4 {
		case 0:
			text += ` "quoted" and \ backslash`
		case 1:
			text += " with\nnewline and\ttab"
		case 2:
			text += " caf\u00e9 \u6771\u4eac \U0001F680"
		default:
			text += " plain ascii text"
		}
		user := User{
			ID:         1000000000000000 + int64(i)*7919,
			ScreenName: screen,
			Verified:   i%7 == 0,
			Followers:  int64(r.intn(1000000)),
		}
		hashtags := make([]string, 0, 2)
		if i%3 != 0 {
			hashtags = append(hashtags, hashtagPool[i%len(hashtagPool)])
		}
		if i%5 == 0 {
			hashtags = append(hashtags, hashtagPool[(i+2)%len(hashtagPool)])
		}
		urls := make([]string, 0, 1)
		if i%4 == 1 {
			urls = append(urls, "https://example.com/item/"+itoa(i))
		}
		entities := Entities{Hashtags: hashtags, Urls: urls}
		status := Status{
			ID:            2000000000000000 + int64(i)*104729,
			Text:          text,
			CreatedAt:     "2026-12-21T12:00:00Z",
			RetweetCount:  int64(i % 97),
			FavoriteCount: int64(i % 53),
			User:          user,
			Entities:      entities,
		}
		feed.Statuses[i] = status
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = appendStatus(buf, &status)
	}
	buf = append(buf, "]}"...)
	return feed, buf
}

func appendStatus(dst []byte, s *Status) []byte {
	dst = append(dst, `{"id":`...)
	dst = appendInt(dst, s.ID)
	dst = append(dst, `,"text":`...)
	dst = appendJSONString(dst, s.Text)
	dst = append(dst, `,"created_at":`...)
	dst = appendJSONString(dst, s.CreatedAt)
	dst = append(dst, `,"retweet_count":`...)
	dst = appendInt(dst, s.RetweetCount)
	dst = append(dst, `,"favorite_count":`...)
	dst = appendInt(dst, s.FavoriteCount)
	dst = append(dst, `,"user":{"id":`...)
	dst = appendInt(dst, s.User.ID)
	dst = append(dst, `,"screen_name":`...)
	dst = appendJSONString(dst, s.User.ScreenName)
	dst = append(dst, `,"verified":`...)
	dst = appendBool(dst, s.User.Verified)
	dst = append(dst, `,"followers":`...)
	dst = appendInt(dst, s.User.Followers)
	dst = append(dst, `},"entities":{"hashtags":`...)
	dst = appendStringArray(dst, s.Entities.Hashtags)
	dst = append(dst, `,"urls":`...)
	dst = appendStringArray(dst, s.Entities.Urls)
	return append(dst, `}}`...)
}

// FeedJSON returns a twitter-like feed object and its typed value.
func FeedJSON() ([]byte, Feed) {
	feedOnce.Do(func() {
		feedValue, feedJSON = generateFeed(FeedStatusCount)
	})
	return feedJSON, feedValue
}

// Nested returns an array of nested objects, arrays, and scalars.
func Nested() []byte {
	nestedOnce.Do(func() {
		buf := make([]byte, 0, NestedCount*80+2)
		buf = append(buf, '[')
		for i := range NestedCount {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = append(buf, `{"a":{"x":`...)
			buf = appendInt(buf, int64(i))
			buf = append(buf, `,"y":`...)
			buf = appendInt(buf, -int64(i))
			buf = append(buf, `},"b":[true,false,null],"c":"s`...)
			buf = appendInt(buf, int64(i%13))
			buf = append(buf, `","d":[[1,2,3],[4,5,6]]}`...)
		}
		buf = append(buf, ']')
		nestedJSON = buf
	})
	return nestedJSON
}

// NDJSON returns newline-delimited record objects and typed values.
func NDJSON() ([]byte, []Record) {
	ndjsonOnce.Do(func() {
		_, records := Records()
		ndjsonValues = records[:NDJSONRecordCount]
		buf := make([]byte, 0, NDJSONRecordCount*160)
		for i := range ndjsonValues {
			if i > 0 {
				buf = append(buf, '\n')
			}
			buf = appendRecord(buf, &ndjsonValues[i])
		}
		ndjsonJSON = buf
	})
	return ndjsonJSON, ndjsonValues
}

// MalformedSmall returns a small invalid JSON document.
func MalformedSmall() []byte {
	return []byte(`{"a":[1,2,3,],"b":"unterminated}`)
}

// MalformedLarge returns a truncated record array.
func MalformedLarge() []byte {
	malformedLargeOnce.Do(func() {
		data, _ := Records()
		cut := len(data) * 3 / 4
		malformedLargeJSON = append([]byte(nil), data[:cut]...)
	})
	return malformedLargeJSON
}

// LoadCorpus reads the shared jsonchecker pass and fail JSON fixtures. Files
// with _EXCLUDE or .ndjson names are skipped. fail41_toolarge.json is skipped
// because DOM rejects it while On-Demand validation accepts the finite big
// integer token.
func LoadCorpus(dir string) (pass, fail []Document, err error) {
	load := func(pattern string, skip func(string) bool) ([]Document, error) {
		files, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return nil, err
		}
		docs := make([]Document, 0, len(files))
		for _, path := range files {
			name := filepath.Base(path)
			if skip != nil && skip(name) {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			docs = append(docs, Document{Name: name, Data: data})
		}
		return docs, nil
	}
	pass, err = load("pass*.json", func(name string) bool {
		return strings.Contains(name, "_EXCLUDE")
	})
	if err != nil {
		return nil, nil, err
	}
	fail, err = load("fail*.json", func(name string) bool {
		return strings.Contains(name, "_EXCLUDE") || name == "fail41_toolarge.json"
	})
	if err != nil {
		return nil, nil, err
	}
	return pass, fail, nil
}
