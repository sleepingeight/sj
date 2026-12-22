package benchmarks

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestCanonicalManifest is the naming and row-count gate for the ported
// suite. It validates the manifest against the checked-in C++ references.
func TestCanonicalManifest(t *testing.T) {
	manifest := readDataCSV(
		t,
		"canonical_manifest.csv",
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

	const total = 624
	if len(manifest) != total {
		t.Fatalf("manifest rows = %d, want %d", len(manifest), total)
	}

	statusCount := map[string]int{}
	categoryCount := map[string]int{}
	fixtureCount := map[string]int{}
	cppNames := map[string]bool{}
	goNames := map[string]bool{}
	for _, row := range manifest {
		statusCount[row["status"]]++
		categoryCount[row["category"]]++
		if row["fixture"] != "" {
			fixtureCount[row["fixture"]]++
		}
		if cppNames[row["cpp_name"]] {
			t.Fatalf("duplicate cpp_name %q", row["cpp_name"])
		}
		cppNames[row["cpp_name"]] = true
		if row["go_name"] == "" {
			continue
		}
		if goNames[row["go_name"]] {
			t.Fatalf("duplicate go_name %q", row["go_name"])
		}
		goNames[row["go_name"]] = true
	}
	wantStatus := map[string]int{
		"measured":         603,
		"skipped_threaded": 16,
		"skipped_unported": 4,
		"api_blocked":      1,
	}
	for status, want := range wantStatus {
		if statusCount[status] != want {
			t.Fatalf("status %s = %d, want %d", status, statusCount[status], want)
		}
	}
	if len(statusCount) != len(wantStatus) {
		t.Fatalf("unexpected status values: %v", statusCount)
	}
	wantCategories := map[string]int{
		"array_iteration": 168, "builder_arrays": 204, "car_builder": 1, "dom_api": 14,
		"dom_parse": 1, "from": 32, "number_accessors": 18, "number_serialization": 19,
		"object_revert": 3, "ondemand_walk": 27, "parse_call": 7, "small_documents": 42,
		"stream_formats": 34, "vector_deserialize": 30, "workload": 24,
	}
	if len(categoryCount) != len(wantCategories) {
		t.Fatalf("categories = %v", categoryCount)
	}
	for category, want := range wantCategories {
		if categoryCount[category] != want {
			t.Fatalf("category %s = %d, want %d", category, categoryCount[category], want)
		}
	}
	if len(goNames) != 603 {
		t.Fatalf("unique go names = %d, want 603", len(goNames))
	}
	if len(manifest)-len(goNames) != 21 {
		t.Fatalf("rows without go name = %d, want 21", len(manifest)-len(goNames))
	}
	if len(fixtureCount) != 7 {
		t.Fatalf("fixture families = %v", fixtureCount)
	}
	wantFixtures := map[string]int{
		"twitter.json": 23, "amazon_cellphones.ndjson": 4, "numbers.json": 7,
		"gsoc-2018.json": 2, "canada.json": 1, "mesh.json": 1, "random.json": 1,
	}
	totalFixtures := 0
	for name, want := range wantFixtures {
		if fixtureCount[name] != want {
			t.Fatalf("fixture %s = %d, want %d", name, fixtureCount[name], want)
		}
		totalFixtures += fixtureCount[name]
	}
	if totalFixtures != 39 {
		t.Fatalf("fixture-dependent rows = %d, want 39", totalFixtures)
	}

	topLevel := map[string]bool{}
	allowedConversions := map[string]bool{
		"direct": true, "go_per_value_1e6": true, "cpp_per_byte_x_go_output": true,
		"cpp_per_byte_x_631515": true, "cpp_per_byte_x_161": true,
	}
	for _, row := range manifest {
		if !allowedConversions[row["conversion"]] {
			t.Fatalf("unknown conversion %q for %q", row["conversion"], row["cpp_name"])
		}
		if row["status"] == "measured" && row["go_name"] == "" {
			t.Fatalf("measured row without go_name: %q", row["cpp_name"])
		}
		if row["status"] != "measured" && row["go_name"] != "" {
			t.Fatalf("non-measured row with go_name: %q", row["cpp_name"])
		}
		if row["go_name"] != "" {
			top, _, _ := strings.Cut(row["go_name"], "/")
			topLevel[top] = true
		}
	}
	if len(topLevel) != 407 {
		t.Fatalf("canonical top-level functions = %d, want 407", len(topLevel))
	}

	for _, name := range []string{"cpp_reference_arm64.csv", "cpp_reference_x86.csv"} {
		refs := readDataCSV(
			t,
			name,
			"category",
			"cpp_name",
			"cpp_ns",
			"unit",
			"cpp_ns_per_byte",
			"source",
			"note",
		)
		if len(refs) != total {
			t.Fatalf("%s rows = %d, want %d", name, len(refs), total)
		}
		seen := map[string]bool{}
		for _, row := range refs {
			if seen[row["cpp_name"]] {
				t.Fatalf("%s: duplicate cpp_name %q", name, row["cpp_name"])
			}
			seen[row["cpp_name"]] = true
			if !cppNames[row["cpp_name"]] {
				t.Fatalf("%s: %q is not in the manifest", name, row["cpp_name"])
			}
			if _, err := strconv.ParseFloat(row["cpp_ns"], 64); err != nil {
				t.Fatalf("%s: %q: bad cpp_ns %q", name, row["cpp_name"], row["cpp_ns"])
			}
		}
		for cppName := range cppNames {
			if !seen[cppName] {
				t.Fatalf("%s: missing %q", name, cppName)
			}
		}
	}

	caveats := readDataCSV(t, "caveats.csv", "go_name", "caveat_class", "reason")
	for _, row := range caveats {
		if !goNames[row["go_name"]] {
			t.Fatalf("caveat for unknown benchmark %q", row["go_name"])
		}
		if row["caveat_class"] == "" || row["reason"] == "" {
			t.Fatalf("empty caveat for %q", row["go_name"])
		}
	}
}

func readDataCSV(t *testing.T, name string, required ...string) []map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("data", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(records) == 0 {
		t.Fatalf("%s is empty", name)
	}
	index := map[string]int{}
	for i, h := range records[0] {
		index[h] = i
	}
	for _, h := range required {
		if _, ok := index[h]; !ok {
			t.Fatalf("%s has no %q column", name, h)
		}
	}
	rows := make([]map[string]string, 0, len(records)-1)
	for _, rec := range records[1:] {
		row := make(map[string]string, len(required))
		for _, h := range required {
			row[h] = rec[index[h]]
		}
		rows = append(rows, row)
	}
	return rows
}
