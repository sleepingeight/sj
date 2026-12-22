package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ManifestRow is one row of benchmarks/data/canonical_manifest.csv.
type ManifestRow struct {
	Category   string
	CPPName    string
	GoName     string
	Status     string
	Unit       string
	Conversion string
	CPPSource  string
	Fixture    string
	Note       string
}

// Measured reports whether the row has a Go benchmark.
func (m ManifestRow) Measured() bool { return m.Status == "measured" }

// LoadManifest reads the canonical manifest.
func LoadManifest(path string) ([]ManifestRow, error) {
	records, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	header, err := headerIndex(
		records[0],
		"category",
		"cpp_name",
		"go_name",
		"status",
		"unit",
		"conversion",
		"cpp_source",
		"fixture",
		"note",
	)
	if err != nil {
		return nil, err
	}
	rows := make([]ManifestRow, 0, len(records)-1)
	for _, rec := range records[1:] {
		rows = append(rows, ManifestRow{
			Category:   rec[header["category"]],
			CPPName:    rec[header["cpp_name"]],
			GoName:     rec[header["go_name"]],
			Status:     rec[header["status"]],
			Unit:       rec[header["unit"]],
			Conversion: rec[header["conversion"]],
			CPPSource:  rec[header["cpp_source"]],
			Fixture:    rec[header["fixture"]],
			Note:       rec[header["note"]],
		})
	}
	return rows, nil
}

// CPPRef is one row of a C++ reference CSV.
type CPPRef struct {
	Category  string
	Name      string
	Ns        float64
	Unit      string
	NsPerByte string
	Source    string
	Note      string
}

// LoadCPPReference reads a C++ reference CSV.
func LoadCPPReference(path string) (map[string]CPPRef, error) {
	records, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	header, err := headerIndex(
		records[0],
		"category",
		"cpp_name",
		"cpp_ns",
		"unit",
		"cpp_ns_per_byte",
		"source",
		"note",
	)
	if err != nil {
		return nil, err
	}
	refs := make(map[string]CPPRef, len(records)-1)
	for _, rec := range records[1:] {
		ns, err := parseFloat(rec[header["cpp_ns"]])
		if err != nil {
			return nil, fmt.Errorf(
				"%s: cpp_ns %q: %w",
				rec[header["cpp_name"]],
				rec[header["cpp_ns"]],
				err,
			)
		}
		ref := CPPRef{
			Category:  rec[header["category"]],
			Name:      rec[header["cpp_name"]],
			Ns:        ns,
			Unit:      rec[header["unit"]],
			NsPerByte: rec[header["cpp_ns_per_byte"]],
			Source:    rec[header["source"]],
			Note:      rec[header["note"]],
		}
		if _, dup := refs[ref.Name]; dup {
			return nil, fmt.Errorf("duplicate cpp_name %q", ref.Name)
		}
		refs[ref.Name] = ref
	}
	return refs, nil
}

// Caveat is one row of the caveat registry.
type Caveat struct {
	Class  string
	Reason string
}

// LoadCaveats reads the caveat registry keyed by Go benchmark name.
func LoadCaveats(path string) (map[string]Caveat, error) {
	records, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	header, err := headerIndex(records[0], "go_name", "caveat_class", "reason")
	if err != nil {
		return nil, err
	}
	caveats := make(map[string]Caveat, len(records)-1)
	for _, rec := range records[1:] {
		name := rec[header["go_name"]]
		if name == "" {
			continue
		}
		caveats[name] = Caveat{Class: rec[header["caveat_class"]], Reason: rec[header["reason"]]}
	}
	return caveats, nil
}

// Sample is one parsed benchmark line.
type Sample struct {
	Name  string
	NsOp  float64
	HasNs bool
}

var gomaxprocsSuffix = regexp.MustCompile(`-\d+$`)

// BenchmarkName strips the trailing -GOMAXPROCS suffix.
func BenchmarkName(field string) string {
	return gomaxprocsSuffix.ReplaceAllString(field, "")
}

