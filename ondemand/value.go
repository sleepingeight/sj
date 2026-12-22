package ondemand

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strconv"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func errorsAsInternal(err error) (*sjerr.Error, bool) {
	return errors.AsType[*sjerr.Error](err)
}

func (v Value) checkPresent() error {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) {
		n := 0
		if v.it != nil {
			n = v.it.n
		}
		return errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	if v.it.err != sjerr.CodeOK {
		return errAt(v.it.err, v.it.errOff)
	}
	return nil
}

func containsBackslash(b []byte) bool {
	return bytes.IndexByte(b, '\\') >= 0
}

// validateStringToken checks a string value's escapes without consuming it.
func (v Value) validateStringToken() error {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) ||
		it.byteAt(v.start) != '"' || it.noBackslash {
		return nil
	}
	start, end, err := v.stringBounds(v.start)
	if err != nil {
		return err
	}
	return validateEscapedString(it.b, start, end)
}

func (v Value) stringBounds(pos int) (start, end int, err error) {
	it := v.it
	if pos+1 >= it.idxLen {
		return 0, 0, errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start = it.at(pos)
	end = it.at(pos+1) + 1
	if start < 0 || end > it.n || start+1 > end {
		return 0, 0, errAt(sjerr.CodeTape, int64(start))
	}
	return start, end, nil
}

func (v Value) decodeStringToken(pos int) (string, error) {
	it := v.it
	if it == nil || uint(pos) >= uint(it.idxLen) {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	start, end, err := v.stringBounds(pos)
	if err != nil {
		return "", err
	}
	body := it.b[start+1 : end-1]
	if it.noBackslash || !containsBackslash(body) {
		return it.copyString(body), nil
	}
	out, err := sjstrings.UnescapeString(it.b, start, end, it.scratch[:0])
	it.scratch = out
	if err != nil {
		return "", publicError(err)
	}
	return it.copyString(out), nil
}

func (v Value) decodeStringTokenBytes(pos int) ([]byte, error) {
	it := v.it
	if it == nil || uint(pos) >= uint(it.idxLen) {
		return nil, staticError(sjerr.CodeIncorrectType)
	}
	start, end, err := v.stringBounds(pos)
	if err != nil {
		return nil, err
	}
	body := it.b[start+1 : end-1]
	if len(body) == 0 || it.noBackslash || !containsBackslash(body) {
		return body, nil
	}
	baseScratch := len(it.viewScratch)
	out, err := sjstrings.UnescapeString(it.b, start, end, it.viewScratch)
	if err != nil {
		return nil, publicError(err)
	}
	it.viewScratch = out
	return out[baseScratch:], nil
}

// String returns the value as an owned string that remains valid after the
// input or document is reused.
func (v Value) String() (string, error) {
	if v.it != nil && v.it.err != sjerr.CodeOK {
		return "", errAt(v.it.err, v.it.errOff)
	}
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) || v.it.byteAt(v.start) != '"' {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	if v.it.pos != v.start {
		return "", errAt(sjerr.CodeOutOfOrderIteration, int64(v.it.at(v.start)))
	}
	out, err := v.decodeStringToken(v.start)
	if err != nil {
		return "", err
	}
	v.it.advanceAt(v.start)
	return out, nil
}

// StringBytes returns the decoded string bytes without copying. The result
// borrows the document input or a per-document decode buffer and stays valid
// until the document or parser is reused or a later decode grows that buffer.
func (v Value) StringBytes() ([]byte, error) {
	if v.it != nil && v.it.err != sjerr.CodeOK {
		return nil, errAt(v.it.err, v.it.errOff)
	}
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) || v.it.byteAt(v.start) != '"' {
		return nil, staticError(sjerr.CodeIncorrectType)
	}
	if v.it.pos != v.start {
		return nil, errAt(sjerr.CodeOutOfOrderIteration, int64(v.it.at(v.start)))
	}
	out, err := v.decodeStringTokenBytes(v.start)
	if err != nil {
		return nil, err
	}
	v.it.advanceAt(v.start)
	return out, nil
}

// Bool returns the value as bool.
func (v Value) Bool() (bool, error) {
	if kind, _, ok := v.cachedScalar(); ok {
		switch kind {
		case scalarTrue:
			v.it.advanceAt(v.start)
			return true, nil
		case scalarFalse:
			v.it.advanceAt(v.start)
			return false, nil
		}
	}
	if err := v.checkPresent(); err != nil {
		return false, err
	}
	it := v.it
	start := it.at(v.start)
	c := it.b[start]
	switch c {
	case 't':
		if start+4 > it.n || binary.LittleEndian.Uint32(it.b[start:]) != 0x65757274 {
			return false, staticError(sjerr.CodeIncorrectType)
		}
		if end := start + 4; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
			return false, staticError(sjerr.CodeIncorrectType)
		}
		it.advanceAt(v.start)
		return true, nil
	case 'f':
		if start+5 > it.n || binary.LittleEndian.Uint32(it.b[start:]) != 0x736c6166 ||
			it.b[start+4] != 'e' {
			return false, staticError(sjerr.CodeIncorrectType)
		}
		if end := start + 5; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
			return false, staticError(sjerr.CodeIncorrectType)
		}
		it.advanceAt(v.start)
		return false, nil
	}
	return false, staticError(sjerr.CodeIncorrectType)
}

