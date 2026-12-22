//go:build !arm64 && !amd64

package dom

func (*Parser) tryArchTape(_ []byte, _ int, _ []uint32) (Element, bool, error) {
	return Element{}, false, nil
}
