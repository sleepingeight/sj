package decode

import (
	"reflect"
	"sync"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/scan"
)

// parser is the document parser. It holds reusable scratch storage and is not
// safe for concurrent use. The zero value is ready to use.
type parser struct {
	indexes    []uint32
	padded     []byte
	capacity   int
	it         iterator
	padScratch [512]byte
	rawUTF8    bool
}

const maxParserCapacity = int(min(
	uint64(1<<32-1),
	uint64(int(^uint(0)>>1)-sj.Padding),
))

// padInputContent returns a slice over src with at least sj.Padding readable
// bytes past its length. If src has that much spare capacity, the function
// reuses it in place and sets owned to false. The whole input then needs no
// copy. The code never reads the padding bytes for their contents, only for
// their availability. This behavior matches the stale tail of a reused scratch
// buffer. Callers must not write through the padded slice.
func padInputContent(dst, src []byte) (padded []byte, n int, owned bool) {
	n = len(src)
	need := n + sj.Padding
	if cap(src) >= need {
		return src[:need], n, false
	}
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	copy(dst, src)
	return dst, n, true
}

func storePaddedSlice(s *[]byte, v []byte) {
	if unsafe.SliceData(*s) == unsafe.SliceData(v) {
		*(*int)(unsafe.Add(unsafe.Pointer(s), unsafe.Sizeof(uintptr(0)))) = len(v)
		return
	}
	*s = v
}

func storeIndexSlice(s *[]uint32, v []uint32) {
	if unsafe.SliceData(*s) == unsafe.SliceData(v) {
		h := unsafe.Pointer(s)
		*(*int)(unsafe.Add(h, unsafe.Sizeof(uintptr(0)))) = len(v)
		*(*int)(unsafe.Add(h, 2*unsafe.Sizeof(uintptr(0)))) = cap(v)
		return
	}
	*s = v
}

func removeUTF8BOM(b []byte, n int) ([]byte, int) {
	if n >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return b[3:], n - 3
	}
	return b, n
}

func (p *parser) iterate(b []byte) (jsonValue, error) {
	b, n := removeUTF8BOM(b, len(b))
	if n > p.capacity {
		if n > maxParserCapacity {
			return jsonValue{}, sj.ErrorAt(sj.CodeCapacity, -1)
		}
		p.capacity = n
	}
	padded, n, owned := padInputContent(p.padded, b)
	if owned {
		storePaddedSlice(&p.padded, padded)
	}
	idx, err := p.scanPaddedInto(padded, n, &p.it, p.indexes)
	storeIndexSlice(&p.indexes, idx)
	if err != nil {
		return jsonValue{}, err
	}
	return jsonValue{it: &p.it, start: 0, depth: 1}, nil
}

// scanPaddedInto runs the scanner on b[:n] and resets it to the resulting
// document. It returns the structural index slice so the caller can reuse
// it.
func (p *parser) scanPaddedInto(
	b []byte,
	n int,
	it *iterator,
	indexes []uint32,
) ([]uint32, error) {
	// A lone scalar needs no scan. Index it directly and cache the parsed
	// scalar for the accessors. The general scanner handles objects and arrays
	// that start with an object.
	if n > 0 {
		if b[0] == '{' || b[0] == '[' {
			if n <= tinyDocMax && len(b) >= tinyDocPadLen &&
				(b[0] == '{' || n <= 1 || b[1] != '{') {
				idx, ok, err := scanTinyContainer(indexes, b, n)
				if !ok {
					// Keep the scratch scanTinyContainer sized so the general
					// scanner does not allocate a second index slice.
					indexes = idx
				} else {
					if err != nil {
						return idx, err
					}
					md := min(defaultMaxDepth, int(depthMask))
					it.reset(b, n, idx, uint32(md))
					it.noBackslash = true
					it.fixUTF8 = !p.rawUTF8 && needsUTF8Fix(b, n)
					it.markRootCheckedShortcut()
					return idx, nil
				}
			}
		} else if sc, length := atomKindAt(b, 0, n); sc != scalarNone && length == n {
			if cap(indexes) < 3 {
				indexes = make([]uint32, 3)
			} else {
				indexes = indexes[:3]
			}
			indexes[0] = 0
			indexes[1] = uint32(n)
			indexes[2] = uint32(n)
			md := min(defaultMaxDepth, int(depthMask))
			it.resetScalarRoot(b, n, indexes, uint32(md))
			it.scalarKind = sc
			it.scalarVal = 0
			it.noBackslash = true
			it.fixUTF8 = false
			return indexes, nil
		} else if idx, sc, ok := scanTinyScalar(indexes, b, n); ok {
			md := min(defaultMaxDepth, int(depthMask))
			it.resetScalarRoot(b, n, idx, uint32(md))
			it.scalarKind = sc.kind
			it.scalarVal = sc.val
			it.noBackslash = !sc.escape
			it.fixUTF8 = !p.rawUTF8 && needsUTF8Fix(b, n)
			return idx, nil
		}
		if b[0] != '{' && (b[0] != '[' || n <= 1 || b[1] != '{') {
			if idx, sc, ok := tryScalarIndex(indexes, b, n); ok {
				md := min(defaultMaxDepth, int(depthMask))
				if kind := sc.kind &^ scalarRootFlag; kind != scalarNone {
					it.resetScalarRoot(b, n, idx, uint32(md))
					it.scalarKind = kind
					it.scalarVal = sc.val
					it.noBackslash = !sc.escape
					it.fixUTF8 = !p.rawUTF8 && needsUTF8Fix(b, n)
					return idx, nil
				}
				it.reset(b, n, idx, uint32(md))
				it.scalarKind = sc.kind &^ scalarRootFlag
				it.scalarVal = sc.val
				it.noBackslash = !sc.escape
				it.fixUTF8 = !p.rawUTF8 && needsUTF8Fix(b, n)
				it.markRootCheckedShortcut()
				return idx, nil
			}
		}
	}
	indexes = scan.SeedIndexScratch(indexes[:0], n)
	idx, res, err := scan.IndexesWithOptions(
		b,
		n,
		indexes,
		scan.Options{ValidateUTF8: !p.rawUTF8, PadScratch: &p.padScratch},
	)
	if err != nil {
		return idx, err
	}
	if len(idx) <= 2 {
		return idx, errAt(sj.CodeEmpty, int64(n))
	}
	sawBackslash := res.SawBackslash
	md := min(defaultMaxDepth, int(depthMask))
	it.reset(b, n, idx, uint32(md))
	it.noBackslash = !sawBackslash
	it.fixUTF8 = !p.rawUTF8 && !res.UTF8OK
	it.markRootCheckedShortcut()
	return idx, nil
}

