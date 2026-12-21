package minify_test

import (
	"strconv"
	"strings"
	"testing"
)

func TestMinifyIntegerBoundaries(t *testing.T) {
	numbers := []string{
		"0",
		"-1",
		"-9223372036854775808",
		"9223372036854775807",
		"18446744073709551615",
	}
	power := uint64(1)
	for digits := 1; digits <= 19; digits++ {
		numbers = append(numbers,
			strconv.FormatUint(power, 10),
			strconv.FormatUint(power-1, 10),
			"-"+strconv.FormatUint(power, 10))
		power *= 10
	}
	numbers = append(numbers, strconv.FormatUint(power, 10), strconv.FormatUint(power-1, 10))
	for _, number := range numbers {
		json := "[" + number + "]"
		minified, err := minifyString([]byte(" [  " + number + " ] \n"))
		if err != nil {
			t.Fatalf("minify %s: %v", number, err)
		}
		if string(minified) != json {
			t.Errorf("minify %s = %q want %q", number, minified, json)
		}
	}
	all := "[" + strings.Join(numbers, ",") + "]"
	if got, err := minifyString(
		[]byte("  " + all + "  "),
	); err != nil ||
		string(got) != all {
		t.Errorf("minify all numbers = %q, %v", got, err)
	}
}
