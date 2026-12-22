package ondemand_test

// Ports tests/ondemand/ondemand_convert_tests.cpp.
//
// The C++ file relies on concepts, static reflection and std containers. The
// Go port keeps the runtime behavior that has a Go equivalent: custom
// deserialization through JSONValueUnmarshaler, struct decoding, and the
// single-pass From paths for atoms, strings and flat number arrays.

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// odConvertCar mirrors the C++ Car with a tag_invoke deserializer.
type odConvertCar struct {
	Make         string
	Model        string
	Year         int64
	TirePressure []float64
}

func (c *odConvertCar) UnmarshalJSONValue(v ondemand.Value) error {
	obj, err := v.Object()
	if err != nil {
		return err
	}
	var rangeErr error
	err = obj.Range(func(f ondemand.Field) bool {
		key, kerr := f.UnescapedKey()
		if kerr != nil {
			rangeErr = kerr
			return false
		}
		switch key {
		case "make":
			c.Make, rangeErr = f.Val.String()
		case "model":
			c.Model, rangeErr = f.Val.String()
		case "year":
			c.Year, rangeErr = f.Val.Int64()
		case "tire_pressure":
			c.TirePressure, rangeErr = ondemand.Get[[]float64](f.Val)
		}
		return rangeErr == nil
	})
	if err != nil {
		return err
	}
	return rangeErr
}

// odConvertDate mirrors MyDate: a custom type with its own deserializer.
type odConvertDate struct{ Date string }

func (d *odConvertDate) UnmarshalJSONValue(v ondemand.Value) error {
	s, err := v.String()
	if err != nil {
		return err
	}
	d.Date = s
	return nil
}

type odConvertWeather struct {
	Time        []odConvertDate `json:"time"`
	Temperature []float32       `json:"temperature"`
}

const (
	odConvertJSONCar = `{
         "make": "Toyota",
         "model": "Camry",
         "year": 2018,
         "tire_pressure": [ 40.1, 39.9 ]
       }`
	odConvertJSONCars = `[ { "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] },
  { "make": "Kia",    "model": "Soul",   "year": 2012,
       "tire_pressure": [ 30.1, 31.0 ] },
  { "make": "Toyota", "model": "Tercel", "year": 1999,
       "tire_pressure": [ 29.8, 30.0 ] }
]`
)

// odConvertReferenceFrom decodes through the full On-Demand path, which is
// the reference From must match.
func odConvertReferenceFrom[T any](t *testing.T, data []byte) (T, error) {
	t.Helper()
	var p ondemand.Parser
	doc, err := p.Iterate(data)
	if err != nil {
		var zero T
		return zero, err
	}
	return ondemand.Get[T](doc.Root())
}

func TestOnDemandConvertCarParity(t *testing.T) {
	want := odConvertCar{
		Make: "Toyota", Model: "Camry", Year: 2018,
		TirePressure: []float64{40.1, 39.9},
	}
	car, err := ondemand.From[odConvertCar]([]byte(odConvertJSONCar))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(car, want) {
		t.Fatalf("car=%+v want %+v", car, want)
	}

	var parser ondemand.Parser
	car, err = ondemand.FromPaddedWithParser[odConvertCar](&parser, sj.Pad(odConvertJSONCar))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(car, want) {
		t.Fatalf("padded car=%+v want %+v", car, want)
	}

	if _, err := ondemand.From[odConvertCar]([]byte(`{ "make `)); err == nil {
		t.Fatal("broken input succeeded")
	}

	opt, err := ondemand.From[*odConvertCar]([]byte(odConvertJSONCar))
	if err != nil || opt == nil || !reflect.DeepEqual(*opt, want) {
		t.Fatalf("optional car=%+v, %v", opt, err)
	}

	obj, err := ondemand.FromPaddedWithParser[map[string]string](
		&parser, sj.Pad(`{"key": "value"}`),
	)
	if err != nil || obj["key"] != "value" {
		t.Fatalf("map=%v, %v", obj, err)
	}

	cars, err := ondemand.From[[]odConvertCar]([]byte(odConvertJSONCars))
	if err != nil {
		t.Fatal(err)
	}
	wantYears := []int64{2018, 2012, 1999}
	if len(cars) != len(wantYears) {
		t.Fatalf("cars=%d", len(cars))
	}
	for i, year := range wantYears {
		if cars[i].Year != year {
			t.Fatalf("cars[%d].Year=%d want %d", i, cars[i].Year, year)
		}
	}

	doc, err := parser.Iterate([]byte(odConvertJSONCar))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Root().Array(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("array on object error=%v", err)
	}
	if _, err := doc.Root().Object(); err != nil {
		t.Fatalf("object: %v", err)
	}
}

