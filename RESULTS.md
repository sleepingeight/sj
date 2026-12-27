# jsonbench results: pure-Go `sj` (no asm, no SIMD, no cgo)

Host: Apple M5 Pro (darwin/arm64), Go 1.27.4, `GOMAXPROCS=1`, `CGO_ENABLED=0`.
Harness: `github.com/go-json-experiment/jsonbench` bound to this repository
with `json.Marshal`, `json.Unmarshal`, `NewEncoder`, `NewDecoder` and `Valid`.
Library versions: Sonic v1.16.0, `github.com/buger/jsonparser` v1.7.0,
`github.com/sugawarayuuta/sonnet` v0.0.0-20231004000330,
`github.com/goccy/go-json` v0.10.4, `github.com/json-iterator/go` v1.1.12 and
`github.com/segmentio/encoding` v0.4.1.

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
| **SJ** | 0.322x | 0.96x | 0.19x |
| SonicJSON | 0.577x | 1.89x | 1.90x |
| JSONIterator | 0.680x | 1.51x | 17.06x |
| SonnetJSON | 0.739x | 0.99x | 1.76x |
| GoJSON | 0.791x | 1.51x | 2.60x |
| JSONv2 | 0.793x | 0.99x | 1.32x |
| JSONv1 | 1.000x | 1.00x | 1.00x |
| SegmentJSON | 1.018x | 1.34x | 0.91x |
| JSONv1in2 | 1.007x | 1.00x | 1.00x |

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
| **SJ** | 0.318x | 0.327x |
| SonicJSON | 0.841x | 0.396x |
| JSONIterator | 0.639x | 0.723x |
| SonnetJSON | 0.945x | 0.578x |
| GoJSON | 1.111x | 0.563x |
| JSONv2 | 0.953x | 0.660x |
| JSONv1 | 1.000x | 1.000x |
| SegmentJSON | 1.227x | 0.845x |
| JSONv1in2 | 1.005x | 1.009x |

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
| **SJ** | 0.310x | 0.258x | 0.420x |
| SonicJSON | 0.538x | 0.553x | 0.646x |
| JSONIterator | 0.924x | 0.841x | 0.404x |
| SonnetJSON | 0.608x | 0.607x | 1.093x |
| GoJSON | 0.548x | 0.940x | 0.961x |
| JSONv2 | 0.868x | 0.678x | 0.847x |
| JSONv1 | 1.000x | 1.000x | 1.000x |
| SegmentJSON | 0.611x | 1.500x | 1.152x |
| JSONv1in2 | 1.019x | 1.002x | 1.000x |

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
| CanadaGeometry | Concrete | Marshal | 182.9µs | 0.296x | 1 | SegmentJSON 487.6µs | **0.38** |
| CanadaGeometry | Concrete | Unmarshal | 319.8µs | 0.270x | 24 | SonicJSON 387.1µs | **0.83** |
| CanadaGeometry | Interface | Marshal | 193.6µs | 0.281x | 1 | SonnetJSON 506.7µs | **0.38** |
| CanadaGeometry | Interface | Unmarshal | 499.3µs | 0.193x | 48 | SonicJSON 540.4µs | **0.92** |
| CanadaGeometry | RawValue | Marshal | 106.4µs | 0.407x | 1 | JSONIterator 35.2µs | 3.02 |
| CanadaGeometry | RawValue | Unmarshal | 193.4µs | 0.436x | 2 | SegmentJSON 219.3µs | **0.88** |
| CITMCatalog | Concrete | Marshal | 259.2µs | 0.307x | 1 | GoJSON 334.6µs | **0.77** |
| CITMCatalog | Concrete | Unmarshal | 954.5µs | 0.364x | 439 | SonicJSON 1.07ms | **0.89** |
| CITMCatalog | Interface | Marshal | 383.9µs | 0.225x | 1 | SonnetJSON 1.32ms | **0.29** |
| CITMCatalog | Interface | Unmarshal | 2.30ms | 0.346x | 22408 | SonicJSON 1.97ms | 1.17 |
| CITMCatalog | RawValue | Marshal | 475.5µs | 0.587x | 1 | JSONIterator 242.3µs | 1.96 |
| CITMCatalog | RawValue | Unmarshal | 722.6µs | 0.452x | 2 | SonicJSON 1.05ms | **0.69** |
| SyntheaFHIR | Concrete | Marshal | 1.35ms | 0.269x | 1 | SegmentJSON 1.85ms | **0.73** |
| SyntheaFHIR | Concrete | Unmarshal | 2.07ms | 0.493x | 464 | GoJSON 2.44ms | **0.85** |
| SyntheaFHIR | Interface | Marshal | 774.1µs | 0.266x | 1 | JSONv2 2.26ms | **0.34** |
| SyntheaFHIR | Interface | Unmarshal | 3.54ms | 0.320x | 31907 | SonicJSON 3.39ms | 1.05 |
| SyntheaFHIR | RawValue | Marshal | 740.6µs | 0.654x | 1 | JSONIterator 297.2µs | 2.49 |
| SyntheaFHIR | RawValue | Unmarshal | 962.0µs | 0.464x | 2 | SegmentJSON 1.31ms | **0.73** |
| TwitterStatus | Concrete | Marshal | 183.2µs | 0.310x | 1 | SonnetJSON 285.8µs | **0.64** |
| TwitterStatus | Concrete | Unmarshal | 482.4µs | 0.370x | 168 | SonicJSON 524.1µs | **0.92** |
| TwitterStatus | Interface | Marshal | 320.0µs | 0.272x | 1 | JSONv2 726.8µs | **0.44** |
| TwitterStatus | Interface | Unmarshal | 879.0µs | 0.297x | 3270 | SonicJSON 701.2µs | 1.25 |
| TwitterStatus | RawValue | Marshal | 265.8µs | 0.499x | 1 | JSONIterator 81.1µs | 3.28 |
| TwitterStatus | RawValue | Unmarshal | 322.5µs | 0.424x | 2 | SegmentJSON 453.3µs | **0.71** |
| GolangSource | Concrete | Marshal | 787.2µs | 0.283x | 1 | SegmentJSON 1.35ms | **0.58** |
| GolangSource | Concrete | Unmarshal | 2.48ms | 0.392x | 107 | SegmentJSON 2.61ms | **0.95** |
| GolangSource | Interface | Marshal | 1.42ms | 0.231x | 1 | JSONv2 4.74ms | **0.30** |
| GolangSource | Interface | Unmarshal | 4.64ms | 0.293x | 25705 | SonicJSON 4.72ms | **0.98** |
| GolangSource | RawValue | Marshal | 1.07ms | 0.634x | 1 | JSONIterator 292.2µs | 3.67 |
| GolangSource | RawValue | Unmarshal | 1.22ms | 0.435x | 19 | SegmentJSON 1.32ms | **0.93** |
| StringUnicode | Concrete | Marshal | 4.4µs | 0.238x | 1 | SonicJSON 5.1µs | **0.87** |
| StringUnicode | Concrete | Unmarshal | 8.1µs | 0.219x | 2 | SonicJSON 5.6µs | 1.45 |
| StringUnicode | Interface | Marshal | 4.9µs | 0.224x | 1 | SonicJSON 9.4µs | **0.52** |
| StringUnicode | Interface | Unmarshal | 9.1µs | 0.193x | 7 | SonicJSON 6.5µs | 1.41 |
| StringUnicode | RawValue | Marshal | 6.1µs | 0.184x | 1 | JSONIterator 2.8µs | 2.22 |
| StringUnicode | RawValue | Unmarshal | 6.8µs | 0.198x | 2 | SonicJSON 10.8µs | **0.63** |