// ParseBenchOutput parses `go test -bench` output. Lines that name a
// benchmark without metrics (aggregate parent lines) are kept with HasNs
// false so coverage can tell "emitted" from "missing".
func ParseBenchOutput(r io.Reader) ([]Sample, error) {
	var samples []Sample
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		fields := strings.Fields(line)
		sample := Sample{Name: BenchmarkName(fields[0])}
		if len(fields) >= 3 {
			if _, err := strconv.Atoi(fields[1]); err == nil {
				for i := 2; i+1 < len(fields); i += 2 {
					if fields[i+1] != "ns/op" {
						continue
					}
					v, err := strconv.ParseFloat(fields[i], 64)
					if err != nil {
						return nil, fmt.Errorf("%s: ns/op %q: %w", sample.Name, fields[i], err)
					}
					sample.NsOp = v
					sample.HasNs = true
				}
			}
		}
		samples = append(samples, sample)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return samples, nil
}

// NameStats aggregates every sample emitted under one benchmark name.
type NameStats struct {
	Occurrences int
	Ns          []float64
}

// GroupSamples groups samples by exact benchmark name.
func GroupSamples(samples []Sample) map[string]*NameStats {
	groups := make(map[string]*NameStats)
	for _, s := range samples {
		g := groups[s.Name]
		if g == nil {
			g = &NameStats{}
			groups[s.Name] = g
		}
		g.Occurrences++
		if s.HasNs {
			g.Ns = append(g.Ns, s.NsOp)
		}
	}
	return groups
}

// Median returns the median of v (mean of the two middle values when even).
func Median(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// MinMax returns the smallest and largest value.
func MinMax(v []float64) (float64, float64) {
	if len(v) == 0 {
		return math.NaN(), math.NaN()
	}
	lo, hi := v[0], v[0]
	for _, x := range v[1:] {
		lo = math.Min(lo, x)
		hi = math.Max(hi, x)
	}
	return lo, hi
}

// ConvertGo turns a raw Go ns/op into the C++ comparison unit.
func ConvertGo(nsOp float64, conversion string) float64 {
	if conversion == "go_per_value_1e6" {
		return nsOp / 1e6
	}
	return nsOp
}

// MappingRow is one joined manifest row.
type MappingRow struct {
	Category     string
	CPPName      string
	GoName       string
	Status       string
	CPPNs        float64
	HasCPP       bool
	CPPUnit      string
	CPPNsPerByte string
	GoNsOp       float64
	HasGoSample  bool
	GoNsCompared float64
	Ratio        float64
	HasRatio     bool
	Unit         string
	Reps         int
	RepMin       float64
	RepMax       float64
	CaveatClass  string
	Note         string
}

// BuildMapping joins manifest rows with Go samples and C++ references.
func BuildMapping(
	rows []ManifestRow,
	samples []Sample,
	refs map[string]CPPRef,
	caveats map[string]Caveat,
) []MappingRow {
	groups := GroupSamples(samples)
	out := make([]MappingRow, 0, len(rows))
	for _, row := range rows {
		m := MappingRow{
			Category: row.Category,
			CPPName:  row.CPPName,
			GoName:   row.GoName,
			Status:   row.Status,
			Unit:     row.Unit,
			Note:     row.Note,
		}
		if ref, ok := refs[row.CPPName]; ok {
			m.CPPNs = ref.Ns
			m.HasCPP = true
			m.CPPUnit = ref.Unit
			m.CPPNsPerByte = ref.NsPerByte
		}
		if c, ok := caveats[row.GoName]; ok {
			m.CaveatClass = c.Class
		}
		if g := groups[row.GoName]; g != nil && len(g.Ns) > 0 {
			m.GoNsOp = Median(g.Ns)
			m.HasGoSample = true
			m.Reps = len(g.Ns)
			m.RepMin, m.RepMax = MinMax(g.Ns)
			m.GoNsCompared = ConvertGo(m.GoNsOp, row.Conversion)
			if m.HasCPP && m.CPPNs > 0 {
				m.Ratio = m.GoNsCompared / m.CPPNs
				m.HasRatio = true
			}
		}
		out = append(out, m)
	}
	return out
}

// SummaryRow is one category aggregate.
type SummaryRow struct {
	Category          string
	Measured          int
	Skipped           int
	Min               float64
	Median            float64
	Geomean           float64
	P90               float64
	Max               float64
	GT15              int
	CaveatGT15        int
	ActionableGT15    int
	GeomeanActionable float64
	HasRatios         bool
}

// Summarize aggregates the mapping per category plus an ALL row.
func Summarize(mapping []MappingRow) []SummaryRow {
	var order []string
	byCategory := make(map[string][]MappingRow)
	for _, m := range mapping {
		if _, ok := byCategory[m.Category]; !ok {
			order = append(order, m.Category)
		}
		byCategory[m.Category] = append(byCategory[m.Category], m)
	}
	out := make([]SummaryRow, 0, len(order)+1)
	for _, category := range order {
		out = append(out, summarizeOne(category, byCategory[category]))
	}
	out = append(out, summarizeOne("ALL", mapping))
	return out
}

func summarizeOne(category string, rows []MappingRow) SummaryRow {
	s := SummaryRow{Category: category}
	var ratios []float64
	var actionable []float64
	for _, m := range rows {
		if m.Status == "measured" {
			s.Measured++
		} else {
			s.Skipped++
		}
		if !m.HasRatio {
			continue
		}
		ratios = append(ratios, m.Ratio)
		if m.Ratio > 1.5 {
			s.GT15++
			if m.CaveatClass != "" {
				s.CaveatGT15++
			} else {
				actionable = append(actionable, m.Ratio)
			}
		}
	}
	s.ActionableGT15 = s.GT15 - s.CaveatGT15
	if len(ratios) == 0 {
		return s
	}
	s.HasRatios = true
	s.Min, s.Max = MinMax(ratios)
	s.Median = Median(ratios)
	s.Geomean = Geomean(ratios)
	s.P90 = Percentile(ratios, 0.90)
	s.GeomeanActionable = Geomean(actionable)
	return s
}

// Geomean returns the geometric mean of positive values.
func Geomean(v []float64) float64 {
	var sum float64
	n := 0
	for _, x := range v {
		if x > 0 {
			sum += math.Log(x)
			n++
		}
	}
	if n == 0 {
		return math.NaN()
	}
	return math.Exp(sum / float64(n))
}

// Percentile returns the nearest-rank percentile of v.
func Percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	rank := int(math.Ceil(p * float64(len(s))))
	rank = max(1, rank)
	rank = min(rank, len(s))
	return s[rank-1]
}