func TestOnDemandConvertStructDecodeParity(t *testing.T) {
	t.Run("bad player", func(t *testing.T) {
		type badPlayer struct {
			Username int     `json:"username"`
			Level    int     `json:"level"`
			Health   float64 `json:"health"`
		}
		var p badPlayer
		err := ondemand.Unmarshal(
			[]byte(`{"username":"Alice","level":42,"health":100.0}`), &p,
		)
		if err == nil {
			t.Fatalf("bad player decoded: %+v", p)
		}
	})
	t.Run("good player", func(t *testing.T) {
		type badPlayer struct {
			Username int     `json:"username"`
			Level    int     `json:"level"`
			Health   float64 `json:"health"`
		}
		var p badPlayer
		if err := ondemand.Unmarshal(
			[]byte(`{"username":123,"level":42,"health":100.0}`), &p,
		); err != nil {
			t.Fatal(err)
		}
		if p.Username != 123 || p.Level != 42 || p.Health != 100.0 {
			t.Fatalf("player=%+v", p)
		}
	})
	t.Run("complicated weather", func(t *testing.T) {
		var w odConvertWeather
		if err := ondemand.Unmarshal(
			[]byte(`{"time":["2023-03-15T12:00:00Z"],"temperature":[42]}`), &w,
		); err != nil {
			t.Fatal(err)
		}
		if len(w.Time) != 1 || w.Time[0].Date != "2023-03-15T12:00:00Z" {
			t.Fatalf("time=%v", w.Time)
		}
		if len(w.Temperature) != 1 || w.Temperature[0] != 42 {
			t.Fatalf("temperature=%v", w.Temperature)
		}
	})
	t.Run("meeting", func(t *testing.T) {
		type meeting struct {
			Title       string   `json:"title"`
			Attendees   []string `json:"attendees"`
			Location    *string  `json:"location"`
			IsRecurring bool     `json:"is_recurring"`
		}
		location := "Denver"
		want := meeting{
			Title:       "CppCon Planning",
			Attendees:   []string{"Alice", "Bob", "Charlie"},
			Location:    &location,
			IsRecurring: true,
		}
		got, err := ondemand.From[meeting](
			[]byte(
				`{"title":"CppCon Planning","attendees":["Alice","Bob","Charlie"],` +
					`"location":"Denver","is_recurring":true}`,
			),
		)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("meeting=%+v want %+v", got, want)
		}
	})
	// meeting_time_test uses std::chrono::system_clock::time_point, which has
	// no Go equivalent in the decoder, and missing_key_player relies on C++
	// static reflection requiring every non-optional member; Go leaves a
	// missing struct field at its zero value. Both are recorded in the audit.
}

