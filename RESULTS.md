# jsonbench results: pure-Go `sj` (no asm, no SIMD, no cgo)

Host: Apple M5 Pro (darwin/arm64), Go 1.27.4, `GOMAXPROCS=1`, `CGO_ENABLED=0`.
Harness: `github.com/go-json-experiment/jsonbench` bound to this repository
with `json.Marshal`, `json.Unmarshal`, `NewEncoder`, `NewDecoder` and `Valid`.
Library versions: every library is at its latest release as of December
2026: SonicJSON v1.16.0, `github.com/buger/jsonparser` v1.7.0,
`github.com/sugawarayuuta/sonnet` v0.0.0-20231004000330,
`github.com/goccy/go-json` v0.12.0, `github.com/json-iterator/go` v1.1.12,
`github.com/segmentio/encoding` v0.5.4 and `github.com/go-json-experiment/json`
v1.27.2.

All libraries run in the same session. Ratios between libraries in one table
are therefore directly comparable.

## 1. Full `Benchmark/...` (324 cells)

Ratios are geomean values relative to `encoding/json` (JSONv1). A lower ratio
is faster.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-overall-dark.svg">
  <img alt="jsonbench geomean ns/op relative to encoding/json" src="docs/img/bench-overall.svg">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-alloc-dark.svg">
  <img alt="jsonbench geomean allocations relative to encoding/json" src="docs/img/bench-alloc.svg">
</picture>

<details>
<summary>Raw table</summary>

| Implementation | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| **SJ** | 0.288x | 0.99x | 0.22x |
| GoJSON | 0.435x | 0.96x | 0.62x |
| SonicJSON | 0.525x | 1.89x | 1.90x |
| JSONIterator | 0.595x | 1.37x | 16.71x |
| SonnetJSON | 0.720x | 0.98x | 1.69x |
| JSONv2 | 0.788x | 0.99x | 1.31x |
| SegmentJSON | 0.902x | 1.09x | 0.77x |
| JSONv1in2 | 0.996x | 1.00x | 1.00x |
| JSONv1 | 1.000x | 1.00x | 1.00x |

</details>

### By operation (ns/op geomean vs JSONv1)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-operation-dark.svg">
  <img alt="jsonbench geomean by operation" src="docs/img/bench-operation.svg">
</picture>

<details>
<summary>Raw table</summary>

| Implementation | Marshal | Unmarshal |
|---|---:|---:|
| **SJ** | 0.308x | 0.269x |
| JSONIterator | 0.524x | 0.676x |
| GoJSON | 0.609x | 0.311x |
| SonicJSON | 0.812x | 0.339x |
| SonnetJSON | 0.928x | 0.559x |
| JSONv2 | 0.958x | 0.648x |
| JSONv1in2 | 0.991x | 1.002x |
| JSONv1 | 1.000x | 1.000x |
| SegmentJSON | 1.101x | 0.739x |

</details>

### By value type (ns/op geomean vs JSONv1)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-type-dark.svg">
  <img alt="jsonbench geomean by value type" src="docs/img/bench-type.svg">
</picture>

<details>
<summary>Raw table</summary>

| Implementation | Concrete | Interface | RawValue |
|---|---:|---:|---:|
| **SJ** | 0.277x | 0.245x | 0.351x |
| GoJSON | 0.349x | 0.462x | 0.511x |
| SonicJSON | 0.501x | 0.501x | 0.575x |
| SegmentJSON | 0.583x | 1.144x | 1.101x |
| SonnetJSON | 0.596x | 0.579x | 1.082x |
| JSONv2 | 0.857x | 0.661x | 0.862x |
| JSONIterator | 0.892x | 0.811x | 0.291x |
| JSONv1 | 1.000x | 1.000x | 1.000x |
| JSONv1in2 | 1.003x | 0.994x | 0.992x |

</details>

### SJ per-cell (ns/op; ratio vs JSONv1; allocs/op; best rival)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-cells-dark.svg">
  <img alt="sj time divided by the fastest rival time for each jsonbench cell" src="docs/img/bench-cells.svg">
</picture>

<details>
<summary>Raw table</summary>