// Coverage is the -check-coverage result.
type Coverage struct {
	Matched      int
	Skipped      int
	Missing      int
	Duplicates   int
	FixtureSkips int
}

// CoverageOptions configures CheckCoverage.
type CoverageOptions struct {
	RequireFixtures bool
	Count           int
}

// CheckCoverage matches every measured manifest row against the samples.
// A name emitted without ns/op still counts as matched. A missing
// fixture-dependent row counts as a fixture skip unless RequireFixtures is
// set, in which case it is a failure.
func CheckCoverage(rows []ManifestRow, samples []Sample, opts CoverageOptions) Coverage {
	groups := GroupSamples(samples)
	count := max(1, opts.Count)
	var c Coverage
	for _, row := range rows {
		if !row.Measured() {
			c.Skipped++
			continue
		}
		g := groups[row.GoName]
		occurrences := 0
		hasNs := false
		if g != nil {
			occurrences = g.Occurrences
			hasNs = len(g.Ns) > 0
		}
		if occurrences > count {
			c.Duplicates++
		}
		if occurrences == 0 {
			if row.Fixture != "" && !opts.RequireFixtures {
				c.Matched++
				c.FixtureSkips++
				continue
			}
			c.Missing++
			continue
		}
		c.Matched++
		if !hasNs && row.Fixture != "" {
			c.FixtureSkips++
		}
	}
	return c
}

// String renders the coverage report line.
func (c Coverage) String() string {
	return fmt.Sprintf("matched=%d skipped=%d missing=%d duplicates=%d fixture_skips=%d\n",
		c.Matched, c.Skipped, c.Missing, c.Duplicates, c.FixtureSkips)
}

// OK reports whether the coverage result passes.
func (c Coverage) OK(requireFixtures bool) bool {
	return c.Missing == 0 && c.Duplicates == 0 && (!requireFixtures || c.FixtureSkips == 0)
}

// BenchRegexp returns an anchored -bench regexp of canonical top-level
// functions, sorted and de-duplicated.
func BenchRegexp(rows []ManifestRow) string {
	seen := make(map[string]bool)
	var names []string
	for _, row := range rows {
		if !row.Measured() {
			continue
		}
		top := row.GoName
		if i := strings.IndexByte(top, '/'); i >= 0 {
			top = top[:i]
		}
		if top == "" || seen[top] {
			continue
		}
		seen[top] = true
		names = append(names, top)
	}
	sort.Strings(names)
	return "^(" + strings.Join(names, "|") + ")$"
}

