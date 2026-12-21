package ondemand

// Parser is the on-demand parser. The zero value is ready to use, and parsed
// documents use a single forward cursor consumed in order.
type Parser struct {
	// MaxDepth limits nesting depth. A nonpositive value selects the default.
	MaxDepth int
}
