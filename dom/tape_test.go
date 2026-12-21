package dom

import "testing"

func TestTapeCellEncoding(t *testing.T) {
	tests := []struct {
		name    string
		tag     uint8
		payload uint64
		want    uint64
	}{
		{name: "null", tag: tagNull, payload: 0, want: 0},
		{name: "true", tag: tagTrue, payload: 0, want: uint64(tagTrue) << tapeTagShift},
		{
			name:    "string arena offset",
			tag:     tagString,
			payload: 0x1234,
			want:    uint64(tagString)<<tapeTagShift | 0x1234,
		},
		{
			name:    "bigint arena offset",
			tag:     tagBigInt,
			payload: 0xABCDEF0123456,
			want:    uint64(tagBigInt)<<tapeTagShift | 0xABCDEF0123456,
		},
		{
			name:    "payload bits masked",
			tag:     tagInt,
			payload: ^uint64(0),
			want:    uint64(tagInt)<<tapeTagShift | tapePayloadMask,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tapeCell(tt.tag, tt.payload); got != tt.want {
				t.Fatalf("tapeCell(%d, %#x) = %#x, want %#x", tt.tag, tt.payload, got, tt.want)
			}
			tape := []uint64{tapeCell(tt.tag, tt.payload)}
			if got := tapeTag(tape, 0); got != tt.tag {
				t.Fatalf("tapeTag = %d, want %d", got, tt.tag)
			}
		})
	}
}

func TestContainerCellEncoding(t *testing.T) {
	if got, want := containerStartCell(tagObjectStart, 2, 15),
		uint64(tagObjectStart)<<tapeTagShift|2<<32|15; got != want {
		t.Fatalf("containerStartCell = %#x, want %#x", got, want)
	}
	if got, want := containerStartCell(tagArrayStart, tapeCountMax, 7),
		uint64(tagArrayStart)<<tapeTagShift|uint64(tapeCountMax)<<32|7; got != want {
		t.Fatalf("max containerStartCell = %#x, want %#x", got, want)
	}
	if got, want := containerStartCell(tagArrayStart, tapeCountMax+3, 7),
		uint64(tagArrayStart)<<tapeTagShift|uint64(tapeCountMax)<<32|7; got != want {
		t.Fatalf("saturated containerStartCell = %#x, want %#x", got, want)
	}
	if got, want := containerStartCell(tagArrayStart, -1, 7),
		uint64(tagArrayStart)<<tapeTagShift|7; got != want {
		t.Fatalf("negative count containerStartCell = %#x, want %#x", got, want)
	}
	if got, want := arrayEndCell(3, true),
		uint64(tagArrayEnd)<<tapeTagShift|uint64(1)<<32|3; got != want {
		t.Fatalf("flat arrayEndCell = %#x, want %#x", got, want)
	}
	if got, want := arrayEndCell(3, false),
		uint64(tagArrayEnd)<<tapeTagShift|3; got != want {
		t.Fatalf("nested arrayEndCell = %#x, want %#x", got, want)
	}
	if got, want := objectEndCell(5),
		uint64(tagObjectEnd)<<tapeTagShift|5; got != want {
		t.Fatalf("objectEndCell = %#x, want %#x", got, want)
	}
}

func TestTapeTagValues(t *testing.T) {
	tests := []struct {
		name string
		tag  uint8
		want uint8
	}{
		{name: "null", tag: tagNull, want: 0},
		{name: "false", tag: tagFalse, want: 1},
		{name: "true", tag: tagTrue, want: 2},
		{name: "int", tag: tagInt, want: 3},
		{name: "uint", tag: tagUint, want: 4},
		{name: "float", tag: tagFloat, want: 5},
		{name: "string", tag: tagString, want: 6},
		{name: "array start", tag: tagArrayStart, want: 7},
		{name: "object start", tag: tagObjectStart, want: 8},
		{name: "array end", tag: tagArrayEnd, want: 9},
		{name: "object end", tag: tagObjectEnd, want: 10},
		{name: "bigint", tag: tagBigInt, want: 11},
	}
	for _, tt := range tests {
		if tt.tag != tt.want {
			t.Errorf("%s tag = %d, want %d", tt.name, tt.tag, tt.want)
		}
	}
}
