//go:build !arm64 && !amd64

package dom

func (p *Parser) tryArchTape(_ []byte, _ int, _ []uint32) (Element, bool, error) {
	_ = &p.asmSess
	return Element{}, false, nil
}

func (p *Parser) tryArchTapeView(
	_ []byte,
	_ int,
	_ []uint32,
	_ uint32,
) (Element, bool, error) {
	_ = &p.asmSess
	return Element{}, false, nil
}
