package decode

import (
	"encoding/base64"
	"reflect"

	"github.com/sleepingeight/sj"
)

// ByteSliceError reports a byte-slice target with a JSON string value that
// is not valid base64. Corrupt holds the base64 package error. Type is the
// target slice type. Offset is the byte offset just after the JSON string
// token.
type ByteSliceError struct {
	Corrupt error
	Type    reflect.Type
	Offset  int64
}

// Error returns the base64 error text.
func (e *ByteSliceError) Error() string { return e.Corrupt.Error() }

// Unwrap returns the base64 error so errors.As reaches base64.CorruptInputError.
func (e *ByteSliceError) Unwrap() error { return e.Corrupt }

// decodeByteSliceAt decodes a JSON string or a JSON array of byte values
// into rv, whose element kind is uint8. The string uses base64 standard
// encoding and requires padding.
func decodeByteSliceAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	total := it.count()
	if pos >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	switch it.byteAt(pos) {
	case '"':
		s, err := ctx.stringAt(it, pos)
		if err != nil {
			return 0, err
		}
		b, derr := base64.StdEncoding.DecodeString(s)
		if derr != nil {
			off := int64(it.at(pos+1)) + 1
			return 0, &ByteSliceError{Corrupt: derr, Type: rv.Type(), Offset: off}
		}
		if b == nil {
			b = []byte{}
		}
		rv.SetBytes(b)
		return pos + 2, nil
	case '[':
		return decodeSliceAt(it, pos, rv, ctx)
	default:
		return 0, sj.ErrorAt(sj.CodeIncorrectType, int64(it.at(pos)))
	}
}
