package ondemand

import (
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
