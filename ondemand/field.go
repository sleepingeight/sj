package ondemand

// UnescapedKey returns the decoded key as an owned string that remains valid
// after the input or document is reused.
func (f Field) UnescapedKey() (string, error) {
	if f.Val.it != nil {
		if code := f.Val.it.err; code != 0 {
			return "", errAt(code, f.Val.it.errOff)
		}
	}
	if key := f.Key; len(key) >= 2 {
		body := key[1 : len(key)-1]
		if (f.Val.it != nil && f.Val.it.noBackslash) || !containsBackslash(body) {
			return f.Val.it.copyString(body), nil
		}
	}
	return f.Val.decodeStringToken(f.keyPos())
}

// UnescapedKeyBytes returns the decoded key bytes without copying. The result
// borrows the document input or a per-document decode buffer and stays valid
// until the document or parser is reused or a later decode grows that buffer.
func (f Field) UnescapedKeyBytes() ([]byte, error) {
	if f.Val.it != nil {
		if code := f.Val.it.err; code != 0 {
			return nil, errAt(code, f.Val.it.errOff)
		}
	}
	if key := f.Key; len(key) >= 2 {
		body := key[1 : len(key)-1]
		if len(body) == 0 || (f.Val.it != nil && f.Val.it.noBackslash) || !containsBackslash(body) {
			return body, nil
		}
	}
	return f.Val.decodeStringTokenBytes(f.keyPos())
}

func (f Field) keyPos() int {
	// Object.Next places the value three index entries after its key token:
	// key opening quote, closing quote, colon, then the value.
	return f.Val.start - 3
}
