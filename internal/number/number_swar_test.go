package number_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// scanNumberScalar is the pre-SWAR reference grammar scan. The SWAR path must
// report the same token end and error code and offset for every input.
func scanNumberScalar(b []byte, i int, n int) (int, error) {
	b = b[:n]
	if uint(i) >= uint(n) {
		return i, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	j := i
	if b[j] == '-' {
		j++
	}
	if uint(j) >= uint(n) {
		return j, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	switch {
	case b[j] == '0':
		j++
	case b[j] >= '1' && b[j] <= '9':
		for uint(j) < uint(n) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
	default:
		return j, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if uint(j) < uint(n) && b[j] == '.' {
		j++
		if uint(j) >= uint(n) || b[j] < '0' || b[j] > '9' {
			return j, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		for uint(j) < uint(n) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
	}
	if uint(j) < uint(n) && (b[j] == 'e' || b[j] == 'E') {
		j++
		if uint(j) < uint(n) && (b[j] == '+' || b[j] == '-') {
			j++
		}
		if uint(j) >= uint(n) || b[j] < '0' || b[j] > '9' {
			return j, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		for uint(j) < uint(n) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
	}
	if uint(j) < uint(n) && !number.NumberTerminators[b[j]] {
		return j, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	return j, nil
}

func checkNumberScanParity(t *testing.T, tok string) {
	t.Helper()
	b := []byte(tok)
	gotEnd, gotErr := number.ScanNumber(b, 0, len(b))
	wantEnd, wantErr := scanNumberScalar(b, 0, len(b))
	if gotEnd != wantEnd || (gotErr == nil) != (wantErr == nil) {
		t.Fatalf(
			"number.ScanNumber(%q) = (%d, %v), want (%d, %v)",
			tok,
			gotEnd,
			gotErr,
			wantEnd,
			wantErr,
		)
	}
	if gotErr != nil || wantErr != nil {
		if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) || gotErr.Error() != wantErr.Error() {
			t.Fatalf("number.ScanNumber(%q) error = %v, want %v", tok, gotErr, wantErr)
		}
	}
}

func TestScanNumberSWARParity(t *testing.T) {
	suffixes := []string{"", " ", ",", "]", "}", "\n", "\t", "a", ".", "x"}
	for _, fracLen := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 11, 12, 13, 15, 16, 17, 23, 24} {
		frac := strings.Repeat("1", fracLen)
		for _, base := range []string{"0.", "1.", "-12."} {
			for _, suffix := range suffixes {
				checkNumberScanParity(t, base+frac+suffix)
			}
			for _, sign := range []string{"e", "E", "e+", "e-"} {
				for _, expLen := range []int{0, 1, 3, 4, 8, 9, 12, 16} {
					tok := base + frac + sign + strings.Repeat("7", expLen)
					checkNumberScanParity(t, tok)
				}
			}
		}
	}
	badBodies := []string{
		".", "-", "-.", "0.", "0.e1", "0e", "0e+", "0e-", "1.2.3", "01",
		"1a", "0x", "+1", "--1", "00.1", "1..2", "1e1e1",
	}
	for _, body := range badBodies {
		checkNumberScanParity(t, body)
	}
	for _, base := range []string{"0.", "12."} {
		for i := range 20 {
			ok := strings.Repeat("3", i)
			for _, bad := range []byte{'a', '/', ':', '.', 'e'} {
				checkNumberScanParity(t, fmt.Sprintf("%s%s%c1", base, ok, bad))
			}
		}
	}
	for _, base := range []string{"0e", "0.", "1."} {
		for i := range 20 {
			checkNumberScanParity(t, base+strings.Repeat("2", i)+"a")
		}
	}
}
