# Architecture

`sj` is a pure-Go JSON encoder and decoder tuned for the `jsonbench` harness.
The engine uses Go only: no cgo, no assembly, no architecture-specific SIMD
intrinsics, and no `GOARCH`-specific files. The only build-tagged production
files are `internal/number/numberformat_le.go` and
`internal/number/numberformat_be.go`. These files isolate little-endian word
loads and stores. All parsing kernels use portable word-at-a-time (SWAR)
arithmetic, lookup tables, and branchless masks.

The production tree has 40.4k lines across 86 files (excluding tests):

| Package | Files | Lines | Role |
|---|---:|---:|---|
| `json` | 6 | 1,731 | facade compatible with `encoding/json` |
| `encode` | 21 | 10,526 | encoder: `Marshal` and the streaming `Encoder` |
| `decode` | 31 | 18,740 | decoder: `UnmarshalJSON`, the streaming `Decoder`, `ValidJSON` |
| `internal/number` | 12 | 6,547 | number grammar, decimal↔binary64 conversion, output format |
| `internal/scan` | 5 | 951 | 64-byte block scanner and structural index |
| `internal/strings` | 1 | 514 | unescape kernel |
| `internal/utf8` | 5 | 914 | SWAR UTF-8 validator and U+FFFD replacement |
| `internal/structfields` | 1 | 196 | shared `encoding/json` struct field discovery and tag rules |
| root `sj` | 4 | 263 | public error model, raw token types, `Padding` |

## Reading guide: depth, seams, locality

- **Module**: one Go package. `json`, `encode`, and `decode` are the public
  modules. `internal/*` packages are shared kernels that only this module can
  import.
- **Interface**: the exported surface of a module. This surface is the test
  surface. Tests compare the `json` facade against `encoding/json` behavior,
  `encode` against `json.Marshal` bytes, and each internal kernel against
  differential and property tests.
- **Depth**: a module is deep when its interface is small compared to the
  machinery behind it. `encode` exports two entry points (`Marshal`,
  `Encoder.Encode`) over 5.3k lines. `decode` exports `UnmarshalJSON`,
  `ValidJSON`, and `Decoder.Decode` over 14.9k lines.
