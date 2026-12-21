// Package fractured formats JSON values using fractured layout.
package fractured

import (
	"math"
	"slices"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// Kind identifies the JSON value kind exposed by Value.
type Kind uint8

// Value kinds.
const (
	// KindNull represents a JSON null value.
	KindNull Kind = iota
	// KindBool represents a JSON boolean value.
	KindBool
	// KindNumber represents a parsed JSON number.
	KindNumber
	// KindString represents a JSON string.
	KindString
	// KindBigInt represents a big integer token.
	KindBigInt
	// KindArray represents a JSON array.
	KindArray
	// KindObject represents a JSON object.
	KindObject
)

// Value is a read-only view of a JSON value for fractured formatting.
type Value interface {
	// Kind reports the JSON type of the value.
	Kind() Kind
	// Bool returns the boolean value when Kind is KindBool.
	Bool() bool
	// Number returns the parsed number when Kind is KindNumber.
	Number() number.Number
	// String returns the decoded string when Kind is KindString.
	String() string
	// BigInt returns the integer text when Kind is KindBigInt.
	BigInt() string
	// Len returns the number of array elements or object fields.
	Len() int
	// At returns the indexed array element or object field value.
	At(index int) Value
	// Key returns the indexed object field name.
	Key(index int) string
}

// CommaPlacement selects where commas sit relative to table column
// padding.
type CommaPlacement int

const (
	// CommaBeforePadding places commas before column padding.
	CommaBeforePadding CommaPlacement = iota
	// CommaAfterPadding places commas after column padding.
	CommaAfterPadding
	// CommaBeforePaddingExceptNumbers places numeric commas after padding.
	CommaBeforePaddingExceptNumbers
)

// NumberAlignment selects number alignment in table columns.
type NumberAlignment int

const (
	// NumberAlignLeft left-aligns numbers in table columns.
	NumberAlignLeft NumberAlignment = iota
	// NumberAlignRight right-aligns numbers in table columns.
	NumberAlignRight
)

// Options controls fractured JSON layout. Start from DefaultOptions and
// tweak fields. The zero value is not the default, and MaxTotalLineLength
// must be set.
type Options struct {
	MaxTotalLineLength        int // default 120
	MaxInlineComplexity       int // default 2
	MaxCompactArrayComplexity int // default 2
	IndentSpaces              int // default 4
	AlwaysExpandDepth         int // default -1 (none)
	EnableTableFormat         bool
	MaxTableRowComplexity     int // default 2
	EnableCompactMultiline    bool
	MinCompactArrayRowItems   int // default 3
	SimpleBracketPadding      bool
	NestedBracketPadding      bool
	ColonPadding              bool
	CommaPadding              bool
	CommaPlacement            CommaPlacement
	NumberAlignment           NumberAlignment
}

// DefaultOptions returns the default fractured formatting options.
func DefaultOptions() Options {
	return Options{
		MaxTotalLineLength:        120,
		MaxInlineComplexity:       2,
		MaxCompactArrayComplexity: 2,
		IndentSpaces:              4,
		AlwaysExpandDepth:         -1,
		EnableTableFormat:         true,
		MaxTableRowComplexity:     2,
		EnableCompactMultiline:    true,
		MinCompactArrayRowItems:   3,
		SimpleBracketPadding:      false,
		NestedBracketPadding:      true,
		ColonPadding:              true,
		CommaPadding:              true,
		CommaPlacement:            CommaBeforePaddingExceptNumbers,
		NumberAlignment:           NumberAlignLeft,
	}
}

// --- analyzer ---

type colType int

const (
	colUnknown colType = iota
	colObject
	colArray
	colNumber
	colSimple
	colMixed
)

type tableColumn struct {
	key        string
	hasKey     bool
	keyWidth   int
	typ        colType
	plainWidth int
	width      int
	children   []tableColumn
}

type elementMetrics struct {
	complexity    int
	inlineLen     int
	childCount    int
	canInline     bool
	isUniform     bool
	tableColumns  []tableColumn
	tableRowWidth int
	tableRowFull  int
	children      []elementMetrics
	scalarColType colType
	arrayValues   []Value
	objectFields  []objField
}

func estimateStringLength(s string) int {
	n := 2 // quotes
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			n += 2
		case c < 0x20:
			switch c {
			case '\b', '\f', '\n', '\r', '\t':
				n += 2
			default:
				n += 6
			}
		default:
			n += 1
		}
	}
	return n
}

func estimateIntLength(v int64) int {
	if v == 0 {
		return 1
	}
	if v == math.MinInt64 {
		return 20
	}
	n := 0
	u := uint64(v)
	if v < 0 {
		n++
		u = uint64(-v)
	}
	for u > 0 {
		n++
		u /= 10
	}
	return n
}

func estimateUintLength(v uint64) int {
	if v == 0 {
		return 1
	}
	n := 0
	for v > 0 {
		n++
		v /= 10
	}
	return n
}

