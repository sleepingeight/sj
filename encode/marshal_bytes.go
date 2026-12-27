package encode

import "encoding/base64"

// base64Chunk is the largest byte slice that the encoder writes into the
// stream buffer at once. It is a multiple of 3, so chunk boundaries fall on
// base64 groups and the output matches a single call that encodes the slice.
const base64Chunk = 3 * 4000

// appendBase64 appends b as a quoted standard base64 string with padding.
func appendBase64(dst []byte, b []byte) []byte {
	dst = append(dst, '"')
	dst = base64.StdEncoding.AppendEncode(dst, b)
	return append(dst, '"')
}

// writeBase64 writes b as a quoted standard base64 string with padding. When a
// large slice goes to a streaming writer, the encoder writes it in chunks that
// each fit the stream buffer.
func (o *marshalOut) writeBase64(b []byte) {
	enc := base64.StdEncoding
	if o.w != nil && len(b) > base64Chunk {
		o.writeByte('"')
		for len(b) > 0 {
			n := min(len(b), base64Chunk)
			if !o.reserve(enc.EncodedLen(n)) {
				return
			}
			o.buf = enc.AppendEncode(o.buf, b[:n])
			b = b[n:]
		}
		o.writeByte('"')
		return
	}
	if !o.reserve(enc.EncodedLen(len(b)) + 2) {
		return
	}
	o.buf = append(o.buf, '"')
	o.buf = enc.AppendEncode(o.buf, b)
	o.buf = append(o.buf, '"')
}
