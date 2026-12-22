package main

import (
	"math"
	"strings"
	"testing"
)

const sampleOutput = `goos: darwin
goarch: arm64
pkg: example
cpu: Apple M5 Pro
BenchmarkParseTwitter-15 10 115062.0 ns/op 12.3 MB/s 1024 B/op 7 allocs/op
BenchmarkArrayIterationTraversalForward/0/0-15 1 1.60 ns/op
BenchmarkArrayIterationTraversalForward/0/0-15 1 1.70 ns/op
BenchmarkArrayIterationTraversalForward/4096/0-15 1 12.00 ns/op
BenchmarkDomGetInt64-15                                	        	         0.00 ns/op
BenchmarkDomGetInt64/5-15                             	       1	         9.00 ns/op
BenchmarkDomGetInt64/12-15                            	       1	        10.00 ns/op
BenchmarkDomGetInt64/19-15                            	       1	        11.00 ns/op
PASS
`

func parseSample(t *testing.T) []Sample {
	t.Helper()
	samples, err := ParseBenchOutput(strings.NewReader(sampleOutput))
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestBenchmarkNameStripsGOMAXPROCS(t *testing.T) {
	cases := map[string]string{
		"BenchmarkParseTwitter-15":   "BenchmarkParseTwitter",
		"BenchmarkArray/0/0-8":       "BenchmarkArray/0/0",
		"BenchmarkFastMinifyTwitter": "BenchmarkFastMinifyTwitter",
	}
	for in, want := range cases {
		if got := BenchmarkName(in); got != want {
			t.Errorf("BenchmarkName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseBenchOutput(t *testing.T) {
	samples := parseSample(t)
	if len(samples) != 8 {
		t.Fatalf("samples = %d, want 8", len(samples))
	}
	if samples[0].Name != "BenchmarkParseTwitter" || samples[0].NsOp != 115062 ||
		!samples[0].HasNs {
		t.Fatalf("first sample = %+v", samples[0])
	}
	if samples[4].Name != "BenchmarkDomGetInt64" || samples[4].HasNs {
		t.Fatalf("parent sample = %+v", samples[4])
	}
	if !samples[1].HasNs || samples[1].NsOp != 1.6 {
		t.Fatalf("sub-benchmark sample = %+v", samples[1])
	}
}

func TestGroupSamples(t *testing.T) {
	groups := GroupSamples(parseSample(t))
	g := groups["BenchmarkArrayIterationTraversalForward/0/0"]
	if g == nil || g.Occurrences != 2 || len(g.Ns) != 2 {
		t.Fatalf("group = %+v", g)
	}
	if got := Median(g.Ns); got != 1.65 {
		t.Fatalf("median = %v, want 1.65", got)
	}
	lo, hi := MinMax(g.Ns)
	if lo != 1.6 || hi != 1.7 {
		t.Fatalf("min/max = %v/%v", lo, hi)
	}
	if g := groups["BenchmarkDomGetInt64"]; g == nil || g.Occurrences != 1 || len(g.Ns) != 0 {
		t.Fatalf("parent group = %+v", g)
	}
}

func TestMedianEvenOdd(t *testing.T) {
	if got := Median([]float64{3, 1, 2}); got != 2 {
		t.Fatalf("odd median = %v", got)
	}
	if got := Median([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Fatalf("even median = %v", got)
	}
	if got := Median(nil); !math.IsNaN(got) {
		t.Fatalf("empty median = %v", got)
	}
}

func TestGeomeanAndPercentile(t *testing.T) {
	if got := Geomean([]float64{1, 4}); math.Abs(got-2) > 1e-12 {
		t.Fatalf("geomean = %v, want 2", got)
	}
	v := make([]float64, 100)
	for i := range v {
		v[i] = float64(i + 1)
	}
	if got := Percentile(v, 0.90); got != 90 {
		t.Fatalf("p90 = %v, want 90", got)
	}
}

func TestConvertGo(t *testing.T) {
	if got := ConvertGo(2000000, "go_per_value_1e6"); got != 2 {
		t.Fatalf("per-value = %v", got)
	}
	if got := ConvertGo(123, "direct"); got != 123 {
		t.Fatalf("direct = %v", got)
	}
	if got := ConvertGo(123, "cpp_per_byte_x_161"); got != 123 {
		t.Fatalf("cpp-side conversion = %v", got)
	}
}

func testManifest() []ManifestRow {
	return []ManifestRow{
		{
			Category:   "workload",
			CPPName:    "a<dom>",
			GoName:     "BenchmarkA",
			Status:     "measured",
			Unit:       "ns/op",
			Conversion: "direct",
			Fixture:    "",
		},
		{
			Category:   "workload",
			CPPName:    "b<dom>",
			GoName:     "BenchmarkB",
			Status:     "measured",
			Unit:       "ns/op",
			Conversion: "direct",
			Fixture:    "twitter.json",
		},
		{
			Category:   "number_accessors",
			CPPName:    "c/5",
			GoName:     "BenchmarkC/5",
			Status:     "measured",
			Unit:       "ns/value",
			Conversion: "go_per_value_1e6",
		},
		{
			Category: "stream_formats",
			CPPName:  "d",
			GoName:   "",
			Status:   "skipped_threaded",
			Unit:     "ns/op",
		},
	}
}

func testRefs() map[string]CPPRef {
	return map[string]CPPRef{
		"a<dom>": {Category: "workload", Name: "a<dom>", Ns: 100, Unit: "ns/op"},
		"b<dom>": {Category: "workload", Name: "b<dom>", Ns: 200, Unit: "ns/op"},
		"c/5":    {Category: "number_accessors", Name: "c/5", Ns: 2, Unit: "ns/value"},
		"d":      {Category: "stream_formats", Name: "d", Ns: 50, Unit: "ns/op"},
	}
}

func TestBuildMapping(t *testing.T) {
	samples := []Sample{
		{Name: "BenchmarkA", NsOp: 150, HasNs: true},
		{Name: "BenchmarkA", NsOp: 250, HasNs: true},
		{Name: "BenchmarkC/5", NsOp: 3000000, HasNs: true},
	}
	caveats := map[string]Caveat{"BenchmarkA": {Class: "caveat_x", Reason: "r"}}
	mapping := BuildMapping(testManifest(), samples, testRefs(), caveats)
	if len(mapping) != 4 {
		t.Fatalf("mapping rows = %d", len(mapping))
	}
	a := mapping[0]
	if !a.HasGoSample || a.GoNsOp != 200 || a.Reps != 2 || a.RepMin != 150 || a.RepMax != 250 {
		t.Fatalf("A = %+v", a)
	}
	if !a.HasRatio || a.Ratio != 2 {
		t.Fatalf("A ratio = %+v", a)
	}
	if a.CaveatClass != "caveat_x" {
		t.Fatalf("A caveat = %q", a.CaveatClass)
	}
	if mapping[1].HasGoSample {
		t.Fatalf("B should be missing: %+v", mapping[1])
	}
	c := mapping[2]
	if c.GoNsCompared != 3 || c.Ratio != 1.5 {
		t.Fatalf("C = %+v", c)
	}
	if mapping[3].HasGoSample || mapping[3].Status != "skipped_threaded" || !mapping[3].HasCPP {
		t.Fatalf("D = %+v", mapping[3])
	}
}

func TestSummarize(t *testing.T) {
	samples := []Sample{
		{Name: "BenchmarkA", NsOp: 200, HasNs: true},       // ratio 2, caveat
		{Name: "BenchmarkC/5", NsOp: 3000000, HasNs: true}, // ratio 1.5, actionable boundary
	}
	mapping := BuildMapping(
		testManifest(),
		samples,
		testRefs(),
		map[string]Caveat{"BenchmarkA": {Class: "caveat_x"}},
	)
	summary := Summarize(mapping)
	all := summary[len(summary)-1]
	if all.Category != "ALL" || all.Measured != 3 || all.Skipped != 1 {
		t.Fatalf("ALL = %+v", all)
	}
	if all.GT15 != 1 || all.CaveatGT15 != 1 || all.ActionableGT15 != 0 {
		t.Fatalf("ALL counts = %+v", all)
	}
	if len(summary) != 4 {
		t.Fatalf("summary rows = %d, want 3 categories + ALL", len(summary))
	}
}

func TestCheckCoverage(t *testing.T) {
	samples := []Sample{
		{Name: "BenchmarkA", NsOp: 1, HasNs: true},
		{Name: "BenchmarkC/5", NsOp: 1, HasNs: true},
	}
	c := CheckCoverage(testManifest(), samples, CoverageOptions{})
	if c.Matched != 3 || c.Skipped != 1 || c.Missing != 0 || c.Duplicates != 0 ||
		c.FixtureSkips != 1 {
		t.Fatalf("coverage = %+v", c)
	}
	if !c.OK(false) || c.OK(true) {
		t.Fatalf("OK semantics wrong: %+v", c)
	}

	c = CheckCoverage(testManifest(), samples[1:], CoverageOptions{RequireFixtures: true})
	if c.Missing != 2 || c.FixtureSkips != 0 {
		t.Fatalf("strict missing coverage = %+v", c)
	}
	if c.OK(true) {
		t.Fatalf("strict coverage should fail: %+v", c)
	}

	dup := append(append([]Sample{}, samples...), Sample{Name: "BenchmarkA", NsOp: 1, HasNs: true})
	c = CheckCoverage(testManifest(), dup, CoverageOptions{})
	if c.Duplicates != 1 {
		t.Fatalf("duplicate coverage = %+v", c)
	}

	noNs := []Sample{{Name: "BenchmarkA"}, {Name: "BenchmarkC/5", NsOp: 1, HasNs: true}}
	c = CheckCoverage(testManifest(), noNs, CoverageOptions{})
	if c.Matched != 3 || c.FixtureSkips != 1 {
		t.Fatalf("no-ns coverage = %+v", c)
	}
}

func TestBenchRegexp(t *testing.T) {
	got := BenchRegexp(testManifest())
	want := "^(BenchmarkA|BenchmarkB|BenchmarkC)$"
	if got != want {
		t.Fatalf("regexp = %q, want %q", got, want)
	}
}

func TestCSVRoundTrip(t *testing.T) {
	samples := []Sample{{Name: "BenchmarkA", NsOp: 200, HasNs: true}}
	mapping := BuildMapping(testManifest(), samples, testRefs(), nil)
	records, err := readCSVBytes(MappingCSV(mapping))
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 5 {
		t.Fatalf("mapping CSV rows = %d, want header + 4", len(records))
	}
	if records[0][0] != "category" || records[1][4] != "100" {
		t.Fatalf("mapping CSV = %v", records[:2])
	}

	summary := SummaryCSV(Summarize(mapping))
	records, err = readCSVBytes(summary)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 5 {
		t.Fatalf("summary CSV rows = %d", len(records))
	}

	skipped := SkippedCSV(SkippedRows(mapping))
	records, err = readCSVBytes(skipped)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][2] != "skipped_threaded" {
		t.Fatalf("skipped CSV = %v", records)
	}

	gaps := GapsCSV(GapsOverOnePointFive(mapping))
	records, err = readCSVBytes(gaps)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("gaps CSV rows = %d, want header + 1 (A is a caveat)", len(records))
	}
}