func estimateFloatLength(f float64) int {
	if math.IsNaN(f) {
		return 3
	}
	if math.IsInf(f, 0) {
		if f < 0 {
			return 9
		}
		return 8
	}
	var buf [number.FloatWriteSlack]byte
	return len(number.AppendFloat64Decimal(buf[:0], f))
}

func classifyTableValue(t Kind) colType {
	switch t {
	case KindObject:
		return colObject
	case KindArray:
		return colArray
	case KindNumber, KindBigInt:
		return colNumber
	case KindNull:
		return colUnknown
	default:
		return colSimple
	}
}

type elemWithMetric struct {
	el Value
	m  *elementMetrics
}

func classifyAndMeasure(values []elemWithMetric) (colType, int) {
	common := colUnknown
	maxWidth := 0
	for i := range values {
		t := classifyTableValue(values[i].el.Kind())
		if t != colUnknown {
			if common == colUnknown {
				common = t
			} else if t != common {
				common = colMixed
			}
		}
		if values[i].m != nil && values[i].m.inlineLen > maxWidth {
			maxWidth = values[i].m.inlineLen
		}
	}
	return common, maxWidth
}

func (a *fracturedAnalyzer) buildTableColumns(values []elemWithMetric, out *[]tableColumn) {
	*out = (*out)[:0]
	if len(values) == 0 {
		return
	}
	common := colUnknown
	for i := range values {
		t := classifyTableValue(values[i].el.Kind())
		if t == colUnknown {
			return
		}
		if common == colUnknown {
			common = t
		} else if t != common {
			common = colMixed
			break
		}
	}
	if common != colObject && common != colArray {
		return
	}
	var perColumn [][]elemWithMetric
	if common == colObject {
		columnIndex := make(map[string]int)
		var columnLastRow []int
		row := 0
		for vi := range values {
			v := &values[vi]
			if v.el.Kind() != KindObject {
				continue
			}
			row++
			fieldIdx := 0
			dup := false
			n := v.el.Len()
			for fi := range n {
				k := v.el.Key(fi)
				val := v.el.At(fi)
				colIdx, exists := columnIndex[k]
				if !exists {
					colIdx = len(*out)
					columnIndex[k] = colIdx
					*out = append(
						*out,
						tableColumn{key: k, hasKey: true, keyWidth: estimateStringLength(k)},
					)
					perColumn = append(perColumn, nil)
					columnLastRow = append(columnLastRow, 0)
				}
				if columnLastRow[colIdx] == row {
					*out = (*out)[:0]
					dup = true
					break
				}
				columnLastRow[colIdx] = row
				var fm *elementMetrics
				if v.m != nil && fieldIdx < len(v.m.children) {
					fm = &v.m.children[fieldIdx]
				}
				perColumn[colIdx] = append(perColumn[colIdx], elemWithMetric{el: val, m: fm})
				fieldIdx++
			}
			if dup {
				return
			}
		}
	} else {
		for vi := range values {
			v := &values[vi]
			if v.el.Kind() != KindArray {
				continue
			}
			n := v.el.Len()
			for idx := range n {
				for len(*out) <= idx {
					*out = append(*out, tableColumn{})
					perColumn = append(perColumn, nil)
				}
				var im *elementMetrics
				if v.m != nil && idx < len(v.m.children) {
					im = &v.m.children[idx]
				}
				perColumn[idx] = append(perColumn[idx], elemWithMetric{el: v.el.At(idx), m: im})
			}
		}
	}
	for i := range *out {
		colTypeI, maxWidth := classifyAndMeasure(perColumn[i])
		(*out)[i].typ = colTypeI
		(*out)[i].plainWidth = maxWidth
		if colTypeI == colObject || colTypeI == colArray {
			a.buildTableColumns(perColumn[i], &(*out)[i].children)
		}
		if len((*out)[i].children) == 0 {
			(*out)[i].width = maxWidth
		} else {
			(*out)[i].width = a.computeColumnsWidth((*out)[i].children)
		}
	}
}

func columnHeight(col *tableColumn) int {
	height := 0
	for i := range col.children {
		if h := columnHeight(&col.children[i]); h > height {
			height = h
		}
	}
	if len(col.children) == 0 {
		return 0
	}
	return height + 1
}

func flattenDeepestColumns(columns []tableColumn) bool {
	maxHeight := 0
	for i := range columns {
		if h := columnHeight(&columns[i]); h > maxHeight {
			maxHeight = h
		}
	}
	changed := false
	for i := range columns {
		col := &columns[i]
		if columnHeight(col) != maxHeight || maxHeight == 0 {
			continue
		}
		if maxHeight == 1 {
			col.children = nil
			col.width = col.plainWidth
			changed = true
		} else {
			changed = flattenDeepestColumns(col.children) || changed
		}
	}
	return changed
}

func (a *fracturedAnalyzer) recomputeColumnWidths(columns []tableColumn) {
	for i := range columns {
		if len(columns[i].children) > 0 {
			a.recomputeColumnWidths(columns[i].children)
			columns[i].width = a.computeColumnsWidth(columns[i].children)
		}
	}
}

