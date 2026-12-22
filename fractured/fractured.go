// Package fractured provides public Fractured JSON layout formatting for JSON
// text, DOM elements, and Go values.
package fractured

import (
	"strings"
	"unsafe"

	"github.com/sleepingeight/sj/builder"
	"github.com/sleepingeight/sj/dom"
	base "github.com/sleepingeight/sj/internal/fractured"
	"github.com/sleepingeight/sj/internal/number"
)

// Kind identifies the JSON value kind exposed by Value.
type Kind = base.Kind

// Value kinds.
const (
	KindNull   = base.KindNull
	KindBool   = base.KindBool
	KindNumber = base.KindNumber
	KindString = base.KindString
	KindBigInt = base.KindBigInt
	KindArray  = base.KindArray
	KindObject = base.KindObject
)

// Number is a parsed JSON number used by Value.
type Number = number.Number

// Value is a read-only view of a JSON value for fractured formatting.
type Value = base.Value

// CommaPlacement selects where commas sit relative to table column padding.
type CommaPlacement = base.CommaPlacement

// Comma placement modes.
const (
	CommaBeforePadding              = base.CommaBeforePadding
	CommaAfterPadding               = base.CommaAfterPadding
	CommaBeforePaddingExceptNumbers = base.CommaBeforePaddingExceptNumbers
)

// NumberAlignment selects number alignment in table columns.
type NumberAlignment = base.NumberAlignment

// Number alignment modes.
const (
	NumberAlignLeft  = base.NumberAlignLeft
	NumberAlignRight = base.NumberAlignRight
)

// Options controls fractured JSON layout. Start from DefaultOptions and tweak
// fields. The zero value is not the default, and MaxTotalLineLength must be
// set.
type Options = base.Options

// DefaultOptions returns the default fractured formatting options.
func DefaultOptions() Options { return base.DefaultOptions() }

// FracturedOptions is an alias for Options.
//
//nolint:revive // Old-port compatibility name.
type FracturedOptions = Options

// FracturedCommaPlacement is an alias for CommaPlacement.
//
//nolint:revive // Old-port compatibility name.
type FracturedCommaPlacement = CommaPlacement

// FracturedNumberAlignment is an alias for NumberAlignment.
//
//nolint:revive // Old-port compatibility name.
type FracturedNumberAlignment = NumberAlignment

// Old-port comma placement constants.
const (
	FracturedCommaBeforePadding              = CommaBeforePadding
	FracturedCommaAfterPadding               = CommaAfterPadding
	FracturedCommaBeforePaddingExceptNumbers = CommaBeforePaddingExceptNumbers
)

// Old-port number alignment constants.
const (
	FracturedNumberAlignLeft  = NumberAlignLeft
	FracturedNumberAlignRight = NumberAlignRight
)

// DefaultFracturedOptions returns the default options under the old name.
func DefaultFracturedOptions() FracturedOptions { return DefaultOptions() }

// Format returns v formatted with opts as a newly allocated string.
func Format(v Value, opts Options) string { return base.Format(v, opts) }

// AppendFormat appends v formatted with opts to dst and returns the extended
// slice.
func AppendFormat(dst []byte, v Value, opts Options) []byte {
	return base.AppendFormat(dst, v, opts)
}

// JSONString formats a JSON string with default options. When input does not
// parse, it is returned unchanged.
func JSONString(input string) string {
	return JSONStringWithOptions(input, DefaultOptions())
}

// JSONStringWithOptions formats a JSON string with opts. When input does not
// parse, it is returned unchanged.
func JSONStringWithOptions(input string, opts Options) string {
	el, err := dom.ParseString(input)
	if err != nil {
		return input
	}
	return FormatDOMElement(el, opts)
}

// FracturedJSONString is JSONString under the old-port name.
//
//nolint:revive // Old-port compatibility name.
func FracturedJSONString(input string) string {
	return JSONString(input)
}

// FracturedJSONStringWithOptions is JSONStringWithOptions under the old-port
// name.
//
//nolint:revive // Old-port compatibility name.
func FracturedJSONStringWithOptions(input string, opts FracturedOptions) string {
	return JSONStringWithOptions(input, opts)
}