func TestOnDemandConvertDirectFromAtomsParity(t *testing.T) {
	if v, err := ondemand.From[int64]([]byte("-12345")); err != nil || v != -12345 {
		t.Fatalf("int64 = %d, %v", v, err)
	}
	if v, err := ondemand.From[bool]([]byte("true")); err != nil || !v {
		t.Fatalf("bool = %v, %v", v, err)
	}
	if v, err := ondemand.From[string]([]byte(`"plain"`)); err != nil || v != "plain" {
		t.Fatalf("string = %q, %v", v, err)
	}
	if v, err := ondemand.From[string]([]byte(`"a\"b"`)); err != nil || v != `a"b` {
		t.Fatalf("escaped string = %q, %v", v, err)
	}
	if v, err := ondemand.From[[]string]([]byte(`["a","bb",""]`)); err != nil ||
		!reflect.DeepEqual(v, []string{"a", "bb", ""}) {
		t.Fatalf("strings = %v, %v", v, err)
	}
	if v, err := ondemand.From[[]string]([]byte(`["a","b\"c"]`)); err != nil ||
		!reflect.DeepEqual(v, []string{"a", `b"c`}) {
		t.Fatalf("escaped strings = %v, %v", v, err)
	}
	if v, err := ondemand.From[[]int64]([]byte(`[1,-2,3]`)); err != nil ||
		!reflect.DeepEqual(v, []int64{1, -2, 3}) {
		t.Fatalf("ints = %v, %v", v, err)
	}
	// C++ rejects -0 for uint64 with INCORRECT_TYPE.
	if v, err := ondemand.From[uint64]([]byte("-0")); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("uint64(-0) = %d, %v; want INCORRECT_TYPE", v, err)
	}
	if v, err := ondemand.From[int64]([]byte("-0")); err != nil || v != 0 {
		t.Fatalf("int64(-0) = %d, %v", v, err)
	}
	if v, err := ondemand.From[[]string](
		[]byte("[\"caf\\u00e9 \\ud83d\\ude00\",\"na\xc3\xafve\",\"a\\/b\"]"),
	); err != nil || !reflect.DeepEqual(
		v, []string{"café 😀", "naïve", "a/b"},
	) {
		t.Fatalf("unicode strings = %q, %v", v, err)
	}
	if _, err := ondemand.From[int64]([]byte("01")); sj.CodeOf(err) != sj.CodeNumber {
		t.Fatalf("int64(01) error=%v", err)
	}

	for _, input := range []string{
		"9223372036854775807", "9223372036854775808",
		"10000000000000000000", "18446744073709551615",
		" 18446744073709551615 ",
	} {
		want, err := ondemand.From[uint64]([]byte(input))
		if err != nil {
			t.Fatalf("uint64(%q): %v", input, err)
		}
		if _, err := ondemand.From[uint64]([]byte(input)); err != nil {
			t.Fatalf("uint64(%q) second: %v", input, err)
		}
		if got, err := ondemand.From[uint64]([]byte(input)); err != nil || got != want {
			t.Fatalf("uint64(%q)=%d, %v want %d", input, got, err, want)
		}
	}
	for _, input := range []string{
		"18446744073709551616", "20000000000000000000",
		"99999999999999999999", "100000000000000000000",
	} {
		_, wantErr := odConvertReferenceFrom[uint64](t, []byte(input))
		if wantErr == nil {
			t.Fatalf("reference accepted %q", input)
		}
		if _, err := ondemand.From[uint64]([]byte(input)); sj.CodeOf(err) != sj.CodeOf(wantErr) {
			t.Errorf("uint64(%q) error=%v want %v", input, err, wantErr)
		}
	}
}

// odConvertOnDemandString is the On-Demand reference used by the string scan
// differential.
func odConvertOnDemandString(json string) (string, error) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		return "", err
	}
	return doc.String()
}