func tableRowIsNested(columns []tableColumn) bool {
	for i := range columns {
		if columns[i].typ == colObject || columns[i].typ == colArray {
			return true
		}
	}
	return false
}

func (a *fracturedAnalyzer) computeColumnsWidth(columns []tableColumn) int {
	width := 2 // "{}" or "[]"
	if tableRowIsNested(columns) {
		if a.opts.NestedBracketPadding {
			width += 2
		}
	} else if a.opts.SimpleBracketPadding {
		width += 2
	}
	for i := range columns {
		col := &columns[i]
		if col.hasKey {
			width += col.keyWidth
			if a.opts.ColonPadding {
				width += 2
			} else {
				width += 1
			}
		}
		width += col.width
	}
	if len(columns) > 1 {
		if a.opts.CommaPadding {
			width += (len(columns) - 1) * 2
		} else {
			width += len(columns) - 1
		}
	}
	return width
}

type fracturedAnalyzer struct {
	opts Options
}

func (a *fracturedAnalyzer) checkArrayUniformity(
	elems []Value,
	metrics *elementMetrics,
	depth int,
) bool {
	values := make([]elemWithMetric, 0, len(elems))
	for i, e := range elems {
		var rm *elementMetrics
		if i < len(metrics.children) {
			rm = &metrics.children[i]
		}
		values = append(values, elemWithMetric{el: e, m: rm})
	}
	a.buildTableColumns(values, &metrics.tableColumns)
	if len(metrics.tableColumns) == 0 {
		common, maxWidth := classifyAndMeasure(values)
		if common != colNumber && common != colSimple {
			return false
		}
		metrics.scalarColType = common
		metrics.tableRowWidth = maxWidth
		metrics.tableRowFull = maxWidth
		return true
	}
	metrics.tableRowFull = a.computeColumnsWidth(metrics.tableColumns)
	rowIndent := (depth + 1) * a.opts.IndentSpaces
	budget := 0
	if rowIndent+1 < a.opts.MaxTotalLineLength {
		budget = a.opts.MaxTotalLineLength - rowIndent - 1
	}
	width := metrics.tableRowFull
	for width > budget && flattenDeepestColumns(metrics.tableColumns) {
		a.recomputeColumnWidths(metrics.tableColumns)
		width = a.computeColumnsWidth(metrics.tableColumns)
	}
	metrics.tableRowWidth = width
	return true
}

func (*fracturedAnalyzer) analyzeScalar(e Value) elementMetrics {
	m := elementMetrics{complexity: 0, childCount: 0, canInline: true}
	switch e.Kind() {
	case KindString:
		m.inlineLen = estimateStringLength(e.String())
	case KindNumber:
		num := e.Number()
		switch num.Kind {
		case number.NumInt64:
			m.inlineLen = estimateIntLength(num.I64)
		case number.NumUint64:
			m.inlineLen = estimateUintLength(num.U64)
		default:
			m.inlineLen = estimateFloatLength(num.F64)
		}
	case KindBigInt:
		m.inlineLen = len(e.BigInt())
	case KindBool:
		if e.Bool() {
			m.inlineLen = 4
		} else {
			m.inlineLen = 5
		}
	case KindNull:
		m.inlineLen = 4
	}
	return m
}

func (a *fracturedAnalyzer) analyzeArray(elems []Value, depth int) elementMetrics {
	m := elementMetrics{complexity: 1, inlineLen: 2, childCount: len(elems), arrayValues: elems}
	m.children = make([]elementMetrics, len(elems))
	maxChild := 0
	for ci, child := range elems {
		if ci > 0 {
			if a.opts.CommaPadding {
				m.inlineLen += 2
			} else {
				m.inlineLen += 1
			}
		}
		cm := a.analyzeElement(child, depth+1)
		m.inlineLen += cm.inlineLen
		if cm.complexity > maxChild {
			maxChild = cm.complexity
		}
		m.children[ci] = cm
	}
	m.complexity = 1 + maxChild
	usePadding := a.opts.SimpleBracketPadding
	if maxChild >= 1 {
		usePadding = a.opts.NestedBracketPadding
	}
	if usePadding && m.childCount > 0 {
		m.inlineLen += 2
	}
	m.canInline = m.complexity <= a.opts.MaxInlineComplexity
	wantsTable := (a.opts.EnableTableFormat && maxChild <= a.opts.MaxTableRowComplexity) ||
		(a.opts.EnableCompactMultiline && maxChild <= a.opts.MaxCompactArrayComplexity)
	if wantsTable {
		m.isUniform = a.checkArrayUniformity(elems, &m, depth)
	}
	return m
}

type objField struct {
	key string
	val Value
}

