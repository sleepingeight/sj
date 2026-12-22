package ondemand

import streampkg "github.com/sleepingeight/sj/internal/stream"

// Parser is the on-demand parser. It owns reusable scratch storage and is not
// safe for concurrent use. The zero value is ready to use. Documents use a
// single forward cursor and are consumed in order.
//
// The document returned by Iterate is parser-owned and reused by later Iterate
// calls, which invalidates values from the earlier document. IterateInto stores
// document state in caller-owned Document storage, but copy-in IterateInto still
// lends the parser's padded input buffer and is invalidated by later copy-in
// parser calls. IterateIntoPadded instead borrows caller padded bytes. String
// getters such as Value.String and Field.UnescapedKey return owned strings that
// survive parser reuse; byte getters such as Value.StringBytes and
// Field.UnescapedKeyBytes borrow document input or scratch buffers.
//
// Options are read on each parse. MaxDepth limits nesting depth and a
// nonpositive value selects the default limit.
type Parser struct {
	indexes       []uint32
	streamIndexes []uint32
	streamStarts  []int
	streamShared  *streampkg.Shared
	padded        []byte
	fileBuf       []byte
	capacity      int
	maxCapacity   int
	// MaxDepth limits nesting depth. A nonpositive value selects the default.
	MaxDepth   int
	doc        documentState
	padScratch [512]byte
}
