package dom

import (
	"io"
	"os"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

const maxParserCapacity = int(min(uint64(1<<32-1), uint64(int(^uint(0)>>1)-sj.Padding)))

// Allocate sets initial capacity hints for parser scratch buffers. An explicit
// hint can exceed MaxCapacity, but hints above the supported platform limit
// are ignored.
func (p *Parser) Allocate(capacity int, maxDepth int) {
	if capacity > maxParserCapacity {
		return
	}
	if capacity > 0 {
		indexCap, tapeCap, numsCap, strsCap := requiredCapacities(capacity)
		if cap(p.indexes) < indexCap {
			p.indexes = make([]uint32, 0, indexCap)
		}
		if cap(p.doc.tape) < tapeCap {
			p.doc.tape = make([]uint64, 0, tapeCap)
		}
		if cap(p.doc.nums) < numsCap {
			p.doc.nums = make([]uint64, 0, numsCap)
		}
		if cap(p.doc.strs) < strsCap {
			p.doc.strs = make([]byte, 0, strsCap)
		}
		p.doc.setStorage(p.doc.tape[:0], p.doc.nums[:0], p.doc.strs[:0])
		p.capacity = max(p.capacity, capacity)
		depth := p.MaxDepth
		if maxDepth > 0 {
			depth = maxDepth
		}
		stackCap := depth
		if stackCap <= 0 {
			stackCap = defaultMaxDepth
		}
		if stackCap > 65536 {
			stackCap = 65536
		}
		if bound := capacity/2 + 2; bound < stackCap {
			stackCap = bound
		}
		if stackCap < 1 {
			stackCap = 1
		}
		if cap(p.asmStack) < 4*stackCap {
			p.asmStack = make([]uint64, 4*stackCap)
		}
		scratchEntries := min(capacity+2, 4096)
		if cap(p.asmEscs) < 3*scratchEntries {
			p.asmEscs = make([]uint64, 3*scratchEntries)
		}
	}
	if maxDepth > 0 {
		p.MaxDepth = maxDepth
	}
}

// Capacity returns the largest input size in bytes the parser has prepared
// for, or zero before use. Parsing accounts for at least 32 bytes and smaller
// inputs do not shrink this value.
func (p *Parser) Capacity() int { return p.capacity }

// MaxCapacity returns the input byte limit for automatic growth.
func (p *Parser) MaxCapacity() int {
	if p.maxCapacity == 0 {
		return maxParserCapacity
	}
	return p.maxCapacity
}

// SetMaxCapacity sets the limit for automatic growth, clamped to the supported
// range of 32 bytes through the platform limit. It does not shrink existing
// capacity.
func (p *Parser) SetMaxCapacity(capacity int) {
	p.maxCapacity = min(max(capacity, minDOMCapacity), maxParserCapacity)
}

func (p *Parser) prepareCapacity(n int) error {
	needed := max(n, minDOMCapacity)
	if needed > p.capacity {
		if needed > p.MaxCapacity() {
			return staticError(sjerr.CodeCapacity)
		}
		p.capacity = needed
	}
	return nil
}

// MaxNestingDepth returns the effective nesting limit. A nonpositive MaxDepth
// selects the default limit.
func (p *Parser) MaxNestingDepth() int {
	if p.MaxDepth > 0 {
		return p.MaxDepth
	}
	return defaultMaxDepth
}

func parserStringBytes(s string) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

func removeUTF8BOM(b []byte, n int) ([]byte, int) {
	if n >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return b[3:], n - 3
	}
	return b, n
}

// Parse parses b as one JSON document and returns its root element. The
// returned element holds decoded copies and does not reference b.
func (p *Parser) Parse(b []byte) (Element, error) {
	if err := p.prepareCapacity(len(b)); err != nil {
		return Element{}, err
	}
	return p.parseInput(b, len(b))
}

// ParseUnpadded parses b without copying it. The caller must not modify b
// during the call.
func (p *Parser) ParseUnpadded(b []byte) (Element, error) {
	if err := p.prepareCapacity(len(b)); err != nil {
		return Element{}, err
	}
	return p.parseInput(b, len(b))
}

// ParseString parses s as one JSON document without copying it.
func (p *Parser) ParseString(s string) (Element, error) {
	return p.Parse(parserStringBytes(s))
}

// ParsePadded parses a buffer returned by Pad or LoadFile without copying the
// content. The input must contain exactly Padding trailing bytes.
func (p *Parser) ParsePadded(b []byte) (Element, error) {
	if len(b) < sj.Padding {
		return Element{}, staticError(sjerr.CodeInsufficientPadding)
	}
	if err := p.prepareCapacity(len(b) - sj.Padding); err != nil {
		return Element{}, err
	}
	return p.parseInput(b, len(b)-sj.Padding)
}

