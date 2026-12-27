// Package structfields implements encoding/json's struct field discovery. It
// finds which fields are visible, how `json` tags name and configure them, how
// embedded structs are promoted, and how conflicting names are resolved. The
// encoder and the decoder both build their plans from Collect, so the two
// directions agree on field order, names, and options by construction.
package structfields

import (
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// Field is one leaf field after encoding/json applies its promotion, depth,
// tag dominance, and ambiguity rules. Collect returns the fields in index
// order. The index order is the declaration order.
type Field struct {
	// Name is the JSON member name: the tag name when valid, otherwise the Go
	// field name.
	Name string
	// Index is the path of Go field indices from the root struct type to this
	// field. The path follows embedded structs.
	Index []int
	// tagged reports whether a valid json tag set the JSON name.
	tagged bool
	// OmitEmpty reports whether the json tag carries "omitempty".
	OmitEmpty bool
	// OmitZero reports whether the json tag carries "omitzero".
	OmitZero bool
	// CaseStrict reports whether the json tag carries "case:strict". That
	// option turns off encoding/json's case-insensitive match of field names for
	// this field.
	CaseStrict bool
	// Quoted reports whether the `,string` option applies to this field.
	Quoted bool
	// StructField is the leaf reflect.StructField.
	StructField reflect.StructField
}

// Collect returns the fields of struct type t that encoding/json considers
// for encode and decode. Collect flattens the fields and orders them by
// the index path.
func Collect(t reflect.Type) []Field {
	type levelField struct {
		typ   reflect.Type
		index []int
	}
	var found []Field
	var current, next []levelField
	next = []levelField{{typ: t}}
	var count, nextCount map[reflect.Type]int
	visited := map[reflect.Type]bool{}
	for len(next) > 0 {
		current, next = next, current[:0]
		count, nextCount = nextCount, map[reflect.Type]int{}
		for _, f := range current {
			if visited[f.typ] {
				continue
			}
			visited[f.typ] = true
			for i := range f.typ.NumField() {
				sf := f.typ.Field(i)
				if sf.Anonymous {
					ft := sf.Type
					if ft.Kind() == reflect.Pointer {
						ft = ft.Elem()
					}
					if !sf.IsExported() && ft.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, opts, _ := strings.Cut(tag, ",")
				if !validName(name) {
					name = ""
				}
				index := make([]int, len(f.index)+1)
				copy(index, f.index)
				index[len(f.index)] = i
				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if name != "" || !sf.Anonymous || ft.Kind() != reflect.Struct {
					tagged := name != ""
					if name == "" {
						name = sf.Name
					}
					found = append(found, Field{
						Name:        name,
						Index:       index,
						tagged:      tagged,
						OmitEmpty:   hasOption(opts, "omitempty"),
						OmitZero:    hasOption(opts, "omitzero"),
						CaseStrict:  hasOption(opts, "case:strict"),
						Quoted:      hasOption(opts, "string") && isQuotedType(sf.Type),
						StructField: sf,
					})
					if count[f.typ] > 1 {
						found = append(found, found[len(found)-1])
					}
					continue
				}
				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, levelField{typ: ft, index: index})
				}
			}
		}
	}
	slices.SortFunc(found, func(a, b Field) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := len(a.Index) - len(b.Index); c != 0 {
			return c
		}
		if a.tagged != b.tagged {
			if a.tagged {
				return -1
			}
			return 1
		}
		return slices.Compare(a.Index, b.Index)
	})
	out := found[:0]
	for i := 0; i < len(found); {
		j := i + 1
		for j < len(found) && found[j].Name == found[i].Name {
			j++
		}
		if j-i == 1 ||
			len(found[i].Index) != len(found[i+1].Index) ||
			found[i].tagged != found[i+1].tagged {
			out = append(out, found[i])
		}
		i = j
	}
	slices.SortFunc(out, func(a, b Field) int {
		return slices.Compare(a.Index, b.Index)
	})
	return out
}

// hasOption reports whether opts, the text after the first comma of a json
// struct tag, contains the exact option name.
func hasOption(opts, name string) bool {
	for opts != "" {
		var opt string
		opt, opts, _ = strings.Cut(opts, ",")
		if opt == name {
			return true
		}
	}
	return false
}

// isQuotedType reports whether the `,string` tag option applies to a field of
// type t. encoding/json dereferences one unnamed pointer level and quotes only
// strings, floats, integers, and booleans.
func isQuotedType(t reflect.Type) bool {
	if t.Name() == "" && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// validName reports whether s is a valid JSON field name per encoding/json.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c):
			// Allowed punctuation.
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			return false
		}
	}
	return true
}
