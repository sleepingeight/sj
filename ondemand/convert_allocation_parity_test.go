package ondemand_test

// Ports tests/ondemand/ondemand_convert_allocation_tests.cpp.
//
// The C++ test replaces the global operator new so allocations above a limit
// throw std::bad_alloc, then checks that simdjson::from propagates it. Go has
// no way to intercept allocation failure: the runtime aborts the program when
// memory is exhausted, and individual allocations cannot be made to fail.
// There is no Go equivalent for this test.

import "testing"

func TestOnDemandConvertAllocationFailureParity(t *testing.T) {
	t.Skip("Go cannot intercept allocation failure; the runtime aborts on OOM")
}
