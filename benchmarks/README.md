# sj canonical benchmarks

This directory is the Go side of the canonical C++ benchmark mapping. Every
measured benchmark maps to a row of `data/canonical_manifest.csv`:

- 624 manifest rows: 603 measured Go benchmarks plus 21 C++ rows that are
  skipped (threaded C++ parsers, unported stream variants, one API-blocked
  `revert_position`).
- 407 canonical top-level Go benchmark functions; sub-benchmarks bring the
  measured total to 603.
- 15 C++ benchmark sources grouped into 15 Go files named after them.
- 39 measured rows need a `jsonexamples` fixture; the other 564 use inline
  generated inputs.

The manifest is the naming contract. Do not rename a benchmark without
changing the manifest, and never edit the manifest to hide a missing
benchmark.

## Layout

```text
benchmarks/
├── doc.go
├── fixtures_test.go                  # jsonexamples resolver, padded loaders
├── sinks_test.go                     # package sinks and MT19937-64
├── manifest_test.go                  # TestCanonicalManifest
├── bench_*.go / car_builder_test.go / dom_parse_test.go
├── micro_*.go                        # non-canonical public micros
├── data/
│   ├── canonical_manifest.csv        # naming + status contract (624 rows)
│   ├── cpp_reference_arm64.csv       # saved ARM64 C++ timings
│   ├── cpp_reference_x86.csv         # saved x86 C++ timings
│   ├── caveats.csv                   # benchmark -> caveat class
│   └── EXCLUSIONS.md                 # excluded classes not in the manifest
├── tools/benchreport/                # stdlib-only join/summary tool
└── results/                          # report snapshots per host family
```

White-box micros live beside the code they exercise:
`dom/bench_test.go`, `builder/bench_test.go`,
`internal/stage1/bench_test.go`, `internal/stream/bench_test.go`, and
`internal/strings/bench_test.go`.

## Fixtures

`jsonexamples` is not vendored. `fixturePath` searches, in order:

1. `$SJ_BENCH_JSONEXAMPLES`
2. `benchmarks/testdata/jsonexamples` (optional local copy, not committed)
3. `../simdjson/jsonexamples`
4. `../simdjson/buildm/_deps/simdjson-data-src/jsonexamples`
5. `../../jsonexamples`
6. `../../buildm/_deps/simdjson-data-src/jsonexamples`

When no fixture is found the benchmark calls `b.Skipf`. The coverage tool
counts those 39 rows as `fixture_skips`; `-require-fixtures` turns any
fixture skip into a failure.

## Running

```sh
# Compile and one-iteration coverage (fixtures optional).
go test ./benchmarks -run '^$' -bench . -benchtime=1x -count=1 > /tmp/bench-1x.txt
go run ./benchmarks/tools/benchreport -check-coverage -in /tmp/bench-1x.txt

# Fixture gate: every measured row must have a numeric sample.
SJ_BENCH_JSONEXAMPLES=/path/to/jsonexamples \
  go test ./benchmarks -run '^$' -bench . -benchmem -count=1 -benchtime=1x \
  > /tmp/bench-1x-fixtures.txt
go run ./benchmarks/tools/benchreport -check-coverage \
  -in /tmp/bench-1x-fixtures.txt -require-fixtures

# Timing run and joined report.
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 -benchtime=1s > /tmp/bench-5x.txt
go run ./benchmarks/tools/benchreport -in /tmp/bench-5x.txt \
  -cpp benchmarks/data/cpp_reference_arm64.csv -out benchmarks/results/arm64

# Focused run of the 407 canonical top-level functions.
go test ./benchmarks -run '^$' -bench "$(go run ./benchmarks/tools/benchreport -print-regex)"
```

`benchreport` modes:

- `-check-coverage`: exact-name match of every measured manifest row, plus
  `matched`, `skipped`, `missing`, `duplicates`, and `fixture_skips`.
- default report: needs `-cpp` and `-out`; writes `mapping.csv`,
  `summary.csv`, `skipped.csv`, and `gaps-over-1.5.csv`.
- `-print-regex`: anchored `-bench` regexp of the canonical top-level names.

## Comparison bar

- Category geomean Go/C++ at or below about 1.2x.
- Individual row at or below about 1.5x, or registered in `caveats.csv`.
- Rep spread: median below 5%, p90 below 10%; rerun otherwise.
- No row regresses more than 20% against the previous canonical snapshot
  without a note.
- Allocation-sensitive reuse rows keep 0 allocs/op and do not regress B/op
  by more than 10%.

Converted units are recorded in the manifest `conversion` column:

| Conversion | Rows | Meaning |
|---|---:|---|
| `direct` | 601 | Go ns/op compares with the saved C++ ns |
| `go_per_value_1e6` | 18 | C++ reports ns/value; divide Go ns/op by 1,000,000 values |
| `cpp_per_byte_x_go_output` | 1 | C++ reports ns/byte; multiply by the Go serialized volume |
| `cpp_per_byte_x_631515` | 1 | C++ reports ns/byte; fixed twitter.json size |
| `cpp_per_byte_x_161` | 3 | C++ reports ns/byte; fixed 161-byte revert dataset |

The C++ reference CSVs already store the converted ns values, so the tool
only applies the Go-side conversion.
