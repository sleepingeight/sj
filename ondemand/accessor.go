package ondemand

import (
	"bytes"
	"math"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// Uint32 returns the value as uint32, with narrow-integer range semantics.
func (v Value) Uint32() (uint32, error) {
	u, err := v.narrowUint(math.MaxUint32)
	if err != nil {
		return 0, err
	}
	return uint32(u), nil
}

// Int32 returns the value as int32, with narrow-integer range semantics.
func (v Value) Int32() (int32, error) {
	i, err := v.narrowInt(math.MinInt32, math.MaxInt32)
	if err != nil {
		return 0, err
	}
	return int32(i), nil
}

// Uint16 returns the value as uint16, with narrow-integer range semantics.
func (v Value) Uint16() (uint16, error) {
	u, err := v.narrowUint(math.MaxUint16)
	if err != nil {
		return 0, err
	}
	return uint16(u), nil
}

// Int16 returns the value as int16, with narrow-integer range semantics.
func (v Value) Int16() (int16, error) {
	i, err := v.narrowInt(math.MinInt16, math.MaxInt16)
	if err != nil {
		return 0, err
	}
	return int16(i), nil
}

// Uint8 returns the value as uint8, with narrow-integer range semantics.
func (v Value) Uint8() (uint8, error) {
	u, err := v.narrowUint(math.MaxUint8)
	if err != nil {
		return 0, err
	}
	return uint8(u), nil
}

// Int8 returns the value as int8, with narrow-integer range semantics.
func (v Value) Int8() (int8, error) {
	i, err := v.narrowInt(math.MinInt8, math.MaxInt8)
	if err != nil {
		return 0, err
	}
	return int8(i), nil
}

func (v Value) narrowUint(max uint64) (uint64, error) {
	if v.it != nil && uint(v.start) < uint(v.it.idxLen) && v.it.byteAt(v.start) == '-' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	switch num.Kind {
	case NumUint64:
		if num.U64 > max {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		return num.U64, nil
	case NumInt64:
		if num.I64 < 0 {
			return 0, staticError(sjerr.CodeIncorrectType)
		}
		if uint64(num.I64) > max {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		return uint64(num.I64), nil
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

func (v Value) narrowInt(min, max int64) (int64, error) {
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	switch num.Kind {
	case NumInt64:
		if num.I64 < min || num.I64 > max {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		return num.I64, nil
	case NumUint64:
		if num.U64 > math.MaxInt64 {
			return 0, staticError(sjerr.CodeIncorrectType)
		}
		if int64(num.U64) > max {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		return int64(num.U64), nil
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Float32 returns the value as float32, rounding directly to binary32.
func (v Value) Float32() (float32, error) {
	if err := v.checkPresent(); err != nil {
		return 0, err
	}
	it := v.it
	start := it.at(v.start)
	c := it.b[start]
	if !number.ODNumberStartByte[c] {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	neg := int(((uint32(c) ^ 45) - 1) >> 31)
	if j := start + neg; j < it.n {
		if f, ok := number.ParseODFloat32Head(it.b, it.n, neg, j); ok {
			it.advanceAt(v.start)
			return f, nil
		}
	}
	f, advanced, err := number.ParseODFloat32(it.b, start, it.n)
	if advanced {
		it.advanceAt(v.start)
	}
	if err != nil {
		return 0, publicError(err)
	}
	it.advanceAt(v.start)
	return f, nil
}

// IsString reports whether the value is a string.
func (v Value) IsString() (bool, error) {
	if err := v.checkPresent(); err != nil {
		return false, err
	}
	return v.it.byteAt(v.start) == '"', nil
}

// IsNegative reports whether the value is a number token starting with '-'.
func (v Value) IsNegative() bool {
	if v.it == nil || v.start >= v.it.count() {
		return false
	}
	return v.it.byteAt(v.start) == '-'
}

// IsInteger reports whether the value is an integer token.
func (v Value) IsInteger() (bool, error) {
	if err := v.checkPresent(); err != nil {
		return false, err
	}
	it := v.it
	c := it.byteAt(v.start)
	start := it.at(v.start)
	if c != '-' && (c < '0' || c > '9') {
		return false, errAt(sjerr.CodeNumber, int64(start))
	}
	end := start
	for end < it.n && !number.NumberTerminators[it.b[end]] {
		end++
	}
	p := start
	if it.b[p] == '-' {
		p++
	}
	digitStart := p
	for p < end && it.b[p] >= '0' && it.b[p] <= '9' {
		p++
	}
	if p == digitStart {
		return false, errAt(sjerr.CodeNumber, int64(start))
	}
	return p == end, nil
}

// NumberType classifies the value's number token without converting it.
func (v Value) NumberType() (NumKind, error) {
	if err := v.checkPresent(); err != nil {
		return 0, err
	}
	it := v.it
	c := it.byteAt(v.start)
	start := it.at(v.start)
	if c != '-' && (c < '0' || c > '9') {
		return 0, errAt(sjerr.CodeNumber, int64(start))
	}
	end := start
	for end < it.n && !number.NumberTerminators[it.b[end]] {
		end++
	}
	neg := c == '-'
	p := start
	if neg {
		p++
	}
	ds := p
	for p < end && it.b[p] >= '0' && it.b[p] <= '9' {
		p++
	}
	if p == ds {
		return 0, errAt(sjerr.CodeNumber, int64(start))
	}
	if p < end {
		return NumFloat64, nil
	}
	digits := it.b[ds:p]
	dc := len(digits)
	if neg {
		if dc > 19 || (dc == 19 && bytes.Compare(digits, []byte("9223372036854775808")) > 0) {
			return NumBigInt, nil
		}
		return NumInt64, nil
	}
	if dc > 20 || (dc == 20 && bytes.Compare(digits, []byte("18446744073709551616")) >= 0) {
		return NumBigInt, nil
	}
	if dc == 20 || (dc == 19 && bytes.Compare(digits, []byte("9223372036854775808")) >= 0) {
		return NumUint64, nil
	}
	return NumInt64, nil
}

// CurrentDepth returns the nesting depth of this value: the root has depth 1,
// its container children depth 2, and so on. It returns 0 after fatal errors.
func (v Value) CurrentDepth() int {
	if v.it == nil || v.it.isDead() || v.start >= v.it.count() {
		return 0
	}
	d := 1
	inStr := false
	for i := 0; i < v.start; i++ {
		c := v.it.byteAt(i)
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '{', '[':
			d++
		case '}', ']':
			d--
		}
	}
	if d < 0 {
		return 0
	}
	return d
}

// AtEnd reports whether a scalar or object cursor has been consumed to the end
// of its value without a fatal error. Root arrays are not tracked by the
// shared iterator cursor and report false, matching the old port.
func (v Value) AtEnd() bool {
	it := v.it
	if it == nil || it.isDead() || v.start >= it.count() {
		return false
	}
	if it.pos >= it.count() {
		return true
	}
	cur, ok := it.lookupObjectCursor(v.start)
	if !ok || cur.pendingValue {
		return false
	}
	end, err := v.skipValue(v.start)
	return err == nil && cur.pos >= end-1 && end >= it.count()
}