// ToJSONString formats a Go value with default options. It marshals the value
// with builder.Marshal, parses the result, and formats it.
func ToJSONString(v any) (string, error) {
	return ToJSONStringWithOptions(v, DefaultOptions())
}

// ToJSONStringWithOptions formats a Go value with opts. It marshals the value
// with builder.Marshal, parses the result, and formats it.
func ToJSONStringWithOptions(v any, opts Options) (string, error) {
	raw, err := builder.Marshal(v)
	if err != nil {
		return "", err
	}
	el, err := dom.Parse(raw)
	if err != nil {
		return "", err
	}
	return FormatDOMElement(el, opts), nil
}

// ToFracturedJSONString is ToJSONString under the old-port name.
func ToFracturedJSONString(v any) (string, error) {
	return ToJSONString(v)
}

// ToFracturedJSONStringWithOptions is ToJSONStringWithOptions under the
// old-port name.
func ToFracturedJSONStringWithOptions(
	v any,
	opts FracturedOptions,
) (string, error) {
	return ToJSONStringWithOptions(v, opts)
}

// FormatDOMElement returns a parsed DOM element formatted with opts.
func FormatDOMElement(el dom.Element, opts Options) string {
	return base.Format(&domValue{el: el}, opts)
}

// AppendFormatDOMElement appends a parsed DOM element formatted with opts to
// dst and returns the extended slice.
func AppendFormatDOMElement(dst []byte, el dom.Element, opts Options) []byte {
	return base.AppendFormat(dst, &domValue{el: el}, opts)
}

// DOMValue returns a Value view of a parsed DOM element for Format and
// AppendFormat.
func DOMValue(el dom.Element) Value {
	return newDOMTree(el).value(0)
}

func newDOMTree(el dom.Element) domTree {
	return domTree{nodes: appendDOMNode(nil, el)}
}

// domValue adapts a live DOM element to Value for formatting. It reads the
// DOM directly and caches container children on first use. String values
// borrow the parser arena, which outlives formatting; only DOMValue
// materializes an owned snapshot. The handle stays small so child slices are
// cheap.
type domValue struct {
	el dom.Element
	c  *domChildren
}

// domChildren caches one container's direct children and object keys.
type domChildren struct {
	kids []domValue
	keys []string
}

// emptyDomValue backs out-of-range At and Key results.
var emptyDomValue domValue

func (d *domValue) Kind() Kind {
	switch d.el.Type() {
	case dom.TypeBool:
		return KindBool
	case dom.TypeNumber:
		return KindNumber
	case dom.TypeString:
		return KindString
	case dom.TypeBigInt:
		return KindBigInt
	case dom.TypeArray:
		return KindArray
	case dom.TypeObject:
		return KindObject
	}
	return KindNull
}

func (d *domValue) Bool() bool {
	b, err := d.el.Bool()
	return err == nil && b
}

func (d *domValue) Number() Number {
	n, err := d.el.Number()
	if err != nil {
		return Number{}
	}
	switch n.Kind {
	case dom.NumInt64:
		return Number{Kind: number.NumInt64, I64: n.I64}
	case dom.NumUint64:
		return Number{Kind: number.NumUint64, U64: n.U64}
	default:
		return Number{Kind: number.NumFloat64, F64: n.F64}
	}
}