func (a *fracturedAnalyzer) analyzeObject(fields []objField, depth int) elementMetrics {
	m := elementMetrics{complexity: 1, inlineLen: 2, childCount: len(fields), objectFields: fields}
	m.children = make([]elementMetrics, len(fields))
	maxChild := 0
	for ci, f := range fields {
		if ci > 0 {
			if a.opts.CommaPadding {
				m.inlineLen += 2
			} else {
				m.inlineLen += 1
			}
		}
		m.inlineLen += estimateStringLength(f.key)
		if a.opts.ColonPadding {
			m.inlineLen += 2
		} else {
			m.inlineLen += 1
		}
		cm := a.analyzeElement(f.val, depth+1)
		m.inlineLen += cm.inlineLen
		if cm.complexity > maxChild {
			maxChild = cm.complexity
		}
		m.children[ci] = cm
	}
	m.complexity = 1 + maxChild
	usePadding := a.opts.SimpleBracketPadding
	if maxChild >= 1 {
		usePadding = a.opts.NestedBracketPadding
	}
	if usePadding && m.childCount > 0 {
		m.inlineLen += 2
	}
	m.canInline = m.complexity <= a.opts.MaxInlineComplexity
	return m
}

func (a *fracturedAnalyzer) analyzeElement(e Value, depth int) elementMetrics {
	switch e.Kind() {
	case KindArray:
		return a.analyzeArray(collectArrayElements(e), depth)
	case KindObject:
		return a.analyzeObject(collectObjectFields(e), depth)
	default:
		return a.analyzeScalar(e)
	}
}

func collectArrayElements(v Value) []Value {
	n := v.Len()
	out := make([]Value, n)
	for i := range out {
		out[i] = v.At(i)
	}
	return out
}

func collectObjectFields(v Value) []objField {
	n := v.Len()
	out := make([]objField, n)
	for i := range out {
		out[i] = objField{key: v.Key(i), val: v.At(i)}
	}
	return out
}

type layoutMode int

const (
	layoutSingleLine layoutMode = iota
	layoutCompactMultiline
	layoutTable
	layoutExpanded
)

func decideLayout(
	m *elementMetrics,
	depth int,
	opts Options,
	hasTrailingComma bool,
	keyWidth int,
) layoutMode {
	if m.childCount == 0 {
		return layoutSingleLine
	}
	depthAllowsInlineOrCompact := depth > opts.AlwaysExpandDepth
	depthAllowsTable := depth >= opts.AlwaysExpandDepth

	reserved := depth*opts.IndentSpaces + keyWidth
	if hasTrailingComma {
		reserved++
	}
	if depthAllowsInlineOrCompact && m.canInline &&
		m.inlineLen+reserved <= opts.MaxTotalLineLength {
		return layoutSingleLine
	}
	rowIndent := (depth + 1) * opts.IndentSpaces
	compactEnabled := opts.EnableCompactMultiline &&
		m.complexity <= opts.MaxCompactArrayComplexity+1 &&
		m.childCount >= opts.MinCompactArrayRowItems
	if depthAllowsInlineOrCompact && compactEnabled {
		commaWidth := 1
		if opts.CommaPadding {
			commaWidth = 2
		}
		var avgItem int
		if m.isUniform {
			avgItem = m.tableRowFull + commaWidth
		} else {
			sum := 0
			for i := range m.children {
				sum += m.children[i].inlineLen
			}
			avgItem = commaWidth + sum/m.childCount
		}
		rowPackSpace := 0
		if rowIndent < opts.MaxTotalLineLength {
			rowPackSpace = opts.MaxTotalLineLength - rowIndent
		}
		if avgItem*opts.MinCompactArrayRowItems <= rowPackSpace {
			return layoutCompactMultiline
		}
	}
	if depthAllowsTable && opts.EnableTableFormat && m.isUniform &&
		m.tableRowWidth+1+rowIndent <= opts.MaxTotalLineLength {
		return layoutTable
	}
	return layoutExpanded
}

// --- formatter ---

type fracturedFormatter struct {
	buf     []byte
	opts    Options
	mode    layoutMode
	lineLen int
}

func (f *fracturedFormatter) printNewline() {
	if f.mode == layoutSingleLine {
		return
	}
	for len(f.buf) > 0 && f.buf[len(f.buf)-1] == ' ' {
		f.buf = f.buf[:len(f.buf)-1]
	}
	f.buf = append(f.buf, '\n')
	f.lineLen = 0
}

func (f *fracturedFormatter) printIndents(depth int) {
	if f.mode == layoutSingleLine {
		return
	}
	for i := 0; i < depth*f.opts.IndentSpaces; i++ {
		f.buf = append(f.buf, ' ')
		f.lineLen++
	}
}

func (f *fracturedFormatter) printSpace() {
	f.buf = append(f.buf, ' ')
	f.lineLen++
}

func (f *fracturedFormatter) oneChar(c byte) {
	f.buf = append(f.buf, c)
}

func (f *fracturedFormatter) trackLineLength(n int) { f.lineLen += n }

func (f *fracturedFormatter) shouldBreakLine(upcoming int) bool {
	return f.lineLen+upcoming > f.opts.MaxTotalLineLength
}

func (f *fracturedFormatter) comma() { f.buf = append(f.buf, ',') }

func arrayValuesFor(e Value, m *elementMetrics) []Value {
	if m != nil && m.arrayValues != nil {
		return m.arrayValues
	}
	return collectArrayElements(e)
}