| Dataset | Type | Op | SJ | vs v1 | allocs | Best rival | SJ/rival |
|---|---|---|---:|---:|---:|---|---:|
| CanadaGeometry | Concrete | Marshal | 149.5µs | 0.296x | 1 | GoJSON 290.5µs | **0.51** |
| CanadaGeometry | Concrete | Unmarshal | 253.8µs | 0.247x | 35 | GoJSON 255.2µs | **0.99** |
| CanadaGeometry | Interface | Marshal | 168.2µs | 0.287x | 1 | GoJSON 388.2µs | **0.43** |
| CanadaGeometry | Interface | Unmarshal | 371.2µs | 0.166x | 48 | SonicJSON 431.4µs | **0.86** |
| CanadaGeometry | RawValue | Marshal | 84.5µs | 0.403x | 1 | JSONIterator 12.7µs | 6.68 |
| CanadaGeometry | RawValue | Unmarshal | 115.4µs | 0.308x | 2 | GoJSON 165.1µs | **0.70** |
| CITMCatalog | Concrete | Marshal | 185.0µs | 0.241x | 1 | GoJSON 219.8µs | **0.84** |
| CITMCatalog | Concrete | Unmarshal | 721.2µs | 0.292x | 288 | GoJSON 803.8µs | **0.90** |
| CITMCatalog | Interface | Marshal | 341.4µs | 0.193x | 1 | SonnetJSON 1.23ms | **0.28** |
| CITMCatalog | Interface | Unmarshal | 1.79ms | 0.288x | 22411 | SonicJSON 1.53ms | 1.17 |
| CITMCatalog | RawValue | Marshal | 409.7µs | 0.575x | 1 | JSONIterator 89.8µs | 4.56 |
| CITMCatalog | RawValue | Unmarshal | 470.9µs | 0.349x | 2 | GoJSON 567.8µs | **0.83** |
| SyntheaFHIR | Concrete | Marshal | 1.08ms | 0.240x | 2530 | GoJSON 1.25ms | **0.86** |
| SyntheaFHIR | Concrete | Unmarshal | 1.71ms | 0.454x | 541 | GoJSON 1.58ms | 1.08 |
| SyntheaFHIR | Interface | Marshal | 706.3µs | 0.245x | 1 | GoJSON 2.17ms | **0.33** |
| SyntheaFHIR | Interface | Unmarshal | 3.03ms | 0.329x | 31921 | SonicJSON 2.70ms | 1.12 |
| SyntheaFHIR | RawValue | Marshal | 668.9µs | 0.639x | 1 | JSONIterator 151.9µs | 4.40 |
| SyntheaFHIR | RawValue | Unmarshal | 758.8µs | 0.389x | 2 | GoJSON 697.8µs | 1.09 |
| TwitterStatus | Concrete | Marshal | 166.1µs | 0.303x | 1 | GoJSON 167.9µs | **0.99** |
| TwitterStatus | Concrete | Unmarshal | 402.4µs | 0.312x | 159 | GoJSON 379.7µs | 1.06 |
| TwitterStatus | Interface | Marshal | 321.4µs | 0.268x | 1 | JSONv2 726.3µs | **0.44** |
| TwitterStatus | Interface | Unmarshal | 714.2µs | 0.245x | 3276 | SonicJSON 611.7µs | 1.17 |
| TwitterStatus | RawValue | Marshal | 237.7µs | 0.503x | 1 | JSONIterator 68.5µs | 3.47 |
| TwitterStatus | RawValue | Unmarshal | 230.9µs | 0.337x | 2 | GoJSON 216.8µs | 1.07 |
| GolangSource | Concrete | Marshal | 619.6µs | 0.221x | 1 | GoJSON 927.9µs | **0.67** |
| GolangSource | Concrete | Unmarshal | 1.62ms | 0.271x | 95 | GoJSON 1.73ms | **0.94** |
| GolangSource | Interface | Marshal | 1.35ms | 0.227x | 1 | GoJSON 3.73ms | **0.36** |
| GolangSource | Interface | Unmarshal | 4.06ms | 0.270x | 25718 | SonicJSON 3.67ms | 1.11 |
| GolangSource | RawValue | Marshal | 965.0µs | 0.604x | 1 | JSONIterator 186.5µs | 5.17 |
| GolangSource | RawValue | Unmarshal | 900.2µs | 0.348x | 2 | GoJSON 896.6µs | 1.00 |
| StringUnicode | Concrete | Marshal | 5.9µs | 0.337x | 1 | SonicJSON 4.8µs | 1.24 |
| StringUnicode | Concrete | Unmarshal | 7.1µs | 0.188x | 2 | SonicJSON 5.2µs | 1.36 |
| StringUnicode | Interface | Marshal | 6.3µs | 0.302x | 1 | SonicJSON 8.5µs | **0.73** |
| StringUnicode | Interface | Unmarshal | 8.9µs | 0.183x | 9 | SonicJSON 5.6µs | 1.59 |
| StringUnicode | RawValue | Marshal | 4.8µs | 0.143x | 1 | JSONIterator 2.0µs | 2.42 |
| StringUnicode | RawValue | Unmarshal | 4.0µs | 0.110x | 2 | GoJSON 3.8µs | 1.06 |