func isStructuralOrWhitespace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', ',', ':', '[', ']', '{', '}':
		return true
	}
	return false
}

// IsNull reports whether the value is null.
func (v Value) IsNull() (bool, error) {
	if err := v.checkPresent(); err != nil {
		return false, err
	}
	it := v.it
	start := it.at(v.start)
	if it.b[start] != 'n' {
		return false, nil
	}
	if start+4 > it.n || binary.LittleEndian.Uint32(it.b[start:]) != 0x6c6c756e {
		return false, staticError(sjerr.CodeIncorrectType)
	}
	if end := start + 4; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
		return false, staticError(sjerr.CodeIncorrectType)
	}
	it.advanceAt(v.start)
	return true, nil
}

// Number parses the value as a number.
func (v Value) Number() (Number, error) {
	if err := v.checkPresent(); err != nil {
		return Number{}, err
	}
	it := v.it
	start := it.at(v.start)
	if num, ok := number.ParseODNumberFast(it.b, start, it.n); ok {
		it.advanceAt(v.start)
		if err := v.rootNumberTrailing(); err != nil {
			return Number{}, err
		}
		return numberFromInternal(num), nil
	}
	_, num, err := number.ParseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return Number{}, errAt(sjerr.CodeBigint, int64(start))
		}
		return Number{}, publicError(err)
	}
	it.advanceAt(v.start)
	if err := v.rootNumberTrailing(); err != nil {
		return Number{}, err
	}
	return numberFromInternal(num), nil
}

// rootNumberTrailing rejects extra tokens after a root number.
func (v Value) rootNumberTrailing() error {
	it := v.it
	if v.start == 0 && v.start+1 < it.idxLen {
		return errAt(sjerr.CodeTrailingContent, int64(it.at(v.start+1)))
	}
	return nil
}

func publicCode(err error) sjerr.Code {
	if err == nil {
		return sjerr.CodeOK
	}
	switch sj.CodeOf(err) {
	case sj.CodeBigint:
		return sjerr.CodeBigint
	case sj.CodeNumber:
		return sjerr.CodeNumber
	case sj.CodeNumberOutOfRange:
		return sjerr.CodeNumberOutOfRange
	case sj.CodeIncorrectType:
		return sjerr.CodeIncorrectType
	case sj.CodeTape:
		return sjerr.CodeTape
	case sj.CodeString:
		return sjerr.CodeString
	case sj.CodeUTF8:
		return sjerr.CodeUTF8
	default:
		if e, ok := errorsAsInternal(err); ok {
			return e.Code
		}
	}
	return sjerr.CodeUnexpected
}

// parseIntOnly parses an integer token with the C++ integer-getter rules:
// malformed tokens report CodeNumber, and tokens that do not fit the 64-bit
// integer range report CodeIncorrectType.
func (v Value) parseIntOnly() (Number, error) {
	if err := v.checkPresent(); err != nil {
		return Number{}, err
	}
	it := v.it
	start := it.at(v.start)
	c := it.byteAt(v.start)
	if c != '-' && (c < '0' || c > '9') {
		return Number{}, staticError(sjerr.CodeIncorrectType)
	}
	digit := start
	if c == '-' {
		digit++
	}
	if digit >= it.n || it.b[digit] < '0' || it.b[digit] > '9' {
		return Number{}, staticError(sjerr.CodeIncorrectType)
	}
	if num, ok := number.ParseODNumberFast(it.b, start, it.n); ok &&
		num.Kind != number.NumFloat64 {
		it.advanceAt(v.start)
		return numberFromInternal(num), nil
	}
	_, num, isFloat, err := number.ScanIntegerToken(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return Number{}, staticError(sjerr.CodeIncorrectType)
		}
		return Number{}, publicError(err)
	}
	if isFloat {
		return Number{}, staticError(sjerr.CodeIncorrectType)
	}
	it.advanceAt(v.start)
	return numberFromInternal(num), nil
}

