package sj

import (
	"bytes"
	"io"
	"os"
	"slices"
	"unsafe"
)

// Padding is the number of zero bytes required after JSON input by padded
// parsing APIs.
const Padding = 64

var _zeroPadding [Padding]byte

// errIO is the shared error returned when file loading fails.
var errIO = &Error{Code: CodeIO, Offset: -1}

// padInput copies src into a reused buffer of len(src)+Padding with a zero
// tail and returns the padded slice plus the real length.
func padInput(dst, src []byte) ([]byte, int) {
	n := len(src)
	need := n + Padding
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	copy(dst, src)
	copy(dst[n:need], _zeroPadding[:])
	return dst, n
}

// padInputContent copies src into dst with room for padding and extends the
// slice to include the padding bytes without clearing them. It is for parser
// internal buffers whose padding consumers never read past the content.
func padInputContent(dst, src []byte) ([]byte, int) {
	n := len(src)
	need := n + Padding
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	copy(dst, src)
	return dst, n
}

// stringBytesView returns a read-only byte view of s without copying. The
// result is valid only while s is live and must not be modified.
func stringBytesView(s string) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// removeUTF8BOM advances past a leading UTF-8 byte order mark without copying.
func removeUTF8BOM(b []byte, n int) ([]byte, int) {
	if n >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return b[3:], n - 3
	}
	return b, n
}

// PageSize returns the system memory page size in bytes. It returns 4096 when
// the size cannot be determined.
func PageSize() int {
	if size := os.Getpagesize(); size > 0 {
		return size
	}
	return 4096
}

// LoadFile reads a whole file and returns it ready to parse, with Padding zero
// bytes appended. It returns an error with CodeIO when the file cannot be
// read.
func LoadFile(path string) (padded []byte, err error) {
	f, openErr := os.Open(path)
	if openErr != nil {
		return nil, errIO
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			padded = nil
			err = errIO
		}
	}()

	info, statErr := f.Stat()
	if statErr != nil {
		return nil, errIO
	}
	if info.Mode().IsRegular() {
		size := info.Size()
		maxSize := int64(int(^uint(0)>>1) - Padding)
		if size < 0 || size > maxSize {
			return nil, errIO
		}
		n := int(size)
		out := make([]byte, n+Padding)
		if _, readErr := io.ReadFull(f, out[:n]); readErr != nil {
			return nil, errIO
		}
		return out, nil
	}

	data, readErr := io.ReadAll(f)
	if readErr != nil {
		return nil, errIO
	}
	out, _ := padInput(nil, data)
	return out, nil
}

// LoadPaddedString reads a whole file as a PaddedString.
func LoadPaddedString(path string) (PaddedString, error) {
	padded, err := LoadFile(path)
	if err != nil {
		return nil, err
	}
	return PaddedString(padded), nil
}

// Pad returns a padded copy of s with len(s)+Padding bytes and a zero tail.
func Pad(s string) []byte {
	padded := make([]byte, len(s)+Padding)
	copy(padded, s)
	return padded
}

// PadBytes returns a PaddedView over b padded with space bytes. Trailing JSON
// whitespace already in b counts toward the padding, and the view length
// excludes the spaces added.
func PadBytes(b []byte) PaddedView {
	existing := 0
	for _, c := range slices.Backward(b) {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			existing++
		} else {
			break
		}
	}
	needed := 0
	if existing < Padding {
		needed = Padding - existing
	}
	extended := make([]byte, len(b), len(b)+needed)
	copy(extended, b)
	for i := 0; i < needed; i++ {
		extended = append(extended, ' ')
	}
	return PaddedView{b: extended[:len(b)], capacity: len(extended)}
}

// PadWithReserve returns a PaddedView over b whose capacity covers
// len(b)+Padding. If b has spare capacity, it reuses the backing array and
// zeroes the padding region. Otherwise it copies b into a fresh allocation.
func PadWithReserve(b []byte) PaddedView {
	if cap(b)-len(b) < Padding {
		grown := make([]byte, len(b), len(b)+Padding)
		copy(grown, b)
		b = grown
	}
	full := b[:len(b)+Padding]
	clear(full[len(b):])
	return PaddedView{b: b, capacity: cap(b)}
}

// PaddedString is JSON input with Padding zero bytes appended, ready for
// ParsePadded and IteratePadded. Convert it to []byte where a plain slice is
// needed.
type PaddedString []byte

// NewPaddedString returns a padded copy of b.
func NewPaddedString(b []byte) PaddedString {
	padded, _ := padInput(nil, b)
	return PaddedString(padded)
}