</details>

SJ is the fastest implementation in **17 of 36** cells in this run.
A rival is faster in the other 19 cells:

- **6 RawValue Marshal cells**: JSONIterator leads at 2.4 to 6.7× because it
  emits the raw bytes without validation, compaction or escape. SJ does the
  full `encoding/json` raw-value contract in one pass at 2.2 to 4.1 GB/s.
  This contract includes validation, whitespace removal, HTML escape,
  U+2028/29 and `MarshalerError` on invalid output. The next subsection gives
  the per-cell detail. In the GolangSource RawValue Marshal cell GoJSON is
  also 1.16× faster than SJ, and in the StringUnicode RawValue Marshal cell
  SonicJSON is 1.40× faster.
- **2 Concrete Unmarshal cells** and **4 RawValue Unmarshal cells**:
  GoJSON v0.12.0 (a one-pass cursor decoder with per-field compiled
  decoders) leads these by 1.00 to 1.09×. The closest is GolangSource
  RawValue (1.00×); the largest is SyntheaFHIR RawValue (1.09×).
- **5 Interface Unmarshal cells**: SonicJSON (ARM64 NEON SIMD) leads at 1.11
  to 1.60×.
- **StringUnicode Concrete Unmarshal (1.36×) and Concrete Marshal (1.24×)**:
  SonicJSON leads. The input is 91% non-ASCII UTF-8, so both directions
  spend most of their time in the UTF-8 validator, where NEON is faster than
  SWAR. The Concrete Marshal cell was an SJ win before the invalid-UTF-8
  parity rule added validation to the encoder.

Across rivals, SJ is faster than GoJSON in 29 of 36 cells (17 of 18 Marshal
cells and 12 of 18 Unmarshal cells), than SonicJSON in 28, than JSONIterator
in 30, than `encoding/json/v2` in 36, and than SonnetJSON (2.50×) and
SegmentJSON (3.13×) in all 36.

### The 6 RawValue Marshal cells in detail

In these cells the value is a pre-encoded JSON blob: a `jsontext.Value` or a
`json.RawMessage` that holds the whole dataset. Marshal writes that blob to
the output. There is no struct reflection and no map key ordering in this
cell.

Two contracts exist for writing a raw value back:

| Step | JSONIterator | `encoding/json` | SJ |
|---|---|---|---|
| Validate the JSON grammar | no | yes | yes |
| Remove insignificant whitespace | no | yes | yes |
| Escape `<`, `>`, `&`, U+2028 and U+2029 | no | yes | yes |
| Report an error on invalid output | no | yes | yes |
| Copy the bytes to the output | yes | yes | yes |

JSONIterator does only the copy. Its time in these cells is close to a plain
`memcpy`. SJ does all five steps in one pass, and that extra work is the cost
the ratio shows. `encoding/json` requires this work for drop-in parity, and
the audits in section 3 depend on it: the go-openapi and slack-go suites
expect an error for invalid raw output.

| Dataset | SJ | JSONIterator | SJ / JSONIterator | SJ vs `encoding/json` |
|---|---:|---:|---:|---:|
| CanadaGeometry | 84.5 µs | 12.7 µs | 6.68× | 0.40× |
| CITMCatalog | 409.7 µs | 89.8 µs | 4.56× | 0.58× |
| SyntheaFHIR | 668.9 µs | 151.9 µs | 4.40× | 0.64× |
| TwitterStatus | 237.7 µs | 68.5 µs | 3.47× | 0.50× |
| GolangSource | 965.0 µs | 186.5 µs | 5.17× | 0.60× |
| StringUnicode | 4.8 µs | 2.0 µs | 2.42× | 0.14× |

