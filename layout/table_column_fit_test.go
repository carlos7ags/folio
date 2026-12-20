// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

var longToken = strings.Repeat("ABCDEFGHIJ", 18)

// longTokenTable is a three-column auto-width table whose first body cell
// holds one word far wider than any page.
func longTokenTable(wordBreak string) *Table {
	tbl := NewTable()
	tbl.SetAutoColumnWidths()
	h := tbl.AddHeaderRow()
	for _, s := range []string{"Description", "Qty", "Amount"} {
		h.AddCellElement(NewParagraph(s, font.HelveticaBold, 12))
	}
	r := tbl.AddRow()
	long := NewParagraph(longToken, font.Helvetica, 12)
	if wordBreak != "" {
		long.SetWordBreak(wordBreak)
	}
	r.AddCellElement(long)
	r.AddCellElement(NewParagraph("2", font.Helvetica, 12))
	r.AddCellElement(NewParagraph("$1,234.00", font.Helvetica, 12))
	return tbl
}

func sum(ws []float64) float64 {
	total := 0.0
	for _, w := range ws {
		total += w
	}
	return total
}

// TestParagraphMinWidthHonorsBreakAnywhere checks that a paragraph whose
// words may break anywhere reports its widest grapheme cluster as its
// minimum width, not its longest word.
func TestParagraphMinWidthHonorsBreakAnywhere(t *testing.T) {
	widest := font.Helvetica.MeasureString("W", 12)
	for _, wb := range []string{"break-all", "break-word"} {
		p := NewParagraph("WWW "+longToken, font.Helvetica, 12).SetWordBreak(wb)
		if got := p.MinWidth(); math.Abs(got-widest) > 1e-9 {
			t.Errorf("%s: MinWidth = %v, want %v (one W)", wb, got, widest)
		}
	}
	p := NewParagraph(longToken, font.Helvetica, 12)
	if got, want := p.MinWidth(), font.Helvetica.MeasureString(longToken, 12); got != want {
		t.Errorf("normal: MinWidth = %v, want %v (longest word)", got, want)
	}
}

// TestTableLongTokenFitsWidth checks that a column whose content has a
// word wider than the page does not push the table past its width, with
// or without word-break, and that the other columns keep their minimum.
func TestTableLongTokenFitsWidth(t *testing.T) {
	const avail = 468.0
	for _, wb := range []string{"", "break-all", "break-word"} {
		t.Run("word-break="+wb, func(t *testing.T) {
			tbl := longTokenTable(wb)
			widths := tbl.resolveColWidths(avail)
			if total := sum(widths); total > avail+0.01 {
				t.Fatalf("columns sum to %.1f, wider than %.1f: %v", total, avail, widths)
			}
			amountMin := font.Helvetica.MeasureString("$1,234.00", 12) + 8
			if widths[2] < amountMin-0.01 {
				t.Errorf("Amount column %.1f narrower than its content %.1f", widths[2], amountMin)
			}
			plan := tbl.PlanLayout(LayoutArea{Width: avail, Height: 700})
			if plan.Status != LayoutFull {
				t.Fatalf("status = %v, want LayoutFull", plan.Status)
			}
		})
	}
}

// TestCapColumnsToFit checks that only the widest minimums shrink.
func TestCapColumnsToFit(t *testing.T) {
	widths := make([]float64, 3)
	capColumnsToFit(widths, []float64{1000, 30, 60}, 400)
	want := []float64{310, 30, 60}
	for i := range want {
		if math.Abs(widths[i]-want[i]) > 1e-9 {
			t.Fatalf("widths = %v, want %v", widths, want)
		}
	}
	capColumnsToFit(widths, []float64{300, 300, 300}, 300)
	for _, w := range widths {
		if math.Abs(w-100) > 1e-9 {
			t.Fatalf("widths = %v, want 100 each", widths)
		}
	}
}

// TestTableHeaderWidthSetsColumn checks that a width on a header cell
// sets its column's width even when another cell of the column has
// wider content that can wrap.
func TestTableHeaderWidthSetsColumn(t *testing.T) {
	tbl := NewTable()
	tbl.SetAutoColumnWidths()
	h := tbl.AddHeaderRow()
	h.AddCellElement(NewParagraph("Description", font.HelveticaBold, 10)).SetWidthHintUnit(Pct(25))
	h.AddCellElement(NewParagraph("Notes", font.HelveticaBold, 10))
	r := tbl.AddRow()
	r.AddCellElement(NewParagraph(strings.Repeat("several short words ", 20), font.Helvetica, 10))
	r.AddCellElement(NewParagraph("ok", font.Helvetica, 10))
	widths := tbl.resolveColWidths(400)
	if math.Abs(widths[0]-100) > 0.01 {
		t.Errorf("first column = %.2f, want 100 (25%% of 400)", widths[0])
	}
}

