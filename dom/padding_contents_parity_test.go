package dom_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/dom/padding_contents_tests.cpp: bytes in the padding
// must never change the result of a parse.

const paddingMaxLen = 300

var paddingFills = []string{
	"\"", "\\", "{", "]", ",", "1", "a", "\x00",
	"\xff", "\xc3", "\xe2\x82", "\"\\", "\"{\"",
}

func paddingText(fill string, n int) string {
	if len(fill) == 0 {
		return ""
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = fill[i%len(fill)]
	}
	return string(out)
}

func domResult(t *testing.T, p *dom.Parser, input []byte) (string, sj.Code) {
	t.Helper()
	el, err := p.Parse(input)
	if err != nil {
		return "", sj.CodeOf(err)
	}
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(out), 0
}

func ondemandResult(t *testing.T, p *ondemand.Parser, view sj.PaddedView) (string, sj.Code) {
	t.Helper()
	doc, err := p.IterateView(view)
	if err != nil {
		return "", sj.CodeOf(err)
	}
	raw, err := doc.RawJSON()
	if err != nil {
		return "", sj.CodeOf(err)
	}
	return string(raw), 0
}

func checkPaddingContents(t *testing.T, json string) {
	t.Helper()
	var domParser dom.Parser
	var odParser ondemand.Parser

	wantDOM, wantDOMCode := domResult(t, &domParser, []byte(json))
	wantOD, wantODCode := ondemandResult(t, &odParser, sj.NewPaddedViewString(json))

	// parse_unpadded() never reads past len.
	{
		exact := []byte(json)
		el, err := domParser.ParseUnpadded(exact)
		gotCode := sj.CodeOf(err)
		got := ""
		if err == nil {
			out, mErr := el.MarshalJSON()
			if mErr != nil {
				t.Fatalf("unpadded MarshalJSON: %v", mErr)
			}
			got = string(out)
		}
		if gotCode != wantDOMCode || got != wantDOM {
			t.Fatalf(
				"ParseUnpadded(%q) = %q/%v, want %q/%v",
				json,
				got,
				gotCode,
				wantDOM,
				wantDOMCode,
			)
		}
	}

	for _, fill := range paddingFills {
		buf := make([]byte, len(json)+sj.Padding)
		copy(buf, json)
		copy(buf[len(json):], paddingText(fill, sj.Padding))
		view := sj.NewPaddedView(buf[:len(json)], len(buf))

		gotDOM, gotDOMCode := func() (string, sj.Code) {
			el, err := domParser.ParseView(view)
			if err != nil {
				return "", sj.CodeOf(err)
			}
			out, err := el.MarshalJSON()
			if err != nil {
				t.Fatalf("MarshalJSON: %v", err)
			}
			return string(out), 0
		}()
		if gotDOMCode != wantDOMCode || gotDOM != wantDOM {
			t.Fatalf("DOM padding %q changed %q: %q/%v, want %q/%v",
				fill, json, gotDOM, gotDOMCode, wantDOM, wantDOMCode)
		}

		gotOD, gotODCode := ondemandResult(t, &odParser, view)
		if gotODCode != wantODCode || gotOD != wantOD {
			t.Fatalf("On-Demand padding %q changed %q: %q/%v, want %q/%v",
				fill, json, gotOD, gotODCode, wantOD, wantODCode)
		}
	}
}

func TestDOMPaddingContentsValidDocumentsParity(t *testing.T) {
	for length := 1; length <= paddingMaxLen; length++ {
		checkPaddingContents(t, strings.Repeat("7", length))
		if length >= 2 {
			checkPaddingContents(t, `"`+strings.Repeat("a", length-2)+`"`)
			checkPaddingContents(t, "["+strings.Repeat(" ", length-2)+"]")
		}
		if length >= 4 {
			checkPaddingContents(t, `["`+strings.Repeat("a", length-4)+`"]`)
			checkPaddingContents(t, "null"+strings.Repeat(" ", length-4))
		}
		if length >= 8 {
			checkPaddingContents(t, `{"k":"`+strings.Repeat("a", length-8)+`"}`)
		}
		if length >= 6 {
			checkPaddingContents(t, "["+strings.Repeat(" ", length-6)+"true]")
		}
	}
}

