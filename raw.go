package sj

// RawMessage is a raw encoded JSON value. The encode package writes it
// verbatim, and the decode package decodes a JSON value into it verbatim.
// Thus code can marshal a value decoded as RawMessage back without
// conversion.
type RawMessage []byte

// RawString is a raw JSON string token that includes its quotes.
type RawString []byte