func (d *domValue) String() string {
	b, err := d.el.StringBytes()
	if err != nil || len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func (d *domValue) BigInt() string {
	s, err := d.el.BigInt()
	if err != nil {
		return ""
	}
	return s
}

func (d *domValue) Len() int {
	return d.el.Len()
}

func (d *domValue) At(index int) Value {
	c := d.load()
	if c == nil || uint(index) >= uint(len(c.kids)) {
		return &emptyDomValue
	}
	return &c.kids[index]
}

func (d *domValue) Key(index int) string {
	c := d.load()
	if c == nil || uint(index) >= uint(len(c.keys)) {
		return ""
	}
	return c.keys[index]
}

// load walks the DOM container once and caches its direct children. Keys and
// strings borrow the parser arena.
func (d *domValue) load() *domChildren {
	if d.c != nil {
		return d.c
	}
	switch d.el.Type() {
	case dom.TypeArray:
		arr, err := d.el.Array()
		if err != nil {
			return nil
		}
		c := &domChildren{kids: make([]domValue, 0, arr.Len())}
		arr.Range(func(_ int, v dom.Element) bool {
			c.kids = append(c.kids, domValue{el: v})
			return true
		})
		d.c = c
	case dom.TypeObject:
		obj, err := d.el.Object()
		if err != nil {
			return nil
		}
		c := &domChildren{
			kids: make([]domValue, 0, obj.Len()),
			keys: make([]string, 0, obj.Len()),
		}
		obj.Range(func(k string, v dom.Element) bool {
			c.keys = append(c.keys, k)
			c.kids = append(c.kids, domValue{el: v})
			return true
		})
		d.c = c
	}
	return d.c
}

type domNode struct {
	kind     Kind
	b        bool
	num      Number
	text     string
	keys     []string
	children []int
}

type domTree struct {
	nodes []domNode
	idx   int
}

func (t domTree) Kind() Kind { return t.nodes[t.idx].kind }

func (t domTree) Bool() bool { return t.nodes[t.idx].b }

func (t domTree) Number() Number { return t.nodes[t.idx].num }

func (t domTree) String() string { return t.nodes[t.idx].text }

func (t domTree) BigInt() string { return t.nodes[t.idx].text }

func (t domTree) Len() int {
	n := t.nodes[t.idx]
	if n.kind == KindArray || n.kind == KindObject {
		return len(n.children)
	}
	return 0
}

func (t domTree) At(index int) Value {
	children := t.nodes[t.idx].children
	if uint(index) >= uint(len(children)) {
		return domTree{nodes: t.nodes, idx: -1}
	}
	return t.value(children[index])
}

func (t domTree) Key(index int) string {
	keys := t.nodes[t.idx].keys
	if uint(index) >= uint(len(keys)) {
		return ""
	}
	return keys[index]
}

func (t domTree) value(idx int) Value {
	return domTree{nodes: t.nodes, idx: idx}
}

func appendDOMNode(nodes []domNode, el dom.Element) []domNode {
	idx := len(nodes)
	nodes = append(nodes, domNode{})
	n := domNode{kind: KindNull}
	switch el.Type() {
	case dom.TypeNull:
		n.kind = KindNull
	case dom.TypeBool:
		b, err := el.Bool()
		if err == nil {
			n.kind = KindBool
			n.b = b
		}
	case dom.TypeNumber:
		num, err := el.Number()
		if err == nil {
			n.kind = KindNumber
			switch num.Kind {
			case dom.NumInt64:
				n.num = Number{Kind: number.NumInt64, I64: num.I64}
			case dom.NumUint64:
				n.num = Number{Kind: number.NumUint64, U64: num.U64}
			case dom.NumFloat64:
				n.num = Number{Kind: number.NumFloat64, F64: num.F64}
			}
		}
	case dom.TypeString:
		s, err := el.String()
		if err == nil {
			n.kind = KindString
			n.text = s
		}
	case dom.TypeBigInt:
		s, err := el.BigInt()
		if err == nil {
			n.kind = KindBigInt
			n.text = s
		}
	case dom.TypeArray:
		arr, err := el.Array()
		if err == nil {
			n.kind = KindArray
			arr.Range(func(_ int, value dom.Element) bool {
				child := len(nodes)
				nodes = appendDOMNode(nodes, value)
				n.children = append(n.children, child)
				return true
			})
		}
	case dom.TypeObject:
		obj, err := el.Object()
		if err == nil {
			n.kind = KindObject
			obj.Range(func(key string, value dom.Element) bool {
				child := len(nodes)
				nodes = appendDOMNode(nodes, value)
				// Object.Range keys borrow the DOM string arena; keep the tree
				// valid if the caller reuses the parser after DOMValue returns.
				n.keys = append(n.keys, strings.Clone(key))
				n.children = append(n.children, child)
				return true
			})
		}
	}
	nodes[idx] = n
	return nodes
}
