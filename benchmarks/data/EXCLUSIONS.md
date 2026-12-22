# Benchmark exclusions

Rows listed here are outside the 624-row canonical manifest. The accounting
matches the old flat port's parity docs (`docs/benchmark-parity*.md`,
`docs/benchmark-upstream-mapping.md`).

## Not in the manifest

| Class | Count | Reason |
|---|---:|---|
| Third-party competitor benchmarks | 64 | nlohmann, RapidJSON, yyjson, Boost.JSON, SAXON/sajson and their SAX variants have no sj counterpart |
| Static-reflection Google Benchmark names | 4 | C++ static reflection is not part of the sj API |
| Custom static-reflection labels | 16 | same, custom harness labels |
| Dormant or unbuilt headers | - | `largerandom/*` and `partial_tweets/ondemand.h` are not built upstream |
| Exception-overload cases | 11 | Go uses the error-code API |
| Threaded parser cases | - | beyond the measured single-threaded stream rows; covered by the 16 `skipped_threaded` manifest rows |
| `prettify_twitter`, `prettify_citm` | 2 | no Go `prettify` API |
| `serialize_twitter_string_builder` | 1 | no public Element-to-string-builder append |
| `partial_tweets<simdjson_ondemand_key_selector>` | 1 | no key-selector API |

## In the manifest but skipped

| Status | Rows | Reason |
|---|---:|---|
| `skipped_threaded` | 16 | C++ parser is threaded, or `bench_sliced` spawns 2/4/8 workers |
| `skipped_unported` | 4 | C++ stream format case has no canonical Go function |
| `api_blocked` | 1 | `object_revert/revert_position`: no Go `revert_position` API |

The 21 skipped rows are tracked in `canonical_manifest.csv` and in the
`skipped.csv` output of `benchreport`.

## Non-canonical Go-only microbenchmarks

39 old Go microbenchmarks have no C++ canonical row. They are ported outside
the 603-row gate: public ones under `benchmarks/micro_*_test.go`, white-box
ones beside their package (`dom`, `builder`, `internal/stage1`,
`internal/stream`, `internal/strings`).