</details>

SJ is the fastest implementation in **25 of 36** cells. A rival is faster in
the other 11 cells:

- **6 RawValue Marshal cells**: JSONIterator leads at 2.0 to 3.7× because it
  emits the raw bytes without validation, compaction or escape. SJ does the
  full `encoding/json` raw-value contract in one pass at 2.2 to 4.1 GB/s. This
  contract includes validation, whitespace removal, HTML escape, U+2028/29
  and `MarshalerError` on invalid output. SJ is approximately 2× faster than
  `encoding/json.Compact`, for example CanadaGeometry 106 µs vs 238 to 278 µs.
  The next subsection gives the per-cell detail.
- **5 Unmarshal cells**: SonicJSON (ARM64 NEON SIMD) leads in these cells. It
  wins StringUnicode Concrete at 1.45× and Interface at 1.41×, TwitterStatus
  Interface at 1.25×, CITMCatalog Interface at 1.17× and SyntheaFHIR
  Interface at 1.05×. For StringUnicode, dense non-ASCII text makes UTF-8
  validation and structural scan dominate. SJ wins all other Unmarshal cells,
  including GolangSource Interface (0.98×), CITMCatalog Concrete,
  TwitterStatus Concrete, CanadaGeometry, SyntheaFHIR Concrete and all
  RawValue Unmarshal cells.