// MappingCSV renders mapping rows.
func MappingCSV(mapping []MappingRow) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(
		[]string{
			"category",
			"cpp_name",
			"go_name",
			"status",
			"cpp_ns",
			"cpp_unit",
			"cpp_ns_per_byte",
			"go_ns_op",
			"go_ns_compared",
			"ratio",
			"unit",
			"reps",
			"rep_min",
			"rep_max",
			"caveat_class",
			"note",
		},
	)
	for _, m := range mapping {
		rec := []string{
			m.Category,
			m.CPPName,
			m.GoName,
			m.Status,
			"",
			m.CPPUnit,
			m.CPPNsPerByte,
			"",
			"",
			"",
			m.Unit,
			"",
			"",
			"",
			m.CaveatClass,
			m.Note,
		}
		if m.HasCPP {
			rec[4] = formatFloat(m.CPPNs)
		}
		if m.HasGoSample {
			rec[7] = formatFloat(m.GoNsOp)
			rec[8] = formatFloat(m.GoNsCompared)
			rec[11] = strconv.Itoa(m.Reps)
			rec[12] = formatFloat(m.RepMin)
			rec[13] = formatFloat(m.RepMax)
		}
		if m.HasRatio {
			rec[9] = formatFloat(m.Ratio)
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.Bytes()
}

// SummaryCSV renders category summaries.
func SummaryCSV(summary []SummaryRow) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(
		[]string{"category", "measured", "skipped", "min", "median", "geomean", "p90", "max",
			"gt1_5", "caveat_gt1_5", "actionable_gt1_5", "geomean_actionable"},
	)
	for _, s := range summary {
		rec := []string{
			s.Category,
			strconv.Itoa(s.Measured),
			strconv.Itoa(s.Skipped),
			"",
			"",
			"",
			"",
			"",
			strconv.Itoa(s.GT15),
			strconv.Itoa(s.CaveatGT15),
			strconv.Itoa(s.ActionableGT15),
			"",
		}
		if s.HasRatios {
			rec[3] = formatFloat(s.Min)
			rec[4] = formatFloat(s.Median)
			rec[5] = formatFloat(s.Geomean)
			rec[6] = formatFloat(s.P90)
			rec[7] = formatFloat(s.Max)
			if !math.IsNaN(s.GeomeanActionable) {
				rec[11] = formatFloat(s.GeomeanActionable)
			}
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.Bytes()
}

// SkippedRows returns mapping rows without a Go benchmark.
func SkippedRows(mapping []MappingRow) []MappingRow {
	var out []MappingRow
	for _, m := range mapping {
		if m.Status != "measured" {
			out = append(out, m)
		}
	}
	return out
}

// SkippedCSV renders skipped manifest rows.
func SkippedCSV(skipped []MappingRow) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"category", "cpp_name", "status", "reason"})
	for _, m := range skipped {
		_ = w.Write([]string{m.Category, m.CPPName, m.Status, m.Note})
	}
	w.Flush()
	return buf.Bytes()
}

// GapsOverOnePointFive returns actionable rows above 1.5x.
func GapsOverOnePointFive(mapping []MappingRow) []MappingRow {
	var out []MappingRow
	for _, m := range mapping {
		if m.HasRatio && m.Ratio > 1.5 && m.CaveatClass == "" {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Ratio > out[j].Ratio
	})
	return out
}

// GapsCSV renders actionable gap rows.
func GapsCSV(gaps []MappingRow) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(
		[]string{
			"category",
			"cpp_name",
			"go_name",
			"ratio",
			"go_ns_compared",
			"cpp_ns",
			"unit",
			"note",
		},
	)
	for _, m := range gaps {
		_ = w.Write([]string{m.Category, m.CPPName, m.GoName, formatFloat(m.Ratio),
			formatFloat(m.GoNsCompared), formatFloat(m.CPPNs), m.Unit, m.Note})
	}
	w.Flush()
	return buf.Bytes()
}

func formatFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func parseFloat(s string) (float64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, errors.New("empty number")
	}
	return strconv.ParseFloat(s, 64)
}

func readCSVBytes(data []byte) ([][]string, error) {
	return csv.NewReader(bytes.NewReader(data)).ReadAll()
}

func readCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%s: empty CSV", path)
	}
	return records, nil
}

func headerIndex(header []string, names ...string) (map[string]int, error) {
	index := make(map[string]int, len(header))
	for i, h := range header {
		index[h] = i
	}
	for _, name := range names {
		if _, ok := index[name]; !ok {
			return nil, fmt.Errorf("CSV header has no %q column", name)
		}
	}
	return index, nil
}