SJ validates and compacts at 2.2 to 4.1 GB/s, and is about 1.6 to 7.1× faster
than `encoding/json` in these six cells. The two other compatible libraries,
SonnetJSON and GoJSON, also validate raw output, and SJ is faster than both
in these cells. `json.MarshalFast` skips the validation, compaction and
escape for raw values. With it the six cells drop by 72 to 86% and land
within 1 to 9% of JSONIterator.

## 2. Streaming (`BenchmarkStreaming`, 100k small objects, ~6.47MB)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-streaming-dark.svg">
  <img alt="jsonbench streaming throughput in MB/s" src="docs/img/bench-streaming.svg">
</picture>

<details>
<summary>Raw table</summary>

| Implementation | Encode MB/s | Encode B/op | Enc allocs | Decode MB/s | Decode B/op | Dec allocs |
|---|---:|---:|---:|---:|---:|---:|
| **SJ (pure Go)** | 3074.3 | 16,408 | 2 | 1841.2 | 25,216 | 2 |
| GoJSON | 2310.8 | 160 | 3 | 906.1 | 50,336 | 10 |
| SegmentJSON | 1182.9 | 160 | 3 | 358.5 | 16,745,464 | 35 |
| SonnetJSON | 938.2 | 26,608,056 | 12 | 737.8 | 6,313,640 | 39 |
| SonicJSON | 752.7 | 27,639,216 | 31 | 558.9 | 91,472,080 | 36 |
| JSONv1in2 | 646.7 | 184 | 4 | 225.6 | 16,778,024 | 27 |
| JSONv2 | 622.4 | 184 | 4 | 345.1 | 136 | 2 |
| JSONIterator | 592.6 | 33,257,856 | 38 | 490.4 | 4,001,208 | 167939 |
| JSONv1 | 511.6 | 184 | 4 | 226.1 | 16,778,024 | 27 |

</details>

SJ is fastest on streaming Encode (3.0 GB/s) and streaming Decode
(1.8 GB/s). It uses 2 allocations.

## 3. Validation and conformance

- `json.Valid` (single-pass scanner): ~40 ns small, ~107 ns medium, ~132 ns
  large, 0 allocs/op. This is ~2× faster than `encoding/json.Valid` on the
  same host (83, 180 and 196 ns).
- JSONTestSuite conformance (`json/testdata/JSONTestSuite`, 318 cases): SJ
  and `encoding/json` agree on every file for `Valid`, `Unmarshal` into any
  and `Unmarshal` into `RawMessage`. Invalid UTF-8 inside a string is accepted
  and replaced by U+FFFD, as `encoding/json` does. Lone-surrogate escapes
  decode to U+FFFD.
- Compatibility checks against real projects. For each project, the import of
  `encoding/json` is replaced with the `json` facade and the full test suite
  runs:

  | Project | Result |
  |---|---|
  | golang-jwt/jwt v5 | all tests pass |
  | slack-go/slack | all packages pass |
  | go-openapi/spec | all tests pass |
  | getkin/kin-openapi | all 12 test packages pass |
  | opencontainers/runtime-spec | parity probe passes |
- Gates: `gofmt`, `go vet ./...`, `golangci-lint run ./...` 0 issues,
  `go test ./... -count=1`, `-race`, cross builds, fuzz seed replay,
  bounded fuzz campaigns, rapid property checks.

## 4. Performance of the parity rules (against a build that omits the parity rules)

`encoding/json` parity sets the observable output. It also sets the work that
the encoder must do. The benchmark is interleaved (5 rounds, 150 ms,
`GOMAXPROCS=1`) at the end of the encode performance passes. It predates the
invalid-UTF-8 validation rule, which adds cost on high-byte strings
(StringUnicode and TwitterStatus):

| Cell (Marshal) | Without the rules | Current | Delta |
|---|---:|---:|---:|
| CanadaGeometry Concrete and Interface | 158.4 and 168.4 µs | 154.6 and 172.5 µs | ~ |
| CITMCatalog Concrete and Interface | 185.9 and 330.8 µs | 216.3 and 350.6 µs | +16% and +6% |
| SyntheaFHIR Concrete and Interface | 966.5 and 511.6 µs | 1101.5 and 682.4 µs | +14% and +33% |
| TwitterStatus Concrete and Interface | 117.4 and 144.2 µs | 148.0 and 282.0 µs | +26% and +96% |
| GolangSource Concrete and Interface | 598.4 and 1092 µs | 643.5 and 1300 µs | +8% and +19% |
| StringUnicode Concrete and Interface | 2.14 and 2.11 µs | 2.68 and 3.28 µs | +25% and ~ |
| all 18 Unmarshal cells | n/a | n/a | ~ (no significant change) |

