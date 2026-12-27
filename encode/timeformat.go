package encode

import (
	"time"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// appendTimeRFC3339Fast writes a quoted RFC 3339 timestamp identical to
// time.Time.AppendText at base+p and returns the end position. When the
// timestamp needs the standard library error path, it returns -1 without a
// complete result. That condition is a year outside [0,9999] or a zone hour
// of 24 or more; the caller can then resubmit the value to Time.AppendText.
//
// The fast path formats the date directly from the Unix seconds and zone
// offset with the two-digit tables. It does not use the general layout
// engine of time.
func appendTimeRFC3339Fast(base unsafe.Pointer, p int, t time.Time) int {
	if t.IsZero() && t.Location() == time.UTC {
		// The zero time is `"0001-01-01T00:00:00Z"`, the value most
		// zero-valued time.Time fields encode to.
		number.PutLittle64(unsafe.Add(base, p), 0x31302d3130303022)
		number.PutLittle64(unsafe.Add(base, p+8), 0x303a30305431302d)
		number.PutLittle64(unsafe.Add(base, p+14), 0x225a30303a30303a)
		return p + 22
	}
	sec := t.Unix()
	_, off := t.Zone()
	// Any timestamp that can format as RFC 3339 lies well inside this range;
	// fall back for the rest so the offset addition cannot overflow.
	if sec < -(1<<40) || off < -(1<<24) || off > 1<<24 {
		return -1
	}
	local := sec + int64(off)
	days := local / 86400
	sod := local - days*86400
	if sod < 0 {
		days--
		sod += 86400
	}
	z := days + 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era--
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := int(yoe + era*400)
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	day := doy - (153*mp+2)/5 + 1
	month := mp + 3
	if mp >= 10 {
		month = mp - 9
		y++
	}
	if y < 0 || y > 9999 {
		return -1
	}
	zone := int64(off / 60)
	zoneNeg := zone < 0
	if zoneNeg {
		zone = -zone
	}
	if off != 0 && zone/60 >= 24 {
		return -1
	}
	hour := sod / 3600
	rem := sod - hour*3600
	minute := rem / 60
	second := rem - minute*60

	*(*byte)(unsafe.Add(base, p)) = '"'
	p++
	number.WriteFourDigits(unsafe.Add(base, p), uint32(y))
	*(*byte)(unsafe.Add(base, p+4)) = '-'
	put2Digits(unsafe.Add(base, p+5), int(month))
	*(*byte)(unsafe.Add(base, p+7)) = '-'
	put2Digits(unsafe.Add(base, p+8), int(day))
	*(*byte)(unsafe.Add(base, p+10)) = 'T'
	put2Digits(unsafe.Add(base, p+11), int(hour))
	*(*byte)(unsafe.Add(base, p+13)) = ':'
	put2Digits(unsafe.Add(base, p+14), int(minute))
	*(*byte)(unsafe.Add(base, p+16)) = ':'
	put2Digits(unsafe.Add(base, p+17), int(second))
	p += 19
	if ns := t.Nanosecond(); ns != 0 {
		*(*byte)(unsafe.Add(base, p)) = '.'
		h := uint32(ns / 1000000)
		*(*byte)(unsafe.Add(base, p+1)) = byte('0' + h/100)
		put2Digits(unsafe.Add(base, p+2), int(h%100))
		m := uint32((ns / 1000) % 1000)
		*(*byte)(unsafe.Add(base, p+4)) = byte('0' + m/100)
		put2Digits(unsafe.Add(base, p+5), int(m%100))
		l := uint32(ns % 1000)
		*(*byte)(unsafe.Add(base, p+7)) = byte('0' + l/100)
		put2Digits(unsafe.Add(base, p+8), int(l%100))
		end := p + 10
		for *(*byte)(unsafe.Add(base, end-1)) == '0' {
			end--
		}
		p = end
	}
	if off == 0 {
		*(*byte)(unsafe.Add(base, p)) = 'Z'
		p++
	} else {
		if zoneNeg {
			*(*byte)(unsafe.Add(base, p)) = '-'
		} else {
			*(*byte)(unsafe.Add(base, p)) = '+'
		}
		put2Digits(unsafe.Add(base, p+1), int(zone/60))
		*(*byte)(unsafe.Add(base, p+3)) = ':'
		put2Digits(unsafe.Add(base, p+4), int(zone%60))
		p += 6
	}
	*(*byte)(unsafe.Add(base, p)) = '"'
	return p + 1
}

// put2Digits writes the zero-padded two-digit form of v (0 <= v < 100).
func put2Digits(p unsafe.Pointer, v int) {
	if v < 10 {
		*(*byte)(p) = '0'
		*(*byte)(unsafe.Add(p, 1)) = byte('0' + v)
		return
	}
	number.PutLittle16(p, number.OneOrTwoDigitsAt(uint64(v)))
}
