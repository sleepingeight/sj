package ondemand

// Parser is the on-demand parser. It owns reusable scratch storage and is not
// safe for concurrent use. The zero value is ready to use. Parsed documents
// use a single forward cursor and are consumed in order.
//
// Options are read on each parse. MaxDepth limits nesting depth and a
// nonpositive value selects the default limit.
type Parser struct {
	indexes       []uint32
	streamIndexes []uint32
	streamStarts  []int
	padded        []byte
	fileBuf       []byte
	capacity      int
	maxCapacity   int
	// MaxDepth limits nesting depth. A nonpositive value selects the default.
	MaxDepth int
	doc      documentState
}
