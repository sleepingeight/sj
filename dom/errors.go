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
		if e.Offset < 0 {
			return staticError(e.Code)
		}
		return sj.ErrorAt(sj.Code(e.Code), e.Offset)
	}
	return err
}

var errIO = sj.ErrorAt(sj.CodeIO, -1)

var staticErrors = func() [sjerr.CodeNumCodes]sj.Error {
	var errs [sjerr.CodeNumCodes]sj.Error
	for c := range int(sjerr.CodeNumCodes) {
		errs[c] = sj.Error{Code: sj.Code(c), Offset: -1}
	}
	return errs
}()

// staticError returns a shared public error with the exact code and unknown
// offset. Callers must not modify the returned error.
func staticError(code sjerr.Code) *sj.Error {
	if code >= 0 && code < sjerr.CodeNumCodes {
		return &staticErrors[code]
	}
	return sj.ErrorAt(sj.Code(code), -1)
}
