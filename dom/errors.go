package dom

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
