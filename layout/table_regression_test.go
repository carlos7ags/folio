// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestTablePercentHintsSumToFullWidth checks that cell widths in percent
// that add up to 100% give each column its share of the table, even when
// the shares do not sum to the available width exactly in floating point.
func TestTablePercentHintsSumToFullWidth(t *testing.T) {
	shares := []float64{24, 9, 7, 12, 6, 11, 11, 11, 9}
	for _, avail := range []float64{468, 523.28, 500, 612} {
		tbl := NewTable()
		tbl.SetAutoColumnWidths()
		tbl.SetMinWidthUnit(Pct(100))
		for range 2 {
			r := tbl.AddRow()
			for _, s := range shares {
				r.AddCellElement(NewParagraph("x", font.Helvetica, 7)).SetWidthHintUnit(Pct(s))
			}
		}
		widths := tbl.resolveColWidths(avail)
		for i, s := range shares {
			if want := s / 100 * avail; math.Abs(widths[i]-want) > 1e-6 {
				t.Errorf("avail %v: column %d width = %v, want %v", avail, i, widths[i], want)
			}
		}
	}
}

// TestCapColumnsToFitRoundingSlack checks that minimums which exceed the
// total only by rounding, or not at all, are kept rather than collapsed.
func TestCapColumnsToFitRoundingSlack(t *testing.T) {
	colMin := []float64{112.32, 42.12, 32.76, 56.16, 28.08, 51.48, 51.48, 51.48, 42.12}
	widths := make([]float64, len(colMin))
	capColumnsToFit(widths, colMin, sum(colMin)+1e-9)
	for i := range colMin {
		if math.Abs(widths[i]-colMin[i]) > 1e-6 {
			t.Errorf("column %d width = %v, want %v", i, widths[i], colMin[i])
		}
	}
}

// TestTableOverflowHiddenCellBalanced checks that a table cell whose
// content clips (overflow:hidden) restores the graphics state, so the
// clip does not reach the cells drawn after it.
func TestTableOverflowHiddenCellBalanced(t *testing.T) {
	tbl := NewTable()
	tbl.SetAutoColumnWidths()
	for range 3 {
		r := tbl.AddRow()
		cut := NewDiv().SetOverflow("hidden")
		cut.Add(NewParagraph(longToken, font.Helvetica, 10))
		r.AddCellElement(cut)
		r.AddCellElement(NewParagraph("next", font.Helvetica, 10))
	}
	rend := NewRenderer(612, 792, Margins{Top: 72, Right: 72, Bottom: 72, Left: 72})
	rend.Add(tbl)
	rend.Add(NewParagraph("after", font.Helvetica, 10))
	pages := renderBalanced(t, rend)
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
}