- **Seam or adapter**: a seam is a place with two real implementations. The
  tree keeps only the seams that are real (see [Seams and adapters](#seams-and-adapters)).
  Fallback twins selected by build tags, a generalized traversal and DOM API,
  and an explicit streaming encoder are not part of the design.
- **Locality**: code that changes together lives together. The tree splits
  each public package by pipeline stage and data shape (plans, scalar writers,
  string writers, structs, collections). Each kernel owns one concern (the
  scan, unescape, UTF-8, numbers, tag rules).

## Dependency rules

Imports form an acyclic graph. `internal/*` packages never import `encode`,
`decode`, or `json`. These packages can import the root `sj` package for the
shared error model. The edges are:

```text
json      -> encode, decode, sj(root)
encode   -> internal/{structfields,number,scan,strings}, sj(root)
decode   -> internal/{structfields,number,scan,strings}, sj(root)
strings   -> internal/{number,scan}, sj(root)
scan    -> internal/utf8, sj(root)
number    -> sj(root)
structfields -> (nothing)
utf8      -> (nothing)
root sj   -> (nothing)
```

`encode` and `decode` are siblings: neither imports the other. The shared
types (`sj.RawMessage`, `sj.RawString`, the error model, and the tag rules in
`internal/structfields`) live in the root or in a kernel. Decoded raw values
and errors therefore flow between the engines without conversion. `encode -> scan`
serves the escape-word probe (`HasEscapeWord` and `GatherBits`). `decode` does
not import `encode` or `json`. The facade is a one-way adapter layer over the
two engines.

### Package and dependency map

```mermaid
flowchart TB
    subgraph Public["Public packages"]
        JSON["json<br/>encoding/json-compatible facade<br/>Marshal · Unmarshal · Valid · Encoder · Decoder"]
        ENCODE["encode<br/>encoder<br/>Marshal · Encoder"]
        DECODE["decode<br/>decoder<br/>UnmarshalJSON · Decoder · ValidJSON"]
        ROOT["sj (root)<br/>Error · Code · CodeOf · RawMessage · RawString · Padding"]
    end
    subgraph Internal["Internal kernels (pure Go)"]
        SCAN_NODE["internal/scan<br/>64-byte block scanner · structural index"]
        UTF8["internal/utf8<br/>SWAR UTF-8 validator"]
        STRINGS["internal/strings<br/>unescape"]
        NUMBER["internal/number<br/>number grammar · float parse/format"]
        FIELDS["internal/structfields<br/>struct field discovery · tag rules"]
    end

    JSON --> ENCODE
    JSON --> DECODE
    JSON --> ROOT
    ENCODE --> FIELDS
    DECODE --> FIELDS
    ENCODE --> NUMBER
    ENCODE --> STRINGS
    ENCODE --> SCAN
    ENCODE --> ROOT
    DECODE --> SCAN
    DECODE --> STRINGS
    DECODE --> NUMBER
    DECODE --> ROOT
    SCAN --> UTF8
    SCAN --> ROOT
    STRINGS --> ROOT
    NUMBER --> ROOT
    STRINGS --> SCAN
    STRINGS --> NUMBER
```

## Public surface (the interfaces)

| Module | Exported surface |
|---|---|
| `json` | Exported surface: `Marshal`, `MarshalIndent`, `Unmarshal`, `Valid`, `Compact`, `Indent`, and `HTMLEscape`. `Encoder` and `NewEncoder` provide `Encode`, `SetIndent`, and `SetEscapeHTML`. `Decoder` and `NewDecoder` provide `Decode`, `UseNumber`, `DisallowUnknownFields`, `Token`, `More`, `Buffered`, and `InputOffset`. The package also exports `Number` and type aliases `RawMessage`, `Marshaler`, `Unmarshaler`, `TextMarshaler`, `TextUnmarshaler`, `Token`, `Delim`, and `Options`. It also exports the Go 1.27 `Options` helper functions, `SyntaxError`, `UnmarshalTypeError`, and aliases to the other `encoding/json` error types. |
| `encode` | `Marshal`, `Encoder` and `NewEncoder` (`Encode`, `Init`), `RawMessage` and `RawString` (aliases of `sj`). |
| `decode` | `UnmarshalJSON`, `ValidJSON`, `Decoder` and `NewDecoder` (`Decode`, `Init`, `RemainingBytes`), `RawMessage` and `RawString` (aliases of `sj`). |
| root `sj` | The package exports `Code` and code constants, `CodeOf`, `(Code).IsFatal`, `(Code).String`, `Error`, `ErrorAt`, `Format`, the `Err*` category sentinels, `RawMessage`, `RawString`, and `Padding` (64). |
| `internal/*` | Module-private kernels. Their exported names exist only to cross package boundaries inside this module. |

The facade is thin by design. `json.Marshal` calls `encode.Marshal` and maps
the errors. `json.Unmarshal` calls `decode.UnmarshalJSON` and maps the errors.
`json.Valid` calls `decode.ValidJSON`. No facade fast path allocates extra
objects on success.

## `json` facade (module role)

| File | Responsibility |
|---|---|
| `json/json.go` | Package documentation and compatibility scope; type aliases and `Options` helpers. The file holds `Marshal`, `MarshalIndent`, `Unmarshal`, `Valid`, `Compact`, `Indent`, `HTMLEscape`, and an `Encoder` wrapper. When no request asks for indentation, the wrapper streams through `encode.Encoder` and forwards the HTML escape toggle. Otherwise the wrapper buffers through `Marshal` plus the standard-library `Indent`. |
| `json/decoder.go` | `Decoder` wrapper. `Decode` streams through `decode.Decoder` over a `countingReader`. A call to `UseNumber`, `DisallowUnknownFields`, or `Token` or `More` switches to a buffered decoder compatible with `encoding/json` over the same reader. `RemainingBytes` hands over buffered input. `InputOffset` adds the counted prefix. `consumed()` is the one place that computes the consumed-byte prefix. |
| `json/errors.go` | Aliases of the `encoding/json` error types (`SyntaxError`, `UnmarshalTypeError`, `InvalidUnmarshalError`, `MarshalerError`, `UnsupportedTypeError`, `UnsupportedValueError`, `InvalidUTF8Error`, `UnmarshalFieldError`) and the `engineError` wrapper. The wrapper keeps `*sj.Error` reachable through `As`. |
| `json/number.go` | `Number`, a type alias of `encoding/json.Number`. Values, type switches, and `jsontext` hooks interoperate with the standard library's type. The file also holds `validJSONNumber`, the check for the JSON number grammar. |
| `json/classify.go` | Error classification: `mapUnmarshalError`, `mapMarshalError`, and `mapStdClassified` map an engine `*sj.Error` to `*SyntaxError` or `*UnmarshalTypeError`. They reconstruct the offset and token text through `describeValueAt`. `wrapSjError` attaches the engine cause. `classifyError` and the shadow-target mirror recover `Struct`, `Field`, and `Value` for type errors. |
| `json/hookerr.go` | Rewrites a `*jsonv2.SemanticError` that a user `UnmarshalJSON` hook returns into the v1 `*UnmarshalTypeError` shape that Go 1.27's `encoding/json` reports. The shape includes the root struct name, field path, value, type, and offset. |

## `encode` (deep module)

The exported interface has two entry points. The implementation has 21 files.

| File | Responsibility |
|---|---|
| `encode/marshal.go` | Package entry: `Marshal` → pooled encoder; raw type aliases (`RawMessage`, `RawString`); `MarshalJSON` and `RawJSON` hook interfaces. |
| `encode/marshal_plan.go` | Type-plan cache (`marshalPlanCache` `sync.Map`, per-type recursion detection, cached `marshalTypeSet` via atomic pointer). The file builds `marshalPlan` with the resolved `marshalOp` and struct fields, with their offsets, embedded-field paths, `omitempty`, and `,string` options. The plan includes pre-encoded key bytes and preloaded key words (`keyComma`, `keyWord0` and `keyWord1`), maximum encoded size, quoted fast kinds, and hook detection. |
| `encode/marshal_encode.go` | One dispatch switch (`encPlan`) with hook and text fallthrough. The output sink `marshalOut` holds a buffer, an optional `io.Writer`, and a map scratch arena. It provides `reserve`, `grow`, and `flushLocked`. Top-level discipline uses `marshalBufPool` (`sync.Pool`), `marshalPooled`, `marshalIntoBufArena`, a right-sized result copy, and `copyRawTop`. Dynamic `any` dispatch uses cached eface type words. The words are `writeAny`, `encIface`, `writeValueAny`, `encAnyMapValue`, and `encAnySlice`. The direct `map[string]any` walk entry is `encStringAnyMap`, `encStringAnyMapDirect`, and `encStringAnyGroup`. |
| `encode/marshal_format.go` | Scalar writers are `writeNull`, `writeBool`, `writeTime`, and one `ensureSlack` helper. The file also holds the literal word constants and raw-pointer `append*At` helpers. `writeInt` and `writeUint` use the shared `appendIntAt` and `appendUintAt`. `writeFloat64` and `writeFloat32` use the integer fast path in `[1e8, 2^53)` and the Zmij shortest output otherwise. Both share `roundThousandths` and `appendThousandthsAt`. |
| `encode/marshal_struct.go` | Struct encoder: `encStruct` dispatches to per-kind specializations. These are `encStructBounded`, `encStructPromoted`, `encStructField`, `encQuotedFast`, `encQuotedReflect`, and `appendStructAt`. The file also holds `fieldBase` for promoted and embedded field resolution, and `isEmptyField`. |
| `encode/marshal_collection.go` | Slice, array, and map encoders for the plan encoder: `encSlice`, `encPrimitiveSlice`, `encPrimitiveSliceDirect`, `encFloatArray`, `writeScalar`, `encArray`, and `encMap`. The file also holds `mapScratch`, `encMapEntries`, `appendMapKey`, and `appendMapTextKey`. |
| `encode/marshal_slices.go` | Top-level fast paths for typed slices into a `[]byte` destination (`[]int*`, `[]uint*`, `[]float*`, `[]string`, `[]bool`). They share `checkedMarshalNeed` for overflow-safe size calculation. |
| `encode/marshal_arrays.go` | Fixed-buffer element writers into a raw destination pointer (`writeSignedArrayAt`, `writeUnsigned16ArrayAt`, `writeUnsignedArrayAt`, `writeFloat64ArrayAt`, `writeFloat32ArrayAt`). The code uses them where the caller already reserved exact space (struct fields, streaming). Wide-division magics split integer digit runs without per-element capacity checks. |
| `encode/marshal_bytes.go` | Padded standard base64 for untyped `[]byte` values (`appendBase64`, `writeBase64`). |
| `encode/marshal_maporder.go` | Deterministic map key order: key comparisons (`keyLess`, `keyLessAfter6`, `keyLessAfter7`), packed prefix records for typed maps and `map[string]any`, and tie fixes. The file also holds scratch stacks on `marshalOut` and integer and text key helpers. |
| `encode/marshal_string.go` | String and key writers on `marshalOut`: `writeMapKey`, `writeMapKeyHot`, `writeString`, `appendStringPlainAt`, `appendJSONStringStringLong`, `writeJSONBytes`, and `writeRawBytes`. The file also holds `writeKey`, `writeKeySlow`, `appendEscapedByte`, and `copyKeyRest`. |
| `encode/escape.go` | Byte-slice string appenders and SWAR escape probes: `hasEscapeWord`, `jsonStringEncodedSize`, `writePlainQuoted`, and the `appendJSONString*` variants for short, long, and array forms. The file also holds `appendPlainShortOne`, `appendPlainShortArray`, `appendPlainLongArray`, and `escapePlainRunPtr`. `escapePlainRunPtr` delegates to the `internal/strings` and `internal/scan` probes. |
| `encode/compact_raw.go` | Raw JSON compactor: a SWAR scanner that strips whitespace (`appendCompactRaw`, `appendCompactRawFast`, `appendCompactRawString`, `rawSkipSpace`, `rawDigitRun`). The scanner also HTML-escapes strings and always escapes U+2028 and U+2029. For unusual input, it falls back to a bytewise validator. |
| `encode/raw_error.go` | `encoding/json`-style syntax diagnostics for invalid raw values (`rawJSONError`). |
| `encode/float_error.go` | `NonFiniteFloatError` for NaN and infinities. The facade converts this error into `encoding/json.UnsupportedValueError`. |
| `encode/timeformat.go` | `appendTimeRFC3339Fast` (quoted RFC 3339 output that matches `time.Time.AppendText`, with a zero-time fast path) and `put2Digits`. |
| `encode/mapiter.go` | Direct walk of Go's Swiss-table `map[string]any`. The code probes and checks the runtime map layout once in `init()` (`verifyStringAnyMapLayout`), then iterates groups without a `range` iterator (`walkStringAnyMap`, `walkStringAnyGroup`). On a layout mismatch, the fast flag stays off and the encoder falls back to `reflect` map iteration. |
| `encode/jsoncompat.go` | `encoding/json` compatibility helpers: `hasJSONTagOption`, `isQuotedFieldType`, `isPrimitiveMarshalKind`, `isSupportedMapKey`, `Marshaler` and `TextMarshaler` hooks (`marshalerHookOf`, `textMarshalerBytes`, `marshalerHookBytes`), and `marshalQuotedValue`. |
| `encode/numbertype.go` | `encoding/json.Number` literal support: grammar check, `NumberLiteralError`, and `writeNumberLiteral` (registered as `opNumber` in the marshal plan). |
| `encode/streaming.go` | Streaming API: `Encoder`, `NewEncoder`, `Init`, `Encode`, `writeAll`, `streamBufferSize = 16 KiB`. `Encode` writes into the same `marshalOut` sink with `w` set. If a write would cross the 16 KiB bound, `Encode` flushes. |

## `decode` (deep module)

The exported interface has `UnmarshalJSON`, `ValidJSON`, and the streaming
`Decoder`. The implementation has 31 files.

| File | Responsibility |
|---|---|
| `decode/decode.go` | The file implements the public `UnmarshalJSON` pipeline. The pipeline does BOM rejection, parser borrow, scan iterate, and root fast paths. It also does the grammar pre-pass via `grammarErrorWithPrecedence` and `decodeValidatedMode` typed dispatch for root built-in targets through `builtinTargetFor`. The file also holds the strict root slice validators (`strictRootInt64Slice`, `strictRootFloat64Slice`, `strictRootStringSlice`), raw-token types (`RawMessage`), and `strictNullAtom`. |
| `decode/decode_parser.go` | Reusable `parser` (pooled via `sync.Pool`): BOM removal, `padInputContent`, `iterate`, and `scanPaddedInto`. `padInputContent` copies the input into a scratch buffer plus `sj.Padding` zero bytes. `scanPaddedInto` bridges `internal/scan` (`SeedIndexScratch` + `IndexesWithOptions` with UTF-8 validation and pad scratch). It short-circuits tiny and lone scalars first. |
| `decode/decode_iter.go` | `iterator`: the structural-index cursor with position, depth, error state, UTF-8 and backslash flags. The file also holds `reset` and `resetView`, step helpers, and container skip (`skipValue`, `skipContainer`, `skipRestAt`, `skipChildAt`). It also holds root checks (`checkRoot`, `balanced`, `arrayUnclosed`). |
| `decode/decode_values.go` | Position-indexed value accessors on `iterator`: `valueTypeAt`, `countArrayAt`, `decodeStringAt`, `decodeStringAppendAt`, `decodeStringBytesAt`, `stringAt`, `boolAt`, `int64At`, `uint64At`, `float64At`, and context-aware `stringAt`. `float64At` uses SWAR decimal fast paths before the general parser. |
| `decode/decode_value.go` | `jsonValue` positional handle and `jsonType` constants; `odIntSWAR` integer fast path. The file also holds `intNumber`, `parseIntOnly`, `Int64`, `Uint64`, `tokenEndByte`, `publicCode`, and `errorsAsInternal` map errors. It also holds `RawJSON` and `Raw` accessors for raw-token targets, with the `RawMessage` type in `decode.go`. The other helpers are `checkPresent` and `valueDepth`. |
| `decode/decode_reflect.go` | Reflection decoder: `decodeValueAt`, `decodeArrayAt`, `decodeSliceAt`, `decodeMapAt`, `decodeStructAt`, skip helpers, and bit-overflow checks. `decodeValueAt` does plan lookup, and handles `Unmarshaler` and raw or hook targets via `hookRaw` borrow semantics. |
| `decode/decode_plan.go` | Per-call `decodeContext` and `decodePlanStore`: `decodePlan` with field offsets, tags, `quoted`, `raw`, `custom`, and direct-struct flags. The file also holds inline first plans, a 64-slot direct-mapped type cache keyed by type word, and a root out-type cache. The file builds plans from `reflect.Type`. |
| `decode/decode_syntax.go` | Syntax-only validation for entry points compatible with `encoding/json`. `validateSyntaxWalk*` works over structural indexes (grammar, literals, depth; number and escape syntax only). `validateSyntaxRoot` does full token validation for root raw targets. `validateSkippedTokens` validates tokens that the decoder skips. `rootValueEndByte` is a helper. |
| `decode/decode_validate.go` | Token validation kernels: `validateEscapedString`, `validateStringBackslash`, `validateNumberQuick`, and `validateNumberValue`. The file also holds index-driven `validateWalk` and `jsonValue.Validate`. It also holds the single-pass `ValidJSON` scanner: `validJSONSpace`, `validJSONString`, `validJSONNumber`, `validSpecialMask`, and `validationStack`. |
| `decode/decode_validate_any.go` | Generic decoder with validation for `*any` and `*interface{}` targets. `tryDecodeRootAnyValidating` checks grammar (delimiters, literals, depth, single root, content after the root) while it builds the value. `decodeStringAppendRange` reuses the arena string append. If a failure occurs, the code discards the partial value, so `UnmarshalJSON` falls back to the pre-pass path for the exact error. |
| `decode/decode_generic.go` | Direct decode from structural indexes into `interface{}` without cursor re-scans: `decodeGenericAt`, `decodeGenericArrayAt`, `decodeGenericObjectAt`, and `decodeGenericNumberAt`. The file also holds element-count hints: `countArrayFast`, `countArrayHint`, `countFlatArrayFast`, `countFlatObjectHint`, and `countObjectMembersExact`. |
| `decode/decode_builtin.go` | Decoders for built-in targets: scalar `decode*Into`, including `decodeBoolInto`, `decodeStringInto`, `decodeIntInto`, `decodeUintInto`, and `decodeFloatInto`. The file also holds typed array and slice decoders for int64, float64, string, and int64 matrices, plus the `*ElemAt` element accessors that typed slices use. |
| `decode/decode_fast_paths.go` | Fixed-shape fast decoders that write typed storage directly. Typed slices use `decodeTypedSliceAt` (`[]any`, `[]string`, signed and unsigned families, floats, bools) and `decodeDirectStructSliceAt`. Typed maps cover `map[string]string`, `map[int64]string`, `map[uint64]string`, and `map[uint64][]uint64`. The file also holds the root raw-hook hand-off (`decodeRootRawHook`). |
| `decode/decode_direct.go` | Whole-document direct parsers for root numeric arrays (compact and general forms): `directParseInt64`, `directParseInt64Array`, `directParseFloat64Array`, token helpers, and exact-error fallbacks. When a parser returns `ok=false`, the code always defers to the indexed decoder, so error behavior stays identical. |
| `decode/decode_raw.go` | Raw-byte root slice decoders for struct arrays: `decodeDirectStructArrayRaw`, `decodeDirectFloatStructArrayRaw`, `decodeDirectStructCanonicalSlice`, and `decodeDirectStructSlice*`. The file also holds combined arena size calculation and slice backing allocation: `allocDecodeSliceBacking`, `allocDecodeDirectSlice`, and `combinedArenaSize`. |
| `decode/decode_nested.go` | Fast path for nested slices and arrays of `float64` leaves (`nestedFloatSliceType`, `nestedFloatAt`, `decodeNestedFloatSliceAt`, `decodeNestedFloatArrayAt`). The code carves slice headers and pointer-free leaf arrays from per-call arenas. |
| `decode/decode_number.go` | Inline fast token parsers tuned for the inline scanner: `parseInt64Fast` and `parseInt64EndFast`, `parseFloat64EndFast` and `parseFloat64EndSlow`, `digitCountUint64`. Decimal→binary64 conversion uses the shared `number.ComputeFloat64`. |
| `decode/decode_jsonnumber.go` | `encoding/json.Number` decode (`isNumber` plan flag). A number stores its literal text. A string that holds a valid number stores that number. Null leaves the target unchanged. |
| `decode/decode_swar.go` | SWAR helpers shared by the direct and indexed paths: `lowByteMask`, `swarHighs`, `digits8Values`, `hasBackslashAt`, `smallDigitCount`, and the ordered float cascade `parseFloatFast` and `parseFloatVal`. The cascade covers the common decimal shape, the compact three-by-two shape, and then `parseFloat64EndFast`. The code keeps the cascade in one function so a number token costs one call. |
| `decode/decode_arena.go` | Per-call typed backing arenas for slice elements and pointer targets: `allocTypedBacking`, `chunkArrayType`, `allocPointerFreeSlice`. Chunks use a typed array, so the GC keeps an exact pointer map while slices reference disjoint regions. |
| `decode/decode_interface_arena.go` | Per-call arenas for `interface{}` decode: one generic `boxArena[T]` for string, slice, float64, int64, and uint64, with a single chunk policy. The file also holds `efaceWords`, `boxedAny`, `newAnyBacking`, `boxString`, `boxSliceAny`, `boxFloat64`, and `boxInt64`. |
| `decode/decode_scalar_fast.go` | Shortcut index builders that bypass the scanner for lone scalars and tiny containers: `tryScalarIndex`, `cachedScalar`, `parseCachedScalar`, `parseCachedDecimal`, `scanTinyScalar`, `scanTinyContainer`, `scanPlainTinyContainer`, and `plainStringBodyOK`. For unusual input, these builders return `false` and the full scanner runs. |
| `decode/decode_stream.go` | Streaming `Decoder`: a fixed 16 KiB read buffer plus `sj.Padding` zero tail (`streamReadSize`), `refill`, and scalar and container readers (`readValue`, `readStringBody`, `readContainer`). The file also holds the top-level array stream. The indexed chunk path scans complete elements per window. Its pieces are 16 KiB `streamChunkWindow`, `fillChunkWindow`, `scanChunkWindow`, `bindView`, `nextElement`, `decodeChunkElement`, and `decodeSliceStream`. For oversized or unusual values, this path falls back per element. |
| `decode/decode_stream_fast.go` | Direct byte-cursor stream decoder for top-level arrays of flat structs. `streamFastPlan` and `streamFastField` have limits: at most 8 direct fields and key names of at most 8 bytes. They also exclude promoted paths, quoted fields, custom or raw hooks, and layouts that contain pointers. The file also holds `fastKeyMatch`, `fastSkipSpace`, `fastScanInt`, `fastScanUint`, and `fastScanDigits` for bool, int, uint, and string fields. It also holds `parseFloat64EndFast` for float64 leaves and `decodeSliceStreamFast`. If the window end cuts an element, the code compacts the element and retries it. Unusual constructs fall back to the per-element parser for exact errors. |
| `decode/decode_bytes.go` | Base64 decode of JSON strings into `[]byte` (and named byte slices, plus the array-of-numbers fallback). `ByteSliceError` carries corrupt-input details. |
| `decode/decode_byteclass.go` | One `[256]byte` byte-class table (space, structural, delimiter, number terminator) behind the predicates that the parser, validator, and stream decoder share. |
| `decode/decode_atom.go` | One matcher for `true`, `false`, and `null` atoms that the parser, validator, and scalar fast paths share. |
| `decode/decode_compat.go` | `encoding/json` compatibility helpers for the reflection decoder: `fieldImplementsJSONHook`, `mapKeyKindOf`, `mapKeyValueOf`, `numberKeyError`, `decodeQuotedValueAt`, `decodeQuotedContent`, and `unquoteQuotedContent`. The file also holds the two facade hooks `Decoder.Init` and `Decoder.RemainingBytes`. |
| `decode/decode_utf8.go` | Invalid UTF-8 replacement for the decoder (`fixString`, `fixUTF8Bytes`, `fixUTF8Buf`). When the scanner reports invalid UTF-8, materialized strings and map keys replace each invalid byte with U+FFFD, the same as `encoding/json`. On valid documents the helpers test one flag. |
| `decode/decode_root_fast.go` | Single-pass streaming check for raw-root targets (`RawMessage`, `RawString`, `json.Unmarshaler`). It validates grammar, escapes, numbers, nesting, trailing content and UTF-8 while it finds the root byte span. Unusual input falls back to the general path. |
| `decode/decode_optimistic.go` | Optimistic single-pass cursor decoder for plain root targets: structs, struct slices, maps, interface fields, `time.Time`, `TextUnmarshaler`, `json.Number`, base64 `[]byte`, `,string`, embedded structs, nested pointers, nullable values and scalar arrays. It returns false on any doubt, and `decode.go` then runs the canonical pipeline, so results and errors stay identical. |

## `internal/*` kernels

### `internal/scan`

| File | Responsibility |
|---|---|
| `internal/scan/index.go` | Public entry of the kernel: `Options` (`ValidateUTF8`, `PadScratch`), `Result`, `IndexesWithOptions`, `SeedIndexScratch`, and the `validPrefixAllowIncomplete` glue to `internal/utf8`. |
| `internal/scan/index_table.go` | 64-byte block classifier (`classifyWord`, `classifyBlock64`) and structural index emission (`emitMaskAt`, `emitMaskExact`, `emitMaskInto`). The file also holds escape and backslash carry, the UTF-8 validation call, and short inputs (`scanBytesRange`). |
| `internal/scan/masks.go` | Portable byte-lane mask primitives: `EqMaskBytes`, `CtrlMaskBytes`, `HasEscapeWord`, `GatherBits`. |
| `internal/scan/escape.go` | `ComputeEscapeMasks`: backslash-run classification across blocks. |
| `internal/scan/tiny.go` | `TinyBlock`: index build for inputs smaller than one full block, without the general loop. |

### `internal/strings`

| File | Responsibility |
|---|---|
| `internal/strings/unescape.go` | `UnescapeString` (chunked copy and find with 32-byte and 64-byte masks), `SimpleEscapeResult`, `ParseUnicodeEscape`, `appendEscape`, `appendUnicodeRun` and `appendUnicodeRunSlow`, `appendRune`. |

### `internal/utf8`

| File | Responsibility |
|---|---|
| `internal/utf8/utf8.go` | `Valid`, `ValidPrefix`, `ValidPrefixWithIncompleteTail` (tolerates one truncated sequence at the end for unclosed streaming strings). |
| `internal/utf8/utf8_swar.go` | Word classifiers (`wordClasses`, `checkWord`, `slowWordClass`) and `validUTF8`. |
| `internal/utf8/utf8_block.go` | 8x8 byte transpose (`transpose8x8`) and block state machine (`utf8BlockState`). |
| `internal/utf8/replace.go` | `ValidString`, `ReplaceInvalid`, and `AppendReplaceInvalid` replace each invalid UTF-8 byte with U+FFFD, matching `encoding/json`. |
| `internal/utf8/utf8_fast.go` | `proveFast` and the `u3*` tables prove that a string of at least 256 bytes is a whole number of valid three-byte sequences. `validUTF8` calls it before the exact state machine and falls back on any other shape. |

### `internal/number`

| File | Responsibility |
|---|---|
| `internal/number/numberparsing.go` | `Number` value and kinds, and accessors (`Int64`, `Uint64`, `Float64`). The grammar scanner holds `ScanNumberStatus`, `ScanNumber`, and `ScanIntegerToken`. The document parsers are `ParseODNumberFast`, `ParseODFloat64Head`, `ParseDOMNumber`, and `ParseNumberValue`. The SWAR digit helpers are `Digits8SWAR`, `MarkNonDigits`, `digits8Value`, and `digits4Value`. |
| `internal/number/numberparsing_tables.go` | Generated power-of-five table (`PowerOfFive128`) and exponent bounds. |
| `internal/number/fast_float.go` | `computeFloat64`: Eisel-Lemire decimal→binary64 conversion. |
| `internal/number/numberfloat.go` | Shortest decimal formatter for binary64 and binary32: `WriteShortestDigitsAt`, `WriteThousandthsFastAt`, `AppendFloat64Decimal`, `AppendFloat32Decimal`, `WriteFloat32SlowFiniteAt`, and `Pow10Table`. The file also holds `GrowBytes`, `BoolToInt`, `DecimalDigitCount`, and `FloatWriteSlack`. |
| `internal/number/numberfloat_tables.go` | Generated 128-bit power-of-ten mantissa table (`pow10Tab`). |
| `internal/number/numberzmij.go` | Zmij shortest-digit generator: 128-bit helpers, exponent computation, `WriteZmijFloat64`. |
| `internal/number/numberzmij_tables.go` | Generated Zmij tables (`zmijPow10`, `zmijDigitOffsets`, `zmijPow10Small`). |
| `internal/number/numberformat.go` | Integer and fixed-width digit writers: `WriteUintDecimalPtr`, `AppendIntDecimal`, `AppendUintDecimal`, `WriteOneToFourDigits`, and `WriteOneToFourDigitsBase`. The file also holds `WriteFourDigits` and `WriteFourDigitsBase`, `WriteEightDigits` and `WriteEightDigitsBase`, `WriteOneOrTwoDigits` and `WriteOneOrTwoDigitsBase`. It also holds `OneOrTwoDigitsWord`, `OneOrTwoDigitsAt`, `FourDigitsAt`, `UnsignedCommaWord`, and `InThousandthsRange`. |
| `internal/number/numberformattables.go` | `OneOrTwoDigits`, `FourDigits` packed digit tables. |
| `internal/number/commatables.go` | `unsignedCommaTable` for comma-separated digit runs. |
| `internal/number/numberformat_le.go`, `internal/number/numberformat_be.go` | The only build-tagged production files: little-endian `LoadLittle16/32/64` and `PutLittle16/32/64`. No SIMD, no assembly. |

### `internal/structfields`

`internal/structfields/structfields.go` implements the `encoding/json` struct
field discovery in one place. `Collect(t reflect.Type) []Field` walks embedded
structs breadth-first and applies the visibility, `json` tag name, and `-`
rules. It promotes anonymous structs, resolves name conflicts by depth and tag
dominance, drops ambiguous duplicates, and returns the leaf fields that remain
in index order. Each `Field` carries its JSON name, index path, `OmitEmpty`,
`OmitZero`, `Quoted`, and `CaseStrict` flags, and the `reflect.StructField`.
Both the encoder `buildMarshalPlan` and the decoder `buildDecodePlan` iterate
this slice, so the two directions agree on field order, names, and tag options
by construction. The helper predicates (`hasOption`, `isQuotedType`,
`validName`) are unexported, and `Collect` is the whole interface of the
module.

## Seams and adapters

Only four places in the tree have two real implementations or two real
layouts:

1. **Byte order** (`internal/number/numberformat_le.go` and `numberformat_be.go`):
   two real implementations behind `LoadLittle*` and `PutLittle*`. Build tags
   select the implementation.
2. **`json.Decoder` fallback** (`json/decoder.go`): the fast adapter
   (`decode.Decoder`) and the buffered standard-library adapter
   (`encoding/json.Decoder`) over the same `io.Reader`. When `UseNumber`,
   `DisallowUnknownFields`, or `Token` or `More` needs semantics that the fast
   engine does not implement, the code switches. `countingReader` and
   `RemainingBytes` hand over exact byte offsets and buffered bytes.
3. **`json.Encoder` output** (`json/json.go`): by default, it streams through
   `encode.Encoder`; with indentation it buffers one value and reuses
   `stdjson.Indent`. `Compact`, `Indent`, and `HTMLEscape` are direct
   standard-library adapters.
4. **Runtime map layout** (`encode/mapiter.go`): when the probed layout passes
   verification, the direct Swiss-table walk runs. Otherwise the encoder keeps
   the reflective `range` fallback. This is a guarded runtime capability, not
   an architecture split.

Everything else has exactly one implementation. The tree has no build-tagged
SIMD or fallback twins, no architecture interfaces, and no speculative
generalization. `internal/number` keeps a few small decode-specific parsers
(`decode/decode_number.go`, `decode/decode_swar.go`) inline with the decoder
hot loop. It does not thread an interface into the kernel.

## Locality: what changes together lives together

| Change | Files |
|---|---|
| Field discovery (tags, embedded fields, `omitempty`, `,string`) | `internal/structfields/structfields.go` |
| Marshal plan (size estimate, key words, paths) | `encode/marshal_plan.go`, `encode/jsoncompat.go` |
| Scalar format (ints, floats, time, bool) | `encode/marshal_format.go`, `encode/timeformat.go`, `internal/number/numberformat.go`, `internal/number/numberfloat.go`, `internal/number/numberzmij.go` |
| Struct encode and stream key words (up to 32 bytes) | `encode/marshal_struct.go`, `encode/marshal_plan.go` (`keyComma`, `keyWord0` to `keyWord3`) |
| Slice, array, and map encode | `encode/marshal_collection.go`, `encode/marshal_slices.go`, `encode/marshal_arrays.go`, `encode/mapiter.go` |
| `any` encode | `encode/marshal_encode.go` (eface words, `writeAny`, `encIface`) |
| String escape (encode) | `encode/marshal_string.go`, `encode/escape.go`, `encode/escape_fast.go`, `internal/scan/masks.go` |
| Byte classes and atom match (decode) | `decode/decode_byteclass.go`, `decode/decode_atom.go` |
| Decoder entry and grammar pre-pass | `decode/decode.go`, `decode/decode_parser.go`, `decode/decode_syntax.go`, `decode/decode_validate.go` |
| Single-pass decode paths | `decode/decode_optimistic.go` (planned root targets), `decode/decode_root_fast.go` (raw root targets), `decode/decode_utf8.go` (U+FFFD fix-up) |
| Reflection decode and plans | `decode/decode_reflect.go`, `decode/decode_plan.go`, `decode/decode_compat.go`, `decode/decode_iter.go`, `decode/decode_values.go`, `decode/decode_value.go` |
| Typed, nested, and direct decode fast paths | `decode/decode_builtin.go`, `decode/decode_fast_paths.go`, `decode/decode_direct.go`, `decode/decode_raw.go`, `decode/decode_nested.go`, `decode/decode_scalar_fast.go` |
| Number scan and float parse | `decode/decode_number.go`, `decode/decode_swar.go`, `internal/number/numberparsing.go`, `internal/number/fast_float.go`, `internal/number/numberparsing_tables.go` |
| Generic `any` decode and allocations | `decode/decode_generic.go`, `decode/decode_interface_arena.go`, `decode/decode_arena.go` |
| Stream decode | `decode/decode_stream.go`, `decode/decode_stream_fast.go` |
| Stream encode | `encode/streaming.go`, `encode/marshal_encode.go` |
| Validation (`Valid`) | `decode/decode_validate.go`, `internal/utf8/*`, `internal/scan/*` |
| Errors | `errors.go` (codes, messages, shared tables), `json/errors.go`, `json/classify.go` |
| Struct fields and tags | `internal/structfields/structfields.go`, `encode/marshal_plan.go`, `decode/decode_plan.go` |

## Pipelines

### Decode pipeline (`json.Unmarshal`, `decode.UnmarshalJSON`)

```mermaid
flowchart TB
    IN["input []byte"] --> BOM{"leading UTF-8 BOM bytes?"}
    BOM -->|"yes: reject"| ERR["*sj.Error"]
    BOM -->|"no"| RAWFAST["decodeRootRawFast (decode_root_fast)<br/>one streaming pass: grammar, escapes, numbers,<br/>depth, trailing content, UTF-8, root span"]
    RAWFAST -->|"handled: raw target"| HOOK["call the hook with the root bytes<br/>RawMessage / RawString / json.Unmarshaler"]
    RAWFAST -->|"not a raw target or declined"| OPT["tryOptimisticUnmarshal (decode_optimistic)<br/>single-pass cursor decode for plain root targets:<br/>structs, struct slices, maps, any, time.Time,<br/>TextUnmarshaler, Number, []byte, ,string, pointers"]
    OPT -->|"success"| OUT["Go value"]
    OPT -->|"declined (unsupported shape or any error)"| POOL["borrowParser + iterate -> scan.IndexesWithOptions<br/>structural indexes []uint32 + iterator state<br/>Result.UTF8OK (invalid UTF-8 is not a scan error)"]
    POOL --> ROOTFAST["root fast paths<br/>decode_strict_builtin_slice · tryDecodeRootStructSliceValidating · tryDecodeRootAnyValidating"]
    ROOTFAST -->|"handled"| OUT
    ROOTFAST -->|"not handled"| PRE["grammar pre-pass<br/>decode_syntax: validateSyntaxRootGrammar<br/>(validateSyntaxRoot for raw/hook targets)"]
    PRE -->|"syntax error"| ERR
    PRE --> MODE["decodeValidatedMode<br/>root typed dispatch"]
    MODE --> REFL["reflection decoder<br/>decode_reflect + decode_plan cache"]
    MODE --> FAST["fixed-shape fast paths<br/>decode_builtin (scalars, int64/float64/string arrays)<br/>decode_fast_paths (typed slices & maps)<br/>decode_nested (nested float slices)<br/>decode_direct / decode_raw (root arrays, matrices, direct-struct slices)"]
    MODE --> ANY["generic interface{}<br/>decode_generic + decode_interface_arena"]
    REFL --> VWD["validate-while-decode / skip<br/>decode_syntax.validateSkippedTokens<br/>decode_validate token kernels (numbers, escapes)"]
    FAST --> VWD
    REFL --> ARENA["per-call decode arena<br/>decode_arena: slice backings, pointer targets"]
    FAST --> ARENA
    ANY --> ARENA
    REFL --> FIX["decode_utf8 fix-up on materialized strings<br/>it.fixUTF8: each invalid byte becomes U+FFFD"]
    FAST --> FIX
    FIX --> OUT
    ARENA --> OUT
    VWD -->|"token error"| ERR
```

Key properties:

- **Three fast entries run in order.** `decodeRootRawFast` (`decode_root_fast.go`)
  validates the whole document and returns the root byte span for a raw root
  target (`RawMessage`, `RawString`, `json.Unmarshaler`) in one streaming
  pass; any input it declines falls back to the canonical path.
  `tryOptimisticUnmarshal` (`decode_optimistic.go`) decodes plain root targets
  in one cursor pass over the bytes, with no structural index and no grammar
  walk. It covers structs, struct slices, maps, interface fields,
  `time.Time`, `TextUnmarshaler`, `json.Number`, base64 `[]byte`, `,string`,
  embedded structs, nested pointers, nullable values and scalar arrays. It
  returns false on any doubt or invalid input, and the canonical pipeline
  then runs from scratch. Errors and partial targets therefore always come
  from the canonical decoder.
- **Interface targets skip the pre-pass.** `UnmarshalJSON` into `*any` first
  runs `tryDecodeRootAnyValidating` (`decode_validate_any.go`). That function
  checks the same grammar while it builds the value. It returns success only
  after the decoder validates every token and the fresh value is complete. If
  a failure occurs, the code discards the partial value and runs the pre-pass
  path. Errors and `*out` on failure are therefore identical to the typed
  paths.
- **Invalid UTF-8 is not a decode error.** The scanner reports
  `Result.UTF8OK` instead of failing, and the iterator sets `fixUTF8` when
  the flag is false. Every string materialization calls the `decode_utf8.go`
  helpers, which replace each invalid byte with U+FFFD on that path only.
  Valid documents pay one flag test. Raw targets keep the verbatim bytes.
- The **grammar pre-pass** walks the structural indexes once for structure,
  literals, and depth. The decoder validates number syntax and string
  escapes as it consumes or skips each token (`validate-while-decode`). The
  decoder therefore does not repeat work for tokens that it reads. Root raw
  targets that decline the one-pass validator take the full token
  validation walk because they receive bytes verbatim.
- **SWAR float parse** lives in two layers. The decode-side inline fast paths
  (`decode_swar.go` `parseFloatFast`, `decode_number.go` `parseFloat64EndFast`)
  handle the common short decimal shapes. A longer or harder value goes to the
  `internal/number` power-of-five tables with an Eisel-Lemire fallback
  (`number.ComputeFloat64` and `internal/number/fast_float.go`).
- **Nested float slices** (`decode_nested.go`) carve slice headers and
  pointer-free array backings from the typed arena. They parse leaves without
  `reflect.Value` dispatch.
- **Generic `any`** (`decode_generic.go`) walks the same indexes without
  cursor re-scans. Arenas in `decode_interface_arena.go` hand out string
  headers, `[]any` headers, `float64`, and `int64` boxes from typed chunks with
  exact GC pointer maps.
- Per-call state (`decodeContext`, plans, arenas) is local to the call. The
  only shared state is the `sync.Pool` of parsers and read-only tables.

### Encode pipeline (`json.Marshal`, `encode.Marshal`)

```mermaid
flowchart LR
    V["Go value (any)"] --> POOL["marshalPooled<br/>marshalBufPool: scratch out + map arena"]
    POOL --> RAWTOPD{"top-level raw value?"}
    RAWTOPD -->|"yes"| RAWCP["copyRawTop: exact-size copy"]
    RAWTOPD -->|"no"| SLCHK{"top-level builtin slice<br/>or []byte?"}
    SLCHK -->|"yes"| SLICE["marshal_slices<br/>int/uint/float/string/bool slices"]
    SLICE --> OUTSINK["output buffer / io.Writer"]
    SLCHK -->|"no"| PLAN["marshalPlanFor(type)<br/>marshal_plan: sync.Map plan cache<br/>op · struct fields · key words · max bytes"]
    PLAN --> OPSW{"resolved op"}
    OPSW --> STRUCT["opStruct<br/>marshal_struct: per-kind encStruct,<br/>appendStructAt, bounded/promoted/quoted"]
    OPSW --> COLL["opSlice / opArray / opMap<br/>marshal_collection + marshal_arrays"]
    OPSW --> MAPWALK["map[string]any<br/>mapiter: direct Swiss-table group walk<br/>(layout verified at init, range fallback)"]
    OPSW --> ANY["opInterface<br/>marshal_encode: cached eface type words,<br/>writeAny / encIface / encAnySlice"]
    OPSW --> SCALAR["scalars<br/>marshal_format + timeformat<br/>internal/number int & float writers<br/>(integer fast path, Zmij shortest)"]
    OPSW --> STR["strings & keys<br/>marshal_string + escape<br/>SWAR escape probes, plain fast paths]
    STRUCT --> SINK["marshalOut sink<br/>reserve / grow / flush to Writer"]
    COLL --> SINK
    MAPWALK --> SINK
    ANY --> SINK
    SCALAR --> SINK
    STR --> SINK
    SINK --> OUTSINK
    OUTSINK --> RES["exact-sized result copy (Marshal)<br/>or stream node (Encoder)"]
```

Key properties:

- The code computes `marshalPlan` once per Go type and caches it in a
  `sync.Map`. The encoder dispatches with one switch on `marshalOp`.
- The struct encoder specializes per field kind (`encStruct` and its bounded
  and promoted variants). It does one capacity check per field and uses no
  `reflect.Value` for primitive fields.
- Strings probe `'"'`, `'\\'`, and control bytes with SWAR masks. Plain runs
  of 33 to 96 bytes have inline fast paths. Longer strings use the SWAR
  `escapePlainRun` copy loop in `encode/escape.go`. Strings with high-bit
  bytes are checked with the SWAR UTF-8 validator; invalid bytes are replaced
  by U+FFFD to match `encoding/json`, and `MarshalFast` skips the check.
- Struct keys up to 32 bytes are preloaded in the plan as four words
  (`keyWord0` to `keyWord3`) and written inline without a slice lookup.
- Integer-valued floats in `[1e8, 2^53)` take an integer fast path. Other
  finite floats use the Zmij shortest formatter in `internal/number`.
- When the runtime map layout probe succeeds, the code walks `map[string]any`
  directly over Swiss-table groups. Otherwise it uses reflective iteration.
- `any` values dispatch on cached eface type words instead of an interface
  type switch.
- `Marshal` encodes into a pooled scratch buffer and returns an exact-sized
  copy. The result therefore owns exactly `len(result)` bytes.

### Streaming decode and encode

```mermaid
flowchart TB
    subgraph DEC["Streaming decode (decode.Decoder, json.Decoder fast path)"]
        R["io.Reader"] --> RBUF["Decoder read buffer<br/>16 KiB streamReadSize + 64 B zero pad<br/>refill / clear pad tail"]
        RBUF --> TOP{"top-level array into slice?"}
        TOP -->|"struct element with direct fields<br/>(bool/int/uint/float64/string, no hooks)"| SF["decode_stream_fast<br/>byte cursor over window:<br/>fastSkipSpace · fastKeyMatch<br/>SWAR digit / string scans · streamFastPlan"]
        SF --> CUT{"element cut by window end?"}
        CUT -->|"retry after compact/refill"| RBUF
        CUT -->|"unusual construct / malformed"| FB["per-element fallback parser<br/>(exact error semantics)"]
        TOP -->|"other slice shapes"| CHUNK["decode_stream (indexed chunk path)<br/>16 KiB streamChunkWindow → scan chunk scan<br/>complete element ranges → bindView / nextElement<br/>decodeChunkElement"]
        CHUNK --> TARGET["destination slice (append)"]
        FB --> TARGET
        SF --> TARGET
        TOP -->|"non-slice value"| RV["readValue / readStringBody / readContainer<br/>into scratch buffer → UnmarshalJSON"]
        RV --> ONEV["single decoded value"]
    end

    subgraph ENC["Streaming encode (encode.Encoder, json.Encoder fast path)"]
        EV["Encode(v)"] --> OUT["marshalOut with w set<br/>16 KiB streamBufferSize"]
        OUT --> KEY["struct key words: encoded key ≤32 B<br/>stored from keyWord0 .. keyWord3"]
        KEY --> FLUSH{"buffer bound about to be crossed?"}
        FLUSH -->|"flush"| WR["writeAll(io.Writer, buf)"]
        FLUSH -->|"append in place"| OUT
        WR --> NL["json.Encoder appends newline"]
    end
```

- Stream decode keeps a fixed 16 KiB read window with a 64-byte zeroed pad
  tail. This tail keeps SWAR loads past the last byte read in bounds.
- The **fast byte cursor** path (`decode_stream_fast.go`) decodes flat-struct
  array elements in place with no index tape. If an element straddles the
  window boundary, the code compacts it and retries it. Any unusual construct
  falls back to the per-element parser.
- The **indexed chunk fallback** (`decode_stream.go`) runs the scanner over
  each window, keeps complete top-level element ranges, and decodes them into
  the destination slice. Oversized elements switch to the buffered reader.
- Stream encode writes through the same `marshalOut` sink bounded at 16 KiB.
  If a write would cross the bound, the code flushes to the writer. In stream
  mode, the encoder stores struct encoded keys (`,"name":`) up to 32 bytes
  from four preloaded 64-bit words (`marshalField.keyWord0` to `keyWord3`).

### Valid (`json.Valid`, `decode.ValidJSON`)

```mermaid
flowchart LR
    IN["input []byte"] --> SCAN["ValidJSON single-pass scanner<br/>decode/decode_validate.go"]
    SCAN --> SPACE["validJSONSpace<br/>skip JSON whitespace"]
    SPACE --> VAL{"next byte"}
    VAL -->|"object or array start"| PUSH["validationStack: push container kind<br/>(inline + overflow extra stack)"]
    VAL -->|"quoted string"| STR["validJSONString:<br/>validSpecialMask SWAR scan (quote/backslash/control)<br/>escapes and uXXXX syntax"]
    VAL -->|"number"| NUM["validJSONNumber:<br/>grammar only, out-of-range literals accepted"]
    VAL -->|"true/false/null"| ATOM["literal match"]
    PUSH --> STACK["stack unchanged · depth limit 10000"]
    STR --> STACK
    NUM --> STACK
    ATOM --> STACK
    STACK -->|"delimiter mismatch or end"| RESULT["bool result (0 allocs for small inputs)"]
```

`ValidJSON` is independent of the scanner. It makes one forward pass with
inline escape checks and no structural index allocation. Like
`encoding/json.Valid`, it accepts invalid UTF-8 inside strings and rejects a
UTF-8 BOM. It accepts lone surrogate escapes and numbers that overflow
`float64`. It allows a depth up to 10000 levels.

### Error model

```mermaid
flowchart LR
    SJE["sj.ErrorAt / sj.Error<br/>Code + byte offset<br/>shared small-offset and no-offset tables"] --> PUB["*sj.Error<br/>public Code · Offset<br/>Err* category sentinels · IsFatal"]
    SJE -->|"sj.Format"| MSG["stable message text"]
    PUB -->|"json.Unmarshal"| MAPU["mapUnmarshalError<br/>json/classify.go"]
    PUB -->|"json.Marshal"| MAPM["mapMarshalError<br/>json/classify.go"]
    MAPU --> SYN["*json.SyntaxError (alias of encoding/json)<br/>msg · Offset"]
    MAPU --> UTE["*json.UnmarshalTypeError (alias of encoding/json)<br/>Value · Type · Offset · Struct · Field"]
    MAPM --> MTE["*json.MarshalerError /<br/>*json.UnsupportedTypeError / *json.UnsupportedValueError"]
    PUB -->|"decode.UnmarshalJSON passes through"| USER["callers (errors.Is / errors.As)"]
    MAPU -->|"engineError.As → *sj.Error → sentinel"| USER
    MAPM -->|"NonFiniteFloatError → UnsupportedValueError"| USER
    PUB --> VAL["decode.ValidJSON / json.Valid<br/>bool only"]
```

- There is one error model: the root `sj` package owns `Code`, `Error`,
  `ErrorAt`, `CodeOf`, and `Format`. `encode`, `decode`, and every internal
  kernel return `*sj.Error` directly. `ErrorAt` hands out shared immutable
  entries for offsets below 64 and for the unknown offset (-1). Error paths
  therefore do not allocate and need no conversion layer between layers.
- `json` reports failures as `encoding/json` errors. `SyntaxError` and
  `UnmarshalTypeError` are aliases of the standard-library types, so
  `errors.As` matches errors from either library, and the other error types
  are aliases too. `mapUnmarshalError` classifies a failure on the error path.
  It runs `encoding/json` over a shadow target shaped like the caller target
  (a hook-free mirror when the type reaches an unmarshal hook). The reported
  kind, struct, field, and offset therefore come from the `encoding/json`
  rules. The code wraps the result in an `engineError` whose `As` matches
  `*sj.Error`, so `errors.Is(err, sj.ErrTypeMismatch)` and `sj.CodeOf(err)`
  work through the facade.
- Non-finite floats report `encode.NonFiniteFloatError`. `json.Marshal` turns
  this error into `encoding/json.UnsupportedValueError` with the same value
  text.
- Validation entry points (`Valid`, `ValidJSON`) return only `bool`.

## Invariants and design rules

- **Pure Go only.** The code uses no cgo, assembly, SIMD intrinsics, or
  `GOARCH`-specific files. Only `internal/number/numberformat_le.go` and
  `internal/number/numberformat_be.go` carry build tags, for byte order.
- **Padding contract.** Padded parse paths need `sj.Padding` (64) zero bytes
  after the input. `UnmarshalJSON` copies into parser scratch with the pad
  tail. Stream buffers zero the tail after every read. Direct helpers pass
  aligned padded slices.
- **Keep the interface narrow.** `encode` exports two entry points. `decode`
  exports three. Anything that `json` or the harness does not need is
  unexported or in `internal/`. `encode` and `decode` share nothing directly.
  Shared types and rules live in the root package or in an `internal/*` kernel.
- **One engine per direction, no speculative seams.** If a second real
  implementation exists, add an interface.
- **Arenas keep exact GC pointer maps.** The code carves slice backings and
  interface boxes from typed chunk allocations. It never uses untyped byte
  buffers that hold pointers.
- **Fast paths preserve exact errors.** On unusual input, every direct or fast
  path returns an `ok=false` or `handled=false` signal. The indexed decoder
  then produces identical results and error offsets.
- **No hidden global mutable state.** Shared state includes only read-only
  tables and a few fixed items. The items are the layout probe
  (`stringAnyMapFast`, `stringAnyMapInfo`) set once in `init()`
  (`encode/mapiter.go`), `marshalPlanCache` (`sync.Map`), `marshalBufPool`,
  `decodePlanTemplates`, `streamFastPlanCache`, and `parserPool`.
- **Single-purpose commits, gates that pass**: `gofmt -l .`, `go vet ./...`,
  `golangci-lint run ./...`, `go test ./... -count=1`, `-race` on the public
  packages, fuzz seed replay, cross builds.

## Tests and verification

A test file name matches the behavior that the file covers.

| Area | Files | Coverage |
|---|---|---|
| Facade parity | `json/compat_diff_test.go`, `json/compat_errors_test.go`, `json/compat_errors_iface_test.go`, `json/fastopts_test.go`, `json/json_diff_test.go`, `json/fuzz_facade_test.go`, `json/jsonfuzz_test.go`, `json/rfc_test.go`, `json/valid_test.go` | Differential checks against `encoding/json` for values, structs, containers, encoder and decoder semantics, chunked stream, and concurrency. Rapid property tests. Native fuzz targets (`FuzzJSONFacadeParity` and others). The structure-aware json-fuzz adapter and gates (`FuzzJSONFuzzStructureAware`, `FuzzJSONFuzzFacadeGates`, plus deterministic corpus runs and generated-mutation runs). The RFC 8259 corpus in `json/testdata/JSONTestSuite`. |
| Encoder | `encode/fuzz_roundtrip_test.go`, `encode/fuzz_encoder_fault_test.go`, `encode/jsoncompat_test.go`, `encode/fuzz_test.go`, `encode/pbt_encode_test.go`, `encode/mapkey_test.go`, `encode/mapiter_test.go`, `encode/mapsort_test.go`, `encode/marshal_iface_test.go`, `encode/marshal_omitzero_test.go`, `encode/marshal_htmlescape_test.go`, `encode/raw_diff_test.go`, `encode/raw_invalid_test.go`, `encode/escape_diff_test.go`, `encode/float_int_test.go` | Marshal round-trips, stream encoder chunks, and injected write failures. `encoding/json` tag and hook compatibility. Map-key and map-iterator parity. Allocation counts. |
| Decoder | `decode/fuzz_decode_diff_test.go`, `decode/fuzz_generic_test.go`, `decode/decode_validate_any_test.go`, `decode/compat_bytes_test.go`, `decode/compat_interface_test.go`, `decode/compat_pointer_test.go`, `decode/decode_*_test.go` | Typed, generic, and streaming decode parity with `encoding/json`. Error parity for `*any` validation against the pre-pass. Rapid container state machines. Chunked-decoder semantics. |
| Kernels | `internal/scan/fuzz_scan_invariants_test.go`, `internal/scan/fuzz_test.go`, `internal/strings/*_test.go`, `internal/utf8/*_test.go`, `internal/number/*_test.go` | Portable scanner invariants, unescape and escape differentials, UTF-8 validation, number parse and format differentials, and fuzz seed replay. |

- Shared corpus fixtures: `json/testdata/JSONTestSuite` (RFC 8259
  JSONTestSuite, 318 files), `testdata/corpus/jsonchecker` (JSON_checker pass
  and fail cases, 105 files), and `testdata/twitter.json` for Valid parity and
  scanner benchmarks.
- `pgregory.net/rapid` and `github.com/probelabs/json-fuzz` are test-only
  dependencies. Production packages depend on zero external modules.
- `scripts/fuzz_pure.sh` runs the curated fuzz targets for every package.
  These targets are `FuzzEncodeMarshalDifferential`, `FuzzStreamEncoderFailure`,
  `FuzzJSONFacadeParity`, `FuzzJSONFuzzStructureAware`,
  `FuzzJSONFuzzFacadeGates`, `FuzzUnmarshalJSONContainerSemantics`, and others.
  The script also runs seed replay and rapid property checks.
  `.github/workflows/ci.yml` runs `make fmt-check`, `make lint`, and `make test`.
- `scripts/benchcharts.py` reads the tables in `RESULTS.md` and writes the light
  and dark SVG charts in `docs/img`. `make charts` runs it.
