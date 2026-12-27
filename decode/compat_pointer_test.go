package decode_test

import (
	stdjson "encoding/json"
	"fmt"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

type ptrPair struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type ptrHolder struct {
	P  *ptrPair `json:"p"`
	IP *any     `json:"ip"`
}

// runPointerScenario does one decode into pre-populated pointer, slice, or
// map state. It returns a description of the pointer identity and the result
// values. Tests can compare the description between encoding/json and this
// package.
func runPointerScenario(name string, u func([]byte, any) error) string {
	switch name {
	case "root pointer reuses target":
		orig := &ptrPair{X: 1, Y: 2}
		p := orig
		err := u([]byte(`{"x":3}`), &p)
		return fmt.Sprintf("err=%v same=%v val=%+v orig=%+v", err, p == orig, *p, *orig)
	case "root nil pointer allocates":
		var p *ptrPair
		err := u([]byte(`{"x":3}`), &p)
		return fmt.Sprintf("err=%v val=%+v", err, *p)
	case "struct field pointer reuses target":
		orig := &ptrPair{X: 1, Y: 2}
		h := ptrHolder{P: orig}
		err := u([]byte(`{"p":{"x":3}}`), &h)
		return fmt.Sprintf("err=%v same=%v val=%+v", err, h.P == orig, *h.P)
	case "interface holding pointer keeps target":
		orig := &ptrPair{X: 1, Y: 2}
		var v any = orig
		err := u([]byte(`{"x":3}`), &v)
		return fmt.Sprintf("err=%v same=%v val=%+v", err, v == any(orig), *orig)
	case "interface holding pointer to pointer":
		inner := &ptrPair{X: 1, Y: 2}
		var v any = &inner
		err := u([]byte(`{"x":3}`), &v)
		outer := v.(**ptrPair)
		return fmt.Sprintf("err=%v sameOuter=%v sameInner=%v val=%+v",
			err, outer == &inner, *outer == inner, *inner)
	case "pointer to interface holding pointer":
		inner := &ptrPair{X: 1, Y: 2}
		var box any = inner
		h := ptrHolder{IP: &box}
		err := u([]byte(`{"ip":{"x":3}}`), &h)
		got := (*h.IP).(*ptrPair)
		return fmt.Sprintf("err=%v same=%v val=%+v", err, got == inner, *inner)
	case "slice of structs reuses elements":
		sl := []ptrPair{{X: 1, Y: 2}}
		err := u([]byte(`[{"x":3}]`), &sl)
		return fmt.Sprintf("err=%v len=%d cap=%d val=%+v", err, len(sl), cap(sl), sl)
	case "slice of structs shrinks":
		sl := []ptrPair{{X: 1, Y: 2}, {X: 5, Y: 6}}
		err := u([]byte(`[{"x":3}]`), &sl)
		return fmt.Sprintf("err=%v len=%d cap=%d val=%+v", err, len(sl), cap(sl), sl)
	case "slice of pointers reuses elements":
		orig := &ptrPair{X: 1, Y: 2}
		sl := []*ptrPair{orig}
		err := u([]byte(`[{"x":3}]`), &sl)
		return fmt.Sprintf("err=%v same=%v len=%d val=%+v", err, sl[0] == orig, len(sl), *sl[0])
	case "slice of interfaces reuses targets":
		orig := &ptrPair{X: 1, Y: 2}
		sl := []any{orig}
		err := u([]byte(`[{"x":3}]`), &sl)
		return fmt.Sprintf("err=%v same=%v val=%+v", err, sl[0] == any(orig), *orig)
	case "slice of pointers null element":
		orig := &ptrPair{X: 1, Y: 2}
		sl := []*ptrPair{orig}
		err := u([]byte(`[null]`), &sl)
		return fmt.Sprintf("err=%v same=%v nil=%v", err, sl[0] == orig, sl[0] == nil)
	case "array of pointers reuses elements":
		orig := &ptrPair{X: 1, Y: 2}
		arr := [1]*ptrPair{orig}
		err := u([]byte(`[{"x":3}]`), &arr)
		return fmt.Sprintf("err=%v same=%v val=%+v", err, arr[0] == orig, *arr[0])
	case "map of pointers allocates values":
		orig := &ptrPair{X: 1, Y: 2}
		m := map[string]*ptrPair{"k": orig}
		err := u([]byte(`{"k":{"x":3}}`), &m)
		return fmt.Sprintf("err=%v same=%v val=%+v orig=%+v",
			err, m["k"] == orig, *m["k"], *orig)
	case "map value interface holding pointer":
		orig := &ptrPair{X: 1, Y: 2}
		m := map[string]any{"k": orig}
		err := u([]byte(`{"k":{"x":3}}`), &m)
		val := m["k"]
		return fmt.Sprintf("err=%v same=%v type=%T val=%+v orig=%+v",
			err, val == any(orig), val, val, *orig)
	}
	panic("unknown scenario " + name)
}

func TestPointerTargetReuseMatchesStdlib(t *testing.T) {
	scenarios := []string{
		"root pointer reuses target",
		"root nil pointer allocates",
		"struct field pointer reuses target",
		"interface holding pointer keeps target",
		"interface holding pointer to pointer",
		"pointer to interface holding pointer",
		"slice of structs reuses elements",
		"slice of structs shrinks",
		"slice of pointers reuses elements",
		"slice of interfaces reuses targets",
		"slice of pointers null element",
		"array of pointers reuses elements",
		"map of pointers allocates values",
		"map value interface holding pointer",
	}
	for _, name := range scenarios {
		t.Run(name, func(t *testing.T) {
			want := runPointerScenario(name, stdjson.Unmarshal)
			got := runPointerScenario(name, sjjson.Unmarshal)
			if got != want {
				t.Errorf("sj:\n%s\nstd:\n%s", got, want)
			}
		})
	}
}
