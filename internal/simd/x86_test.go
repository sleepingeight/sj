package simd

import "testing"

func TestX86TierConstants(t *testing.T) {
	if X86TierFallback != 0 || X86TierWestmere != 1 ||
		X86TierHaswell != 2 || X86TierIcelake != 3 {
		t.Fatalf("unexpected tier constants: %d %d %d %d",
			X86TierFallback, X86TierWestmere, X86TierHaswell, X86TierIcelake)
	}
}

func TestX86TierFromFeatures(t *testing.T) {
	westmere := X86FeatureSSE42 | X86FeaturePCLMULQDQ | X86FeaturePOPCNT
	haswell := westmere | X86FeatureAVX | X86FeatureAVX2 |
		X86FeatureBMI1 | X86FeatureBMI2 | X86FeatureLZCNT
	icelake := haswell | X86FeatureAVX512F | X86FeatureAVX512DQ |
		X86FeatureAVX512CD | X86FeatureAVX512BW | X86FeatureAVX512VL |
		X86FeatureAVX512VBMI | X86FeatureAVX512VBMI2

	cases := []struct {
		name     string
		features X86Feature
		want     X86Tier
	}{
		{"no features", 0, X86TierFallback},
		{"sse42 only", X86FeatureSSE42, X86TierFallback},
		{"westmere without sse42", westmere &^ X86FeatureSSE42, X86TierFallback},
		{"westmere without pclmul", westmere &^ X86FeaturePCLMULQDQ, X86TierFallback},
		{"westmere without popcnt", westmere &^ X86FeaturePOPCNT, X86TierFallback},
		{"westmere exact", westmere, X86TierWestmere},
		{"westmere plus avx2 only", westmere | X86FeatureAVX | X86FeatureAVX2, X86TierWestmere},
		{"haswell without sse42", haswell &^ X86FeatureSSE42, X86TierFallback},
		{"haswell without avx", haswell &^ X86FeatureAVX, X86TierWestmere},
		{"haswell without avx2", haswell &^ X86FeatureAVX2, X86TierWestmere},
		{"haswell without bmi1", haswell &^ X86FeatureBMI1, X86TierWestmere},
		{"haswell without bmi2", haswell &^ X86FeatureBMI2, X86TierWestmere},
		{"haswell without lzcnt", haswell &^ X86FeatureLZCNT, X86TierWestmere},
		{"haswell without popcnt", haswell &^ X86FeaturePOPCNT, X86TierFallback},
		{"haswell exact", haswell, X86TierHaswell},
		{"haswell plus avx512f only", haswell | X86FeatureAVX512F, X86TierHaswell},
		{"icelake without avx512dq", icelake &^ X86FeatureAVX512DQ, X86TierHaswell},
		{"icelake without avx512cd", icelake &^ X86FeatureAVX512CD, X86TierHaswell},
		{"icelake without avx512bw", icelake &^ X86FeatureAVX512BW, X86TierHaswell},
		{"icelake without avx512vl", icelake &^ X86FeatureAVX512VL, X86TierHaswell},
		{"icelake without vbmi", icelake &^ X86FeatureAVX512VBMI, X86TierHaswell},
		{"icelake without vbmi2", icelake &^ X86FeatureAVX512VBMI2, X86TierHaswell},
		{"icelake without avx2", icelake &^ X86FeatureAVX2, X86TierWestmere},
		{"icelake exact", icelake, X86TierIcelake},
		{"all features", ^X86Feature(0), X86TierIcelake},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := X86TierFromFeatures(tc.features); got != tc.want {
				t.Fatalf("X86TierFromFeatures(%#x) = %d, want %d", tc.features, got, tc.want)
			}
			for tier := X86TierFallback; tier <= X86TierIcelake; tier++ {
				got := X86FeaturesSupportTier(tc.features, tier)
				want := tier <= tc.want
				if got != want {
					t.Fatalf(
						"X86FeaturesSupportTier(%#x, %d) = %v, want %v",
						tc.features,
						tier,
						got,
						want,
					)
				}
			}
			if X86FeaturesSupportTier(tc.features, -1) ||
				X86FeaturesSupportTier(tc.features, X86TierIcelake+1) {
				t.Fatal("unknown tier must not be supported")
			}
		})
	}
}