The regression is the cost of the rules themselves: the rules sort map keys,
which is approximately half of TwitterStatus Interface. `sortPackedAddr7` is
23% of that cell's profile. With a stub for the sort in a scratch build,
Twitter Interface drops 22.5%; slot collection for sorted maps is ~6%. The
wider escape probe (`<`, `>`, `&` plus U+2028/29) inside strings also adds
cost. A build with the HTML escape off measured no faster than the escaped
path on these datasets. The rest of the time is not in HTML escape.

RawValue Marshal uses validation, compaction and escape in place of the
unvalidated copy. The one-pass compactor runs at 2.2 to 4.1 GB/s. Canada takes
130 → 89 to 106 µs, CITM 471 → 422 to 476 µs and Synthea 786 → 657 to 741 µs.
Twitter takes 287 → 224 to 266 µs, Golang 1102 → 901 to 1070 µs and
StringUnicode 5.4 → 4.6 to 6.1 µs.

## 5. Performance techniques

The effects below are from the session in which each technique landed. Later
changes (invalid UTF-8 validation in the encoder, the single-pass decoder)
moved the absolute totals; sections 1 and 7 have the current numbers.

| Technique | Measured effect |
|---|---|
| Dense RawValue compactor: in-place validation, one copy; 24-byte number window; plain string runs with hoisted escape patterns; numeric array loop (`encode/compact_raw.go`) | RawValue Marshal −10 to −31% vs a parity build without these techniques (Canada 130→89 µs direct) |
| Long string single-pass scan+copy, all-non-ASCII block skip, one-pass escaped long writer (`encode/marshal_string.go`, `encode/escape.go`) | StringUnicode Marshal 5.08 → 3.65 µs (Concrete), 4.9 → 4.3 µs (Interface) at the time; the invalid UTF-8 rule added later |
| Layered key sort for `map[string]any` through slot pointers, snapshot only before impure values, no first-byte bucket pass (`encode/marshal_maporder.go`, `encode/mapiter.go`) | Twitter Interface Marshal 346 → 308 to 320 µs; Synthea Interface 745 → 714 µs; Golang Interface 1.40 → 1.35 ms |
| UTF-8 validator classifies two 64-byte blocks per iteration (`internal/utf8/utf8_swar.go`) | Validator 7.36 → 7.96 GB/s; StringUnicode Unmarshal −2 to −4% |
| Field names compared as strings (`decode/decode_plan.go`) | A small decode gain on struct-heavy inputs |
| Core engine: no grammar pre-pass for `*any`, arena-backed direct struct slices, SWAR int/float parse, transitive-block UTF-8 validator, direct byte-cursor streaming decode, single-pass `ValidJSON` | Unmarshal Interface −2.8%; Golang Concrete −26%; streaming Decode 646 → 1820 MB/s; Valid 79 → 39 ns |

## 6. Opt-in fast mode (`json.MarshalFast` / `json.UnmarshalFast`)

The compatible `Marshal` and `Unmarshal` stay the defaults. The opt-in fast
entry points drop exactly three compatibility guarantees, or one, and recover
time. The measurement uses the same harness, from default to fast, with
`GOMAXPROCS=1` and 150 ms:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/bench-fastmode-dark.svg">
  <img alt="opt-in fast mode against the compatible default" src="docs/img/bench-fastmode.svg">
</picture>

<details>
<summary>Raw table</summary>