Three libraries are behaviour-compatible with `encoding/json`: they sort map
keys, escape HTML by default and validate raw JSON. Against these libraries,
SJ wins every Marshal cell and all Unmarshal cells except the Interface-map
Unmarshal cells. A head-to-head run against SonnetJSON, GoJSON and
SegmentJSON put SJ first in 35 of 36 cells, with geomean ratios of 0.46×,
0.44× and 0.34×.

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
| CanadaGeometry | 106.4 µs | 35.2 µs | 3.02× | 0.41× |
| CITMCatalog | 475.5 µs | 242.3 µs | 1.96× | 0.59× |
| SyntheaFHIR | 740.6 µs | 297.2 µs | 2.49× | 0.65× |
| TwitterStatus | 265.8 µs | 81.1 µs | 3.28× | 0.50× |
| GolangSource | 1.07 ms | 292.2 µs | 3.67× | 0.63× |
| StringUnicode | 6.1 µs | 2.8 µs | 2.22× | 0.18× |

SJ validates and compacts at 2.2 to 4.1 GB/s, and is 1.5 to 5.4× faster than
`encoding/json` in these six cells. The two other compatible libraries,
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
| **SJ (pure Go)** | 3225.2 | 16,420 | 2 | 1807.2 | 23,830 | 2 |
| GoJSON | 1284.9 | 290,718 | 2 | 514.3 | 11,982,140 | 100017 |
| SegmentJSON | 1186.8 | 259,808 | 2 | 345.7 | 16,745,403 | 34 |
| SonnetJSON | 1017.9 | 784,315 | 7 | 707.0 | 6,570,014 | 27 |
| JSONv2 | 619.7 | 182 | 2 | 337.1 | 246 | 0 |
| SonicJSON | 618.9 | 27,641,862 | 28 | 446.9 | 83,253,200 | 28 |
| JSONv1 | 603.8 | 52 | 2 | 215.8 | 16,777,636 | 22 |
| JSONIterator | 534.8 | 33,258,001 | 40 | 454.6 | 4,001,290 | 167940 |
| JSONv1in2 | 532.6 | 16,777,513 | 24 | 214.4 | 16,777,624 | 22 |

</details>

SJ is fastest on streaming Encode (3.2 GB/s) and streaming Decode
(1.8 GB/s). It uses 2 allocations.

## 3. Validation and conformance

- `json.Valid` (single-pass scanner): ~40 ns small, ~107 ns medium, ~132 ns
  large, 0 allocs/op. This is ~2× faster than `encoding/json.Valid` on the
  same host (83, 180 and 196 ns).
- RFC 8259 conformance (`json/testdata/JSONTestSuite`, 318 cases): `y_`
  103/103 pass, `n_` 201/201 reject, `i_` consistent. Lone-surrogate escapes
  decode to U+FFFD. `Valid` rejects invalid UTF-8. This behaviour matches
  `encoding/json`, except for the 10 invalid-UTF-8 `n_string_*` inputs where
  SJ applies RFC 8259 more strictly (documented exceptions in
  `json/rfc_test.go`).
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
`GOMAXPROCS=1`) at the end of the encode performance passes:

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