func objectFieldsFor(e Value, m *elementMetrics) []objField {
	if m != nil && m.objectFields != nil {
		return m.objectFields
	}
	return collectObjectFields(e)
}

func metricOrEmpty(m *elementMetrics) *elementMetrics {
	if m != nil {
		return m
	}
	return &emptyMetrics
}

func childMetricsAt(m *elementMetrics, idx int) *elementMetrics {
	if m != nil && idx < len(m.children) {
		return &m.children[idx]
	}
	return &emptyMetrics
}

var emptyMetrics elementMetrics

type tableRowScratch struct {
	found   []bool
	values  []Value
	metrics []*elementMetrics
}

type fracturedBuilder struct {
	format          fracturedFormatter
	analyzer        fracturedAnalyzer
	opts            Options
	tableScratch    []tableRowScratch
	tableScratchTop int
}

func newFracturedBuilder(opts Options) fracturedBuilder {
	return fracturedBuilder{
		format:   fracturedFormatter{opts: opts, mode: layoutExpanded},
		analyzer: fracturedAnalyzer{opts: opts},
		opts:     opts,
	}
}

func (b *fracturedBuilder) pushTableRowScratch(n int) ([]bool, []Value, []*elementMetrics) {
	if b.tableScratchTop == len(b.tableScratch) {
		b.tableScratch = append(b.tableScratch, tableRowScratch{})
	}
	s := &b.tableScratch[b.tableScratchTop]
	b.tableScratchTop++
	if cap(s.found) < n {
		s.found = make([]bool, n)
	} else {
		s.found = s.found[:n]
		clear(s.found)
	}
	if cap(s.values) < n {
		s.values = make([]Value, n)
	} else {
		s.values = s.values[:n]
		clear(s.values)
	}
	if cap(s.metrics) < n {
		s.metrics = make([]*elementMetrics, n)
	} else {
		s.metrics = s.metrics[:n]
		clear(s.metrics)
	}
	return s.found, s.values, s.metrics
}

func (b *fracturedBuilder) popTableRowScratch() {
	b.tableScratchTop--
}

func (b *fracturedBuilder) bracketPaddingFor(m *elementMetrics) bool {
	if m.complexity >= 2 {
		return b.opts.NestedBracketPadding
	}
	return b.opts.SimpleBracketPadding
}

func (b *fracturedBuilder) formatScalar(e Value) {
	switch e.Kind() {
	case KindString:
		b.format.buf = appendJSONString(b.format.buf, e.String())
	case KindNumber:
		num := e.Number()
		switch num.Kind {
		case number.NumInt64:
			b.format.buf = number.AppendIntDecimal(b.format.buf, num.I64)
		case number.NumUint64:
			b.format.buf = number.AppendUintDecimal(b.format.buf, num.U64)
		default:
			b.format.buf = number.AppendFloat64Decimal(b.format.buf, num.F64)
		}
	case KindBigInt:
		b.format.buf = append(b.format.buf, e.BigInt()...)
	case KindBool:
		if e.Bool() {
			b.format.buf = append(b.format.buf, "true"...)
		} else {
			b.format.buf = append(b.format.buf, "false"...)
		}
	case KindNull:
		b.format.buf = append(b.format.buf, "null"...)
	}
}

func (b *fracturedBuilder) formatElementInline(e Value, m *elementMetrics) {
	switch e.Kind() {
	case KindArray:
		b.formatArrayInline(arrayValuesFor(e, m), m)
	case KindObject:
		b.formatObjectInline(objectFieldsFor(e, m), m)
	default:
		b.formatScalar(e)
	}
}

func (b *fracturedBuilder) formatElement(
	e Value,
	m *elementMetrics,
	depth int,
	hasTrailingComma bool,
	keyWidth int,
) {
	switch e.Kind() {
	case KindArray:
		b.formatArray(arrayValuesFor(e, m), m, depth, hasTrailingComma, keyWidth)
	case KindObject:
		b.formatObject(objectFieldsFor(e, m), m, depth, hasTrailingComma, keyWidth)
	default:
		b.formatScalar(e)
	}
}

func (b *fracturedBuilder) scopedSingleLine() func() {
	prev := b.format.mode
	b.format.mode = layoutSingleLine
	return func() { b.format.mode = prev }
}

