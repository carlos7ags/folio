// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestFlexItemNotShrunkBelowMinContent checks that a shrinking flex item
// keeps its longest word whole and the item with break opportunities
// absorbs the overflow.
func TestFlexItemNotShrunkBelowMinContent(t *testing.T) {
	label := NewParagraph("Total refund (includes rounding)", font.HelveticaBold, 10)
	amount := NewParagraph("$100.00", font.HelveticaBold, 10)
	f := NewFlex().SetJustifyContent(JustifySpaceBetween).Add(label).Add(amount)
	const width = 165.0
	plan := f.PlanLayout(LayoutArea{Width: width, Height: 800})
	if plan.Status != LayoutFull {
		t.Fatalf("status = %v", plan.Status)
	}
	widths := f.resolveGrowShrink(flexLine{items: f.items}, width)
	if want := amount.MinWidth(); widths[1] < want-1e-9 {
		t.Errorf("amount item = %.2f wide, below its min-content %.2f", widths[1], want)
	}
	if widths[0]+widths[1] > width+1e-9 {
		t.Errorf("items %.2f + %.2f overflow %.2f", widths[0], widths[1], width)
	}
	if lines := amount.Layout(widths[1]); len(lines) != 1 {
		t.Errorf("amount wraps to %d lines, want 1", len(lines))
	}
}

// TestFlexNoWrapItemKeepsLine checks that a white-space:nowrap item is not
// shrunk below its single-line width.
func TestFlexNoWrapItemKeepsLine(t *testing.T) {
	label := NewParagraph("Total refund (includes rounding)", font.Helvetica, 10)
	amount := NewParagraph("USD 100.00", font.Helvetica, 10).SetNoWrap(true)
	f := NewFlex().Add(label).Add(amount)
	widths := f.resolveGrowShrink(flexLine{items: f.items}, 150)
	if want := amount.MaxWidth(); widths[1] < want-1e-9 {
		t.Errorf("nowrap item = %.2f wide, want at least %.2f", widths[1], want)
	}
}

// TestEllipsisCutsInsideLongWord checks that text-overflow: ellipsis cuts
// a single word wider than the box at a grapheme boundary.
func TestEllipsisCutsInsideLongWord(t *testing.T) {
	long := strings.Repeat("ABCDEFGHIJ", 18)
	p := NewParagraph(long, font.Helvetica, 12).SetNoWrap(true).SetEllipsis(true)
	const width = 112.5
	lines := p.Layout(width)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	line := lines[0]
	if line.Width > width+1e-9 {
		t.Errorf("line width %.2f exceeds box %.2f", line.Width, width)
	}
	text := ""
	for _, w := range line.Words {
		text += w.Text
	}
	if !strings.HasSuffix(text, "...") || !strings.HasPrefix(long, strings.TrimSuffix(text, "...")) || len(text) < 10 {
		t.Errorf("text = %q, want a prefix of the word followed by ...", text)
	}
	// The cut keeps a combining sequence whole.
	p = NewParagraph(strings.Repeat("e\u0301", 60), font.Helvetica, 12).SetNoWrap(true).SetEllipsis(true)
	for _, w := range p.Layout(50)[0].Words {
		if strings.HasPrefix(strings.TrimSuffix(w.Text, "..."), "\u0301") {
			t.Errorf("cut split a grapheme cluster: %q", w.Text)
		}
	}
}

// TestZeroWidthSpaceBreaksWithoutSpace checks that U+200B is a line break
// opportunity that adds no width and is not drawn.
func TestZeroWidthSpaceBreaksWithoutSpace(t *testing.T) {
	p := NewParagraph("AAAA\u200BBBBB", font.Helvetica, 12)
	one := p.Layout(500)
	if len(one) != 1 || len(one[0].Words) != 2 {
		t.Fatalf("wide: %d lines, want 1 line of 2 words", len(one))
	}
	if got, want := one[0].Width, font.Helvetica.MeasureString("AAAABBBB", 12); got != want {
		t.Errorf("line width %v, want %v (no space)", got, want)
	}
	for _, w := range one[0].Words {
		if strings.ContainsRune(w.Text, '\u200B') {
			t.Errorf("word %q keeps the zero width space", w.Text)
		}
	}
	narrow := p.Layout(font.Helvetica.MeasureString("AAAA", 12) + 1)
	if len(narrow) != 2 || narrow[0].Words[0].Text != "AAAA" || narrow[1].Words[0].Text != "BBBB" {
		t.Errorf("narrow: got %d lines, want AAAA / BBBB", len(narrow))
	}
	if got, want := p.MinWidth(), font.Helvetica.MeasureString("AAAA", 12); got != want {
		t.Errorf("MinWidth = %v, want %v", got, want)
	}
}

// TestZeroHeightDivKeepsContentOnPage checks that a box with height: 0
// holding text lets its content overflow it instead of carrying the box,
// and the content after it, to the next page.
func TestZeroHeightDivKeepsContentOnPage(t *testing.T) {
	d := NewDiv().SetHeightUnit(Pt(0))
	d.Add(NewParagraph("hidden text", font.Helvetica, 0.1))
	plan := d.PlanLayout(LayoutArea{Width: 400, Height: 600, AtFragmentTop: true})
	if plan.Status != LayoutFull {
		t.Fatalf("status = %v, want LayoutFull", plan.Status)
	}
	if plan.Consumed != 0 {
		t.Errorf("consumed %v, want 0", plan.Consumed)
	}
}

// TestSplitTextByFont checks font selection per grapheme cluster.
func TestSplitTextByFont(t *testing.T) {
	face, err := font.LoadFont("../font/testdata/synthetic_cjk.ttf")
	if err != nil {
		t.Fatal(err)
	}
	cjk := font.NewEmbeddedFont(face)
	fb := font.NewFallback(cjk)
	type run struct {
		text string
		emb  bool
	}
	tests := []struct {
		name string
		in   string
		want []run
	}{
		{"decomposed accent stays standard", "Jose\u0301 Pen\u0303a", []run{{"José Peña", false}}},
		{"ignorable does not switch", "A\u200BB\uFEFFC", []run{{"A\u200BB\uFEFFC", false}}},
		{"ignorable joins fallback run", "中\u200B华", []run{{"中\u200B华", true}}},
		{"mixed", "a中b", []run{{"a", false}, {"中", true}, {"b", false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SplitTextByFont(tt.in, font.Helvetica, fb)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d runs %+v, want %d", len(got), got, len(tt.want))
			}
			for i, r := range got {
				if r.Text != tt.want[i].text || (r.Embedded != nil) != tt.want[i].emb {
					t.Errorf("run %d = %q (embedded %v), want %q (embedded %v)", i, r.Text, r.Embedded != nil, tt.want[i].text, tt.want[i].emb)
				}
				if r.Embedded == nil && r.Font != font.Helvetica {
					t.Errorf("run %d has no font", i)
				}
			}
		})
	}
	if got := SplitTextByFont("中", font.Helvetica, nil); len(got) != 1 || got[0].Font != font.Helvetica {
		t.Errorf("nil fallback: got %+v, want one Helvetica run", got)
	}
}
