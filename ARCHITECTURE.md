# Architecture

`sj` is a pure-Go port of the C++ simdjson architecture. It avoids cgo and
keeps the public API split by the same high-level namespaces used upstream:

| C++ namespace / component | Go package |
|---|---|
| `simdjson::dom`, `include/simdjson/dom/*` | `dom` |
| `simdjson::ondemand`, `include/simdjson/generic/ondemand/*` | `ondemand` |
| builder headers and typed serialization | `builder` |
| fractured JSON formatting | `fractured` |
| error, padded input, validation, minify shared APIs | root `sj` package |
| generic stage 1 and architecture kernels | `internal/stage1`, `internal/utf8`, `internal/strings`, `internal/number`, `internal/minify` |
| shared DOM/On-Demand document-stream splitting and lazy scans | `internal/stream` |

## Package boundaries

Go packages cannot expose unexported internals across package boundaries the
way C++ headers share inline helpers. The layout therefore uses:

- Public packages for user-facing APIs: `dom`, `ondemand`, `builder`,
  `fractured`, and shared root `sj` helpers.
- `internal/*` packages for shared parsing primitives and architecture-specific
  kernels. These packages are not part of the public API.
- Build-tagged files inside internal packages for portable fallback, ARM64,
  and x86-64 implementations. The portable fallback remains the reference path.

The common code calls neutral backend hooks rather than architecture-specific
functions directly. A new backend adds matching `_arm64.go`/`_amd64.go` and
assembly files without changing the parser layers.

## Component map

| C++ source | Go area |
|---|---|
| `include/simdjson/error.h`, `src/internal/error_tables.cpp` | root `sj` errors |
| `include/simdjson/padded_string*.h` | root `sj` padded buffers |
| `include/simdjson/dom/*` | `dom` |
| `include/simdjson/ondemand/*`, `include/simdjson/generic/ondemand/*` | `ondemand` |
| `include/simdjson/generic/builder/*` | `builder` |
| `include/simdjson/fractured_json*` | `fractured` |
| `src/generic/stage1/*` | `internal/stage1` |
| `src/generic/stage2/stringparsing.h` | `internal/strings` |
| `src/generic/stage1/utf8_validator.h` | `internal/utf8` |
| `src/generic/stage1/json_minifier.h` | `internal/minify` |
| `include/simdjson/generic/numberparsing.h`, `internal/fast_float.h` | `internal/number` |
| `src/{arm64,westmere,haswell,icelake}.cpp` and matching headers | build-tagged internal kernels |

## Design rules

- Keep public packages small and purposeful. Shared internal kernels stay
  under `internal/`.
- Prefer portable Go implementations as the correctness reference. Architecture
  kernels must match the fallback behavior and carry differential tests.
- Keep allocation-sensitive APIs explicit, especially padded input and owned
  string behavior.
- Do not add cgo, background goroutines, or hidden global mutable state.
- Each repository commit should have a single clear purpose and keep the build
  green.
