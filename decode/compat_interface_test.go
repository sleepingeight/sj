package decode_test

import (
	stdjson "encoding/json"
	"fmt"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

type ifaceS struct {
	X int `json:"x"`
}

func (*ifaceS) Valid() bool { return true }

type ifaceClaims interface{ Valid() bool }

type ifaceVal struct{}

func (ifaceVal) Valid() bool { return true }

type ifaceHolder struct {
	C ifaceClaims    `json:"c"`
	V any            `json:"v"`
	L []any          `json:"l"`
	M map[string]any `json:"m"`
}

// runInterfaceScenario does one decode into an interface target. It returns
// a description of the error and the result values. Tests can compare the
// description between encoding/json and this package.
func runInterfaceScenario(name string, u func([]byte, any) error) string {
	desc := func(v any) string {
		switch x := v.(type) {
		case nil:
			return "<nil>"
		case *ifaceS:
			if x == nil {
				return "(*ifaceS)(nil)"
			}
			return fmt.Sprintf("*ifaceS%+v", *x)
		case ifaceVal:
			return "ifaceVal"
		case map[string]any:
			return fmt.Sprintf("map%v", x)
		default:
			return fmt.Sprintf("%T%v", v, v)
		}
	}
	switch name {
	case "claims nonnil pointer":
		p := &ifaceS{X: 7}
		var c ifaceClaims = p
		err := u([]byte(`{"x":1}`), &c)
		return fmt.Sprintf("err=%v same=%v val=%v", err, c == ifaceClaims(p), *p)
	case "claims typed nil pointer":
		var c ifaceClaims = (*ifaceS)(nil)
		err := u([]byte(`{"x":1}`), &c)
		return fmt.Sprintf("err=%v cleared=%v", err, c == nil)
	case "claims value type":
		var c ifaceClaims = ifaceVal{}
		err := u([]byte(`{"x":1}`), &c)
		return fmt.Sprintf("err=%v cleared=%v", err, c == nil)
	case "claims pointer null":
		p := &ifaceS{X: 7}
		var c ifaceClaims = p
		err := u([]byte(`null`), &c)
		return fmt.Sprintf("err=%v cleared=%v", err, c == nil)
	case "any nonnil pointer":
		p := &ifaceS{X: 7}
		var v any = p
		err := u([]byte(`{"x":1}`), &v)
		return fmt.Sprintf("err=%v same=%v val=%v", err, v == any(p), *p)
	case "any typed nil pointer":
		var v any = (*ifaceS)(nil)
		err := u([]byte(`{"x":1}`), &v)
		return fmt.Sprintf("err=%v val=%s", err, desc(v))
	case "any pointer null":
		p := &ifaceS{X: 7}
		var v any = p
		err := u([]byte(`null`), &v)
		return fmt.Sprintf("err=%v cleared=%v", err, v == nil)
	case "any pointer to pointer":
		p := &ifaceS{X: 7}
		var v any = &p
		err := u([]byte(`{"x":1}`), &v)
		return fmt.Sprintf("err=%v same=%v val=%v", err, v == any(&p), *p)
	case "any pointer to pointer null":
		p := &ifaceS{X: 9}
		pp := &p
		var v any = pp
		err := u([]byte(`null`), &v)
		return fmt.Sprintf("err=%v same=%v innerNil=%v", err, v == any(pp), p == nil)
	case "any pointer to nil pointer":
		var inner *ifaceS
		var v any = &inner
		err := u([]byte(`{"x":3}`), &v)
		return fmt.Sprintf("err=%v inner=%v", err, desc(any(inner)))
	case "any non-pointer value":
		var v any = map[string]int{"q": 1}
		err := u([]byte(`{"x":1}`), &v)
		return fmt.Sprintf("err=%v val=%s", err, desc(v))
	case "nested struct slice map":
		r, s := &ifaceS{X: 7}, &ifaceS{X: 7}
		l0, l1 := &ifaceS{X: 7}, &ifaceS{X: 7}
		mv := &ifaceS{X: 7}
		h := &ifaceHolder{C: r, V: s, L: []any{l0, l1}, M: map[string]any{"k": mv}}
		err := u([]byte(`{"c":{"x":1},"v":{"x":2},"l":[{"x":3},{"x":4}],"m":{"k":{"x":5}}}`), h)
		return fmt.Sprintf("err=%v C=%v:%v V=%v:%v L=%v,%v M=%s",
			err, h.C == ifaceClaims(r), *r, h.V == any(s), *s,
			h.L[0] == any(l0), h.L[1] == any(l1), desc(h.M["k"]))
	}
	panic("unknown scenario " + name)
}

func TestInterfaceHoldingPointerMatchesStdlib(t *testing.T) {
	scenarios := []string{
		"claims nonnil pointer",
		"claims typed nil pointer",
		"claims value type",
		"claims pointer null",
		"any nonnil pointer",
		"any typed nil pointer",
		"any pointer null",
		"any pointer to pointer",
		"any pointer to pointer null",
		"any pointer to nil pointer",
		"any non-pointer value",
		"nested struct slice map",
	}
	for _, name := range scenarios {
		t.Run(name, func(t *testing.T) {
			want := runInterfaceScenario(name, stdjson.Unmarshal)
			got := runInterfaceScenario(name, sjjson.Unmarshal)
			if got != want {
				t.Errorf("sj:\n%s\nstd:\n%s", got, want)
			}
		})
	}
}