// resetScalarRoot resets an iterator for a lone root scalar document. The
// parser found the scalar without a container. The code therefore does not
// consult container-only cursor state, such as object caches, last container
// end, and safety state. A later full reset clears that state. This design
// avoids the slice and cache work of a full reset on the tiny-document hot
// path.
func (it *iterator) resetScalarRoot(b []byte, n int, idx []uint32, maxDepth uint32) {
	it.b = b
	it.n = n
	it.idx = idx
	it.idxLen = len(idx) - 2
	it.base = 0
	it.maxDepth = maxDepth
	it.pos = 0
	it.depth = 1
	it.err = sj.CodeOK
	it.errOff = 0
	it.abandoned = false
	it.rootChecked = false
	it.streaming = false
	it.arrMeta = it.arrMeta[:0]
	it.noArrMeta = false
	it.buildMetaOnCount = false
	it.metaFromIndex = false
	it.fixUTF8 = false
}

// markRootCheckedShortcut marks the root container guard as satisfied. The
// guard is satisfied when the last structural token closes the root container
// and the byte after the document cannot trigger the trailing-bracket balance
// check. The guard then matches the result of its full token walk and does
// not scan again.
func (it *iterator) markRootCheckedShortcut() {
	if it.rootChecked || it.streaming || it.idxLen == 0 {
		return
	}
	c := it.b[it.at(it.idxLen-1)]
	if c != ']' && c != '}' {
		return
	}
	if it.n < len(it.b) {
		if after := it.b[it.n]; after == '}' || after == ']' || after == ',' {
			return
		}
	}
	it.rootChecked = true
}

// Parser and decode-plan reuse for the copy-in entry points.
//
// Without reuse, each UnmarshalJSON call would allocate a new parser, a new
// padded-input copy, and new index scratch. It would also allocate a new
// decode plan store from reflect metadata. A parser belongs to one goroutine.
// A sync.Pool therefore
// hands each call a parser that only that call owns, and its scratch buffers
// stay across calls. The code derives decode plans only from reflect.Type.
// A process-wide template cache therefore lets each parser build the plan
// for each type once.

// decodePlanTemplates caches immutable plan templates with reflect.Type keys.
// The smallArrayTypes and combinedSliceArenaTypes slots of each template stay
// zero. Each parser copies the template into its own store. It then fills the
// typed backing-array caches there as necessary. Concurrent parsers therefore
// never share mutable state.
var decodePlanTemplates sync.Map

// parserPool reuses copy-in parsers. A parser that the pool hands out
// belongs only to the caller until the caller returns it.
var parserPool = sync.Pool{
	New: func() any { return new(parser) },
}

func borrowParser() *parser {
	p := parserPool.Get().(*parser)
	p.rawUTF8 = false
	return p
}

func releaseParser(p *parser) {
	if p == nil {
		return
	}
	parserPool.Put(p)
}

// typeWordOf returns the concrete type-descriptor pointer behind a
// reflect.Type interface value. Go type identity is descriptor pointer
// identity. Plan lookups can therefore compare this single word and not do
// an interface comparison.
func typeWordOf(t reflect.Type) unsafe.Pointer {
	if t == nil {
		return nil
	}
	return efaceDataPtr(t)
}

// planTemplateFor returns the shared immutable plan template for t.
func planTemplateFor(t reflect.Type) *decodePlan {
	if v, ok := decodePlanTemplates.Load(t); ok {
		return v.(*decodePlan)
	}
	p := new(decodePlan)
	buildDecodePlan(p, t)
	actual, _ := decodePlanTemplates.LoadOrStore(t, p)
	return actual.(*decodePlan)
}
