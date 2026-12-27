package decode

import (
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// validNumberString reports whether s matches the JSON number grammar.
func validNumberString(s string) bool {
	if s == "" {
		return false
	}
	b := unsafe.Slice(unsafe.StringData(s), len(s))
	end, code, _ := number.ScanNumberStatus(b, 0, len(b))
	return code == sj.CodeOK && end == len(b)
}

// decodeJSONNumberAt decodes a value into an encoding/json.Number with
// encoding/json semantics. A JSON number stores its literal text. A JSON
// string that contains a valid number stores that number. The null path
// handles null before dispatch and leaves the target unchanged.
func decodeJSONNumberAt(it *iterator, pos int, rv reflect.Value, _ *decodeContext) (int, error) {
	if pos >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	switch {
	case c == '"':
		s, next, err := it.stringAt(pos)
		if err != nil {
			return 0, err
		}
		if !validNumberString(s) {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		rv.SetString(s)
		return next, nil
	case c == '-' || (c >= '0' && c <= '9'):
		start := it.at(pos)
		end, code, off := number.ScanNumberStatus(it.b, start, it.n)
		if code != sj.CodeOK {
			return 0, errAt(code, off)
		}
		rv.SetString(string(it.b[start:end]))
		return pos + 1, nil
	}
	return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
}
