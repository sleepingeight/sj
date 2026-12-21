package dom

// Len returns the array element count, saturated at 0xFFFFFF.
func (a Array) Len() int { return a.e.Len() }

// At returns the i-th array element.
func (a Array) At(i int) (Element, error) { return a.e.At(i) }
