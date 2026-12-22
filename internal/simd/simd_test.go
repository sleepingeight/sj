package simd_test

import (
	"runtime"
	"testing"

	"github.com/sleepingeight/sj/internal/simd"
)

func TestCurrentArchMatchesGOARCH(t *testing.T) {
	var want simd.Arch
	var wantName string
	switch runtime.GOARCH {
	case "arm64":
		want, wantName = simd.ArchARM64, "arm64"
	case "amd64":
		want, wantName = simd.ArchAMD64, "amd64"
	default:
		want, wantName = simd.ArchGeneric, "generic"
	}
	if got := simd.CurrentArch(); got != want {
		t.Fatalf("CurrentArch() = %v, want %v", got, want)
	}
	if got := simd.CurrentArch().String(); got != wantName {
		t.Fatalf("CurrentArch().String() = %q, want %q", got, wantName)
	}
	wantNEON := runtime.GOARCH == "arm64"
	if got := simd.HasNEON(); got != wantNEON {
		t.Fatalf("HasNEON() = %v, want %v", got, wantNEON)
	}
}

func TestCurrentX86TierConsistency(t *testing.T) {
	features := simd.CurrentX86Features()
	tier := simd.CurrentX86Tier()
	if tier != simd.X86TierFromFeatures(features) {
		t.Fatalf("CurrentX86Tier() = %d, want %d from features %#x",
			tier, simd.X86TierFromFeatures(features), features)
	}
	if runtime.GOARCH != "amd64" {
		if features != 0 || tier != simd.X86TierFallback {
			t.Fatalf("non-amd64 host reported x86 features=%#x tier=%d", features, tier)
		}
	}
	if !simd.X86Supports(simd.X86TierFallback) || !simd.X86Supports(tier) {
		t.Fatalf("supported tier reported unsupported: %d", tier)
	}
	for candidate := simd.X86TierFallback; candidate <= simd.X86TierIcelake; candidate++ {
		want := candidate <= tier
		if got := simd.X86Supports(candidate); got != want {
			t.Fatalf("X86Supports(%d) = %v, want %v", candidate, got, want)
		}
	}
}
