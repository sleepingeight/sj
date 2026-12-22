//go:build amd64

package simd

import "testing"

func TestX86CPUIDInstruction(t *testing.T) {
	maxLeaf, ebx, ecx, edx := x86CPUID(0, 0)
	if maxLeaf == 0 {
		t.Fatal("CPUID leaf 0 returned max leaf 0")
	}
	if ebx == 0 && ecx == 0 && edx == 0 {
		t.Fatal("CPUID leaf 0 returned empty vendor string")
	}
	_, _, leaf1ECX, _ := x86CPUID(1, 0)
	osxsaveMask := x86CPUIDLeaf1ECXXSAVE | x86CPUIDLeaf1ECXOSXSAVE
	if leaf1ECX&osxsaveMask == osxsaveMask {
		lo, hi := x86XGETBV()
		if lo == 0 && hi == 0 {
			t.Fatal("XGETBV returned zero XCR0")
		}
	}
}

func TestX86NativeDetectionConsistency(t *testing.T) {
	features := CurrentX86Features()
	tier := CurrentX86Tier()
	t.Logf("x86 features=%#x tier=%d westmere=%v haswell=%v icelake=%v",
		features, tier, X86Supports(X86TierWestmere),
		X86Supports(X86TierHaswell), X86Supports(X86TierIcelake))

	if tier != detectedX86Tier || tier != X86TierFromFeatures(features) {
		t.Fatalf("tier=%d detectedTier=%d fromFeatures=%d disagree",
			tier, detectedX86Tier, X86TierFromFeatures(features))
	}
	if tier < X86TierFallback || tier > X86TierIcelake {
		t.Fatalf("tier %d out of range", tier)
	}
	if !X86Supports(X86TierFallback) || !X86Supports(tier) {
		t.Fatalf("supported tier reported unsupported: %d", tier)
	}
	if tier < X86TierIcelake && X86Supports(tier+1) {
		t.Fatalf("tier %d reported support for higher tier %d", tier, tier+1)
	}
	if X86Supports(-1) || X86Supports(X86TierIcelake+1) {
		t.Fatal("out-of-range tier reported supported")
	}
	for candidate := X86TierFallback; candidate <= X86TierIcelake; candidate++ {
		want := candidate <= tier
		if got := X86Supports(candidate); got != want {
			t.Fatalf("X86Supports(%d) = %v, want %v", candidate, got, want)
		}
	}
	if features&X86FeatureAVX512F == 0 && X86Supports(X86TierIcelake) {
		t.Fatal("Icelake reported supported without AVX512F")
	}
	for range 100 {
		if CurrentX86Tier() != tier {
			t.Fatal("CurrentX86Tier changed on repeat call")
		}
	}
}
