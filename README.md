# sj

`sj` is a pure-Go JSON parser, validator, and serializer inspired by the
simdjson design. It uses staged parsing, optional On-Demand traversal, and
architecture-specific kernels where they help.

The module is organized around three public packages:

- `dom` - tape-backed DOM parsing and random access
- `ondemand` - lazy traversal without materializing a DOM
- `builder` - explicit JSON building and typed encoding

Shared public primitives live in the root `sj` package.

## Package layout

```text
sj/
├── dom/           # DOM parser, iterators, serialization, streams
├── ondemand/      # On-Demand parser, traversal, validation, typed decoding
├── builder/       # JSON builder and reflection-based marshalling
├── fractured/     # Fractured JSON pretty formatting
├── internal/      # shared stage-1, UTF-8, number, string, stream, and minify engines
├── benchmarks/    # Go benchmarks and parity tooling
├── examples/      # runnable examples
└── docs/          # architecture and design documentation
```

## License

The module is licensed under the MIT License. See [LICENSE](LICENSE).

It is a Go port derived from simdjson, which is dual-licensed under
Apache-2.0 or MIT, this repository uses the MIT option and preserves the
upstream simdjson copyright notice.
