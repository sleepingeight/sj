package ondemand_test

import (
	"errors"
	"io"
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_iterate_many_csv.cpp.

func TestOnDemandIterateManyCSVParity(t *testing.T) {
	const csv = ` 1, 2, 3, 4, "a", "b", "c", {"hello": "world"} , [1, 2, 3]`

	t.Run("normal", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateManyWithFormat([]byte(csv), ondemand.CommaDelimited)
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			count++
		}
		if count != 9 {
			t.Errorf("documents = %d, want 9", count)
		}
	})

	t.Run("small_batch_size", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateManyWithFormatAndBatchSize([]byte(csv), ondemand.CommaDelimited, 32)
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			count++
		}
		if count != 9 {
			t.Errorf("documents = %d, want 9", count)
		}
	})

	t.Run("trailing_comma", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateManyWithFormat([]byte(`1,`), ondemand.CommaDelimited)
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			count++
		}
		if count != 1 {
			t.Errorf("documents = %d, want 1", count)
		}
	})

	t.Run("check_parsed_values", func(t *testing.T) {
		input := `  1  , "a" , [100, 1]  , {"hello"  :    "world"}  , `
		var p ondemand.Parser
		stream := p.IterateManyWithFormat([]byte(input), ondemand.CommaDelimited)
		cnt := 0
		for cnt < 4 {
			doc, err := stream.Next()
			if err != nil {
				t.Fatalf("doc %d: %v", cnt, err)
			}
			switch cnt {
			case 0:
				if n, err := doc.Int64(); err != nil || n != 1 {
					t.Errorf("doc 0 = %d, %v; want 1", n, err)
				}
			case 1:
				if s, err := doc.String(); err != nil || s != "a" {
					t.Errorf("doc 1 = %q, %v; want a", s, err)
				}
			case 2:
				arr, err := doc.Root().Array()
				if err != nil {
					t.Fatalf("doc 2 array: %v", err)
				}
				if n, err := arr.CountElements(); err != nil || n != 2 {
					t.Errorf("doc 2 count = %d, %v; want 2", n, err)
				}
				want := []int64{100, 1}
				i := 0
				for {
					el, ok, err := arr.Next()
					if err != nil {
						t.Fatalf("doc 2 element %d: %v", i, err)
					}
					if !ok {
						break
					}
					if n, err := el.Int64(); err != nil || n != want[i] {
						t.Errorf("doc 2 element %d = %d, %v; want %d", i, n, err, want[i])
					}
					i++
				}
			case 3:
				obj, err := doc.Root().Object()
				if err != nil {
					t.Fatalf("doc 3 object: %v", err)
				}
				v, err := obj.FindField("hello")
				if err != nil {
					t.Fatalf("doc 3 hello: %v", err)
				}
				if s, err := v.String(); err != nil || s != "world" {
					t.Errorf("doc 3 hello = %q, %v; want world", s, err)
				}
			}
			cnt++
		}
		if cnt != 4 {
			t.Errorf("count = %d, want 4", cnt)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Errorf("Next after four documents = %v, want EOF", err)
		}
	})

	t.Run("leading_comma", func(t *testing.T) {
		// The C++ test iterates inside a try block and only checks an
		// exception if one is thrown; the root comma is filtered and the
		// scalar 1 is a valid document.
		var p ondemand.Parser
		stream := p.IterateManyWithFormat([]byte(`,1`), ondemand.CommaDelimited)
		doc, err := stream.Next()
		if err != nil {
			t.Fatalf("leading comma error = %v", err)
		}
		if v, err := doc.Int64(); err != nil || v != 1 {
			t.Errorf("leading comma doc = %v, %v; want 1", v, err)
		}
	})
}
