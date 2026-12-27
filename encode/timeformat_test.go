package encode

import (
	"math/rand"
	"testing"
	"time"
	"unsafe"
)

func TestAppendTimeRFC3339FastMatchesStdlib(t *testing.T) {
	zones := []*time.Location{
		time.UTC,
		time.FixedZone("UTC+05:30", 5*3600+30*60),
		time.FixedZone("UTC-08:00", -(8 * 3600)),
		time.FixedZone("odd", -30),
		time.FixedZone("odd2", 30),
		time.FixedZone("UTC+23:59", 23*3600+59*60),
		time.FixedZone("UTC-23:59", -(23*3600 + 59*60)),
		time.FixedZone("UTC+23:59:59", 23*3600+59*60+59),
		time.FixedZone("UTC-23:59:59", -(23*3600 + 59*60 + 59)),
		time.FixedZone("UTC+24:00", 24*3600),
		time.FixedZone("UTC-24:00", -(24 * 3600)),
		time.FixedZone("UTC+25:00", 25*3600),
	}
	mustMatch := func(tm time.Time) {
		want := make([]byte, 0, 64)
		want, err := tm.AppendText(want)
		if err != nil {
			// Error path must decline the fast path.
			buf := make([]byte, 64)
			base := unsafe.Pointer(unsafe.SliceData(buf))
			if end := appendTimeRFC3339Fast(base, 0, tm); end >= 0 {
				t.Fatalf("fast path accepted error time %v: %q", tm, buf[:end])
			}
			return
		}
		buf := make([]byte, 64)
		base := unsafe.Pointer(unsafe.SliceData(buf))
		end := appendTimeRFC3339Fast(base, 0, tm)
		if end < 0 {
			t.Fatalf("fast path declined valid time %v", tm)
		}
		got := buf[:end]
		want = append(append([]byte{'"'}, want...), '"')
		if string(got) != string(want) {
			t.Fatalf("time %v: got %q want %q", tm, got, want)
		}
	}
	fixed := []time.Time{
		{},
		time.Unix(0, 0).UTC(),
		time.Unix(-1, 0).UTC(),
		time.Unix(-62135596800, 0).UTC(), // 0001-01-01
		time.Unix(-62135596801, 0).UTC(),
		time.Unix(253402300799, 0).UTC(), // 9999-12-31T23:59:59
		time.Unix(253402300800, 0).UTC(),
		time.Date(2020, 2, 29, 12, 34, 56, 789000000, time.UTC),
		time.Date(1969, 12, 31, 23, 59, 59, 1, time.UTC),
	}
	for _, tm := range fixed {
		for _, loc := range zones {
			mustMatch(tm.In(loc))
		}
	}
	// The cases use dates on both sides of the years 0000 and 10000. At these
	// limits the calendar kernel meets the range limit of time.AppendText.
	for _, bound := range []int64{-62135596800, 253402300799} {
		for _, delta := range []int64{-2 * 86400, -86400, -1, 0, 1, 86400, 2 * 86400} {
			for _, loc := range zones {
				mustMatch(time.Unix(bound+delta, 0).In(loc))
			}
		}
	}
	r := rand.New(rand.NewSource(1))
	for range 2000 {
		off := r.Intn(50*3600) - 25*3600
		loc := time.FixedZone("rand", off)
		sec := r.Int63n(253402300800+62135596800+200000) - 62135596800 - 100000
		mustMatch(time.Unix(sec, int64(r.Intn(1000000000))).In(loc))
	}
	for range 20000 {
		sec := r.Int63n(253402300800+62135596800+200000) - 62135596800 - 100000
		ns := int64(r.Intn(1000000000))
		if r.Intn(3) == 0 {
			ns = 0
		}
		if r.Intn(4) == 0 {
			ns = ns / 1000000 * 1000000
		}
		loc := zones[r.Intn(len(zones))]
		tm := time.Unix(sec, ns).In(loc)
		mustMatch(tm)
	}
}
