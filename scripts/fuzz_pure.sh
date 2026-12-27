#!/usr/bin/env bash
# Fuzz, seed replay, and property tests for the pure-Go SJ tree.
#
# Environment:
#   FUZZTIME      fuzz time for each target (default 8s)
#   RAPID_CHECKS  rapid checks for each property test (default 1000)
#   FUZZ_TARGETS  space-separated pkg:regex list to fuzz (default curated)
#   SKIP_SEED=1   skip the seed replay
#   SKIP_FUZZ=1   skip the bounded fuzz campaigns
#   SKIP_RAPID=1  skip the rapid property checks
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

FUZZTIME="${FUZZTIME:-8s}"
RAPID_CHECKS="${RAPID_CHECKS:-1000}"
SEED_TIMEOUT="${SEED_TIMEOUT:-10m}"

DEFAULT_TARGETS="
./internal/number:^FuzzParseFloatToken$
./internal/number:^FuzzParseNumberValue$
./internal/number:^FuzzParseDOMAndFastNumbers$
./internal/number:^FuzzFormatNumbers$
./internal/scan:^FuzzPortableScanInvariants$
./internal/scan:^FuzzScanIndexes$
./internal/scan:^FuzzScanIndexesOptions$
./internal/strings:^FuzzUnescapeString$
./internal/utf8:^FuzzUTF8Valid$
./internal/utf8:^FuzzPBTUTF8Valid$
./encode:^FuzzEncodeMarshalDifferential$
./encode:^FuzzStreamEncoderChunked$
./encode:^FuzzMarshalStrings$
./encode:^FuzzMarshalValues$
./encode:^FuzzPBTEncodeMarshal$
./encode:^FuzzStreamEncoderFailure$
./decode:^FuzzJsonUnmarshalDifferential$
./decode:^FuzzStreamingDecoderChunked$
./decode:^FuzzUnmarshalJSONContainerSemantics$
./decode:^FuzzEncodingJSONParityRandom$
./decode:^FuzzJSONDecoderChunkedAdv$
./json:^FuzzJSONFacadeParity$
./json:^FuzzJSONFuzzStructureAware$
./json:^FuzzJSONFuzzFacadeGates$
"
TARGETS="${FUZZ_TARGETS:-$DEFAULT_TARGETS}"

RAPID_PKGS="./encode ./decode ./internal/scan ./internal/strings"
RAPID_PKGS="$RAPID_PKGS ./internal/utf8 ./internal/number ./json"

if [[ "${SKIP_SEED:-0}" != "1" ]]; then
	echo "== seed replay: go test ./... -run Fuzz =="
	go test ./... -run 'Fuzz' -count=1 -timeout "$SEED_TIMEOUT"
fi

if [[ "${SKIP_FUZZ:-0}" != "1" ]]; then
	echo "== fuzz campaigns (fuzztime=$FUZZTIME) =="
	for target in $TARGETS; do
		pkg="${target%%:*}"
		regex="${target#*:}"
		echo "-- $pkg $regex ($FUZZTIME)"
		go test "$pkg" -run '^$' -fuzz "$regex" -fuzztime "$FUZZTIME" \
			-parallel 1 -timeout 5m
	done
fi

if [[ "${SKIP_RAPID:-0}" != "1" ]]; then
	echo "== rapid checks (-rapid.checks=$RAPID_CHECKS) =="
	# shellcheck disable=SC2086
	go test $RAPID_PKGS -run '^Test' -count=1 -rapid.checks="$RAPID_CHECKS" \
		-timeout "$SEED_TIMEOUT"
fi