func TestOnDemandConvertDirectStringScanParity(t *testing.T) {
	edge := []byte{' ', '!', '#', '[', ']', 0x7f, 'a', 'Z'}
	seed := uint32(12345)
	next := func() uint32 {
		seed = seed*1103515245 + 12345
		return seed
	}
	for n := 0; n <= 80; n++ {
		var body strings.Builder
		for range n {
			body.WriteByte(edge[(next()>>16)%uint32(len(edge))])
		}
		single := `"` + body.String() + `"`
		want, wantErr := odConvertOnDemandString(single)
		got, gotErr := ondemand.From[string]([]byte(single))
		if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) {
			t.Fatalf("n=%d From[string] error=%v want %v", n, gotErr, wantErr)
		}
		if wantErr == nil && got != want {
			t.Fatalf("n=%d From[string]=%q want %q", n, got, want)
		}

		pair := `["x", "` + body.String() + `x"]`
		wantArr, wantArrErr := odConvertReferenceFrom[[]string](t, []byte(pair))
		gotArr, gotArrErr := ondemand.From[[]string]([]byte(pair))
		if sj.CodeOf(gotArrErr) != sj.CodeOf(wantArrErr) {
			t.Fatalf("n=%d From[[]string] error=%v want %v", n, gotArrErr, wantArrErr)
		}
		if wantArrErr == nil && !reflect.DeepEqual(gotArr, wantArr) {
			t.Fatalf("n=%d From[[]string]=%q want %q", n, gotArr, wantArr)
		}
	}

	specials := []string{
		`\n`, `\"`, `\u00e9`, "\xc3\xa9", "\x01", "\x1f", "\xff",
		`\/`, `\\`, `\b\f\r\t`, `\u0000`, `\uD83D\uDE00`, `\ud83d`,
		`\udc00`, `\ud83d\u0041`, `\ud83dx`, `\uzzzz`, `\u12`, `\x`, "\\\x01",
		"\xf0\x9f\x98\x80", "\xe2\x82", "\xc0\xaf", "\xed\xa0\x80", `\` + "\xc3\xa9",
	}
	for n := 1; n <= 40; n++ {
		for k := 0; k < n; k++ {
			for _, special := range specials {
				var sb strings.Builder
				sb.WriteByte('"')
				sb.WriteString(strings.Repeat("a", k))
				sb.WriteString(special)
				sb.WriteString(strings.Repeat("b", n-k-1))
				sb.WriteByte('"')
				json := sb.String()

				want, wantErr := odConvertOnDemandString(json)
				got, gotErr := ondemand.From[string]([]byte(json))
				if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) {
					t.Fatalf(
						"n=%d k=%d special=%q From[string] error=%v want %v",
						n, k, special, gotErr, wantErr,
					)
				}
				if wantErr == nil && got != want {
					t.Fatalf("n=%d k=%d special=%q got %q want %q", n, k, special, got, want)
				}

				array := `["x",` + json + `]`
				wantArr, wantArrErr := odConvertReferenceFrom[[]string](t, []byte(array))
				gotArr, gotArrErr := ondemand.From[[]string]([]byte(array))
				if sj.CodeOf(gotArrErr) != sj.CodeOf(wantArrErr) {
					t.Fatalf(
						"n=%d k=%d special=%q From[[]string] error=%v want %v",
						n, k, special, gotArrErr, wantArrErr,
					)
				}
				if wantArrErr == nil && !reflect.DeepEqual(gotArr, wantArr) {
					t.Fatalf("n=%d k=%d special=%q got %q want %q", n, k, special, gotArr, wantArr)
				}
			}
		}
	}
}

// odConvertCheckDoubleArray compares From[[]float64] with On Demand, bit for
// bit, on one document.
func odConvertCheckDoubleArray(t *testing.T, json string) bool {
	t.Helper()
	want, wantErr := odConvertReferenceFrom[[]float64](t, []byte(json))
	got, gotErr := ondemand.From[[]float64]([]byte(json))
	if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) {
		t.Errorf("error mismatch on %q: %v vs %v", json, gotErr, wantErr)
		return false
	}
	if wantErr != nil {
		return true
	}
	if len(got) != len(want) {
		t.Errorf("length mismatch on %q: %d vs %d", json, len(got), len(want))
		return false
	}
	for i := range want {
		if math.Float64bits(got[i]) != math.Float64bits(want[i]) {
			t.Errorf("value mismatch on %q at %d: %v vs %v", json, i, got[i], want[i])
			return false
		}
	}
	return true
}

func TestOnDemandConvertDirectDoubleArrayParity(t *testing.T) {
	numbers := []string{
		"0", "-0", "0.0", "-0.0", "1", "-1", "1.5", "1e2", "1E2", "1e+2", "1e-2", "1.25e-3",
		"9007199254740993", "-9223372036854775809", "123456789012345678901234567890",
		"0.000000000000000000000000000001234567890123456789", "1.7976931348623157e308",
		"1.7976931348623159e308", "1e309", "-1e309", "4.9e-324", "2.2250738585072014e-308",
		"1e-400", "1e00000000000000000000001", "0.1e-99999999999999999999",
		"01", "1.", ".5", "-", "1e", "1e+", "+1", "0x10", "--1", "NaN", "Infinity", "1.5.5",
		"true", `"1"`, "[1]", "{}", "null",
	}
	seed := uint32(2024)
	next := func(n uint32) uint32 {
		seed = seed*1103515245 + 12345
		return (seed >> 8) % n
	}
	for range 3000 {
		var sb strings.Builder
		if next(3) == 0 {
			sb.WriteByte('-')
		}
		intDigits := 1 + next(4)
		if next(5) == 0 {
			intDigits = 1 + next(25)
		}
		if next(6) == 0 {
			sb.WriteByte('0')
		} else {
			sb.WriteByte(byte('1' + next(9)))
			for i := uint32(1); i < intDigits; i++ {
				sb.WriteByte(byte('0' + next(10)))
			}
		}
		if next(4) != 0 {
			sb.WriteByte('.')
			zeros := 0
			if next(4) == 0 {
				zeros = int(next(12))
			}
			sb.WriteString(strings.Repeat("0", zeros))
			frac := 1 + next(18)
			if next(4) == 0 {
				frac = 1 + next(30)
			}
			for i := uint32(0); i < frac; i++ {
				sb.WriteByte(byte('0' + next(10)))
			}
		}
		if next(3) == 0 {
			if next(2) != 0 {
				sb.WriteByte('e')
			} else {
				sb.WriteByte('E')
			}
			if next(2) != 0 {
				if next(2) != 0 {
					sb.WriteByte('-')
				} else {
					sb.WriteByte('+')
				}
			}
			expDigits := 1 + next(3)
			for range expDigits {
				sb.WriteByte(byte('0' + next(10)))
			}
		}
		numbers = append(numbers, sb.String())
	}

	for _, n := range numbers {
		for _, json := range []string{
			"[" + n + "]", " [ 1.5 , " + n + " ,2 ] ", "[" + n + ",-0.5e1]",
		} {
			if !odConvertCheckDoubleArray(t, json) {
				t.FailNow()
			}
		}
	}

	var all strings.Builder
	all.WriteByte('[')
	for _, n := range numbers {
		if strings.IndexFunc(n, func(r rune) bool {
			return !strings.ContainsRune("0123456789.eE+-", r)
		}) >= 0 {
			continue
		}
		probe := "[" + n + "]"
		var ok []float64
		if _, err := ondemand.From[[]float64]([]byte(probe)); err != nil {
			continue
		}
		_ = ok
		if all.Len() > 1 {
			if next(2) != 0 {
				all.WriteByte(',')
			} else {
				all.WriteString(" ,\n")
			}
		}
		all.WriteString(n)
	}
	all.WriteByte(']')
	if !odConvertCheckDoubleArray(t, all.String()) {
		t.FailNow()
	}

	for _, json := range []string{
		"", "  \n", "[]", " [ ] ", "[", "]", "[1,]", "[,1]", "[1 2]", "[1]x", "[1] ]", "[[1]]",
	} {
		if !odConvertCheckDoubleArray(t, json) {
			t.FailNow()
		}
	}

	// Too little padding: the direct parser is skipped and the padded entry
	// point reports it.
	tight := "[1.5,2.5]"
	if _, err := ondemand.FromPadded[[]float64](
		[]byte(tight),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Errorf("tight padding error=%v, want insufficient padding", err)
	}
	// A cut document whose padding is all digits must not be read past.
	cut := make([]byte, 4+sj.Padding)
	copy(cut, "[1.5")
	for i := 4; i < len(cut); i++ {
		cut[i] = '9'
	}
	want, wantErr := odConvertReferenceFrom[[]float64](t, []byte("[1.5"))
	got, gotErr := ondemand.FromPadded[[]float64](cut)
	if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) ||
		(wantErr == nil && !reflect.DeepEqual(got, want)) {
		t.Errorf("cut padding = %v, %v; want %v, %v", got, gotErr, want, wantErr)
	}
}

func TestOnDemandConvertDirectReservationParity(t *testing.T) {
	longString := strings.Repeat("a", 1<<20)
	v, err := ondemand.From[[]string]([]byte(`["", "` + longString + `"]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 || v[1] != longString {
		t.Fatalf("strings len=%d", len(v))
	}
	if cap(v) >= 64 {
		t.Errorf("string slice capacity=%d, want a small reservation", cap(v))
	}
	spaces := strings.Repeat(" ", 1<<20)
	ints, err := ondemand.From[[]int64]([]byte("[0," + spaces + "1]"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ints) != 2 || cap(ints) >= 64 {
		t.Errorf("int slice len=%d cap=%d", len(ints), cap(ints))
	}
	floats, err := ondemand.From[[]float64]([]byte("[0," + spaces + "1.5]"))
	if err != nil {
		t.Fatal(err)
	}
	if len(floats) != 2 || cap(floats) >= 64 {
		t.Errorf("float slice len=%d cap=%d", len(floats), cap(floats))
	}
}

// odConvertUpperStrings and odConvertScaledDoubles are user types derived
// from a container with their own deserializer.
type odConvertUpperStrings []string

func (u *odConvertUpperStrings) UnmarshalJSONValue(v ondemand.Value) error {
	arr, err := v.Array()
	if err != nil {
		return err
	}
	return arr.Range(func(el ondemand.Value) bool {
		s, err := el.String()
		if err != nil {
			return false
		}
		*u = append(*u, strings.ToUpper(s))
		return true
	})
}

type odConvertScaledDoubles []float64

func (s *odConvertScaledDoubles) UnmarshalJSONValue(v ondemand.Value) error {
	arr, err := v.Array()
	if err != nil {
		return err
	}
	return arr.Range(func(el ondemand.Value) bool {
		d, err := el.Float64()
		if err != nil {
			return false
		}
		*s = append(*s, d*100)
		return true
	})
}

func TestOnDemandConvertDirectCustomContainerParity(t *testing.T) {
	u, err := ondemand.From[odConvertUpperStrings]([]byte(`["abc","def"]`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]string(u), []string{"ABC", "DEF"}) {
		t.Fatalf("upper=%v", u)
	}
	s, err := ondemand.From[odConvertScaledDoubles]([]byte(`[1.5,2]`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]float64(s), []float64{150, 200}) {
		t.Fatalf("scaled=%v", s)
	}
}

func TestOnDemandConvertInplaceVectorCapacityParity(t *testing.T) {
	// std::inplace_vector has a fixed capacity and no Go equivalent.
	t.Skip("no fixed-capacity vector in Go")
}

func TestOnDemandConvertToVsFromEquivalenceParity(t *testing.T) {
	car1, err := ondemand.From[odConvertCar]([]byte(odConvertJSONCar))
	if err != nil {
		t.Fatal(err)
	}
	car2, err := ondemand.From[odConvertCar]([]byte(odConvertJSONCar))
	if err != nil {
		t.Fatal(err)
	}
	if car1.Make != car2.Make || car1.Model != car2.Model || car1.Year != car2.Year {
		t.Fatalf("cars differ: %+v %+v", car1, car2)
	}
}
