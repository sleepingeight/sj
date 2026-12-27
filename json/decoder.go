package json

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/decode"
)

// Decoder reads and decodes JSON values from an input stream. It mirrors
// encoding/json.Decoder. Decode calls use decode.Decoder until code uses an
// advanced option (UseNumber, DisallowUnknownFields, Token, More). After that,
// Decode continues through an encoding/json-compatible buffered path over the
// unread input.
type Decoder struct {
	r  io.Reader
	cr countingReader

	fast        decode.Decoder
	fastStarted bool
	fastUsed    bool

	std      *stdjson.Decoder
	stdBase  int64
	useNum   bool
	disallow bool
}

// NewDecoder returns a new decoder that reads from r.
func NewDecoder(r io.Reader) *Decoder {
	d := &Decoder{r: r}
	d.cr.r = r
	return d
}

// Decode reads the next JSON-encoded value from its input and stores it in
// the value that v points to.
func (d *Decoder) Decode(v any) error {
	if d.std != nil || d.useNum || d.disallow {
		dec := d.stdDecoder()
		return dec.Decode(v)
	}
	if !d.fastStarted {
		d.fast.Init(&d.cr)
		d.fastStarted = true
	}
	err := d.fast.Decode(v)
	d.fastUsed = true
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.EOF
		}
		code := sj.CodeOf(err)
		if code == sj.CodeIncomplete || code == sj.CodeUnclosedString {
			return io.ErrUnexpectedEOF
		}
		raw, whole := d.fast.AttemptedValue()
		var data []byte
		if whole {
			data = raw
			_, isSj := errors.AsType[*sj.Error](err)
			_, isBSE := errors.AsType[*decode.ByteSliceError](err)
			if isSj || isBSE {
				base := d.consumed() - int64(len(raw))
				opt := classifyOptions{base: max(base, 0), stream: true}
				if mapped := classifyError(sjCause(err), raw, v, opt); mapped != nil {
					return mapped
				}
			}
		}
		return mapUnmarshalError(err, data, v)
	}
	return nil
}

// UseNumber causes the Decoder to unmarshal a number into an interface value
// as Number, not float64.
func (d *Decoder) UseNumber() {
	d.useNum = true
	if d.std != nil {
		d.std.UseNumber()
	}
}

// DisallowUnknownFields causes the Decoder to return an error for an object
// key with no match in the non-ignored, non-exported fields of the
// destination. The Decoder reports this error only when the destination is a
// struct.
func (d *Decoder) DisallowUnknownFields() {
	d.disallow = true
	if d.std != nil {
		d.std.DisallowUnknownFields()
	}
}

// Token returns the next JSON token in the input stream. At the end of the
// input stream, Token returns nil, io.EOF.
func (d *Decoder) Token() (Token, error) {
	tok, err := d.stdDecoder().Token()
	if err != nil {
		return nil, err
	}
	if n, ok := tok.(stdjson.Number); ok {
		return Number(n), nil
	}
	return tok, nil
}

// More reports whether the current array or object has another element.
func (d *Decoder) More() bool {
	return d.stdDecoder().More()
}

// Buffered returns a reader of the unread data in the Decoder's buffer.
// The reader is valid until the next call to Decode.
func (d *Decoder) Buffered() io.Reader {
	if d.std != nil {
		return d.std.Buffered()
	}
	if d.fastStarted && d.fastUsed {
		return bytes.NewReader(d.fast.RemainingBytes())
	}
	return bytes.NewReader(nil)
}

// InputOffset returns the input stream byte offset of the current decoder
// position. The offset gives the location of the end of the most recently
// returned token and the start of the next token.
func (d *Decoder) InputOffset() int64 {
	if d.std != nil {
		return d.stdBase + d.std.InputOffset()
	}
	if d.fastStarted && d.fastUsed {
		return d.consumed()
	}
	return 0
}

// consumed returns the number of input bytes that the streaming decoder read,
// less the bytes in its unread buffer. The reader that counts bytes tracks
// reads only until stdDecoder wraps the raw reader. Thus consumed stays fixed
// after the handoff to the encoding/json-compatible decoder.
func (d *Decoder) consumed() int64 {
	return d.cr.n - int64(len(d.fast.RemainingBytes()))
}

// stdDecoder switches to the encoding/json-compatible decoder, or returns it
// when it is active. The call keeps unread buffered input from the streaming
// decoder.
func (d *Decoder) stdDecoder() *stdjson.Decoder {
	if d.std != nil {
		return d.std
	}
	var r io.Reader
	if d.fastStarted && d.fastUsed {
		rem := d.fast.RemainingBytes()
		d.stdBase = d.consumed()
		r = io.MultiReader(bytes.NewReader(rem), d.r)
	} else {
		r = d.r
	}
	d.std = stdjson.NewDecoder(r)
	if d.useNum {
		d.std.UseNumber()
	}
	if d.disallow {
		d.std.DisallowUnknownFields()
	}
	return d.std
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
