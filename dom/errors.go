package dom

import (
	"errors"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// errAt converts an internal error code and offset to the public error type.
func errAt(code sjerr.Code, offset int64) error {
	if code == sjerr.CodeOK {
		return nil
	}
	return sj.ErrorAt(sj.Code(code), offset)
}

// publicError converts an internal error to the public error type while
// preserving code and offset. Non-internal errors pass through unchanged.
func publicError(err error) error {
	if err == nil {
		return nil
	}
	if e, ok := errors.AsType[*sjerr.Error](err); ok {
		return sj.ErrorAt(sj.Code(e.Code), e.Offset)
	}
	return err
}