// NewPaddedStringFromString returns a padded copy of s.
func NewPaddedStringFromString(s string) PaddedString {
	return PaddedString(Pad(s))
}

// NewPaddedStringSize returns a PaddedString with n zero content bytes.
func NewPaddedStringSize(n int) PaddedString {
	if n < 0 {
		n = 0
	}
	return PaddedString(make([]byte, n+Padding))
}

// Swap exchanges the contents of p and other.
func (p *PaddedString) Swap(other *PaddedString) {
	*p, *other = *other, *p
}

// Append appends b to the content and keeps the zero padding after it.
func (p *PaddedString) Append(b []byte) {
	length := p.Len()
	out := make([]byte, length+len(b)+Padding)
	copy(out, p.Bytes())
	copy(out[length:], b)
	*p = PaddedString(out)
}

// View returns a PaddedView over the same allocation.
func (p PaddedString) View() PaddedView {
	return PaddedView{b: p.Bytes(), capacity: cap(p)}
}

// Len returns the content length, excluding padding.
func (p PaddedString) Len() int {
	if len(p) < Padding {
		return 0
	}
	return len(p) - Padding
}

// Capacity returns the allocated length, including padding.
func (p PaddedString) Capacity() int { return cap(p) }

// Padding returns the number of allocated bytes past the content.
func (p PaddedString) Padding() int {
	diff := cap(p) - p.Len()
	if diff < 0 {
		return 0
	}
	return diff
}

// Bytes returns the content without padding.
func (p PaddedString) Bytes() []byte { return p[:p.Len()] }

// String returns the content as a string.
func (p PaddedString) String() string { return string(p.Bytes()) }

// WriteTo writes the content without padding to w.
func (p PaddedString) WriteTo(w io.Writer) (int64, error) {
	n, err := w.Write(p.Bytes())
	return int64(n), err
}

// PaddedView describes content bytes plus a promised allocation capacity that
// includes padding. The zero value is an empty view. Bytes returns the
// content, and PaddedBytes returns the full underlying allocation when the
// slice capacity allows, suitable for ParsePadded and IteratePadded.
type PaddedView struct {
	b        []byte
	capacity int
}

// NewPaddedViewString returns a view over a padded copy of s with capacity
// covering the content plus Padding.
func NewPaddedViewString(s string) PaddedView {
	padded := Pad(s)
	return PaddedView{b: padded[:len(s)], capacity: len(padded)}
}

// NewPaddedView returns a view of b with the given capacity in bytes, clamped
// to at least len(b). The caller promises the underlying allocation really
// has that capacity.
func NewPaddedView(b []byte, capacity int) PaddedView {
	if capacity < len(b) {
		capacity = len(b)
	}
	return PaddedView{b: b, capacity: capacity}
}

// Len returns the content length, excluding padding.
func (v PaddedView) Len() int { return len(v.b) }

// Capacity returns the promised allocated length, including padding.
func (v PaddedView) Capacity() int { return v.capacity }

// Padding returns the number of allocated bytes past the content.
func (v PaddedView) Padding() int { return v.capacity - len(v.b) }

// Bytes returns the content without padding.
func (v PaddedView) Bytes() []byte { return v.b }

// String returns the content as a string.
func (v PaddedView) String() string { return string(v.b) }

// WriteTo writes the content without padding to w.
func (v PaddedView) WriteTo(w io.Writer) (int64, error) {
	n, err := w.Write(v.b)
	return int64(n), err
}

// PaddedBytes returns the content plus up to Padding bytes from the
// underlying allocation, suitable for ParsePadded and IteratePadded. It
// returns just the content when the allocation does not extend that far.
func (v PaddedView) PaddedBytes() []byte {
	end := min(len(v.b)+Padding, v.capacity)
	if end <= cap(v.b) {
		return v.b[:end]
	}
	return v.b
}

