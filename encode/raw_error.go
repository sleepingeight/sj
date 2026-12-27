package encode

import (
	"errors"
	"fmt"
	"strconv"
)

// errRawUnexpectedEnd reports a raw JSON value that ends too early.
var errRawUnexpectedEnd = errors.New("unexpected end of JSON input")

// errRawInvalidJSON is the fallback when the compactor rejects a value but the
// diagnostic scan finds no specific syntax error.
var errRawInvalidJSON = errors.New("invalid JSON value")

// rawQuoteChar formats c as a single-quoted character literal the way
// encoding/json does in syntax errors.
func rawQuoteChar(c byte) string {
	if c == '\'' {
		return `'\''`
	}
	if c == '"' {
		return `'"'`
	}
	s := strconv.Quote(string(c))
	return "'" + s[1:len(s)-1] + "'"
}

func rawCharErr(c byte, context string) error {
	return fmt.Errorf("invalid character %s %s", rawQuoteChar(c), context)
}

// rawJSONError describes the first syntax error in src in the style of
// encoding/json. The code calls it only when appendCompactRaw rejects a value,
// so it favors clear diagnostics over speed.
func rawJSONError(src []byte) error {
	n := len(src)
	i := 0
	var stack []byte
	const (
		stValue = iota
		stArrFirst
		stObjFirst
		stKey
		stColon
		stAfterArr
		stAfterObj
		stAfterTop
	)
	state := stValue
	afterValue := func() int {
		if len(stack) == 0 {
			return stAfterTop
		}
		if stack[len(stack)-1] == '[' {
			return stAfterArr
		}
		return stAfterObj
	}
	for {
		i = rawSkipSpace(src, i)
		if i >= n {
			if state == stAfterTop {
				return errRawInvalidJSON
			}
			return errRawUnexpectedEnd
		}
		c := src[i]
		switch state {
		case stValue, stArrFirst:
			if state == stArrFirst && c == ']' {
				i++
				stack = stack[:len(stack)-1]
				state = afterValue()
				continue
			}
			var err error
			switch c {
			case '{':
				stack = append(stack, '{')
				i++
				state = stObjFirst
				continue
			case '[':
				stack = append(stack, '[')
				i++
				state = stArrFirst
				continue
			case '"':
				i, err = rawSkipErrorString(src, i)
			case 't':
				i, err = rawSkipErrorLiteral(src, i, "true")
			case 'f':
				i, err = rawSkipErrorLiteral(src, i, "false")
			case 'n':
				i, err = rawSkipErrorLiteral(src, i, "null")
			default:
				if c == '-' || c >= '0' && c <= '9' {
					i, err = rawSkipErrorNumber(src, i)
				} else {
					return rawCharErr(c, "looking for beginning of value")
				}
			}
			if err != nil {
				return err
			}
			state = afterValue()
		case stObjFirst, stKey:
			if state == stObjFirst && c == '}' {
				i++
				stack = stack[:len(stack)-1]
				state = afterValue()
				continue
			}
			if c != '"' {
				return rawCharErr(c, "looking for beginning of object key string")
			}
			var err error
			i, err = rawSkipErrorString(src, i)
			if err != nil {
				return err
			}
			state = stColon
		case stColon:
			if c != ':' {
				return rawCharErr(c, "after object key")
			}
			i++
			state = stValue
		case stAfterArr:
			switch c {
			case ',':
				i++
				state = stValue
			case ']':
				i++
				stack = stack[:len(stack)-1]
				state = afterValue()
			default:
				return rawCharErr(c, "after array element")
			}
		case stAfterObj:
			switch c {
			case ',':
				i++
				state = stKey
			case '}':
				i++
				stack = stack[:len(stack)-1]
				state = afterValue()
			default:
				return rawCharErr(c, "after object key:value pair")
			}
		case stAfterTop:
			return rawCharErr(c, "after top-level value")
		}
	}
}

// rawSkipErrorString validates the string token that starts at src[i] and
// returns the position after the quote that closes the token.
func rawSkipErrorString(src []byte, i int) (int, error) {
	n := len(src)
	i++ // the quote that opens the string
	for i < n {
		c := src[i]
		switch {
		case c == '"':
			return i + 1, nil
		case c == '\\':
			i++
			if i >= n {
				return i, errRawUnexpectedEnd
			}
			e := src[i]
			switch e {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				i++
			case 'u':
				i++
				for range 4 {
					if i >= n {
						return i, errRawUnexpectedEnd
					}
					if !isHexRaw(src[i]) {
						return i, rawCharErr(src[i], "in \\u hexadecimal character escape")
					}
					i++
				}
			default:
				return i, rawCharErr(e, "in string escape code")
			}
		case c < 0x20:
			return i, rawCharErr(c, "in string literal")
		default:
			i++
		}
	}
	return i, errRawUnexpectedEnd
}

// rawSkipErrorLiteral validates the literal lit (true, false, or null) that
// starts at src[i].
func rawSkipErrorLiteral(src []byte, i int, lit string) (int, error) {
	for k := 1; k < len(lit); k++ {
		if i+k >= len(src) {
			return i, errRawUnexpectedEnd
		}
		if src[i+k] != lit[k] {
			return i + k, fmt.Errorf("invalid character %s in literal %s (expecting %s)",
				rawQuoteChar(src[i+k]), lit, rawQuoteChar(lit[k]))
		}
	}
	return i + len(lit), nil
}

// rawSkipErrorNumber validates the number that starts at src[i].
func rawSkipErrorNumber(src []byte, i int) (int, error) {
	n := len(src)
	if src[i] == '-' {
		i++
		if i >= n {
			return i, errRawUnexpectedEnd
		}
		if src[i] < '0' || src[i] > '9' {
			return i, rawCharErr(src[i], "in numeric literal")
		}
	}
	switch {
	case src[i] == '0':
		i++
	case src[i] >= '1' && src[i] <= '9':
		i++
		for i < n && src[i] >= '0' && src[i] <= '9' {
			i++
		}
	default:
		return i, rawCharErr(src[i], "in numeric literal")
	}
	if i < n && src[i] == '.' {
		i++
		if i >= n {
			return i, errRawUnexpectedEnd
		}
		if src[i] < '0' || src[i] > '9' {
			return i, rawCharErr(src[i], "after decimal point in numeric literal")
		}
		i++
		for i < n && src[i] >= '0' && src[i] <= '9' {
			i++
		}
	}
	if i < n && (src[i] == 'e' || src[i] == 'E') {
		i++
		if i >= n {
			return i, errRawUnexpectedEnd
		}
		if src[i] == '+' || src[i] == '-' {
			i++
			if i >= n {
				return i, errRawUnexpectedEnd
			}
		}
		if src[i] < '0' || src[i] > '9' {
			return i, rawCharErr(src[i], "in exponent of numeric literal")
		}
		i++
		for i < n && src[i] >= '0' && src[i] <= '9' {
			i++
		}
	}
	return i, nil
}
