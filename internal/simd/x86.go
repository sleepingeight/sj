package simd

// X86Feature is a bitmask of CPU and OS-supported x86-64 features.
type X86Feature uint64

// Supported x86 feature bits.
const (
	X86FeatureSSE42 X86Feature = 1 << iota
	X86FeaturePCLMULQDQ
	X86FeaturePOPCNT
	X86FeatureLZCNT
	X86FeatureAVX
	X86FeatureAVX2
	X86FeatureBMI1
	X86FeatureBMI2
	X86FeatureAVX512F
	X86FeatureAVX512DQ
	X86FeatureAVX512CD
	X86FeatureAVX512BW
	X86FeatureAVX512VL
	X86FeatureAVX512VBMI
	X86FeatureAVX512VBMI2
)

// X86Tier identifies an x86-64 SIMD kernel tier. The numeric order is
// monotonic: each tier requires every instruction in the tiers below it.
type X86Tier int

// Supported x86 kernel tiers.
const (
	X86TierFallback X86Tier = iota
	X86TierWestmere
	X86TierHaswell
	X86TierIcelake
)

// CPUID bit masks used by X86FeaturesFromCPUID.
const (
	x86CPUIDLeaf1ECXPCLMULQDQ = uint32(1) << 1
	x86CPUIDLeaf1ECXSSE42     = uint32(1) << 20
	x86CPUIDLeaf1ECXPOPCNT    = uint32(1) << 23
	x86CPUIDLeaf1ECXXSAVE     = uint32(1) << 26
	x86CPUIDLeaf1ECXOSXSAVE   = uint32(1) << 27
	x86CPUIDLeaf1ECXAVX       = uint32(1) << 28

	x86CPUIDLeaf7EBXBMI1     = uint32(1) << 3
	x86CPUIDLeaf7EBXAVX2     = uint32(1) << 5
	x86CPUIDLeaf7EBXBMI2     = uint32(1) << 8
	x86CPUIDLeaf7EBXAVX512F  = uint32(1) << 16
	x86CPUIDLeaf7EBXAVX512DQ = uint32(1) << 17
	x86CPUIDLeaf7EBXAVX512CD = uint32(1) << 28
	x86CPUIDLeaf7EBXAVX512BW = uint32(1) << 30
	x86CPUIDLeaf7EBXAVX512VL = uint32(1) << 31

	x86CPUIDLeaf7ECXAVX512VBMI  = uint32(1) << 1
	x86CPUIDLeaf7ECXAVX512VBMI2 = uint32(1) << 6

	x86CPUIDExtLeaf1ECXLZCNT = uint32(1) << 5

	x86XCR0SSE    = uint64(1) << 1
	x86XCR0AVX    = uint64(1) << 2
	x86XCR0Opmask = uint64(1) << 5
	x86XCR0ZMMHi  = uint64(1) << 6
	x86XCR0Hi16   = uint64(1) << 7
)

// Required feature masks for each kernel tier. The masks are nested so a host
// that supports a higher tier also supports every lower tier.
const (
	x86WestmereRequired = X86FeatureSSE42 | X86FeaturePCLMULQDQ | X86FeaturePOPCNT
	x86HaswellRequired  = x86WestmereRequired | X86FeatureAVX | X86FeatureAVX2 |
		X86FeatureBMI1 | X86FeatureBMI2 | X86FeatureLZCNT
	x86IcelakeRequired = x86HaswellRequired |
		X86FeatureAVX512F | X86FeatureAVX512DQ | X86FeatureAVX512CD |
		X86FeatureAVX512BW | X86FeatureAVX512VL | X86FeatureAVX512VBMI |
		X86FeatureAVX512VBMI2
)

// X86CPUIDRegisters holds the raw CPUID and XCR0 values used for detection.
type X86CPUIDRegisters struct {
	Leaf1ECX    uint32
	ExtLeaf1ECX uint32
	Leaf7EBX    uint32
	Leaf7ECX    uint32
	XCR0        uint64
}

