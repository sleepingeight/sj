package ondemand

// UnescapedKey returns the decoded key string.
func (f Field) UnescapedKey() (string, error) {
	if key := f.Key; len(key) >= 2 {
		body := key[1 : len(key)-1]
		if !containsBackslash(body) {
			return copyString(body), nil
		}
	}
	return f.Val.decodeStringToken(f.keyPos())
}

// UnescapedKeyBytes returns the decoded key bytes without copying. The result
// borrows the document input or a per-document decode buffer.
func (f Field) UnescapedKeyBytes() ([]byte, error) {
	if key := f.Key; len(key) >= 2 {
		body := key[1 : len(key)-1]
		if len(body) == 0 || !containsBackslash(body) {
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