func (b *fracturedBuilder) formatArrayInline(elems []Value, m *elementMetrics) {
	restore := b.scopedSingleLine()
	defer restore()
	b.format.buf = append(b.format.buf, '[')
	empty := true
	first := true
	for i, e := range elems {
		empty = false
		if !first {
			b.format.comma()
			if b.opts.CommaPadding {
				b.format.printSpace()
			}
		} else if b.bracketPaddingFor(m) {
			b.format.printSpace()
		}
		first = false
		b.formatElementInline(e, childMetricsAt(m, i))
	}
	if b.bracketPaddingFor(m) && !empty {
		b.format.printSpace()
	}
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatObjectInline(fields []objField, m *elementMetrics) {
	restore := b.scopedSingleLine()
	defer restore()
	b.format.buf = append(b.format.buf, '{')
	empty := true
	first := true
	for i, f := range fields {
		empty = false
		if !first {
			b.format.comma()
			if b.opts.CommaPadding {
				b.format.printSpace()
			}
		} else if b.bracketPaddingFor(m) {
			b.format.printSpace()
		}
		first = false
		b.format.buf = appendJSONString(b.format.buf, f.key)
		b.format.buf = append(b.format.buf, ':')
		if b.opts.ColonPadding {
			b.format.printSpace()
		}
		b.formatElementInline(f.val, childMetricsAt(m, i))
	}
	if b.bracketPaddingFor(m) && !empty {
		b.format.printSpace()
	}
	b.format.buf = append(b.format.buf, '}')
}

func (b *fracturedBuilder) formatArray(
	elems []Value,
	m *elementMetrics,
	depth int,
	hasTrailingComma bool,
	keyWidth int,
) {
	switch decideLayout(m, depth, b.opts, hasTrailingComma, keyWidth) {
	case layoutSingleLine:
		b.formatArrayInline(elems, m)
	case layoutCompactMultiline:
		b.formatArrayCompactMultiline(elems, m, depth)
	case layoutTable:
		b.formatArrayAsTable(elems, m, depth)
	default:
		b.formatArrayExpanded(elems, m, depth)
	}
}

func (b *fracturedBuilder) formatObject(
	fields []objField,
	m *elementMetrics,
	depth int,
	hasTrailingComma bool,
	keyWidth int,
) {
	if decideLayout(m, depth, b.opts, hasTrailingComma, keyWidth) == layoutSingleLine {
		b.formatObjectInline(fields, m)
	} else {
		b.formatObjectExpanded(fields, m, depth)
	}
}

func (b *fracturedBuilder) formatArrayCompactMultiline(
	elems []Value,
	m *elementMetrics,
	depth int,
) {
	if m.isUniform {
		b.formatArrayCompactAligned(elems, m, depth)
		return
	}
	b.format.buf = append(b.format.buf, '[')
	b.format.printNewline()
	b.format.printIndents(depth + 1)
	first := true
	prevExpanded := false
	for i, e := range elems {
		cm := childMetricsAt(m, i)
		isLast := i+1 == m.childCount
		if !first {
			b.format.comma()
			b.format.trackLineLength(1)
			upcoming := cm.inlineLen
			if b.opts.CommaPadding {
				upcoming++
			}
			if !isLast {
				upcoming++
			}
			if prevExpanded || b.format.shouldBreakLine(upcoming) {
				b.format.printNewline()
				b.format.printIndents(depth + 1)
			} else if b.opts.CommaPadding {
				b.format.printSpace()
			}
		}
		first = false
		itemLayout := decideLayout(cm, depth+1, b.opts, !isLast, 0)
		itemFits := itemLayout == layoutSingleLine
		if itemFits {
			restore := b.scopedSingleLine()
			b.formatElement(e, cm, depth+1, !isLast, 0)
			restore()
			b.format.trackLineLength(cm.inlineLen)
		} else {
			b.formatElement(e, cm, depth+1, !isLast, 0)
		}
		prevExpanded = !itemFits
	}
	b.format.printNewline()
	b.format.printIndents(depth)
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatArrayCompactAligned(elems []Value, m *elementMetrics, depth int) {
	columns := m.tableColumns
	b.format.buf = append(b.format.buf, '[')
	b.format.printNewline()
	b.format.printIndents(depth + 1)
	indentWidth := (depth + 1) * b.opts.IndentSpaces
	available := 0
	if indentWidth < b.opts.MaxTotalLineLength {
		available = b.opts.MaxTotalLineLength - indentWidth
	}
	commaWidth := 1
	if b.opts.CommaPadding {
		commaWidth = 2
	}
	remaining := available
	first := true
	for i, e := range elems {
		needsComma := i+1 < m.childCount
		spaceNeeded := m.tableRowFull
		if needsComma {
			spaceNeeded += commaWidth
		}
		if !first {
			if remaining < spaceNeeded {
				b.format.printNewline()
				b.format.printIndents(depth + 1)
				remaining = available
			} else if b.opts.CommaPadding {
				b.format.printSpace()
			}
		}
		first = false
		rm := childMetricsAt(m, i)
		if len(columns) == 0 {
			b.formatTableScalarRow(e, rm, m.tableRowFull, m.scalarColType)
		} else {
			b.formatTableRow(e, rm, columns, depth+1)
		}
		if needsComma {
			b.format.comma()
		}
		if remaining > spaceNeeded {
			remaining -= spaceNeeded
		} else {
			remaining = 0
		}
	}
	b.format.printNewline()
	b.format.printIndents(depth)
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatArrayAsTable(elems []Value, m *elementMetrics, depth int) {
	if !m.isUniform {
		b.formatArrayExpanded(elems, m, depth)
		return
	}
	columns := m.tableColumns
	b.format.buf = append(b.format.buf, '[')
	b.format.printNewline()
	firstRow := true
	for i, e := range elems {
		if !firstRow {
			b.format.comma()
			b.format.printNewline()
		}
		firstRow = false
		b.format.printIndents(depth + 1)
		rm := childMetricsAt(m, i)
		if len(columns) == 0 {
			b.formatTableScalarRow(e, rm, m.tableRowWidth, m.scalarColType)
		} else {
			b.formatTableRow(e, rm, columns, depth+1)
		}
	}
	b.format.printNewline()
	b.format.printIndents(depth)
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatArrayExpanded(elems []Value, m *elementMetrics, depth int) {
	b.format.buf = append(b.format.buf, '[')
	empty := true
	first := true
	for i, e := range elems {
		empty = false
		if !first {
			b.format.comma()
		}
		first = false
		b.format.printNewline()
		b.format.printIndents(depth + 1)
		isLast := i+1 == m.childCount
		b.formatElement(e, childMetricsAt(m, i), depth+1, !isLast, 0)
	}
	if !empty {
		b.format.printNewline()
		b.format.printIndents(depth)
	}
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatObjectExpanded(fields []objField, m *elementMetrics, depth int) {
	b.format.buf = append(b.format.buf, '{')
	empty := true
	first := true
	for i, f := range fields {
		empty = false
		if !first {
			b.format.comma()
		}
		first = false
		b.format.printNewline()
		b.format.printIndents(depth + 1)
		b.format.buf = appendJSONString(b.format.buf, f.key)
		b.format.buf = append(b.format.buf, ':')
		if b.opts.ColonPadding {
			b.format.printSpace()
		}
		isLast := i+1 == m.childCount
		keyWidth := estimateStringLength(f.key) + 1
		if b.opts.ColonPadding {
			keyWidth++
		}
		b.formatElement(f.val, childMetricsAt(m, i), depth+1, !isLast, keyWidth)
	}
	if !empty {
		b.format.printNewline()
		b.format.printIndents(depth)
	}
	b.format.buf = append(b.format.buf, '}')
}

func (b *fracturedBuilder) commaGoesBeforePadding(t colType) bool {
	switch b.opts.CommaPlacement {
	case CommaBeforePadding:
		return true
	case CommaAfterPadding:
		return false
	default:
		return t != colNumber
	}
}

func (b *fracturedBuilder) formatTableLeafValue(
	e Value,
	vm *elementMetrics,
	width int,
	t colType,
	needsComma bool,
	addCommaSpace bool,
) {
	commaBeforePad := needsComma && b.commaGoesBeforePadding(t)
	commaAfterPad := needsComma && !commaBeforePad
	rightAlign := t == colNumber && b.opts.NumberAlignment == NumberAlignRight
	valueLen := vm.inlineLen
	leftPad := 0
	rightPad := 0
	if rightAlign {
		if width > valueLen {
			leftPad = width - valueLen
		}
		commaBeforePad = needsComma
		commaAfterPad = false
	} else if width > valueLen {
		rightPad = width - valueLen
	}
	for i := 0; i < leftPad; i++ {
		b.format.oneChar(' ')
	}
	b.formatElementInline(e, vm)
	if commaBeforePad {
		b.format.comma()
	}
	for i := 0; i < rightPad; i++ {
		b.format.oneChar(' ')
	}
	if commaAfterPad {
		b.format.comma()
	}
	if needsComma && addCommaSpace && b.opts.CommaPadding {
		b.format.printSpace()
	}
}

func (b *fracturedBuilder) formatTableScalarRow(e Value, rm *elementMetrics, width int, t colType) {
	b.formatTableLeafValue(e, rm, width, t, false, false)
}

func (b *fracturedBuilder) formatTableRowColumns(
	columns []tableColumn,
	found []bool,
	values []Value,
	valueMetrics []*elementMetrics,
	depth int,
) {
	numColumns := len(columns)
	lastPresent := numColumns
	for i := range numColumns {
		if found[i] {
			lastPresent = i
		}
	}
	commaWidth := 1
	if b.opts.CommaPadding {
		commaWidth = 2
	}
	for colIdx := range numColumns {
		column := &columns[colIdx]
		isLastCol := colIdx == numColumns-1
		if found[colIdx] {
			if column.hasKey {
				b.format.buf = appendJSONString(b.format.buf, column.key)
				b.format.buf = append(b.format.buf, ':')
				if b.opts.ColonPadding {
					b.format.printSpace()
				}
			}
			needsComma := !isLastCol && colIdx < lastPresent
			if len(column.children) > 0 {
				subMetrics := valueMetrics[colIdx]
				if column.typ == colObject {
					b.formatTableObjectRow(
						objectFieldsFor(values[colIdx], subMetrics),
						subMetrics,
						column.children,
						depth,
					)
				} else {
					b.formatTableArrayRow(
						arrayValuesFor(values[colIdx], subMetrics),
						subMetrics,
						column.children,
						depth,
					)
				}
				if needsComma {
					b.format.comma()
					if b.opts.CommaPadding {
						b.format.printSpace()
					}
				}
			} else {
				b.formatTableLeafValue(
					values[colIdx],
					metricOrEmpty(valueMetrics[colIdx]),
					column.width,
					column.typ,
					needsComma,
					true,
				)
			}
			if !isLastCol && !needsComma {
				for i := 0; i < commaWidth; i++ {
					b.format.oneChar(' ')
				}
			}
		} else {
			slotWidth := column.width
			if column.hasKey {
				slotWidth += column.keyWidth
				if b.opts.ColonPadding {
					slotWidth += 2
				} else {
					slotWidth++
				}
			}
			for i := 0; i < slotWidth; i++ {
				b.format.oneChar(' ')
			}
			if !isLastCol {
				for i := 0; i < commaWidth; i++ {
					b.format.oneChar(' ')
				}
			}
		}
	}
}

func (b *fracturedBuilder) formatTableObjectRow(
	fields []objField,
	rowMetrics *elementMetrics,
	columns []tableColumn,
	depth int,
) {
	numColumns := len(columns)
	found, values, valueMetrics := b.pushTableRowScratch(numColumns)
	defer b.popTableRowScratch()
	for colIdx := range numColumns {
		for fi, f := range fields {
			if f.key == columns[colIdx].key {
				found[colIdx] = true
				values[colIdx] = f.val
				if rowMetrics != nil && fi < len(rowMetrics.children) {
					valueMetrics[colIdx] = &rowMetrics.children[fi]
				}
				break
			}
		}
	}
	nested := tableRowIsNested(columns)
	b.format.buf = append(b.format.buf, '{')
	if nested {
		if b.opts.NestedBracketPadding {
			b.format.printSpace()
		}
	} else if b.opts.SimpleBracketPadding {
		b.format.printSpace()
	}
	b.formatTableRowColumns(columns, found, values, valueMetrics, depth)
	if nested {
		if b.opts.NestedBracketPadding {
			b.format.printSpace()
		}
	} else if b.opts.SimpleBracketPadding {
		b.format.printSpace()
	}
	b.format.buf = append(b.format.buf, '}')
}

func (b *fracturedBuilder) formatTableArrayRow(
	elems []Value,
	rowMetrics *elementMetrics,
	columns []tableColumn,
	depth int,
) {
	numColumns := len(columns)
	found, values, valueMetrics := b.pushTableRowScratch(numColumns)
	defer b.popTableRowScratch()
	for idx, item := range elems {
		if idx >= numColumns {
			break
		}
		found[idx] = true
		values[idx] = item
		if rowMetrics != nil && idx < len(rowMetrics.children) {
			valueMetrics[idx] = &rowMetrics.children[idx]
		}
	}
	nested := tableRowIsNested(columns)
	b.format.buf = append(b.format.buf, '[')
	if nested {
		if b.opts.NestedBracketPadding {
			b.format.printSpace()
		}
	} else if b.opts.SimpleBracketPadding {
		b.format.printSpace()
	}
	b.formatTableRowColumns(columns, found, values, valueMetrics, depth)
	if nested {
		if b.opts.NestedBracketPadding {
			b.format.printSpace()
		}
	} else if b.opts.SimpleBracketPadding {
		b.format.printSpace()
	}
	b.format.buf = append(b.format.buf, ']')
}

func (b *fracturedBuilder) formatTableRow(
	e Value,
	rm *elementMetrics,
	columns []tableColumn,
	depth int,
) {
	if e.Kind() == KindArray {
		b.formatTableArrayRow(arrayValuesFor(e, rm), rm, columns, depth)
	} else if e.Kind() == KindObject {
		b.formatTableObjectRow(objectFieldsFor(e, rm), rm, columns, depth)
	}
}

// AppendFormat appends v formatted with opts to dst and returns the extended
// slice. It allocates temporary analysis metadata and table scratch slices.
// Reusing dst capacity avoids output-buffer growth.
func AppendFormat(dst []byte, v Value, opts Options) []byte {
	b := newFracturedBuilder(opts)
	m := b.analyzer.analyzeElement(v, 0)
	b.format.buf = slices.Grow(dst, m.inlineLen+32)
	b.formatElement(v, &m, 0, false, 0)
	return b.format.buf
}

// Format returns v formatted with opts as a newly allocated string. It
// allocates temporary analysis metadata and formatting buffers. Use
// AppendFormat to reuse an output buffer.
func Format(v Value, opts Options) string {
	return string(AppendFormat(nil, v, opts))
}

func appendJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	if len(s) == 0 {
		return append(dst, '"')
	}
	src := unsafe.Slice(unsafe.StringData(s), len(s))
	for len(src) > 0 {
		if cap(dst)-len(dst) < len(src)+6 {
			dst = slices.Grow(dst, len(src)+6)
		}
		start := len(dst)
		dst = dst[:start+len(src)]
		k := sjstrings.EscapePlainRun(src, dst[start:])
		dst = dst[:start+k]
		src = src[k:]
		if len(src) == 0 {
			break
		}
		switch c := src[0]; c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			const hexDigits = "0123456789abcdef"
			dst = append(dst, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&15])
		}
		src = src[1:]
	}
	return append(dst, '"')
}
