package ondemand

import streampkg "github.com/sleepingeight/sj/internal/stream"

// StreamFormat selects how consecutive JSON documents are separated.
type StreamFormat = streampkg.Format

// Stream formats accepted by Parser.IterateManyWithFormat.
const (
	// WhitespaceDelimited separates documents with JSON whitespace.
	WhitespaceDelimited = streampkg.WhitespaceDelimited
	// JSONSequence separates documents with the RFC 7464 record separator.
	JSONSequence = streampkg.JSONSequence
	// CommaDelimited separates documents with top-level commas.
	CommaDelimited = streampkg.CommaDelimited
	// CommaDelimitedArray wraps comma-separated documents in outer brackets.
	CommaDelimitedArray = streampkg.CommaDelimitedArray
	// NewlineDelimited separates documents with top-level newlines.
	NewlineDelimited = streampkg.NewlineDelimited
)

// DefaultBatchSize is the default stream batch window in bytes.
const DefaultBatchSize = streampkg.DefaultBatchSize

// MinimalBatchSize is the smallest stream batch window accepted. Batch-size
// stream methods clamp smaller values up to it.
const MinimalBatchSize = streampkg.MinimalBatchSize