// X86TierFromFeatures maps a feature mask to the best supported tier. It is
// pure and deterministic so tests can exercise synthetic feature sets.
func X86TierFromFeatures(features X86Feature) X86Tier {
	switch {
	case features&x86IcelakeRequired == x86IcelakeRequired:
		return X86TierIcelake
	case features&x86HaswellRequired == x86HaswellRequired:
		return X86TierHaswell
	case features&x86WestmereRequired == x86WestmereRequired:
		return X86TierWestmere
	default:
		return X86TierFallback
	}
}

// X86FeaturesSupportTier reports whether features satisfy the tier's required
// instruction sets. The fallback tier always needs no features.
func X86FeaturesSupportTier(features X86Feature, tier X86Tier) bool {
	switch tier {
	case X86TierFallback:
		return true
	case X86TierWestmere:
		return features&x86WestmereRequired == x86WestmereRequired
	case X86TierHaswell:
		return features&x86HaswellRequired == x86HaswellRequired
	case X86TierIcelake:
		return features&x86IcelakeRequired == x86IcelakeRequired
	default:
		return false
	}
}

// X86FeaturesFromCPUID converts raw CPUID and XCR0 state into the feature
// mask. Features that need VEX or EVEX state are hidden unless the OS saves
// the corresponding registers, matching the upstream isadetection rules.
func X86FeaturesFromCPUID(raw X86CPUIDRegisters) X86Feature {
	var features X86Feature
	if raw.Leaf1ECX&x86CPUIDLeaf1ECXSSE42 != 0 {
		features |= X86FeatureSSE42
	}
	if raw.Leaf1ECX&x86CPUIDLeaf1ECXPCLMULQDQ != 0 {
		features |= X86FeaturePCLMULQDQ
	}
	if raw.Leaf1ECX&x86CPUIDLeaf1ECXPOPCNT != 0 {
		features |= X86FeaturePOPCNT
	}
	if raw.ExtLeaf1ECX&x86CPUIDExtLeaf1ECXLZCNT != 0 {
		features |= X86FeatureLZCNT
	}

	osxsaveMask := x86CPUIDLeaf1ECXXSAVE | x86CPUIDLeaf1ECXOSXSAVE
	if raw.Leaf1ECX&osxsaveMask != osxsaveMask ||
		raw.Leaf1ECX&x86CPUIDLeaf1ECXAVX == 0 ||
		raw.XCR0&(x86XCR0SSE|x86XCR0AVX) != (x86XCR0SSE|x86XCR0AVX) {
		return features
	}
	features |= X86FeatureAVX

	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX2 != 0 {
		features |= X86FeatureAVX2
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXBMI1 != 0 {
		features |= X86FeatureBMI1
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXBMI2 != 0 {
		features |= X86FeatureBMI2
	}

	avx512State := x86XCR0Opmask | x86XCR0ZMMHi | x86XCR0Hi16
	if raw.XCR0&avx512State != avx512State {
		return features
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX512F != 0 {
		features |= X86FeatureAVX512F
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX512DQ != 0 {
		features |= X86FeatureAVX512DQ
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX512CD != 0 {
		features |= X86FeatureAVX512CD
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX512BW != 0 {
		features |= X86FeatureAVX512BW
	}
	if raw.Leaf7EBX&x86CPUIDLeaf7EBXAVX512VL != 0 {
		features |= X86FeatureAVX512VL
	}
	if raw.Leaf7ECX&x86CPUIDLeaf7ECXAVX512VBMI != 0 {
		features |= X86FeatureAVX512VBMI
	}
	if raw.Leaf7ECX&x86CPUIDLeaf7ECXAVX512VBMI2 != 0 {
		features |= X86FeatureAVX512VBMI2
	}
	return features
}

// Detected x86 features and tier are immutable after package initialization.
var (
	detectedX86Features = detectX86Features()
	detectedX86Tier     = X86TierFromFeatures(detectedX86Features)
)

// CurrentX86Features returns the immutable feature mask detected at init.
func CurrentX86Features() X86Feature { return detectedX86Features }

// CurrentX86Tier returns the best kernel tier supported by the current CPU and
// OS. It is safe to call from hot paths and needs no synchronization.
func CurrentX86Tier() X86Tier { return detectedX86Tier }

// X86Supports reports whether the current CPU and OS support the given tier.
// The fallback tier is always supported. Unknown tiers return false.
func X86Supports(tier X86Tier) bool {
	return X86FeaturesSupportTier(detectedX86Features, tier)
}
