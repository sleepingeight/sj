# sj benchmarks

## Goals

- Measure the current `sj` public packages on realistic JSON shapes and
  workloads.
- Compare `sj/dom`, `sj/ondemand`, `sj/builder`, `sj/fractured`, the stream
  APIs, and shared primitives against the Go standard library and the old
  `github.com/simdjson/simdjson-go` port.
- Keep the suite deterministic, dependency-free for the root module, and
  runnable on both `darwin/arm64` and `amd64`.
- Provide stable benchmark names and inputs for the Phase 5 ARM64 and x86
  kernel work without changing the measured library code.

## Files

- `workload/workload.go` - deterministic generators, typed target structs,
  and jsonchecker corpus loading.
- `workload/workload_test.go` - checks generator values against JSON decode.
- `fixtures_test.go` - shared benchmark helpers and workload sanity tests.
- `dom_bench_test.go` - DOM parse, walk, random access, field access, and
  serialization.
- `ondemand_bench_test.go` - On-Demand iterate, validate, walk, and field
  access.
- `decode_bench_test.go` - `ondemand.From`, `ondemand.Unmarshal`,
  `ondemand.Get`, `ondemand.FromPaddedWithParser`, and
  `encoding/json.Unmarshal` baselines.
- `builder_bench_test.go` - incremental builder, `Marshal` / `MarshalInto`,
  `ToJSON` / `ToJSONInto`, and `encoding/json.Marshal`.
- `fractured_bench_test.go` - fractured formatting through strings, DOM
  elements, reused output buffers, and `encoding/json.Indent`.
- `stream_core_bench_test.go` - NDJSON streams, minify, UTF-8 validation,
  malformed input, jsonchecker corpus, and optional real fixtures.
- `oldport/oldport_bench_test.go` - build-tagged old-port comparison source.
- `run-oldport.sh` - creates a temporary module with replace directives and
  runs the old-port comparison without adding a dependency to the root module.

## Workloads

All generated inputs are cached in memory and treated as read-only. Each
generator uses a fixed SplitMix64 seed, so bytes and sizes do not depend on
the Go version.

| Dataset | Shape | Bytes | Typed target |
|---|---|---:|---|
| `small` | one object with array, nested object, float | 77 | `workload.SmallDoc` |
| `ints` | array of 16,384 signed integers | 120,985 | `[]int64` |
| `floats` | array of 12,000 decimal floats | 135,296 | `[]float64` |
| `strings` | array of 2,048 plain and Unicode strings | 54,020 | `[]string` |
| `escaped` | array of 1,024 strings with escapes and surrogate pairs | 59,307 | `[]string` |
| `records` | array of 1,500 objects with 6 fields and tag arrays | 150,423 | `[]workload.Record` |
| `feed` | twitter-like object with 600 statuses, users, and entities | 176,950 | `workload.Feed` |
| `nested` | array of 1,200 mixed nested objects and arrays | 94,056 | none |
| `ndjson` | 1,200 newline-delimited record objects | 120,377 | `[]workload.Record` |
| `malformed_small` | small invalid object | 32 | none |
| `malformed_large` | truncated record array | 112,817 | none |

Optional real fixtures can be enabled with `SJ_BENCH_JSONEXAMPLES`. The
benchmark loads `twitter.json`, `citm_catalog.json`, and
`amazon_cellphones.ndjson` when present. It skips the group when the
variable is unset.

The shared jsonchecker corpus lives in `testdata/corpus/jsonchecker`.
`fail*_EXCLUDE*` files, `.ndjson` files, and `fail41_toolarge.json` are
excluded from the shared pass/fail aggregate because On-Demand validation
accepts that finite big integer token while DOM rejects it.

## Benchmark matrix

