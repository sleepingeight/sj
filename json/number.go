package json

import stdjson "encoding/json"

// Number is a JSON number literal. It is an alias of encoding/json.Number,
// so values, type switches, and interfaces written against the standard
// library type work with this package without conversion. The encoder writes
// a Number as a raw JSON number, and an empty Number writes 0. The decoder
// accepts a JSON number or a JSON string that holds a valid number, as
// encoding/json does for its v1 semantics.
type Number = stdjson.Number