| Cell | Default | Fast | Delta | Rival after fast mode |
|---|---:|---:|---:|---|
| TwitterStatus Interface Marshal | 295 µs | 190 µs | −36% | beats JSONv2 by 3.8× |
| SyntheaFHIR Interface Marshal | 666 µs | 621 µs | −7% | beats GoJSON by 3.5× |
| GolangSource Interface Marshal | 1.29 ms | 1.05 ms | −18% | beats GoJSON by 3.5× |
| StringUnicode Concrete Unmarshal | 5.7 µs | 3.3 µs | −42% | **beats SonicJSON by 1.6×** |
| StringUnicode Interface Unmarshal | 7.0 µs | 4.5 µs | −35% | **beats SonicJSON by 1.2×** |
| RawValue Marshal (6 cells) | 83 to 832 µs | 13 to 90 µs | −83 to −90% | CanadaGeometry is 1.01× behind JSONIterator; the other five are 1.17× to 2.7× faster than JSONIterator |
| Interface Unmarshal (Twitter, CITM, Synthea, Golang) | 631 to 3,688 µs | 604 to 3,701 µs | −4% to +1% | SonicJSON leads CITM (1.14×), Synthea (1.05×) and Golang (1.01×); TwitterStatus is at parity (0.99×) |

</details>

With fast mode, on the cells measured here, a rival is ahead only on the
three Interface Unmarshal cells (SonicJSON, 1.01 to 1.14×, limited by Go map
build) and the CanadaGeometry RawValue Marshal cell (1.01× behind
JSONIterator, which emits raw bytes). Every other measured cell is an sj win.
Fast mode keeps the same allocation counts. RawValue Marshal B/op grows where
the encoder emits the raw bytes verbatim.

The compatibility cost explains why the defaults stay compatible: unsorted
keys break deterministic golden output. The `golang-jwt` and `go-openapi`
reproducibility audits fail without sorted keys. Unescaped `<>&` changes the
`encoding/json` bytes. Unvalidated raw output lets invalid JSON through, as
the `go-openapi` and `slack-go/slack` audits show. Fast mode keeps invalid
UTF-8 bytes verbatim; the default path replaces them with U+FFFD as
`encoding/json` does.

## 7. GoJSON's benchmark suite (9 realistic payloads)

The jsonbench harness above uses six large datasets. `goccy/go-json` also
publishes a benchmark report of its own (`benchmarks/report_test.go`): 9
payloads, three categories of behaviour (`std` means the same output as
`encoding/json`; `fast` and `fastest` relax HTML escaping, key order and
string copying), with and without a 64 MB live heap, and probes that check
the behaviour of every configuration. SJ is not in that report; a local
clone was extended with `std/sj` (`Marshal`/`Unmarshal`), `fast/sj`
(`MarshalFast`/`UnmarshalFast`) and `fastest/sj`. The measurement below is
`std` (sj and GoJSON both in `std` mode), live heap, GOMAXPROCS default,
3 rounds x 100 ms, median. GoJSON is the published module `v0.12.0`, the same
version that jsonbench pins. `SJ/GoJSON` below 1.00 means SJ is faster. The
machine is shared, so ratios under ~1.1 on the small payloads are noise.

| Payload | Bytes | Encode SJ | Encode GoJSON | SJ/GoJSON | Decode SJ | Decode GoJSON | SJ/GoJSON |
|---|---:|---:|---:|---:|---:|---:|---:|
| small (9 untagged fields) | 143 | 65 ns | 59 ns | 1.12 | 224 ns | 134 ns | 1.67 |
| medium (nested, pointer fields) | 2,071 | 76 ns | 66 ns | 1.16 | 1.73 µs | 792 ns | 2.19 |
| large (`[]*DSUser`) | 28,123 | 811 ns | 798 ns | 1.02 | 21.3 µs | 10.9 µs | 1.95 |
| twitter (struct) | 10,408 | 2.26 µs | 1.89 µs | 1.19 | 6.88 µs | 5.72 µs | 1.20 |
| twitter-any (`any`) | 10,408 | 5.66 µs | 10.1 µs | **0.56** | 13.2 µs | 13.3 µs | **0.99** |
| github (REST issues) | 185,573 | 48.6 µs | 40.1 µs | 1.21 | 147 µs | 106 µs | 1.39 |
| openai (Responses) | 9,790 | 4.34 µs | 3.30 µs | 1.32 | 8.58 µs | 6.19 µs | 1.39 |
| anthropic (Messages) | 3,977 | 1.13 µs | 0.978 µs | 1.15 | 1.86 µs | 1.25 µs | 1.49 |
| code (Go source tree) | 1,940,472 | 559 µs | 821 µs | **0.68** | 1.45 ms | 1.68 ms | **0.86** |
| geomean | | | | **1.01** | | | **1.40** |

