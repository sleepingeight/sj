package sj

import "testing"

func TestSmallOffsetErrorSharing(t *testing.T) {
	const offset = 7

	t.Run("small offsets reuse entries with the same code", func(t *testing.T) {
		first := errCode(CodeTape, offset)
		second := errCode(CodeTape, offset)
		if first != second {
			t.Fatal("errCode did not reuse a small-offset error")
		}
		if first.Code != CodeTape || first.Offset != offset {
			t.Errorf("errCode = %+v, want code %v and offset %d", *first, CodeTape, offset)
		}
		if other := errCode(CodeDepth, offset); other == first {
			t.Fatal("errCode reused an error with a different code")
		}
	})

	t.Run("large offsets allocate distinct entries", func(t *testing.T) {
		first := errCode(CodeTape, 100)
		second := errCode(CodeTape, 100)
		if first == second {
			t.Fatal("large errCode entries should not be shared")
		}
		if first.Code != CodeTape || first.Offset != 100 {
			t.Errorf("large errCode = %+v, want code %v and offset 100", *first, CodeTape)
		}
	})

	t.Run("incomplete errors reuse small-offset entries", func(t *testing.T) {
		first := errCodeIncomplete(offset)
		second := errCodeIncomplete(offset)
		if first != second {
			t.Fatal("errCodeIncomplete did not reuse a small-offset error")
		}
		if first.Code != CodeIncompleteArrayOrObject || first.Offset != offset {
			t.Errorf("errCodeIncomplete = %+v, want code %v and offset %d",
				*first, CodeIncompleteArrayOrObject, offset)
		}
	})

	t.Run("static errors reuse the fixed table", func(t *testing.T) {
		first := staticErrCode(CodeIncorrectType)
		second := staticErrCode(CodeIncorrectType)
		if first != second {
			t.Fatal("staticErrCode did not reuse the offset-less error")
		}
		if first.Code != CodeIncorrectType || first.Offset != -1 {
			t.Errorf("staticErrCode = %+v, want code %v and offset -1",
				*first, CodeIncorrectType)
		}
	})
}