| Area | Benchmark names | Measured work |
|---|---|---|
| DOM | `BenchmarkDOM/Parse/*` | reused parser, `ParsePadded` on padded input |
| DOM | `BenchmarkDOM/ParseCopy/*` | reused parser, `Parse` on unpadded input |
| DOM | `BenchmarkDOM/Walk/*` | parse plus full recursive traversal and scalar decode |
| DOM | `BenchmarkDOM/RandomAccess/records` | warmed array index and field reads |
| DOM | `BenchmarkDOM/FieldAccess/feed` | warmed status, user, and string reads |
| DOM | `BenchmarkDOM/Serialize/*` | warmed DOM `MarshalJSON` |
| DOM | `BenchmarkDOM/ParseSerialize/*` | parse plus `MarshalJSON` |
| On-Demand | `BenchmarkOnDemand/Iterate/*` | stage 1 scan and structural indexes |
| On-Demand | `BenchmarkOnDemand/Validate/*` | iterate plus full validation |
| On-Demand | `BenchmarkOnDemand/Walk/*` | iterate plus cursor walk and scalar decode |
| On-Demand | `BenchmarkOnDemand/FieldAccess/*` | iterate plus targeted field chains |
| Typed decode | `BenchmarkTypedDecode/From/*` | `ondemand.From[T]` with copy-in input |
| Typed decode | `BenchmarkTypedDecode/Unmarshal/*` | `ondemand.Unmarshal` into a fresh target |
| Typed decode | `BenchmarkTypedDecode/Get/*` | padded iterate plus `ondemand.Get[T]` |
| Typed decode | `BenchmarkTypedDecode/FromPaddedWithParser/*` | zero-copy padded decode with reused parser |
| Typed decode | `BenchmarkTypedDecode/EncodingJSONUnmarshal/*` | `encoding/json.Unmarshal` baseline |
| Builder | `BenchmarkBuilder/Manual/records` | reused builder writing records |
| Builder | `BenchmarkBuilder/Marshal/records` | `builder.Marshal` |
| Builder | `BenchmarkBuilder/MarshalInto/records` | `builder.MarshalInto` with reused destination |
| Builder | `BenchmarkBuilder/ToJSON/records` | generic `builder.ToJSON` |
| Builder | `BenchmarkBuilder/ToJSONInto/records` | generic `builder.ToJSONInto` with reused destination |
| Builder | `BenchmarkBuilder/EncodingJSON/records` | `encoding/json.Marshal` baseline |
| Fractured | `BenchmarkFractured/JSONString/*` | parse plus format from string input |
| Fractured | `BenchmarkFractured/FormatDOM/*` | format from warmed DOM |
| Fractured | `BenchmarkFractured/AppendFormatDOM/records` | format into reused output buffer |
| Fractured | `BenchmarkFractured/EncodingJSONIndent/*` | `encoding/json.Indent` baseline |
| Streams | `BenchmarkStreams/DOM/ndjson` | `ParseManyWithFormat` plus id read |
| Streams | `BenchmarkStreams/OnDemand/ndjson` | `IterateManyWithFormat` plus id read |
| Streams | `BenchmarkStreams/OnDemandDecode/ndjson` | stream plus `Get[Record]` |
| Streams | `BenchmarkStreams/EncodingJSON/ndjson` | `json.Decoder` id decode baseline |
| Streams | `BenchmarkStreams/EncodingJSONDecode/ndjson` | `json.Decoder` full record decode |
| Core | `BenchmarkCore/Minify/*` | `sj.Minify` with reused destination |
| Core | `BenchmarkCore/EncodingJSONCompact/*` | `encoding/json.Compact` baseline |
| Core | `BenchmarkCore/ValidateUTF8/*` | `sj.ValidateUTF8` |
| Core | `BenchmarkCore/StdlibUTF8/*` | `unicode/utf8.Valid` baseline |
| Malformed | `BenchmarkMalformed/*` | rejection path for small and large invalid input |
| Corpus | `BenchmarkCorpus/*` | aggregate pass/fail validation over jsonchecker |
| Fixtures | `BenchmarkFixtures/*` | optional `twitter.json`, `citm_catalog.json`, `amazon_cellphones.ndjson` |

## Commands

Run the regular test suite and the benchmark compile check from the
repository root:

```sh
go test ./... -count=1
go test ./benchmarks -run '^$' -bench '^$'
```

Quick smoke pass:

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -benchtime=50ms -count=1
```

Focused runs:

```sh
go test ./benchmarks -run '^$' -bench 'BenchmarkDOM/Parse/records$' -benchmem
go test ./benchmarks -run '^$' -bench 'BenchmarkOnDemand/(Iterate|Validate)/' -benchmem
go test ./benchmarks -run '^$' -bench 'BenchmarkTypedDecode/From/' -benchmem
go test ./benchmarks -run '^$' -bench 'BenchmarkBuilder/' -benchmem
go test ./benchmarks -run '^$' -bench 'BenchmarkStreams/' -benchmem
go test ./benchmarks -run '^$' -bench 'BenchmarkFractured/' -benchmem
```

Stable baseline run:

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 -benchtime=1s > current.txt
```

Compare two revisions or a candidate change on the same host:

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 -benchtime=1s > before.txt
# apply the change
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 -benchtime=1s > after.txt
benchstat before.txt after.txt
```

`benchstat` is optional and is not a module dependency. Install it outside
this repository if needed.

Optional real fixtures:

```sh
SJ_BENCH_JSONEXAMPLES=/path/to/simdjson/jsonexamples \
  go test ./benchmarks -run '^$' -bench 'BenchmarkFixtures/' -benchmem
