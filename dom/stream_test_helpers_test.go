package dom

import streampkg "github.com/sleepingeight/sj/internal/stream"

type streamParts = streampkg.Parts
type streamDocRange = streampkg.DocRange

const streamChunkSize = streampkg.StreamChunkSize

func splitWhitespaceDocuments(input []byte, startScratch []int) ([][]byte, []int) {
	return streampkg.SplitWhitespaceDocuments(input, startScratch)
}

func truncateWhitespaceTail(
	input []byte,
	documents [][]byte,
	starts []int,
	scratch []uint32,
) ([][]byte, []int, int, []uint32) {
	return streampkg.TruncateWhitespaceTail(input, documents, starts, scratch)
}

func splitStreamParts(input []byte, format StreamFormat) streamParts {
	return streampkg.SplitStreamParts(input, format)
}

func splitStreamPartsReuse(
	input []byte,
	format StreamFormat,
	scratch []uint32,
	startScratch []int,
) streamParts {
	return streampkg.SplitStreamPartsReuse(input, format, scratch, startScratch)
}

func splitIndexedContainerStream(
	input []byte,
	scratch []uint32,
	startScratch []int,
) (streamParts, bool) {
	return streampkg.SplitIndexedContainerStream(input, scratch, startScratch)
}

func splitIndexedContainerStreamForParser(
	input []byte,
	scanScratch []uint32,
	startScratch []int,
	rangeScratch []streamDocRange,
	docScratch [][]byte,
) (streamParts, []uint32, []streamDocRange, bool) {
	return streampkg.SplitIndexedContainerStreamForParser(
		input, scanScratch, startScratch, rangeScratch, docScratch,
	)
}

func lazyStreamEligible(b []byte, format StreamFormat) bool {
	return streampkg.LazyStreamEligible(b, format)
}

func whitespaceStructuralIndexes(input []byte, scratch []uint32) ([]uint32, int) {
	return streampkg.WhitespaceStructuralIndexes(input, scratch)
}

func whitespaceStructuralIndexesScalar(input []byte, scratch []uint32) ([]uint32, int) {
	return streampkg.WhitespaceStructuralIndexesScalar(input, scratch)
}