| Technique | Measured effect |
|---|---|
| Dense RawValue compactor: in-place validation, one copy; 24-byte number window; plain string runs with hoisted escape patterns; numeric array loop (`encode/compact_raw.go`) | RawValue Marshal −10 to −31% vs a parity build without these techniques (Canada 130→89 µs direct) |
| Long string single-pass scan+copy, all-non-ASCII block skip, one-pass escaped long writer (`encode/marshal_string.go`, `encode/escape.go`) | StringUnicode Marshal 5.08 → 3.65 µs (Concrete), 4.9 → 4.3 µs (Interface); ahead of SonicJSON |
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
| TwitterStatus Interface Marshal | 296 µs | 208 µs | −30% | beats Sonic by 5.8× |
| SyntheaFHIR Interface Marshal | 712 µs | 654 µs | −8% | beats JSONv1 by 4.5× |
| GolangSource Interface Marshal | 1.31 ms | 1.11 ms | −15% | beats JSONv1 by 5.3× |
| StringUnicode Concrete Unmarshal | 6.4 µs | 3.9 µs | −39% | **beats SonicJSON (9%)** |
| StringUnicode Interface Unmarshal | 7.8 µs | 5.2 µs | −33% | Sonic 1.04× faster |
| RawValue Marshal (6 cells) | 85 to 960 µs | 13 to 139 µs | −72 to −86% | 1.01 to 1.09× behind JSONIterator (which emits raw bytes) |
| Interface Unmarshal (Twitter, CITM, Synthea, Golang) | | | −1 to −3% | 1.17 to 1.26× behind SonicJSON |

</details>

With fast mode, a rival wins only the 5 Interface Unmarshal cells and the 6
RawValue Marshal cells. The Interface Unmarshal cells use SonicJSON, limited
by Go map build. The RawValue Marshal cells use JSONIterator at 1 to 9%,
because both libraries use memcpy. All 36 cells keep the same allocation
counts. RawValue Marshal B/op grows where the encoder emits the raw bytes
verbatim.

The compatibility cost explains why the defaults stay compatible: unsorted
keys break deterministic golden output. The `golang-jwt` and `go-openapi`
reproducibility audits fail without sorted keys. Unescaped `<>&` changes the
`encoding/json` bytes. Unvalidated raw output lets invalid JSON through, as
the `go-openapi` and `slack-go/slack` audits show. Invalid UTF-8 acceptance
violates RFC 8259 §8.1. SJ's `Unmarshal` and `Valid` reject invalid UTF-8
deliberately.

## 7. What remains and why

- StringUnicode Unmarshal (1.45× and 1.41× vs SonicJSON): the input is 91%
  non-ASCII UTF-8. Of ~6.3 µs total, the scanner is ~1.2 µs, full-input UTF-8
  validation is ~2.3 µs and decode is ~2.3 µs. The validation uses SWAR in
  pure Go; Sonic uses NEON. The fused validator in the scanner block loop
  measured slower because of register pressure. `simd/archsimd` is not usable
  without `GOEXPERIMENT=simd`. This looks like the pure-Go floor.
- Interface Unmarshal (Twitter 1.25×, CITM 1.17×, Synthea 1.05× vs Sonic):
  Go runtime map allocation and insertion, and interface boxing, dominate
  these cells. The allocations match or beat Sonic: Twitter 3270 vs 3564
  allocs/op, CITM 22408 vs 22379 and Synthea 31907 vs 31869. SJ also has much
  lower B/op: 6.5 MB vs 19 MB for Golang. Direct scan-free decode and sizer
  experiments measured slower.
- RawValue Marshal vs JSONIterator (2.0 to 3.7×): JSONIterator does the copy
  only and does not validate raw output. SJ validates, compacts and escapes
  in one pass at 2.2 to 4.1 GB/s. That path is ~2× faster than
  `encoding/json.Compact`. `json.MarshalFast` skips the check and lands
  within 1 to 9% of JSONIterator.
- Interface Marshal against a build that omits the parity rules: sorted keys
  and escape, measured above.