// cachedScalar returns the root scalar parsed during the fast index build.
func (v Value) cachedScalar() (uint8, uint64, bool) {
	if v.start == 0 && v.it != nil {
		switch v.it.scalarKind {
		case scalarInt64, scalarUint64, scalarFloat64, scalarTrue, scalarFalse, scalarNull:
			return v.it.scalarKind, v.it.scalarVal, true
		}
	}
	return scalarNone, 0, false
}

// Int64 returns the value as int64. Float tokens are rejected.
func (v Value) Int64() (int64, error) {
	if kind, val, ok := v.cachedScalar(); ok {
		switch kind {
		case scalarInt64:
			v.it.advanceAt(v.start)
			return int64(val), nil
		case scalarUint64:
			if val <= math.MaxInt64 {
				v.it.advanceAt(v.start)
				return int64(val), nil
			}
			return 0, staticError(sjerr.CodeIncorrectType)
		}
	}
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	return num.Int64()
}

// Uint64 returns the value as uint64. Float and negative tokens are rejected.
func (v Value) Uint64() (uint64, error) {
	if kind, val, ok := v.cachedScalar(); ok {
		switch kind {
		case scalarUint64:
			v.it.advanceAt(v.start)
			return val, nil
		case scalarInt64:
			if n := int64(val); n >= 0 {
				v.it.advanceAt(v.start)
				return uint64(n), nil
			}
			return 0, staticError(sjerr.CodeIncorrectType)
		}
	}
	if v.it != nil && uint(v.start) < uint(v.it.idxLen) && v.it.byteAt(v.start) == '-' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	return num.Uint64()
}

// Float64 returns the value as float64.
func (v Value) Float64() (float64, error) {
	if kind, val, ok := v.cachedScalar(); ok {
		switch kind {
		case scalarFloat64:
			v.it.advanceAt(v.start)
			return math.Float64frombits(val), nil
		case scalarInt64:
			v.it.advanceAt(v.start)
			return float64(int64(val)), nil
		case scalarUint64:
			v.it.advanceAt(v.start)
			return float64(val), nil
		}
	}
	if err := v.checkPresent(); err != nil {
		return 0, err
	}
	it := v.it
	start := it.at(v.start)
	if !number.ODNumberStartByte[it.b[start]] {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if f, ok := number.ParseODFloat64Fast(it.b, start, it.n); ok {
		if math.IsInf(f, 0) {
			return 0, errAt(sjerr.CodeNumber, int64(start))
		}
		it.advanceAt(v.start)
		return f, nil
	}
	end, code, off := number.ScanNumberStatus(it.b, start, it.n)
	if code != sjerr.CodeOK {
		return 0, publicError(errAt(code, off))
	}
	// Very long mantissas and exponents fall back to the correctly
	// rounded standard library parser, as C++ falls back to strtod.
	f, perr := strconv.ParseFloat(string(it.b[start:end]), 64)
	if math.IsInf(f, 0) || (perr != nil && !errors.Is(perr, strconv.ErrRange)) {
		return 0, errAt(sjerr.CodeNumber, int64(start))
	}
	it.advanceAt(v.start)
	return f, nil
}

func (v Value) numberInString() (Number, error) {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) || v.it.byteAt(v.start) != '"' {
		return Number{}, staticError(sjerr.CodeIncorrectType)
	}
	b, err := v.decodeStringTokenBytes(v.start)
	if err != nil {
		return Number{}, err
	}
	end, scanErr := number.ScanNumber(b, 0, len(b))
	if scanErr != nil {
		return Number{}, publicError(scanErr)
	}
	if end != len(b) {
		return Number{}, errAt(sjerr.CodeNumber, int64(v.it.at(v.start)))
	}
	num, parseErr := number.ParseNumberValue(b, 0, end)
	if parseErr != nil {
		return Number{}, publicError(parseErr)
	}
	v.it.advanceAt(v.start)
	return numberFromInternal(num), nil
}

// Int64InString parses an int64 stored inside a JSON string.
func (v Value) Int64InString() (int64, error) {
	num, err := v.numberInString()
	if err != nil {
		return 0, err
	}
	return num.Int64()
}

// Uint64InString parses a uint64 stored inside a JSON string.
func (v Value) Uint64InString() (uint64, error) {
	num, err := v.numberInString()
	if err != nil {
		return 0, err
	}
	return num.Uint64()
}

// Float64InString parses a float64 stored inside a JSON string.
func (v Value) Float64InString() (float64, error) {
	num, err := v.numberInString()
	if err != nil {
		return 0, err
	}
	return num.Float64(), nil
}

// NumberInString parses a Number stored inside a JSON string.
func (v Value) NumberInString() (Number, error) { return v.numberInString() }