// HasSufficientPadding reports whether the view has at least Padding bytes
// past the content, or enough trailing JSON whitespace to stand in for the
// missing padding.
func (v PaddedView) HasSufficientPadding() bool {
	if v.Padding() >= Padding {
		return true
	}
	missing := Padding - v.Padding()
	if len(v.b) < missing {
		return false
	}
	for _, c := range v.b[len(v.b)-missing:] {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// UseTrailingWhitespaceAsPadding shortens the content by the missing padding
// amount when trailing JSON whitespace can stand in for padding, and reports
// whether it did.
func (v *PaddedView) UseTrailingWhitespaceAsPadding() bool {
	if v.Padding() >= Padding || !v.HasSufficientPadding() {
		return false
	}
	v.b = v.b[:len(v.b)-(Padding-v.Padding())]
	return true
}

// SliceAt returns the index-th document-aligned slice of data. Blocks of
// blockSize bytes snap forward to just past the next delimiter, so a document
// is never split. A slice wholly inside a longer document is empty. The
// returned view keeps the trailing delimiter.
func SliceAt(data PaddedView, delimiter byte, blockSize, index int) PaddedView {
	size := data.Len()
	if blockSize <= 0 || index < 0 || index > size/blockSize {
		return PaddedView{}
	}
	rawBegin := index * blockSize
	if rawBegin >= size {
		return PaddedView{}
	}
	begin := 0
	if rawBegin != 0 {
		blockEnd := size
		if size-rawBegin > blockSize {
			blockEnd = rawBegin + blockSize
		}
		p := bytes.IndexByte(data.b[rawBegin:blockEnd], delimiter)
		if p < 0 {
			return PaddedView{}
		}
		begin = rawBegin + p + 1
	}
	end := size
	if size-rawBegin > blockSize {
		if p := bytes.IndexByte(data.b[rawBegin+blockSize:], delimiter); p >= 0 {
			end = rawBegin + blockSize + p + 1
		}
	}
	if begin >= end {
		return PaddedView{}
	}
	return PaddedView{b: data.b[begin:end], capacity: data.capacity - begin}
}

// RemoveUTF8BOM drops a leading UTF-8 byte order mark and reports whether one
// was present.
func (v *PaddedView) RemoveUTF8BOM() bool {
	if len(v.b) < 3 || v.b[0] != 0xef || v.b[1] != 0xbb || v.b[2] != 0xbf {
		return false
	}
	v.b = v.b[3:]
	v.capacity -= 3
	return true
}

// PaddedStringBuilder builds byte strings with Padding zero bytes of padding.
// Its zero value is ready to use.
type PaddedStringBuilder struct {
	buf []byte
}

// NewPaddedStringBuilder creates a builder with room for capacity bytes.
func NewPaddedStringBuilder(capacity int) *PaddedStringBuilder {
	if capacity < 0 {
		capacity = 0
	}
	return &PaddedStringBuilder{buf: make([]byte, 0, capacity+Padding)}
}

// Append adds bytes to the builder.
func (b *PaddedStringBuilder) Append(data []byte) *PaddedStringBuilder {
	need := len(b.buf) + len(data) + Padding
	if cap(b.buf) < need {
		capacity := max(cap(b.buf)*2, need)
		next := make([]byte, len(b.buf), capacity)
		copy(next, b.buf)
		b.buf = next
	}
	b.buf = append(b.buf, data...)
	return b
}

// AppendString adds a string to the builder.
func (b *PaddedStringBuilder) AppendString(s string) *PaddedStringBuilder {
	need := len(b.buf) + len(s) + Padding
	if cap(b.buf) < need {
		capacity := max(cap(b.buf)*2, need)
		next := make([]byte, len(b.buf), capacity)
		copy(next, b.buf)
		b.buf = next
	}
	b.buf = append(b.buf, s...)
	return b
}

// Len returns the number of content bytes, excluding padding.
func (b *PaddedStringBuilder) Len() int { return len(b.buf) }

// Reset clears the content and keeps the allocated buffer for reuse.
func (b *PaddedStringBuilder) Reset() { b.buf = b.buf[:0] }

// BuildPaddedString returns a padded copy without changing the builder.
func (b *PaddedStringBuilder) BuildPaddedString() PaddedString {
	return PaddedString(b.Build())
}

// Build returns a padded copy without changing the builder.
func (b *PaddedStringBuilder) Build() []byte {
	out := make([]byte, len(b.buf)+Padding)
	copy(out, b.buf)
	return out
}

// ConvertPaddedString returns the padded content as a PaddedString and
// transfers the builder's buffer.
func (b *PaddedStringBuilder) ConvertPaddedString() PaddedString {
	return PaddedString(b.Convert())
}

// Convert returns the padded content and transfers the builder's buffer.
func (b *PaddedStringBuilder) Convert() []byte {
	length := len(b.buf)
	if cap(b.buf) < length+Padding {
		out := make([]byte, length+Padding)
		copy(out, b.buf)
		b.buf = nil
		return out
	}
	out := b.buf[:length+Padding]
	clear(out[length:])
	b.buf = nil
	return out
}