// ParseView parses a PaddedView without copying it. The view must have
// sufficient padding, or enough trailing JSON whitespace to stand in for it.
func (p *Parser) ParseView(v sj.PaddedView) (Element, error) {
	if !v.HasSufficientPadding() {
		return Element{}, staticError(sjerr.CodeInsufficientPadding)
	}
	v.UseTrailingWhitespaceAsPadding()
	if err := p.prepareCapacity(v.Len()); err != nil {
		return Element{}, err
	}
	return p.parseInput(v.PaddedBytes(), v.Len())
}

// Load reads and parses a JSON file.
func (p *Parser) Load(path string) (Element, error) {
	input, err := p.loadFile(path)
	if err != nil {
		return Element{}, err
	}
	return p.Parse(input[:len(input)-sj.Padding])
}

func (p *Parser) loadFile(path string) (out []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errIO
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			out = nil
			err = errIO
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, errIO
	}
	if info.Mode().IsRegular() {
		size := info.Size()
		maxSize := int64(int(^uint(0)>>1) - sj.Padding)
		if size < 0 || size > maxSize {
			return nil, errIO
		}
		n := int(size)
		need := n + sj.Padding
		if cap(p.fileBuf) < need {
			p.fileBuf = make([]byte, need)
		}
		buf := p.fileBuf[:need]
		p.fileBuf = buf
		if _, err := io.ReadFull(f, buf[:n]); err != nil {
			return nil, errIO
		}
		clear(buf[n:])
		return buf, nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, errIO
	}
	need := len(data) + sj.Padding
	if cap(p.fileBuf) < need {
		p.fileBuf = make([]byte, need)
	}
	buf := p.fileBuf[:need]
	p.fileBuf = buf
	copy(buf, data)
	clear(buf[len(data):])
	return buf, nil
}

// Parse parses b with a fresh Parser.
func Parse(b []byte) (Element, error) {
	var p Parser
	return p.Parse(b)
}

// ParseString parses s with a fresh Parser.
func ParseString(s string) (Element, error) {
	var p Parser
	return p.ParseString(s)
}

func (p *Parser) parseInput(padded []byte, n int) (Element, error) {
	padded, n = removeUTF8BOM(padded, n)
	lead := byte(0)
	if n > 0 {
		lead = padded[0]
	}
	if lead != '{' && lead != '[' && lead != '"' {
		if el, ok, err := p.tryParseLoneScalar(padded, n); ok {
			return el, err
		}
	}
	if lead == '"' {
		if el, ok := p.tryParsePlainRootString(padded, n); ok {
			return el, nil
		}
	}
	if el, ok := p.tryParseEmptyContainer(padded, n); ok {
		return el, nil
	}
	if n <= tinyFusedMaxLen {
		if el, ok, err := p.tryParseTinyDOM(padded, n); ok {
			return el, err
		}
	}

	p.invalidateDoc()
	p.indexes = stage1.SeedIndexScratch(p.indexes[:0], n)
	idx, res, err := stage1.ScanIndexesWithOptions(
		padded[:n],
		n,
		p.indexes,
		stage1.ScanOptions{ValidateUTF8: true, PadScratch: &p.padScratch},
	)
	p.indexes = idx
	if err != nil {
		return Element{}, publicError(err)
	}
	if len(idx) <= 2 {
		return Element{}, errAt(sjerr.CodeEmpty, int64(n))
	}
	if !res.UTF8OK {
		return Element{}, staticError(sjerr.CodeUTF8)
	}
	if el, ok, err := p.tryArchTape(padded, n, idx); ok {
		return el, err
	}

	needTape := len(idx)
	tape := p.doc.tape[:0]
	if cap(tape) < needTape {
		tape = make([]uint64, 0, needTape)
	}
	strs := p.doc.strs[:0]
	if cap(strs) < n {
		strs = make([]byte, 0, n)
	}
	bd := domBuilder{
		b: padded, n: n, idx: idx, idxLen: len(idx) - 2,
		tape: tape, nums: p.doc.nums[:0], strs: strs,
		maxDepth: p.maxNestingDepth(), numberAsString: p.NumberAsString,
	}
	if err := bd.buildValue(); err != nil {
		return Element{}, err
	}
	if bd.pos < len(idx)-2 {
		return Element{}, errAt(sjerr.CodeTape, int64(idx[bd.pos]))
	}
	p.doc.setStorage(bd.tape, bd.nums, bd.strs)
	return Element{doc: &p.doc, pos: 0}, nil
}
