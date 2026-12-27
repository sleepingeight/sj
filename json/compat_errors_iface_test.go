package json

import (
	stdjson "encoding/json"
	"strings"
	"testing"
)

// errPointerTarget is a struct that code decodes through an interface slot
// that holds a pointer to it.
type errPointerTarget struct {
	User string `json:"user"`
	Age  int    `json:"age"`
}

func (*errPointerTarget) ErrIface() {}

type errIfaceTarget interface{ ErrIface() }

type errIfaceHolder struct {
	V any               `json:"v"`
	C errIfaceTarget    `json:"c"`
	L []any             `json:"l"`
	M map[string]any    `json:"m"`
	P *errPointerTarget `json:"p"`
}

// errHookText implements json.Unmarshaler so a type with this field has a
// custom unmarshal hook.
type errHookText struct {
	Raw string `json:"raw"`
}

func (h *errHookText) UnmarshalJSON(data []byte) error {
	h.Raw = string(data)
	return nil
}

type errWithHook struct {
	Name  string      `json:"name"`
	Count int         `json:"count"`
	Hook  errHookText `json:"hook"`
}

// errEmbedded promotes errEmbedBase.
type errEmbedBase struct {
	User string `json:"user"`
}

type errEmbedded struct {
	errEmbedBase
	Count int `json:"count"`
}

// TestErrorClassificationThroughInterfacesAndHooks compares the reported
// type-error details with encoding/json. The target reaches the field that
// fails through an interface-held pointer, a promoted field, or a struct with
// a custom unmarshal hook.
func TestErrorClassificationThroughInterfacesAndHooks(t *testing.T) {
	cases := []struct {
		name string
		data string
		mk   func() any
	}{
		{"root any holding pointer", `{"user":123}`, func() any {
			var v any = &errPointerTarget{}
			return &v
		}},
		{"root any holding pointer to pointer", `{"user":123}`, func() any {
			p := &errPointerTarget{}
			var v any = &p
			return &v
		}},
		{"root non-empty interface holding pointer", `{"user":123}`, func() any {
			var c errIfaceTarget = &errPointerTarget{}
			return &c
		}},
		{"nested struct field holding pointer", `{"v":{"user":123}}`, func() any {
			return &errIfaceHolder{V: &errPointerTarget{}}
		}},
		{"nested non-empty interface field", `{"c":{"age":"x"}}`, func() any {
			return &errIfaceHolder{C: &errPointerTarget{}}
		}},
		{"hook-bearing struct field", `{"name":"n","count":"x"}`, func() any {
			return &errWithHook{}
		}},
		{
			"hook-bearing struct with hook field before error",
			`{"hook":[1,2],"count":"x"}`,
			func() any {
				return &errWithHook{}
			},
		},
		{"hook-bearing struct in slice", `[{"count":"x"}]`, func() any {
			return &[]errWithHook{{}}
		}},
		{"embedded promoted field", `{"user":123}`, func() any {
			return &errEmbedded{}
		}},
		{"embedded promoted field pointer target", `{"user":true}`, func() any {
			return &[]*errEmbedded{{}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Unmarshal([]byte(tc.data), tc.mk())
			want := stdjson.Unmarshal([]byte(tc.data), tc.mk())
			if got == nil || want == nil {
				t.Fatalf("sj err=%v, std err=%v; want both errors", got, want)
			}
			var gte, wte *UnmarshalTypeError
			gotTE := asTypeError(got, &gte)
			wantTE := asTypeError(want, &wte)
			if gotTE != wantTE {
				t.Fatalf("type-error class differs: sj=%T %v, std=%T %v", got, got, want, want)
			}
			if !wantTE {
				if got.Error() != want.Error() {
					t.Fatalf("message differs:\nsj : %v\nstd: %v", got, want)
				}
				return
			}
			if gte.Field != wte.Field || gte.Value != wte.Value ||
				gte.Offset != wte.Offset || typeName(gte.Type) != typeName(wte.Type) {
				t.Fatalf("sj {%q %q %q %d %v}\nstd {%q %q %q %d %v}",
					gte.Struct, gte.Field, gte.Value, gte.Offset, gte.Type,
					wte.Struct, wte.Field, wte.Value, wte.Offset, wte.Type)
			}
			if gte.Struct != "" && gte.Struct != wte.Struct {
				t.Fatalf("Struct=%q want %q", gte.Struct, wte.Struct)
			}
			if !strings.Contains(got.Error(), wte.Field) {
				t.Fatalf("message %q does not name field %q", got.Error(), wte.Field)
			}
		})
	}
}

// asTypeError reports whether err carries an *UnmarshalTypeError. If it does,
// it stores the error in dst.
func asTypeError(err error, dst **UnmarshalTypeError) bool {
	te, ok := asTypeErrorOf(err)
	if ok {
		*dst = te
	}
	return ok
}

func asTypeErrorOf(err error) (*UnmarshalTypeError, bool) {
	type aser interface{ As(any) bool }
	for err != nil {
		if te, ok := err.(*UnmarshalTypeError); ok {
			return te, true
		}
		if a, ok := err.(aser); ok {
			var te *UnmarshalTypeError
			if a.As(&te) && te != nil {
				return te, true
			}
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			break
		}
		err = u.Unwrap()
	}
	return nil, false
}