func TestX86FeaturesFromCPUIDGating(t *testing.T) {
	const (
		leaf1PCLMUL = uint32(1) << 1
		leaf1SSE42  = uint32(1) << 20
		leaf1POPCNT = uint32(1) << 23
		leaf1XSAVE  = uint32(1) << 26
		leaf1OSXSAV = uint32(1) << 27
		leaf1AVX    = uint32(1) << 28

		leaf7BMI1    = uint32(1) << 3
		leaf7AVX2    = uint32(1) << 5
		leaf7BMI2    = uint32(1) << 8
		leaf7AVX512F = uint32(1) << 16
		leaf7AVX512D = uint32(1) << 17
		leaf7AVX512C = uint32(1) << 28
		leaf7AVX512B = uint32(1) << 30
		leaf7AVX512V = uint32(1) << 31

		leaf7VBMI  = uint32(1) << 1
		leaf7VBMI2 = uint32(1) << 6
		extLZCNT   = uint32(1) << 5
	)

	base := X86CPUIDRegisters{
		Leaf1ECX:    leaf1SSE42 | leaf1PCLMUL | leaf1POPCNT,
		ExtLeaf1ECX: extLZCNT,
		Leaf7EBX: leaf7BMI1 | leaf7AVX2 | leaf7BMI2 |
			leaf7AVX512F | leaf7AVX512D | leaf7AVX512C | leaf7AVX512B | leaf7AVX512V,
		Leaf7ECX: leaf7VBMI | leaf7VBMI2,
	}
	withOSXSAVE := base
	withOSXSAVE.Leaf1ECX |= leaf1XSAVE | leaf1OSXSAV | leaf1AVX

	t.Run("no OSXSAVE falls back to Westmere", func(t *testing.T) {
		features := X86FeaturesFromCPUID(base)
		if features&x86WestmereRequired != x86WestmereRequired {
			t.Fatalf("missing Westmere features: %#x", features)
		}
		if features&(X86FeatureAVX|X86FeatureAVX2|X86FeatureBMI1|X86FeatureBMI2) != 0 {
			t.Fatalf("VEX features leaked without OSXSAVE: %#x", features)
		}
		if X86TierFromFeatures(features) != X86TierWestmere {
			t.Fatalf("tier = %d, want Westmere", X86TierFromFeatures(features))
		}
	})

	t.Run("missing AVX CPUID bit hides VEX features", func(t *testing.T) {
		raw := withOSXSAVE
		raw.Leaf1ECX &^= leaf1AVX
		raw.XCR0 = 0xE6
		features := X86FeaturesFromCPUID(raw)
		if features&X86FeatureAVX != 0 || X86TierFromFeatures(features) != X86TierWestmere {
			t.Fatalf("AVX reported without CPUID AVX bit: features=%#x tier=%d",
				features, X86TierFromFeatures(features))
		}
	})

	for _, tc := range []struct {
		name string
		xcr0 uint64
	}{
		{"xcr0 missing SSE state", 0x4},
		{"xcr0 missing AVX state", 0x2},
		{"xcr0 missing both AVX states", 0x0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := withOSXSAVE
			raw.XCR0 = tc.xcr0
			features := X86FeaturesFromCPUID(raw)
			if features&(X86FeatureAVX|X86FeatureAVX2|X86FeatureBMI1|X86FeatureBMI2) != 0 {
				t.Fatalf("VEX features leaked with xcr0=%#x: %#x", tc.xcr0, features)
			}
			if X86TierFromFeatures(features) != X86TierWestmere {
				t.Fatalf("tier = %d, want Westmere", X86TierFromFeatures(features))
			}
		})
	}

	t.Run("AVX OS state without AVX512 state", func(t *testing.T) {
		raw := withOSXSAVE
		raw.XCR0 = 0x6
		features := X86FeaturesFromCPUID(raw)
		if features&x86HaswellRequired != x86HaswellRequired {
			t.Fatalf("missing Haswell features: %#x", features)
		}
		if features&(X86FeatureAVX512F|X86FeatureAVX512DQ|X86FeatureAVX512CD|
			X86FeatureAVX512BW|X86FeatureAVX512VL|X86FeatureAVX512VBMI|X86FeatureAVX512VBMI2) != 0 {
			t.Fatalf("AVX512 features leaked without ZMM state: %#x", features)
		}
		if X86TierFromFeatures(features) != X86TierHaswell {
			t.Fatalf("tier = %d, want Haswell", X86TierFromFeatures(features))
		}
	})

	for _, tc := range []struct {
		name string
		xcr0 uint64
	}{
		{"xcr0 missing opmask state", 0xC6},
		{"xcr0 missing ZMM_Hi256 state", 0xA6},
		{"xcr0 missing Hi16_ZMM state", 0x66},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := withOSXSAVE
			raw.XCR0 = tc.xcr0
			features := X86FeaturesFromCPUID(raw)
			if features&X86FeatureAVX512F != 0 || X86TierFromFeatures(features) != X86TierHaswell {
				t.Fatalf("AVX512 leaked with xcr0=%#x: features=%#x tier=%d",
					tc.xcr0, features, X86TierFromFeatures(features))
			}
		})
	}

	t.Run("full AVX512 OS state selects Icelake", func(t *testing.T) {
		raw := withOSXSAVE
		raw.XCR0 = 0xE6
		features := X86FeaturesFromCPUID(raw)
		if features&x86IcelakeRequired != x86IcelakeRequired {
			t.Fatalf("missing Icelake features: %#x", features)
		}
		if X86TierFromFeatures(features) != X86TierIcelake {
			t.Fatalf("tier = %d, want Icelake", X86TierFromFeatures(features))
		}
	})

	t.Run("missing base feature keeps fallback tier", func(t *testing.T) {
		for _, clear := range []uint32{leaf1SSE42, leaf1PCLMUL, leaf1POPCNT} {
			raw := withOSXSAVE
			raw.Leaf1ECX &^= clear
			raw.XCR0 = 0xE6
			features := X86FeaturesFromCPUID(raw)
			if X86TierFromFeatures(features) != X86TierFallback {
				t.Fatalf("clearing leaf1 bit %#x still gave tier %d (features=%#x)",
					clear, X86TierFromFeatures(features), features)
			}
		}
	})
}
