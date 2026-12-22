package dom_test

import "testing"

// Test-only ports of the C++ standard random engines and of the libstdc++
// uniform_int_distribution mapping. The engines are standardized, so their
// output matches every C++ standard library. The distribution mapping can
// differ between standard libraries (libstdc++ and libc++ disagree), so the
// generated stream is exact for libstdc++ and approximate elsewhere. Tests
// that use these helpers assert parser behavior, not the exact stream.
//
// std::mt19937 itself lives in array_reverse_parity_test.go.

type mt19937_64 struct {
	mt  [312]uint64
	idx int
}

func newMT19937_64(seed uint64) *mt19937_64 {
	m := &mt19937_64{idx: 312}
	m.mt[0] = seed
	for i := 1; i < 312; i++ {
		m.mt[i] = 6364136223846793005*(m.mt[i-1]^(m.mt[i-1]>>62)) + uint64(i)
	}
	return m
}

func (m *mt19937_64) Uint64() uint64 {
	if m.idx >= 312 {
		for i := range 312 {
			x := m.mt[i]&0xffffffff80000000 | m.mt[(i+1)%312]&0x7fffffff
			xA := x >> 1
			if x&1 != 0 {
				xA ^= 0xb5026f5aa96619e9
			}
			m.mt[i] = m.mt[(i+156)%312] ^ xA
		}
		m.idx = 0
	}
	y := m.mt[m.idx]
	m.idx++
	y ^= (y >> 29) & 0x5555555555555555
	y ^= (y << 17) & 0x71d67fffeda60000
	y ^= (y << 37) & 0xfff7eee000000000
	y ^= y >> 43
	return y
}

// cppUniformInt maps an engine draw to [lo, hi] the way libstdc++'s
// uniform_int_distribution does with a full-range engine.
func cppUniformInt(draw func() uint64, urngMax uint64, lo, hi int64) int64 {
	uerange := uint64(hi-lo) + 1
	scaling := urngMax / uerange
	past := uerange * scaling
	for {
		ret := draw()
		if ret < past {
			return lo + int64(ret/scaling)
		}
	}
}

func (m *mt19937) UniformInt(lo, hi int64) int64 {
	return cppUniformInt(func() uint64 { return uint64(m.next()) }, 0xffffffff, lo, hi)
}

func (m *mt19937_64) UniformInt(lo, hi int64) int64 {
	return cppUniformInt(m.Uint64, ^uint64(0), lo, hi)
}

func (m *mt19937_64) UniformSize(lo, hi uint64) uint64 {
	return uint64(m.UniformInt(int64(lo), int64(hi)))
}

func TestCPPRandomEngines(t *testing.T) {
	// First draws of std::mt19937(1234) and std::mt19937_64(0x5eed1234).
	m32 := newMT19937(1234)
	for i, want := range []uint32{822569775, 2137449171, 2671936806} {
		if got := m32.next(); got != want {
			t.Fatalf("mt19937 draw %d = %d, want %d", i, got, want)
		}
	}
	m64 := newMT19937_64(0x5eed1234)
	for i, want := range []uint64{11092006052644392428, 5787200260521776729} {
		if got := m64.Uint64(); got != want {
			t.Fatalf("mt19937_64 draw %d = %d, want %d", i, got, want)
		}
	}
}
