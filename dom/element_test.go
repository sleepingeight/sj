package dom

import (
	"math"
	"testing"
)

func TestElementTapeRepresentation(t *testing.T) {
	tape := []uint64{
		tapeCell(tagNull, 0),
		tapeCell(tagFalse, 0),
		tapeCell(tagTrue, 0),
		tapeCell(tagInt, 0),
		tapeCell(tagUint, 1),
		tapeCell(tagFloat, 2),
		tapeCell(tagString, 3),
		containerStartCell(tagArrayStart, 2, 9),
		containerStartCell(tagObjectStart, 2, 12),
		arrayEndCell(7, true),
		objectEndCell(8),
		tapeCell(tagBigInt, 4),
	}
	nums := []uint64{0, math.MaxUint64, math.Float64bits(1.5)}
	strs := []byte{1, 0, 0, 0, 'x', 0, 1, 0, 0, 0, 'y', 0}
	var store domStore
	store.setStorage(tape, nums, strs)

	tests := []struct {
		name    string
		pos     int
		wantTag uint8
		wantTyp Type
	}{
		{name: "null", pos: 0, wantTag: tagNull, wantTyp: TypeNull},
		{name: "false", pos: 1, wantTag: tagFalse, wantTyp: TypeBool},
		{name: "true", pos: 2, wantTag: tagTrue, wantTyp: TypeBool},
		{name: "int", pos: 3, wantTag: tagInt, wantTyp: TypeNumber},
		{name: "uint", pos: 4, wantTag: tagUint, wantTyp: TypeNumber},
		{name: "float", pos: 5, wantTag: tagFloat, wantTyp: TypeNumber},
		{name: "string", pos: 6, wantTag: tagString, wantTyp: TypeString},
		{name: "array start", pos: 7, wantTag: tagArrayStart, wantTyp: TypeArray},
		{name: "object start", pos: 8, wantTag: tagObjectStart, wantTyp: TypeObject},
		{name: "array end", pos: 9, wantTag: tagArrayEnd, wantTyp: TypeNull},
		{name: "object end", pos: 10, wantTag: tagObjectEnd, wantTyp: TypeNull},
		{name: "bigint", pos: 11, wantTag: tagBigInt, wantTyp: TypeBigInt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Element{doc: &store, pos: tt.pos}
			if got := e.tag(); got != tt.wantTag {
				t.Fatalf("tag = %d, want %d", got, tt.wantTag)
			}
			if got := e.cell(); got != tape[tt.pos] {
				t.Fatalf("cell = %#x, want %#x", got, tape[tt.pos])
			}
			if got := e.payload(); got != tape[tt.pos]&tapePayloadMask {
				t.Fatalf("payload = %#x, want %#x", got, tape[tt.pos]&tapePayloadMask)
			}
			if got := e.Type(); got != tt.wantTyp {
				t.Fatalf("Type = %v, want %v", got, tt.wantTyp)
			}
			if got := tapeTag(tape, tt.pos); got != tt.wantTag {
				t.Fatalf("tapeTag = %d, want %d", got, tt.wantTag)
			}
		})
	}

	if got := (Element{doc: &store, pos: 4}).numBits(); got != math.MaxUint64 {
		t.Fatalf("uint numBits = %#x, want max uint64", got)
	}
	if got := (Element{doc: &store, pos: 5}).numBits(); got != math.Float64bits(1.5) {
		t.Fatalf("float numBits = %#x, want %#x", got, math.Float64bits(1.5))
	}
	if tapeTagType[200] != TypeNull {
		t.Fatal("unknown tape tag should map to TypeNull")
	}
}

func TestElementPositionOrderingAndConversions(t *testing.T) {
	var firstStore, secondStore domStore
	firstStore.setStorage([]uint64{tapeCell(tagNull, 0), tapeCell(tagTrue, 0)}, nil, nil)
	secondStore.setStorage([]uint64{tapeCell(tagFalse, 0)}, nil, nil)

	zero := Element{doc: &firstStore, pos: 0}
	one := Element{doc: &firstStore, pos: 1}
	otherOne := Element{doc: &secondStore, pos: 1}

	sameZero := zero
	if !zero.Equal(sameZero) || !one.Equal(otherOne) {
		t.Fatal("Equal should compare tape positions across documents")
	}
	if zero.Equal(one) || !zero.Less(one) || one.Less(zero) || one.Less(one) {
		t.Fatal("Equal or Less returned wrong position ordering")
	}
	if !one.Less(Element{doc: &secondStore, pos: 2}) {
		t.Fatal("Less should compare positions across documents")
	}
	if got := (Object{e: one}).Element(); !got.Equal(one) {
		t.Fatal("Object.Element did not preserve element position")
	}
	if got := (Array{e: zero}).Element(); !got.Equal(zero) {
		t.Fatal("Array.Element did not preserve element position")
	}
	var zeroObject Object
	var zeroElement Element
	if !zeroObject.Element().Equal(zeroElement) {
		t.Fatal("zero Object should convert to zero Element")
	}
	var zeroArray Array
	if !zeroArray.Element().Equal(zeroElement) {
		t.Fatal("zero Array should convert to zero Element")
	}
}