// countingElement counts the PlanLayout calls made on its element.
type countingElement struct {
	Element
	calls *int
}

func (c countingElement) PlanLayout(area LayoutArea) LayoutPlan {
	*c.calls++
	return c.Element.PlanLayout(area)
}

// planAllPages lays e out page by page until it is complete and returns
// the number of pages.
func planAllPages(t *testing.T, e Element, area LayoutArea) int {
	t.Helper()
	pages := 0
	for e != nil {
		pages++
		if pages > 100000 {
			t.Fatal("pagination did not terminate")
		}
		plan := e.PlanLayout(area)
		if plan.Status == LayoutFull {
			return pages
		}
		e = plan.Overflow
	}
	return pages
}

// TestTableLongPaginationMeasuresRowsOnce checks that paginating a long
// table measures each cell's content a bounded number of times, however
// many pages come before it: a continuation table re-measuring every
// remaining row on every page makes a long table quadratic in its rows.
func TestTableLongPaginationMeasuresRowsOnce(t *testing.T) {
	for _, rows := range []int{500, 2000} {
		calls := 0
		tbl := NewTable()
		tbl.SetAutoColumnWidths()
		h := tbl.AddHeaderRow()
		h.AddCellElement(NewParagraph("A", font.HelveticaBold, 10))
		h.AddCellElement(NewParagraph("B", font.HelveticaBold, 10))
		for i := range rows {
			r := tbl.AddRow()
			r.AddCellElement(countingElement{NewParagraph(fmt.Sprintf("row %d", i), font.Helvetica, 10), &calls})
			r.AddCellElement(countingElement{NewParagraph("x", font.Helvetica, 10), &calls})
		}
		pages := planAllPages(t, tbl, LayoutArea{Width: 468, Height: 648})
		if pages < rows/60 {
			t.Fatalf("%d rows: %d pages, expected the table to paginate", rows, pages)
		}
		if perCell := float64(calls) / float64(2*rows); perCell > 3 {
			t.Errorf("%d rows: %d PlanLayout calls on cell content, %.1f per cell; want at most 3", rows, calls, perCell)
		}
	}
}

// TestTableGridBuildStopsAtArea checks that a layout pass builds only the
// rows that can reach the area, plus the footer.
func TestTableGridBuildStopsAtArea(t *testing.T) {
	tbl := NewTable()
	tbl.SetAutoColumnWidths()
	tbl.AddHeaderRow().AddCell("H", font.Helvetica, 10)
	for i := range 1000 {
		tbl.AddRow().AddCell(fmt.Sprintf("row %d", i), font.Helvetica, 10)
	}
	tbl.AddFooterRow().AddCell("F", font.Helvetica, 10)
	grid, truncated := tbl.buildGridUpTo(tbl.resolveColWidths(400), 200)
	if !truncated || len(grid) > 30 {
		t.Fatalf("built %d rows (truncated %v), want a page's worth", len(grid), truncated)
	}
	if !grid[0].isHeader || !grid[len(grid)-1].isFooter {
		t.Error("truncated grid must keep the header first and the footer last")
	}
	full, truncated := tbl.buildGridUpTo(tbl.resolveColWidths(400), math.Inf(1))
	if truncated || len(full) != 1002 {
		t.Errorf("unbounded build: %d rows (truncated %v), want 1002", len(full), truncated)
	}
}

func BenchmarkTableLongPagination(b *testing.B) {
	for _, rows := range []int{2000, 8000} {
		b.Run(fmt.Sprint(rows), func(b *testing.B) {
			for b.Loop() {
				tbl := NewTable()
				tbl.SetAutoColumnWidths()
				h := tbl.AddHeaderRow()
				h.AddCellElement(NewParagraph("A", font.HelveticaBold, 10))
				h.AddCellElement(NewParagraph("B", font.HelveticaBold, 10))
				for i := range rows {
					r := tbl.AddRow()
					r.AddCellElement(NewParagraph(fmt.Sprintf("row %d", i), font.Helvetica, 10))
					r.AddCellElement(NewParagraph("x", font.Helvetica, 10))
				}
				var e Element = tbl
				for e != nil {
					plan := e.PlanLayout(LayoutArea{Width: 468, Height: 648})
					e = plan.Overflow
				}
			}
		})
	}
}
