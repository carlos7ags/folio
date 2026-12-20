// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html

import (
	"testing"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
	"golang.org/x/image/font/gofont/goregular"
)

func goRegularFace(t *testing.T) font.Face {
	t.Helper()
	face, err := font.ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func syntheticCJKFace(t *testing.T) font.Face {
	t.Helper()
	face, err := font.LoadFont("../font/testdata/synthetic_cjk.ttf")
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// paragraphRuns converts src and returns the runs of its first paragraph.
func paragraphRuns(t *testing.T, src string, opts *Options) []layout.TextRun {
	t.Helper()
	elems, err := Convert(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(elems) == 0 {
		t.Fatal("no elements")
	}
	p, ok := elems[0].(*layout.Paragraph)
	if !ok {
		t.Fatalf("got %T, want *layout.Paragraph", elems[0])
	}
	return p.Runs()
}

// TestNoSystemFontsLeavesStandardFont checks that with NoSystemFonts and
// no configured fallback, text outside WinAnsi stays in the standard font
// on every host.
func TestNoSystemFontsLeavesStandardFont(t *testing.T) {
	for _, r := range paragraphRuns(t, `<p>50 μg Москва</p>`, &Options{NoSystemFonts: true}) {
		if r.Embedded != nil {
			t.Errorf("run %q uses an embedded font; want none with NoSystemFonts", r.Text)
		}
	}
}

// TestFallbackFontsChain checks that each character goes to the first
// configured face that has a glyph for it.
func TestFallbackFontsChain(t *testing.T) {
	latin, cjk := goRegularFace(t), syntheticCJKFace(t)
	runs := paragraphRuns(t, `<p>a μ 中 b</p>`, &Options{FallbackFonts: []font.Face{latin, cjk}, NoSystemFonts: true})
	faceOf := map[string]font.Face{}
	for _, r := range runs {
		if r.Embedded != nil {
			faceOf[r.Text] = r.Embedded.Face()
		}
	}
	if faceOf["μ"] != latin {
		t.Errorf("μ not set in the first fallback face: runs %+v", runs)
	}
	if faceOf["中"] != cjk {
		t.Errorf("中 not set in the second fallback face: runs %+v", runs)
	}
}

// TestFallbackFontsBeforePath checks that FallbackFonts is used ahead of
// FallbackFontPath and the system search.
func TestFallbackFontsBeforePath(t *testing.T) {
	latin := goRegularFace(t)
	runs := paragraphRuns(t, `<p>μ</p>`, &Options{FallbackFonts: []font.Face{latin}, FallbackFontPath: "/nonexistent/font.ttf"})
	if len(runs) != 1 || runs[0].Embedded == nil || runs[0].Embedded.Face() != latin {
		t.Errorf("runs = %+v, want one run in the configured face", runs)
	}
}

// TestDecomposedAccentStaysStandard checks that a letter followed by a
// combining mark is composed before fonts are chosen, so it stays in the
// standard font instead of sending the mark alone to the fallback font.
func TestDecomposedAccentStaysStandard(t *testing.T) {
	opts := &Options{FallbackFonts: []font.Face{goRegularFace(t)}}
	runs := paragraphRuns(t, "<p>Jose\u0301 Pen\u0303a</p>", opts)
	if len(runs) != 1 || runs[0].Embedded != nil || runs[0].Text != "José Peña" {
		t.Errorf("runs = %+v, want one standard-font run %q", runs, "José Peña")
	}
}

// TestDefaultIgnorableDoesNotSwitchFont checks that zero-width and other
// default-ignorable characters do not send text to the fallback font.
func TestDefaultIgnorableDoesNotSwitchFont(t *testing.T) {
	opts := &Options{FallbackFonts: []font.Face{goRegularFace(t)}}
	runs := paragraphRuns(t, "<p>A\u200bB\ufeffC\u2060D</p>", opts)
	if len(runs) != 1 || runs[0].Embedded != nil {
		t.Errorf("runs = %+v, want one standard-font run", runs)
	}
}

// TestMarginBoxGetsFallbackFont checks that a margin box drawn with a
// standard font carries the fallback fonts when its content needs them.
func TestMarginBoxGetsFallbackFont(t *testing.T) {
	opts := &Options{FallbackFonts: []font.Face{goRegularFace(t)}}
	res, err := ConvertFull(`<style>@page { @bottom-left { content: "Foot μ Москва" } @bottom-right { content: "Page " counter(page) } }</style><p>x</p>`, opts)
	if err != nil {
		t.Fatal(err)
	}
	if fb := res.MarginBoxes["bottom-left"].Fallback; fb == nil {
		t.Error("bottom-left: Fallback is nil, want the configured fallback")
	}
	if fb := res.MarginBoxes["bottom-right"].Fallback; fb != nil {
		t.Error("bottom-right: Fallback set for WinAnsi-only content")
	}
}