```

Old Go port comparison:

```sh
./benchmarks/run-oldport.sh -bench 'BenchmarkDOMCompare/Parse' -benchtime=100ms -count=1
OLD_PORT_DIR=/path/to/simdjson-go-root \
  ./benchmarks/run-oldport.sh -bench . -benchmem -benchtime=100ms -count=1
```

`run-oldport.sh` defaults `OLD_PORT_DIR` to `../simdjson/sj` relative to the
repository root, which matches the local workspace. The script copies the
build-tagged benchmark source into a temporary module. Its generated
`go.mod` replaces both `github.com/sleepingeight/sj` and
`github.com/simdjson/simdjson-go` with local directories. The root module
therefore stays free of external dependencies, and `go test ./...` from the
repository root does not compile the old-port source.

The old-port harness compares DOM parse/copy/walk/serialize/field access,
On-Demand iterate/validate/walk/field access, typed `From`/`Unmarshal`,
builder manual/`Marshal`/`ToJSON`, fractured `JSONString`, stream ID reads,
and core minify/UTF-8 validation. It does not yet compare typed `Get`,
`FromPaddedWithParser`, `MarshalInto`, `ToJSONInto`, stream full-record
decode, malformed inputs, corpus, or fixture runs. Use the root suite for
those paths until the old-port rows are added.

External C++ comparison:

- Keep the `sj` module free of cgo. A C++ comparison is an external run
  against the same input files from `jsonexamples`.
- Build or reuse the upstream simdjson benchmark binaries, such as
  `dom/parse`, `bench_ondemand`, and `bench_stream_formats`, and compare
  matching APIs only: DOM parse against DOM parse, On-Demand field access
  against On-Demand field access, and stream parsing against stream parsing.
- Record the C++ build type, compiler, SIMD target, and whether the run is
  `UNTHREADED`. C++ timing includes native library work and, for any
  language-boundary harness, the marshalling cost. Treat it as a separate
  reference, not a same-process Go result.
- Map C++ per-iteration timing and allocation counters to `ns/op`, `B/op`,
  and `allocs/op` conceptually. C++ Google Benchmark output uses different
  field names and defaults to multiple real-time iterations.
- The old port has an optional cgo bridge in its own tree. Do not copy it
  into `sj`.

## Metrics and methodology

- Every benchmark reports `b.ReportAllocs`, `b.SetBytes` where a byte stream
  or output volume exists, and `b.ResetTimer` after setup and warmup.
- The measured work uses classic `for i := 0; i < b.N; i++` loops whose
  results flow into package-level sinks or are consumed by the loop.
  Fixture generation, padded copies, and first-use buffer growth for reused
  parsers happen before `ResetTimer`.
- Reused parsers and builders are warmed once before timing. Fresh
  allocation paths (`From`, `Unmarshal`, `builder.Marshal`, stream decoders,
  and similar helpers) construct parser, decoder, or target state inside the
  timed loop, so their `B/op` and `allocs/op` include that setup.
- `MarshalJSON` baselines include their normal output allocations.
- Record `ns/op`, `MB/s`, `B/op`, and `allocs/op`. The primary comparison is
  `ns/op` at equal input, with `B/op` and `allocs/op` as separate signals.
- `B/op` and `allocs/op` matter as much as throughput for `sj`. A change that
  adds an allocation to a parser or builder reuse path should be rejected or
  justified explicitly.
- For `Streams` and `Builder`, `b.SetBytes` uses input size or JSON output
  size as appropriate. For warmed access benchmarks, `MB/s` is not a
  throughput metric; use `ns/op` and allocations.
- Run timing benchmarks on an idle machine. Use `-count=5` or more and
  `benchstat`; a single run is only a smoke check.
- Record the Go version, OS, architecture, and CPU model with every shared
  result. Keep old-port, stdlib, and C++ results in separate columns.

## Architecture and kernel notes

- The host used for the initial smoke pass is `darwin/arm64` (Apple M5 Pro)
  with Go 1.27.4.
- The public build uses normal `go test` with no `-march=native`, `-mavx2`,
  or similar global flags. Architecture kernels are selected inside
  `internal/*` packages with build tags and runtime dispatch.
- Run the same benchmark command on an `amd64` host for x86 results. Do not
  present cross-compiled or emulated runs as native timings.
- For Phase 5 kernel comparisons, use the same benchmark names and generated
  datasets on each host. Record the active CPU model and, if a tier or
  fallback experiment exists, the exact build tags or environment used.
  Compare native ARM64 against native ARM64 and native x86 against native
  x86. Use the same Go version on both sides of a before/after pair.
- Keep changed kernel work separate from workload or harness changes. If a
  new dataset or harness feature is needed, land it first and re-baseline.

## Limitations and caveats

- The generated workloads are deterministic synthetic shapes. They cover
  small objects, numeric arrays, strings, escapes, Unicode, nested
  containers, records, feeds, NDJSON, and malformed input, but they do not
  replace real-world data. Use `BenchmarkFixtures` for `twitter.json`,
  `citm_catalog.json`, and `amazon_cellphones.ndjson`.
- File loading and I/O are excluded. Every measured input is already in
  memory.
- `encoding/json` is a useful baseline, but its semantics differ. It accepts
  invalid UTF-8 and some out-of-range number literals that strict JSON
  validation rejects. `BenchmarkCorpus/EncodingJSON/ValidFail` therefore
  times validation on the shared fail corpus without asserting rejection.
- `encoding/json.Indent` is a whitespace formatter, not a table formatter.
  Compare it to fractured output only as a generic pretty-printing baseline.
- `From` can use direct scalar and flat-array paths, while `Unmarshal` and
  `Get` exercise the general On-Demand decoder. Keep the three paths
  separate when interpreting results.
- `DOM/Parse` uses `ParsePadded` with a reused parser. `DOM/ParseCopy` uses
  `Parse` on an unpadded slice. Do not mix the two when comparing old-port
  results.
- `BenchmarkCorpus` runs many tiny documents and includes per-call overhead.
  Use it for validation edge cases and regressions, not as a large-document
  throughput number.
- The old port comparison depends on a local module checkout and its commit.
  Record that commit with any old-port numbers.

## Expected baseline workflow

1. Start from a clean worktree and run `go test ./... -count=1`.
2. Run a smoke pass with `-benchtime=50ms` to check compilation, panics, and
   allocation sanity.
3. Capture a baseline on the target host with `-count=5 -benchtime=1s`.
4. Make one focused change. Keep the benchmark harness and fixtures fixed.
5. Re-run the same command and compare with `benchstat`.
6. Check allocation regressions on reuse paths first, then throughput.
7. If a new parser or workload is added, update the matrix tables in this
   file and the sanity tests in `fixtures_test.go`.
8. When the old port is part of the question, run `run-oldport.sh` on the
   same host with the same `-benchtime` and record the old-port commit.

## Smoke snapshot (not a regression gate)

Recorded on 2026-12-22 on an Apple M5 Pro (`darwin/arm64`) with Go 1.27.4
from the working tree based on commit `f8f5b77`, before the benchmark-only
commit. Command:

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -benchtime=100ms -count=1
```

This is one short pass to verify the harness and show the expected shape.
Run `-count=5 -benchtime=1s` and use `benchstat` before drawing a
conclusion from any difference.

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| `BenchmarkDOM/Parse/records` | 286,653 | 0 | 0 |
| `BenchmarkDOM/Parse/feed` | 269,529 | 0 | 0 |
| `BenchmarkDOM/Walk/records` | 340,536 | 0 | 0 |
| `BenchmarkDOM/Serialize/records` | 219,313 | 180,224 | 1 |
| `BenchmarkOnDemand/Iterate/records` | 166,130 | 0 | 0 |
| `BenchmarkOnDemand/Validate/records` | 264,656 | 0 | 0 |
| `BenchmarkOnDemand/Walk/records` | 413,015 | 0 | 0 |
| `BenchmarkTypedDecode/From/records` | 594,811 | 1,621,458 | 3,042 |
| `BenchmarkTypedDecode/EncodingJSONUnmarshal/records` | 681,276 | 408,549 | 4,965 |
| `BenchmarkBuilder/Manual/records` | 70,002 | 0 | 0 |
| `BenchmarkBuilder/Marshal/records` | 422,159 | 686,851 | 25 |
| `BenchmarkBuilder/EncodingJSON/records` | 271,173 | 160,519 | 3 |
| `BenchmarkFractured/JSONString/records` | 2,467,798 | 13,497,034 | 62,542 |
| `BenchmarkStreams/DOM/ndjson` | 257,764 | 352 | 1 |
| `BenchmarkStreams/OnDemand/ndjson` | 179,697 | 124,088 | 8 |
| `BenchmarkStreams/EncodingJSON/ndjson` | 638,499 | 18,172 | 1,212 |
| `BenchmarkCore/Minify/records` | 79,453 | 0 | 0 |

The optional fixture pass on the same host with
`SJ_BENCH_JSONEXAMPLES=/Users/surya/simdjson/jsonexamples` and
`-benchtime=50ms` measured, for example, DOM parse at 733,482 ns/op on
`twitter.json` and 1,742,370 ns/op on `citm_catalog.json`.
