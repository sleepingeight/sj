package ondemand

import streampkg "github.com/sleepingeight/sj/internal/stream"

type streamParts = streampkg.Parts
type streamDocRange = streampkg.DocRange

const streamChunkSize = streampkg.StreamChunkSize

func splitWhitespaceDocumentsInto(
	input []byte,
	docScratch [][]byte,
	startScratch []int,
	stripBOM bool,
) ([][]byte, []int) {
	return streampkg.SplitWhitespaceDocumentsInto(input, docScratch, startScratch, stripBOM)
}

func truncateWhitespaceTail(
	input []byte,
	documents [][]byte,
	starts []int,
	scratch []uint32,
) ([][]byte, []int, int, []uint32) {
	return streampkg.TruncateWhitespaceTail(input, documents, starts, scratch)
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

func whitespaceStructuralIndexesMode(
	input []byte,
	scratch []uint32,
	stripBOM bool,
) ([]uint32, int) {
	return streampkg.WhitespaceStructuralIndexesMode(input, scratch, stripBOM)
}

func whitespaceStructuralIndexesScalarMode(
	input []byte,
	scratch []uint32,
	offset int,
) ([]uint32, int) {
	return streampkg.WhitespaceStructuralIndexesScalarMode(input, scratch, offset)
}

func splitStreamInto(input []byte, format StreamFormat, documents [][]byte) [][]byte {
	return streampkg.SplitStreamInto(input, format, documents)
}

func lazyStreamEligible(b []byte, format StreamFormat) bool {
	return streampkg.LazyStreamEligible(b, format)
}
