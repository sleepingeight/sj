# Benchmark result snapshots

Each subdirectory is one `benchreport` run on one host family:

- `arm64/` - Apple Silicon (saved C++ reference: `data/cpp_reference_arm64.csv`)
- `x86/` - x86-64 (saved C++ reference: `data/cpp_reference_x86.csv`)

Never compare a Go run with a C++ reference from another host family.

A snapshot contains `mapping.csv`, `summary.csv`, `skipped.csv`, and
`gaps-over-1.5.csv`. Record the host metadata in the snapshot's `README.md`
when refreshing:

- Go version, `GOOS`/`GOARCH`, CPU model
- C++ compiler and SIMD tier for the reference numbers
- the exact command line
- the caveat registry revision (`data/caveats.csv`)

Refresh with:

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 -benchtime=1s > /tmp/bench-5x.txt
go run ./benchmarks/tools/benchreport -in /tmp/bench-5x.txt \
  -cpp benchmarks/data/cpp_reference_arm64.csv -out benchmarks/results/arm64
```

Snapshots are committed per refresh. Do not edit them by hand.