Encode is at parity overall: SJ is faster on `twitter-any` (1.8×) and `code`
(1.5×), behind by 1.12 to 1.32× on the rest. The `invalid-utf8-encode` parity
rule costs the most on `StringUnicode` (it validates about 16.5 KB of
three-byte text per op) and `twitter` (109 KB of high-byte strings per op).

Decode is the open gap. The optimistic single-pass decoder
(`decode/decode_optimistic.go`) decodes directly from the input bytes and
covers plain structs, struct slices, maps, interface fields, `time.Time`,
`TextUnmarshaler`, `json.Number`, `[]byte` base64, `,string`, embedded
structs, nested pointers, nullable values and scalar arrays. Any failure or
doubt falls back to the canonical pipeline, so errors are unchanged. It
brought decode from 1.92× to 1.40× geomean against GoJSON: `code` 1.53× to
0.86× (SJ is faster), `large` 3.42× to 1.95×, `medium` 2.58× to 2.19×,
`small` 2.32× to 1.67×, `github` 2.38× to 1.39×, `twitter` 1.52× to 1.20×.

Probe note: `std/sj` passes all 13 required probes of the report, including
`invalid-utf8-encode` and `invalid-utf8-decode` (SJ replaces invalid UTF-8
with U+FFFD, the same as `encoding/json`). `fast/sj` fails two required
probes by design, `marshaler-compact` and `invalid-utf8-decode`, because fast
mode skips raw-JSON validation and keeps invalid UTF-8 bytes verbatim. The
table above compares only the timing of the two `std` configurations.

## 8. What remains and why

- Concrete and RawValue Unmarshal against GoJSON v0.12.0 (1.00 to 1.09×):
  GoJSON decodes in one pass with a cursor, per-field compiled decoders and
  a folded-key hash table. SJ's optimistic single-pass decoder now covers
  plain structs, struct slices, maps, interface fields, `time.Time`,
  `TextUnmarshaler`, `json.Number`, `[]byte` base64, `,string`, embedded
  structs, nested pointers, nullable values and scalar arrays. It brought the
  GoJSON-suite decode gap from 1.92× to 1.40× geomean. The six cells that
  remain (2 Concrete, 4 RawValue) are 1.00 to 1.09× behind: GoJSON still
  wins the small-object and pointer-heavy shapes on per-call fixed cost. SJ
  is faster on `code` (0.86×), `twitter-any` (0.99×) and all six
  Interface-dependent Marshal cells.
- StringUnicode (1.36× Concrete Unmarshal and 1.24× Concrete Marshal vs
  SonicJSON): the input is 91% non-ASCII UTF-8, so both directions spend
  most of their time in the UTF-8 validator. The validator runs at ~6 to
  7 GB/s in pure Go SWAR; Sonic uses NEON. A word-level constant-phase
  three-byte-run fast path measured the same as the existing pair-table block
  validator (both ~5 cycles per 8-byte word). `simd/archsimd` is not usable
  without `GOEXPERIMENT=simd`. This looks like the pure-Go floor.
- Interface Unmarshal (1.11 to 1.60× vs SonicJSON): Go runtime map
  allocation and insertion, and interface boxing, dominate these cells. The
  allocations match or beat Sonic: Twitter 3276 vs 3564 allocs/op, CITM
  22411 vs 22379 and Synthea 31921 vs 31869. SJ also has much lower B/op:
  6.5 MB vs 19 MB for Golang. Direct scan-free decode and sizer experiments
  measured slower.
- RawValue Marshal vs JSONIterator (2.4 to 6.7×): JSONIterator does the copy
  only and does not validate raw output. SJ validates, compacts and escapes
  in one pass at 2.2 to 4.1 GB/s. That path is ~2× faster than
  `encoding/json.Compact`. `json.MarshalFast` skips the check and lands
  within 1 to 9% of JSONIterator.
- The invalid-UTF-8 parity rule added a validation pass on every high-byte
  string in the encoder. It costs the most on StringUnicode (16.5 KB of
  three-byte text per op) and TwitterStatus (109 KB of high-byte strings per
  op). Fusing the validator into the encoder's word scan was evaluated; the
  validator compute dominates the second pass, so the gain is small.
- Interface Marshal against a build that omits the parity rules: sorted keys
  and escape, measured above.
