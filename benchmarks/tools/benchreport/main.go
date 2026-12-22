// Command benchreport joins Go benchmark output with the canonical C++
// reference mapping.
//
// Usage:
//
//	go run ./benchmarks/tools/benchreport \
//	  -in /tmp/bench.txt \
//	  -manifest benchmarks/data/canonical_manifest.csv \
//	  -cpp benchmarks/data/cpp_reference_arm64.csv \
//	  -out benchmarks/results/arm64
//
// See benchmarks/README.md for the full workflow.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	var (
		in       = flag.String("in", "", "Go benchmark output file (default stdin)")
		manifest = flag.String(
			"manifest",
			"benchmarks/data/canonical_manifest.csv",
			"canonical manifest CSV",
		)
		cpp     = flag.String("cpp", "", "C++ reference CSV for the report mode")
		caveats = flag.String(
			"caveats",
			"benchmarks/data/caveats.csv",
			"caveat registry CSV",
		)
		out = flag.String(
			"out",
			"",
			"output directory for mapping/summary/skipped/gaps CSVs",
		)
		checkCoverage = flag.Bool(
			"check-coverage",
			false,
			"verify that every measured manifest row is emitted",
		)
		requireFixtures = flag.Bool(
			"require-fixtures",
			false,
			"fail when a fixture-dependent row has no sample",
		)
		allowMissing = flag.Bool(
			"allow-missing",
			false,
			"do not fail on missing Go names in the report mode",
		)
		printRegex = flag.Bool(
			"print-regex",
			false,
			"print an anchored -bench regexp of canonical top-level functions",
		)
		count = flag.Int(
			"count",
			1,
			"expected number of -count repetitions per Go benchmark",
		)
	)
	flag.Parse()

	rows, err := LoadManifest(*manifest)
	if err != nil {
		fatal(err)
	}

	if *printRegex {
		fmt.Println(BenchRegexp(rows))
		return
	}

	samples, err := readSamples(*in)
	if err != nil {
		fatal(err)
	}

	if *checkCoverage {
		coverage := CheckCoverage(rows, samples, CoverageOptions{
			RequireFixtures: *requireFixtures,
			Count:           *count,
		})
		fmt.Print(coverage)
		if !coverage.OK(*requireFixtures) {
			os.Exit(1)
		}
		return
	}

	if *cpp == "" {
		fatal(errors.New("report mode needs -cpp (or use -check-coverage / -print-regex)"))
	}
	refs, err := LoadCPPReference(*cpp)
	if err != nil {
		fatal(err)
	}
	caveatSet, err := LoadCaveats(*caveats)
	if err != nil && !os.IsNotExist(err) {
		fatal(err)
	}

	mapping := BuildMapping(rows, samples, refs, caveatSet)
	missing := 0
	for _, m := range mapping {
		if m.Status == "measured" && !m.HasGoSample {
			missing++
		}
	}
	if missing > 0 && !*allowMissing {
		fatal(
			fmt.Errorf(
				"%d measured rows have no Go sample (use -allow-missing for partial runs)",
				missing,
			),
		)
	}

	summary := Summarize(mapping)
	skipped := SkippedRows(mapping)
	gaps := GapsOverOnePointFive(mapping)

	if *out == "" {
		fatal(errors.New("report mode needs -out"))
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}
	write := func(name string, data []byte) {
		path := filepath.Join(*out, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("wrote %s (%d bytes)\n", path, len(data))
	}
	write("mapping.csv", MappingCSV(mapping))
	write("summary.csv", SummaryCSV(summary))
	write("skipped.csv", SkippedCSV(skipped))
	write("gaps-over-1.5.csv", GapsCSV(gaps))
}

func readSamples(path string) ([]Sample, error) {
	if path == "" {
		return ParseBenchOutput(os.Stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ParseBenchOutput(f)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "benchreport:", err)
	os.Exit(1)
}
