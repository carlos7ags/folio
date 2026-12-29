// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestFlexWrapKeepsFullWidthRowOnOneLine pins that items whose widths and
// margins add up to the whole row share a line at any container width: two
// 48% columns with a 2% margin each sum to 100% only up to rounding.
func TestFlexWrapKeepsFullWidthRowOnOneLine(t *testing.T) {
	lineCount := func(width, margin float64) int {
		f := NewFlex().SetWrap(FlexWrapOn)
		for i := range 2 {
			item := NewFlexItem(NewParagraph("x", font.Helvetica, 10)).SetBasis(width * 48 / 100)
			if i == 0 {
				item.SetMargins(0, margin, 0, 0)
			} else {
				item.SetMargins(0, 0, 0, margin)
			}
			f.AddItem(item)
		}
		basis := []float64{width * 48 / 100, width * 48 / 100}
		return len(f.partitionRowLines(basis, width))
	}
	for w := 100.0; w < 800; w += 0.1 {
		if got := lineCount(w, w*2/100); got != 1 {
			t.Fatalf("container %.17g: items filling the row took %d lines, want 1", w, got)
		}
		// A real overflow still wraps.
		if got := lineCount(w, w*2/100+0.01); got != 2 {
			t.Fatalf("container %.17g: overflowing items took %d lines, want 2", w, got)
		}
	}
}
