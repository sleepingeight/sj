package encode

import (
	stdjson "encoding/json"
	"reflect"
	"strconv"
)

// stdNumberType is encoding/json.Number, the type that the json facade aliases
// as its Number. It has no MarshalJSON method, because encoding/json in Go
// 1.27 encodes it through its jsontext hooks. The encoder recognizes the type
// by identity and writes its literal text directly.
var stdNumberType = reflect.TypeFor[stdjson.Number]()

// NumberLiteralError reports a json.Number whose text is not a valid JSON
// number literal.
type NumberLiteralError struct {
	Literal string
}

// Error reports the invalid literal the way encoding/json's Number hook does.
func (e *NumberLiteralError) Error() string {
	return "cannot parse " + strconv.Quote(e.Literal) + " as JSON number: " +
		strconv.ErrSyntax.Error()
}

// validNumberLiteral reports whether s matches the JSON number grammar.
func validNumberLiteral(s string) bool {
	i := 0
	n := len(s)
	if i < n && s[i] == '-' {
		i++
	}
	if i >= n {
		return false
	}
	switch {
	case s[i] == '0':
		i++
	case s[i] >= '1' && s[i] <= '9':
		i++
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	default:
		return false
	}
	if i < n && s[i] == '.' {
		i++
		if i >= n || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i >= n || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == n
}

// numberLiteral returns the text encoding/json writes for a Number value: an
// empty Number is 0, and any other text must be a valid JSON number.
func numberLiteral(s string) (string, error) {
	if s == "" {
		return "0", nil
	}
	if !validNumberLiteral(s) {
		return "", &NumberLiteralError{Literal: s}
	}
	return s, nil
}

// writeNumberLiteral writes a json.Number literal into the output sink.
func (o *marshalOut) writeNumberLiteral(s string) {
	lit, err := numberLiteral(s)
	if err != nil {
		o.fail(err)
		return
	}
	if !o.reserve(len(lit) + 1) {
		return
	}
	o.buf = append(o.buf, lit...)
}
