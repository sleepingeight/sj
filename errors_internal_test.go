package sj

import "testing"

func TestSmallOffsetErrorSharing(t *testing.T) {
	const offset = 7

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

	large := errCode(CodeTape, 100)
	if large == first || large.Code != CodeTape || large.Offset != 100 {
		t.Errorf("large errCode = %+v, want code %v and offset 100", *large, CodeTape)
	}

	incomplete := errCodeIncomplete(offset)
	if incomplete != errCodeIncomplete(offset) {
		t.Fatal("errCodeIncomplete did not reuse a small-offset error")
	}
	if incomplete.Code != CodeIncompleteArrayOrObject || incomplete.Offset != offset {
		t.Errorf(
			"errCodeIncomplete = %+v, want code %v and offset %d",
			*incomplete,
			CodeIncompleteArrayOrObject,
			offset,
		)
	}

	static := staticErrCode(CodeIncorrectType)
	if static != staticErrCode(CodeIncorrectType) {
		t.Fatal("staticErrCode did not reuse the offset-less error")
	}
	if static.Code != CodeIncorrectType || static.Offset != -1 {
		t.Errorf("staticErrCode = %+v, want code %v and offset -1", *static, CodeIncorrectType)
	}
}