func TestDOMPaddingContentsInvalidDocumentsParity(t *testing.T) {
	for length := 1; length <= paddingMaxLen; length++ {
		checkPaddingContents(t, `"`+strings.Repeat("a", length-1))
		if length >= 2 {
			checkPaddingContents(t, `"`+strings.Repeat("a", length-2)+`\`)
			checkPaddingContents(t, "["+strings.Repeat(" ", length-2)+",")
			checkPaddingContents(t, `"`+strings.Repeat("a", length-2)+"\xc3")
			checkPaddingContents(t, "\"\xff"+strings.Repeat("a", length-2))
		}
		if length >= 3 {
			checkPaddingContents(t, `"`+strings.Repeat("a", length-3)+"\xe2\x82")
		}
		checkPaddingContents(t, strings.Repeat("{", length))
	}
}

func checkTrailingWhitespace(t *testing.T, json string, space byte) {
	t.Helper()
	var domParser dom.Parser
	var odParser ondemand.Parser

	wantDOM, wantDOMCode := domResult(t, &domParser, []byte(json))
	wantOD, wantODCode := ondemandResult(t, &odParser, sj.NewPaddedViewString(json))

	buf := make([]byte, len(json)+sj.Padding)
	copy(buf, json)
	for i := len(json); i < len(buf); i++ {
		buf[i] = space
	}
	view := sj.NewPaddedView(buf, len(buf))
	if !view.HasSufficientPadding() {
		t.Fatal("view does not have sufficient padding")
	}
	trimmed := view
	if !trimmed.UseTrailingWhitespaceAsPadding() {
		t.Fatal("trailing whitespace was not taken as padding")
	}
	if trimmed.Len() != len(json) || trimmed.Padding() != sj.Padding {
		t.Fatalf("trimmed len/padding = %d/%d", trimmed.Len(), trimmed.Padding())
	}

	// Parsing the full buffer (document plus whitespace) must agree.
	if got, code := ondemandResult(t, &odParser, view); code != wantODCode || got != wantOD {
		t.Fatalf("On-Demand trailing whitespace changed %q: %q/%v, want %q/%v",
			json, got, code, wantOD, wantODCode)
	}
	el, err := domParser.ParseView(view)
	gotCode := sj.CodeOf(err)
	got := ""
	if err == nil {
		out, mErr := el.MarshalJSON()
		if mErr != nil {
			t.Fatalf("MarshalJSON: %v", mErr)
		}
		got = string(out)
	}
	if gotCode != wantDOMCode || got != wantDOM {
		t.Fatalf("DOM trailing whitespace changed %q: %q/%v, want %q/%v",
			json, got, gotCode, wantDOM, wantDOMCode)
	}

	// pad() builds a view over the same bytes when it can reuse the space.
	padded := sj.PadBytes(append([]byte(json), paddingText(string(space), sj.Padding)...))
	if got, code := ondemandResult(t, &odParser, padded); code != wantODCode || got != wantOD {
		t.Fatalf("On-Demand PadBytes changed %q: %q/%v, want %q/%v",
			json, got, code, wantOD, wantODCode)
	}

	// Streams hold a single document and must agree too.
	odStream := odParser.IterateMany(view.PaddedBytes())
	odCount := 0
	var odGot string
	var odCode sj.Code
	for {
		doc, err := odStream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			odCode = sj.CodeOf(err)
			break
		}
		raw, err := doc.RawJSON()
		if err != nil {
			odCode = sj.CodeOf(err)
			break
		}
		odGot = string(raw)
		odCount++
	}
	// A document error is reported by Next in Go, so it may not produce a
	// document; C++ counts the failed document.
	if odCode != wantODCode || (wantODCode == 0 && (odCount != 1 || odGot != wantOD)) {
		t.Fatalf("On-Demand stream over whitespace changed %q: %q/%v (%d docs), want %q/%v",
			json, odGot, odCode, odCount, wantOD, wantODCode)
	}

	domStream := domParser.ParseMany(view.PaddedBytes())
	domCount := 0
	var domGot string
	var domCode sj.Code
	for {
		element, err := domStream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			domCode = sj.CodeOf(err)
			break
		}
		out, err := element.MarshalJSON()
		if err != nil {
			domCode = sj.CodeOf(err)
			break
		}
		domGot = string(out)
		domCount++
	}
	if domCode != wantDOMCode || (wantDOMCode == 0 && (domCount != 1 || domGot != wantDOM)) {
		t.Fatalf("DOM stream over whitespace changed %q: %q/%v (%d docs), want %q/%v",
			json, domGot, domCode, domCount, wantDOM, wantDOMCode)
	}
}

func TestDOMPaddingContentsTrailingWhitespaceParity(t *testing.T) {
	for _, space := range []byte{' ', '\n'} {
		for length := 1; length <= paddingMaxLen; length++ {
			checkTrailingWhitespace(t, strings.Repeat("7", length), space)
			if length >= 2 {
				checkTrailingWhitespace(t, `"`+strings.Repeat("a", length-2)+`"`, space)
				checkTrailingWhitespace(t, "["+strings.Repeat(" ", length-2)+"]", space)
			}
			if length >= 8 {
				checkTrailingWhitespace(t, `{"k":"`+strings.Repeat("a", length-8)+`"}`, space)
			}
			if length >= 4 {
				checkTrailingWhitespace(t, "null"+strings.Repeat(" ", length-4), space)
			}
		}
	}
}
