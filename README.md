# sj

The fastest pure-Go JSON library: a drop-in replacement for `encoding/json`.

The library contains only Go code: no cgo, no assembly, no
architecture-specific SIMD and no build tags. It benchmarks ahead of every
other Go JSON library in the
[`jsonbench`](https://github.com/go-json-experiment/jsonbench) suite, including
libraries that contain hand-written assembly. Import it and your code does not
change. It has the same API, the same output and the same error types as
`encoding/json`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-overall-dark.svg">
  <img alt="jsonbench geomean ns/op relative to encoding/json" src="docs/img/bench-overall.svg">
</picture>

| | ns/op | allocations | |
|---|---:|---:|---|
| **sj** | **0.29x** | **0.22x** | pure Go |
| GoJSON | 0.44x | 0.62x | pure Go |
| SonicJSON | 0.53x | 1.90x | assembly |
| `encoding/json` | 1.00x | 1.00x | baseline |

## Install and use

```sh
go get github.com/sleepingeight/sj
```

Replace the import and keep your code:

```go
import json "github.com/sleepingeight/sj/json"
```

The `json` package provides these functions: `Marshal`, `Unmarshal`,
`MarshalIndent`, `Valid`, `Compact`, `Indent` and `HTMLEscape`. It provides
`NewEncoder` and `Encoder`, `NewDecoder` and `Decoder` with `UseNumber`,
`DisallowUnknownFields`, `Token`, `More`, `Buffered` and `InputOffset`. It
also provides `RawMessage`, `Number`, `Marshaler`, `Unmarshaler`,
`TextMarshaler`, `TextUnmarshaler`, `Token` and `Delim`. It provides the error
types `SyntaxError`, `UnmarshalTypeError`, `MarshalerError` and others, and
the Go 1.27 `Options` helpers.

`RawMessage` and `Number` are type aliases of the standard library's types, so
values move between `sj` and `encoding/json` code without conversion.

## Performance

Measurements use the `jsonbench` harness on an Apple M5 Pro with Go 1.27.4,
`GOMAXPROCS=1` and `CGO_ENABLED=0`. Ratios give the geomean ns/op relative to
`encoding/json` over 324 cells: 6 datasets x Concrete, Interface and RawValue
x Marshal and Unmarshal. A lower ratio is faster. The full method and the
per-cell numbers are in [RESULTS.md](RESULTS.md).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-streaming-dark.svg">
  <img alt="jsonbench streaming throughput" src="docs/img/bench-streaming.svg">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-type-dark.svg">
  <img alt="jsonbench geomean by value type" src="docs/img/bench-type.svg">
</picture>

- Fastest in **17 of 36** cells. The 6 RawValue Marshal cells go to
  JSONIterator, which copies the raw bytes back without validation,
  compaction or HTML escape. sj does all three, as `encoding/json` requires.
  GoJSON v0.12.0 leads 2 Concrete and 4 RawValue Unmarshal cells by 1.00 to
  1.09x, and SonicJSON leads 5 Interface Unmarshal cells and 2 StringUnicode
  Concrete cells by 1.11 to 1.60x (it uses NEON assembly on arm64 and does
  not build on every Go architecture).
- **Against the three behaviour-compatible libraries**: sj is faster than
  GoJSON in 29 of 36 cells (17 of 18 Marshal cells and 12 Unmarshal cells),
  than SonicJSON in 28, than JSONIterator in 30, and than SonnetJSON and
  SegmentJSON in all 36.
- **Streaming**: `Encoder` 3.0 GB/s, `Decoder` 1.8 GB/s, 2 allocations per
  operation. sj is fastest of the nine libraries in both.
- **`json.Valid`**: approximately 40 ns for a small document, 0 allocations.
- **`json.Marshal` and `json.Unmarshal` parity is included in those numbers.**
  The encoder escapes HTML by default, sorts map keys, and validates and
  compacts raw JSON. It includes the `encoding/json` float layout, base64
  `[]byte`, `omitzero`, `,string` and the standard error types.

On `goccy/go-json`'s own benchmark suite (9 realistic payloads, `std`
behaviour = the same output as `encoding/json`), encode is at parity: geomean
1.01x of GoJSON, faster on the `any`-typed Twitter payload and the Go source
tree, within 1.12 to 1.32x on the rest. Decode is behind, 1.40x geomean
(small 1.67x, medium 2.19x, large 1.95x, code 0.86x): an optimistic
single-pass decoder handles plain structs and struct slices, maps, interface
fields and custom hooks, and falls back to the canonical pipeline on any
error. The full table is in
[RESULTS.md](RESULTS.md#7-gojsons-benchmark-suite-9-realistic-payloads).

The speed comes from a portable SWAR 64-byte structural scanner, cached
encode and decode plans for each type, and fast paths for typed decode. It
also uses per-call arenas for interface values and an internal kernel that
parses and formats floats and integers (`internal/number`). See
[ARCHITECTURE.md](ARCHITECTURE.md) for the design.

## Compatibility

`json` matches `encoding/json` observable behaviour, including:

- identical output bytes for maps (sorted keys), structs, floats, `[]byte`
  (base64), `time.Time`, `omitempty`, `omitzero`, `,string` and `case:strict`;
- identical error types (`*SyntaxError`, `*UnmarshalTypeError` and more) and
  the same messages for malformed input and type errors. These include the
  struct and field path that the decoder reports from the document root;
- it handles the `MarshalJSON`, `UnmarshalJSON` and `TextMarshaler` hooks,
  `RawMessage` validation and compaction, and `Number` literals in the same
  way as `encoding/json`;
- `encoding/json` handling of invalid UTF-8: `Marshal` replaces invalid UTF-8
  in Go strings and map keys with U+FFFD, `Unmarshal` replaces invalid UTF-8
  inside JSON strings with U+FFFD, and `Valid` accepts it inside strings;
- JSONTestSuite conformance: it matches `encoding/json` on every case of the
  corpus (318 files). Lone surrogate escapes decode to U+FFFD.

Known differences follow. All are deliberate, and none affect well-formed
`encoding/json` workloads:

- **Cyclic pointers**: the encoder does not detect them. It can overflow the
  stack instead of returning `UnsupportedValueError`.
- **Unmarshal stops at the first type error.** It does not decode the other
  fields before it returns the error.
- **`Decoder` advanced modes** (`UseNumber`, `DisallowUnknownFields`,
  `Token`, `More`, `Buffered`, `InputOffset`) use an `encoding/json`-compatible
  buffered path over the same reader instead of the streaming fast path.

## Fast mode (opt-in)

The compatible functions are the default. For trusted input where a few
`encoding/json` guarantees do not matter, the package also provides these
functions and methods:

- `json.MarshalFast(v)` gives map keys in Go map iteration order (not sorted)
  and no HTML escape. The encoder writes `RawMessage` or `MarshalJSON` output
  verbatim without validation or compaction.
- `json.UnmarshalFast(data, v)` keeps invalid UTF-8 bytes in strings verbatim
  and skips the whole-document UTF-8 validation. `json.MarshalFast` keeps
  invalid UTF-8 bytes in Go strings verbatim.
- `Encoder.SetSortMapKeys(false)` gives unsorted map keys for streaming
  encode operations. `SetEscapeHTML(false)` also exists.

Fast mode removes 83 to 90% of RawValue Marshal time. It cuts TwitterStatus
Interface Marshal from 295 to 190 us, SyntheaFHIR Interface Marshal from 666
to 621 us, and StringUnicode Concrete Unmarshal from 5.7 to 3.3 us. With fast
mode, sj beats SonicJSON on both measured StringUnicode Unmarshal cells;
SonicJSON still leads the other Interface Unmarshal cells by 1.01 to 1.14x
because Go's map build dominates them. Use fast mode only when deterministic
map order, HTML-safe output, validated raw JSON or U+FFFD replacement of
invalid UTF-8 is not necessary.

## Package layout

The module has two engines, a facade, and a small shared root:

- `json`: `encoding/json`-compatible facade.
- `decode`: the decoder engine with `UnmarshalJSON`, `NewDecoder` and
  `Decoder`, `ValidJSON` and the raw token types.
- `encode`: the encoder engine with `Marshal`, the streaming `Encoder` and the
  raw token types.
- root `sj`: shared error codes and types (`Error`, `Code`, `CodeOf`,
  `ErrorAt`, `Format`), `RawMessage` and `RawString`, and `Padding`.
- `internal/*`: shared kernels. `number` contains the grammar, the
  decimal<->binary64 conversion and the formatting tables. `scan` contains the
  64-byte block scanner and the structural index. `strings` contains escape
  and unescape. `utf8` contains the SWAR validator. `structfields` contains
  `encoding/json` field discovery and tag rules.

Production packages use no external modules.

## Development

```sh
gofmt -l .
go vet ./...
golangci-lint run ./...
go test ./... -count=1
bash scripts/fuzz_pure.sh
make charts
```

`make charts` runs `scripts/benchcharts.py`. The script reads the tables in
[RESULTS.md](RESULTS.md) and writes a light and a dark SVG for each chart in
`docs/img`. Each page selects the version that matches the viewer theme. Run
the script again after a benchmark update.

`pgregory.net/rapid` and `github.com/probelabs/json-fuzz` are test-only
dependencies.

## License

MIT License. Copyright 2026 sj authors. See [LICENSE](LICENSE).
