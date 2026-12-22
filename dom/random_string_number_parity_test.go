package dom_test

import (
	"strconv"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/random_string_number_tests.cpp: generate random
// JSON numbers and check that every successful parse equals strtod (here
// strconv.ParseFloat). The C++ engine seed is kept. The distribution mapping
// follows libstdc++; another C++ standard library produces a different
// stream from the same engine, so the exact strings are not part of the
// assertion.

type randomNumberEngine struct {
	gen *mt19937
}

func (r *randomNumberEngine) nextBool() bool {
	return r.gen.UniformInt(0, 1) == 1
}

func (r *randomNumberEngine) nextDigit() int {
	return int(r.gen.UniformInt(0, 9))
}

func (r *randomNumberEngine) nextNonzeroDigit() int {
	return int(r.gen.UniformInt(1, 9))
}

func (r *randomNumberEngine) nextDigitCount() int {
	return int(r.gen.UniformInt(1, 40))
}

func (r *randomNumberEngine) nextExpCount() int {
	return int(r.gen.UniformInt(1, 3))
}

func (r *randomNumberEngine) build(buffer []byte) int {
	pos := 0
	if r.nextBool() {
		buffer[pos] = '-'
		pos++
	}
	numberOfDigits := r.nextDigitCount()
	locationOfDecimalSeparator := int(r.gen.UniformInt(1, int64(numberOfDigits)))
	for i := range numberOfDigits {
		if i == locationOfDecimalSeparator {
			buffer[pos] = '.'
			pos++
		}
		if i == 0 && locationOfDecimalSeparator != 1 {
			buffer[pos] = byte(r.nextNonzeroDigit() + '0')
		} else {
			buffer[pos] = byte(r.nextDigit() + '0')
		}
		pos++
	}
	if r.nextBool() {
		if r.nextBool() {
			buffer[pos] = 'e'
		} else {
			buffer[pos] = 'E'
		}
		pos++
		if r.nextBool() {
			buffer[pos] = '-'
			pos++
		} else if r.nextBool() {
			buffer[pos] = '+'
			pos++
		}
		numberOfDigits = r.nextExpCount()
		i := 0
		if numberOfDigits > 0 {
			buffer[pos] = byte(r.nextNonzeroDigit() + '0')
			pos++
			i++
		}
		for ; i < numberOfDigits; i++ {
			buffer[pos] = byte(r.nextDigit() + '0')
			pos++
		}
	}
	return pos
}

func TestDOMRandomStringNumbersParity(t *testing.T) {
	const volume = 1000000
	buffer := make([]byte, 1024)
	var p dom.Parser
	rand := &randomNumberEngine{gen: newMT19937(1234344)}
	for i := range volume {
		length := rand.build(buffer)
		el, err := p.Parse(buffer[:length])
		if err != nil {
			continue
		}
		result, err := el.Float64()
		if err != nil {
			continue
		}
		expected, err := strconv.ParseFloat(string(buffer[:length]), 64)
		if err != nil {
			t.Fatalf("iteration %d: parser accepted %q but strtod rejects it (parsed %v)",
				i, buffer[:length], result)
		}
		if expected != result {
			t.Fatalf("iteration %d: parsed %v from %q, strtod gives %v",
				i, result, buffer[:length], expected)
		}
	}
}
