// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
)

func TestBorderCollapseRemovesDuplicates(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)

	r1 := tbl.AddRow()
	r1.AddCell("A", font.Helvetica, 10)
	r1.AddCell("B", font.Helvetica, 10)

	r2 := tbl.AddRow()
	r2.AddCell("C", font.Helvetica, 10)
	r2.AddCell("D", font.Helvetica, 10)

	// Layout the table.
	lines := tbl.Layout(400)
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 rows, got %d", len(lines))
	}

	// After collapse: first row cells should have no bottom border,
	// and first column cells should have no right border.
	ref0 := lines[0].tableRow
	if ref0 == nil {
		t.Fatal("expected tableRow ref")
	}

	grid := ref0.grid

	// Row 0, Cell 0 (A): should have no right border, no bottom border.
	a := grid[0].cells[0]
	if a.resolved.Right.Width != 0 {
		t.Error("cell A should have no right border after collapse")
	}
	if a.resolved.Bottom.Width != 0 {
		t.Error("cell A should have no bottom border after collapse")
	}
	// The original declared border must survive untouched — resolution
	// must not mutate cell.borders (see resolveBorders).
	if a.cell.borders.Right.Width == 0 {
		t.Error("cell A's original declared border should be unmutated after collapse")
	}

	// Row 0, Cell 1 (B): should have right border (last col), no bottom.
	b := grid[0].cells[1]
	if b.resolved.Right.Width == 0 {
		t.Error("cell B should keep right border (last column)")
	}
	if b.resolved.Bottom.Width != 0 {
		t.Error("cell B should have no bottom border after collapse")
	}

	// Row 1, Cell 0 (C): should have no right border, keeps bottom (last row).
	c := grid[1].cells[0]
	if c.resolved.Right.Width != 0 {
		t.Error("cell C should have no right border after collapse")
	}
	if c.resolved.Bottom.Width == 0 {
		t.Error("cell C should keep bottom border (last row)")
	}

	// Row 1, Cell 1 (D): keeps both right and bottom (last col + last row).
	d := grid[1].cells[1]
	if d.resolved.Right.Width == 0 {
		t.Error("cell D should keep right border (last column)")
	}
	if d.resolved.Bottom.Width == 0 {
		t.Error("cell D should keep bottom border (last row)")
	}
}

func TestBorderCollapseDisabledByDefault(t *testing.T) {
	tbl := NewTable()
	r := tbl.AddRow()
	r.AddCell("A", font.Helvetica, 10)
	r.AddCell("B", font.Helvetica, 10)

	lines := tbl.Layout(400)
	ref := lines[0].tableRow
	grid := ref.grid

	// Without collapse, both cells keep all borders.
	a := grid[0].cells[0].cell
	if a.borders.Right.Width == 0 {
		t.Error("without collapse, cell A should keep right border")
	}
}

func TestBorderCollapseRendering(t *testing.T) {
	r := NewRenderer(612, 792, Margins{Top: 72, Right: 72, Bottom: 72, Left: 72})

	tbl := NewTable().SetBorderCollapse(true)
	for range 3 {
		row := tbl.AddRow()
		row.AddCell("Col 1", font.Helvetica, 10)
		row.AddCell("Col 2", font.Helvetica, 10)
		row.AddCell("Col 3", font.Helvetica, 10)
	}
	r.Add(tbl)

	pages := renderBalanced(t, r)
	if len(pages) != 1 {
		t.Fatalf("expected 1 page, got %d", len(pages))
	}
}

// TestResolveEdgeTable directly exercises resolveEdge's CSS2.1 §17.6.2
// priority order: hidden, then width, then style, then source order.
func TestResolveEdgeTable(t *testing.T) {
	solid := func(w float64) Border { return SolidBorder(w, ColorBlack) }
	dashed := func(w float64) Border { return DashedBorder(w, ColorBlack) }
	dotted := func(w float64) Border { return DottedBorder(w, ColorBlack) }
	double := func(w float64) Border { return DoubleBorder(w, ColorBlack) }
	hidden := Border{Style: BorderHidden}
	hiddenWide := Border{Style: BorderHidden, Width: 10} // API-constructed nonzero-width hidden: the rule must hold regardless of width

	nearColor := Border{Width: 1, Style: BorderSolid, Color: Color{R: 1}}
	farColor := Border{Width: 1, Style: BorderSolid, Color: Color{B: 1}}

	tests := []struct {
		name      string
		near, far Border
		want      Border
	}{
		{"wider far wins over narrower near, same style", solid(0.25), solid(3), solid(3)},
		{"wider near wins over narrower far, same style", solid(3), solid(0.25), solid(3)},
		{"equal width: double beats solid", double(1), solid(1), double(1)},
		{"equal width: solid beats dashed", solid(1), dashed(1), solid(1)},
		{"equal width: dashed beats dotted", dashed(1), dotted(1), dashed(1)},
		{"equal width: double beats dashed regardless of side", double(1), dashed(1), double(1)},
		{"hidden near suppresses even a much wider far", hidden, solid(10), Border{}},
		{"hidden far suppresses even a much wider near", solid(10), hidden, Border{}},
		{"hidden with explicit nonzero width still suppresses", hiddenWide, solid(10), Border{}},
		{"both hidden", hidden, hidden, Border{}},
		{"undeclared near loses to any real far border", Border{}, solid(1), solid(1)},
		{"undeclared far loses to any real near border", solid(1), Border{}, solid(1)},
		{"zero-value near not mistaken for a declared solid border", Border{}, Border{}, Border{}},
		{"exact tie (same width, same style): far wins", nearColor, farColor, farColor},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveEdge(tc.near, tc.far)
			if got != tc.want {
				t.Errorf("resolveEdge(%+v, %+v) = %+v, want %+v", tc.near, tc.far, got, tc.want)
			}
		})
	}
}

// TestBorderConflictWiderWins mirrors the reduction's thead/tbody numbers
// on the column axis: a narrower right border loses to a wider left
// border declared on the neighboring cell.
func TestBorderConflictWiderWins(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)
	row := tbl.AddRow()
	left := row.AddCell("L", font.Helvetica, 10)
	left.SetBorders(CellBorders{Right: SolidBorder(0.25, ColorBlack)})
	right := row.AddCell("R", font.Helvetica, 10)
	right.SetBorders(CellBorders{Left: SolidBorder(3, ColorBlack)})

	lines := tbl.Layout(400)
	grid := lines[0].tableRow.grid
	l := grid[0].cells[0]
	r := grid[0].cells[1]

	if l.resolved.Right != (Border{}) {
		t.Errorf("left cell's own resolved.Right should be zero, got %+v", l.resolved.Right)
	}
	if r.resolved.Left != (SolidBorder(3, ColorBlack)) {
		t.Errorf("expected the wider 3pt border to win, got %+v", r.resolved.Left)
	}
}

// TestBorderConflictRowAxis reproduces issue #378's exact reduction: a
// thead cell declares border-bottom: .25pt solid, the tbody cell below it
// declares an explicit border-top: 0pt (folio has no distinct
// representation for a declared-but-zero border, so this is Border{}).
// Per CSS2.1 §17.6.2 the wider, nonzero border must win.
func TestBorderConflictRowAxis(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)
	top := tbl.AddRow()
	topCell := top.AddCell("Top", font.Helvetica, 10)
	topCell.SetBorders(CellBorders{Bottom: SolidBorder(0.25, ColorBlack)})

	bottom := tbl.AddRow()
	bottomCell := bottom.AddCell("Bottom", font.Helvetica, 10)
	bottomCell.SetBorders(CellBorders{})

	lines := tbl.Layout(400)
	grid := lines[0].tableRow.grid
	topGC := grid[0].cells[0]
	bottomGC := grid[1].cells[0]

	if topGC.resolved.Bottom != (Border{}) {
		t.Errorf("top row's own resolved.Bottom should be zero (the winner is recorded once, on the row below), got %+v", topGC.resolved.Bottom)
	}
	if bottomGC.resolved.Top != (SolidBorder(0.25, ColorBlack)) {
		t.Errorf("expected the header's .25pt border to win over the body's explicit 0pt, got %+v", bottomGC.resolved.Top)
	}
}

// TestBorderConflictHiddenWins proves hidden unconditionally suppresses an
// edge, even against a much wider border on the other side — not merely
// "loses" the way a narrow border would.
func TestBorderConflictHiddenWins(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)
	row := tbl.AddRow()
	left := row.AddCell("L", font.Helvetica, 10)
	left.SetBorders(CellBorders{Right: Border{Style: BorderHidden, Width: 5}})
	right := row.AddCell("R", font.Helvetica, 10)
	right.SetBorders(CellBorders{Left: SolidBorder(10, ColorBlack)})

	lines := tbl.Layout(400)
	grid := lines[0].tableRow.grid
	l := grid[0].cells[0]
	r := grid[0].cells[1]

	if l.resolved.Right != (Border{}) {
		t.Errorf("expected nothing drawn on the left cell's side, got %+v", l.resolved.Right)
	}
	if r.resolved.Left != (Border{}) {
		t.Errorf("hidden must suppress the edge even against a much wider border, got %+v", r.resolved.Left)
	}
}

// TestBorderConflictRowspanBottomEdge is a regression for the rowspan
// bottom-edge bug: a rowspan="2" cell starting at row 0 visually ends at
// row 2, not row 1 — its border-bottom must be resolved against row 2's
// border-top, not row 1's (row 1 is entirely covered by the span).
func TestBorderConflictRowspanBottomEdge(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)

	r0 := tbl.AddRow()
	spanCell := r0.AddCell("Span", font.Helvetica, 10)
	spanCell.SetRowspan(2)
	spanCell.SetBorders(CellBorders{Bottom: SolidBorder(2, ColorBlack)})

	tbl.AddRow() // row 1: fully covered by the rowspan above; irrelevant to the edge under test

	r2 := tbl.AddRow()
	r2Cell := r2.AddCell("R2", font.Helvetica, 10)
	r2Cell.SetBorders(CellBorders{Top: SolidBorder(1, ColorBlack)})

	lines := tbl.Layout(400)
	grid := lines[0].tableRow.grid
	span := grid[0].cells[0]
	row2Cell := grid[2].cells[0]

	if span.resolved.Bottom != (Border{}) {
		t.Errorf("span cell's own resolved.Bottom should be zero, got %+v", span.resolved.Bottom)
	}
	if row2Cell.resolved.Top != (SolidBorder(2, ColorBlack)) {
		t.Errorf("expected the rowspanning cell's 2pt border (its true bottom edge is row 2, not row 1) to win, got %+v", row2Cell.resolved.Top)
	}
}

// TestBorderConflictOverflowTableNonDestructive is the pagination hazard
// pin: a header row is reused (same *Row, same *Cell pointers) across the
// overflow continuation table produced by a page split. Resolving borders
// for page one must not corrupt the header's declared border, or page
// two's independent resolution (against a different neighbor row) would
// compare a corrupted value instead of the header's true declaration.
func TestBorderConflictOverflowTableNonDestructive(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)
	h := tbl.AddHeaderRow()
	hc := h.AddCell("Header", font.HelveticaBold, 10)
	hc.SetBorders(CellBorders{Bottom: SolidBorder(1, ColorBlack)})

	for i := range 20 {
		top := SolidBorder(2, ColorBlack)
		if i == 0 {
			top = SolidBorder(5, ColorBlack) // wider than the header on page one
		}
		row := tbl.AddRow()
		row.AddCell("Row", font.Helvetica, 10).SetBorders(CellBorders{Top: top})
	}

	area := LayoutArea{Width: 400, Height: 130} // roughly half of the 20 rows fit
	plan := tbl.PlanLayout(area)
	if plan.Status != LayoutPartial {
		t.Fatalf("expected LayoutPartial (a real page split), got %v", plan.Status)
	}
	if len(plan.Blocks) != 1 || len(plan.Blocks[0].Children) < 2 {
		t.Fatalf("expected page one to render the header plus at least one body row, got %+v", plan.Blocks)
	}

	overflow, ok := plan.Overflow.(*Table)
	if !ok {
		t.Fatalf("expected *Table overflow, got %T", plan.Overflow)
	}
	if len(overflow.rows) < 2 || !overflow.rows[0].isHeader {
		t.Fatalf("expected overflow to start with the repeated header, got %d rows", len(overflow.rows))
	}
	if overflow.rows[1] == tbl.rows[1] {
		t.Fatal("expected overflow's first body row to differ from page one's first body row (split landed after row 0)")
	}

	// Reconstruct the exact grid PlanLayout resolved for page one.
	colWidths := tbl.resolveColWidths(area.Width)
	grid1 := tbl.buildGrid(colWidths)
	resolveBorders(grid1, len(colWidths), DirectionLTR)
	headerCell1 := grid1[0].cells[0]
	row0Cell := grid1[1].cells[0]

	if headerCell1.resolved.Bottom != (Border{}) {
		t.Error("header's own resolved.Bottom should be zero on page one")
	}
	if row0Cell.resolved.Top != (SolidBorder(5, ColorBlack)) {
		t.Errorf("expected row 0's resolved.Top to be the 5pt winner, got %+v", row0Cell.resolved.Top)
	}
	if hc.borders.Bottom != (SolidBorder(1, ColorBlack)) {
		t.Error("header's declared border must survive page one's resolution unmutated")
	}

	// Reconstruct the grid the overflow table's own PlanLayout resolves,
	// independently of page one — this is the assertion that would have
	// failed under a naive in-place-mutation implementation.
	overflowColWidths := overflow.resolveColWidths(area.Width)
	grid2 := overflow.buildGrid(overflowColWidths)
	resolveBorders(grid2, len(overflowColWidths), DirectionLTR)
	headerCell2 := grid2[0].cells[0]
	overflowRow0Cell := grid2[1].cells[0]

	if headerCell2.resolved.Bottom != (Border{}) {
		t.Error("repeated header's own resolved.Bottom should also be zero on page two")
	}
	if overflowRow0Cell.resolved.Top != (SolidBorder(2, ColorBlack)) {
		t.Errorf("expected page two's row to independently win with its 2pt border (vs the header's narrower 1pt), got %+v", overflowRow0Cell.resolved.Top)
	}
}

// TestBorderConflictPerimeterUnaffected: a cell with no neighbor on a side
// (the table's own outer edge) is never suppressed or compared against
// anything — its resolved value passes through verbatim.
func TestBorderConflictPerimeterUnaffected(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true)
	row := tbl.AddRow()
	cell := row.AddCell("Only", font.Helvetica, 10)
	cell.SetBorders(CellBorders{
		Top:    SolidBorder(1, ColorBlack),
		Right:  SolidBorder(2, ColorBlack),
		Bottom: SolidBorder(3, ColorBlack),
		Left:   SolidBorder(4, ColorBlack),
	})

	lines := tbl.Layout(400)
	grid := lines[0].tableRow.grid
	gc := grid[0].cells[0]

	want := cell.borders
	if gc.resolved != want {
		t.Errorf("a cell with no neighbors should pass its declared border through unresolved, got %+v want %+v", gc.resolved, want)
	}
}

// TestBuildOwnershipHandlesRowspanColspan verifies neighbor lookups
// account for a cell's full occupied span, not just its starting position.
func TestBuildOwnershipHandlesRowspanColspan(t *testing.T) {
	tbl := NewTable().SetColumnWidths([]float64{100, 100, 100})

	r0 := tbl.AddRow()
	spanCell := r0.AddCell("A", font.Helvetica, 10)
	spanCell.SetColspan(2)
	spanCell.SetRowspan(2)
	bCell := r0.AddCell("B", font.Helvetica, 10)

	r1 := tbl.AddRow()
	r1.AddCell("C", font.Helvetica, 10)

	r2 := tbl.AddRow()
	dCell := r2.AddCell("D", font.Helvetica, 10)
	r2.AddCell("E", font.Helvetica, 10)
	fCell := r2.AddCell("F", font.Helvetica, 10)

	colWidths := []float64{100, 100, 100}
	grid := tbl.buildGrid(colWidths)
	owner := buildOwnership(grid, len(colWidths))

	if owner[0][0] == nil || owner[0][0] != owner[0][1] || owner[0][1] != owner[1][0] || owner[1][0] != owner[1][1] {
		t.Fatalf("expected the spanning cell to own all 4 positions of its span, got %+v %+v %+v %+v",
			owner[0][0], owner[0][1], owner[1][0], owner[1][1])
	}
	if owner[0][0].cell != spanCell {
		t.Error("expected owner[0][0] to be the spanning cell A")
	}

	distinct := []*gridCell{owner[0][2], owner[2][0], owner[2][2]}
	seen := map[*gridCell]bool{}
	for _, gc := range distinct {
		if gc == nil {
			t.Fatal("expected a non-nil owner at every non-spanning position")
		}
		if seen[gc] {
			t.Error("expected owner[0][2], owner[2][0], owner[2][2] to be three distinct cells")
		}
		seen[gc] = true
	}
	if owner[0][2].cell != bCell {
		t.Error("expected owner[0][2] to be cell B")
	}
	if owner[2][0].cell != dCell {
		t.Error("expected owner[2][0] to be cell D")
	}
	if owner[2][2].cell != fCell {
		t.Error("expected owner[2][2] to be cell F")
	}
}

// drawPlan draws the blocks of plan at (0, 0) and returns the content stream.
func drawPlan(plan LayoutPlan) []byte {
	ctx := DrawContext{Stream: content.NewStream(), Page: &PageResult{}}
	for _, b := range plan.Blocks {
		drawBlockRecursive(b, 0, 0, ctx)
	}
	return ctx.Stream.Bytes()
}

// TestBorderCollapseSpace checks where borders of different widths put the
// content of their cells: half of the widest border on a side is in the
// cell's box, and half of the widest outer border is outside the columns
// and rows (#523). A hidden border leaves no space. In an RTL table the
// first column is on the right.
func TestBorderCollapseSpace(t *testing.T) {
	type point struct{ x, y float64 }
	line := func(w float64) Border { return SolidBorder(w, ColorBlack) }
	for _, tc := range []struct {
		dir  Direction
		want map[string]point
	}{
		{DirectionLTR, map[string]point{"a": {10, 5}, "b": {113, 8}, "c": {16, 34}, "d": {11, 60}, "e": {108, 62}, "f": {8, 72}}},
		{DirectionRTL, map[string]point{"a": {118, 5}, "b": {13, 8}, "c": {16, 34}, "d": {111, 60}, "e": {8, 62}, "f": {8, 72}}},
	} {
		got := map[string]point{}
		tbl := NewTable().SetBorderCollapse(true).SetDirection(tc.dir).SetColumnWidths([]float64{100, 100})
		add := func(row *Row, name string, b CellBorders) *Cell {
			return row.AddCellElement(&rtlTestColElement{width: 10, height: 10,
				onDraw: func(x, y float64) { got[name] = point{x, -y} }}).SetPadding(0).SetBorders(b)
		}
		row := tbl.AddRow()
		add(row, "a", CellBorders{Top: line(2), Left: line(4), Right: line(6)})
		add(row, "b", CellBorders{Top: line(8), Left: line(10), Right: line(20), Bottom: line(16)})
		add(tbl.AddRow(), "c", CellBorders{Top: line(12), Left: line(16), Bottom: line(14)}).SetColspan(2)
		row = tbl.AddRow()
		add(row, "d", CellBorders{Top: line(2), Left: line(6)})
		add(row, "e", CellBorders{Top: line(18), Bottom: line(6)})
		add(tbl.AddRow(), "f", CellBorders{Top: Border{Style: BorderHidden}, Bottom: line(4)}).SetColspan(2)

		plan := tbl.PlanLayout(LayoutArea{Width: 300, Height: 500})
		if got := countOps(drawPlan(plan), "S"); got != 13 {
			t.Errorf("dir %v: %d lines drawn, want 13", tc.dir, got)
		}
		for name, want := range tc.want {
			if got[name] != want {
				t.Errorf("dir %v: cell %s content at %v, want %v", tc.dir, name, got[name], want)
			}
		}
		if plan.Consumed != 86 {
			t.Errorf("dir %v: table is %v tall, want 86", tc.dir, plan.Consumed)
		}
		sum := 0.0
		for _, l := range tbl.Layout(300) {
			sum += l.Height
		}
		if sum != 86 {
			t.Errorf("dir %v: lines are %v tall, want 86", tc.dir, sum)
		}
	}
}

// TestTableColumnWidthsIncludeBorders checks that automatic columns have
// room for the borders of their cells: all of the width in the separated
// model, and half of it under border-collapse, where the width of the table
// includes the outer borders.
func TestTableColumnWidthsIncludeBorders(t *testing.T) {
	line := func(w float64) Border { return SolidBorder(w, ColorBlack) }
	build := func(collapse bool) *Table {
		tbl := NewTable().SetBorderCollapse(collapse).SetAutoColumnWidths()
		row := tbl.AddRow()
		row.AddCell("one two", font.Helvetica, 10).SetBorders(CellBorders{Left: line(12)})
		row.AddCell("three four", font.Helvetica, 10).SetBorders(CellBorders{Left: line(20), Right: line(8)})
		return tbl
	}
	text := func(s string) float64 { return font.Helvetica.MeasureString(s, 10) + 2*4 }
	check := func(name string, tbl *Table, want ...float64) {
		t.Helper()
		for i, got := range tbl.resolveColWidths(300) {
			if math.Abs(got-want[i]) > 1e-9 {
				t.Errorf("%s: column %d is %v wide, want %v", name, i, got, want[i])
			}
		}
	}
	one, two := text("one two"), text("three four")
	check("separate", build(false), 12+one, 20+two+8)
	check("collapse", build(true), 6+one+10, 10+two+4)

	spanned := build(true)
	spanned.AddRow().AddCell("a longer line of text", font.Helvetica, 10).SetColspan(2).SetBorders(CellBorders{Left: line(60), Right: line(40)})
	extra := (30 + text("a longer line of text") + 20 - (6 + one + 10) - (10 + two + 4)) / 2
	check("colspan", spanned, 6+one+10+extra, 10+two+4+extra)

	// The outer borders take 6pt on the left and 4pt on the right.
	scale := func(total float64) (float64, float64) {
		k := total / (6 + one + 10 + 10 + two + 4)
		return k * (6 + one + 10), k * (10 + two + 4)
	}
	a, b := scale(290)
	check("100% wide", build(true).SetMinWidthUnit(Pct(100)), a, b)
	a, b = scale(190)
	check("200pt wide", build(true).SetMinWidth(200), a, b)
	check("wider than the page", build(true).SetMinWidth(400), 6+one+10, 10+two+4)
}

// TestBorderCollapseNestedTablesMeasuredOnce checks that a table in a cell is
// laid out once to measure the cell, also when the border next to it belongs
// to another cell. Twice at each level is 2^n times for n nested tables.
func TestBorderCollapseNestedTablesMeasuredOnce(t *testing.T) {
	calls := 0
	var e Element = countingElement{NewParagraph("x", font.Helvetica, 10), &calls}
	for range 10 {
		tbl := NewTable().SetBorderCollapse(true)
		row := tbl.AddRow()
		row.AddCellElement(e).SetBorders(CellBorders{})
		row.AddCell("x", font.Helvetica, 10).SetBorders(CellBorders{Left: SolidBorder(2, ColorBlack)})
		e = tbl
	}
	if e.PlanLayout(LayoutArea{Width: 1e6, Height: 1000}); calls != 1 {
		t.Errorf("content of 10 nested tables laid out %d times, want once", calls)
	}
}

// TestBorderCollapseChangedAfterLayout checks that a table that was laid out
// before and then changed is laid out as a new table with that change.
func TestBorderCollapseChangedAfterLayout(t *testing.T) {
	line := func(w float64) Border { return SolidBorder(w, ColorBlack) }
	build := func() *Table {
		tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{60, 60})
		row := tbl.AddRow()
		row.AddCell("a", font.Helvetica, 10).SetBorders(CellBorders{Left: line(12), Right: line(20)})
		row.AddCell("one two", font.Helvetica, 10).SetBorders(CellBorders{})
		row = tbl.AddRow()
		row.AddCell("one two on", font.Helvetica, 10).SetBorders(CellBorders{})
		row.AddCell("d", font.Helvetica, 10).SetBorders(CellBorders{})
		return tbl
	}
	area := LayoutArea{Width: 200, Height: 500}
	height := func(tbl *Table) (h float64) {
		for _, l := range tbl.Layout(area.Width) {
			h += l.Height
		}
		return h
	}
	for name, change := range map[string]func(*Table){
		"direction": func(tbl *Table) { tbl.SetDirection(DirectionRTL) },
		"borders":   func(tbl *Table) { tbl.rows[0].cells[1].SetBorders(CellBorders{Right: line(30)}) },
		"rowspan":   func(tbl *Table) { tbl.rows[0].cells[0].SetRowspan(2) },
	} {
		tbl, want := build(), build()
		tbl.PlanLayout(area)
		change(tbl)
		change(want)
		if got, want := height(tbl), height(want); got != want {
			t.Errorf("%s: %v tall, want %v", name, got, want)
		}
		if got, want := drawPlan(tbl.PlanLayout(area)), drawPlan(want.PlanLayout(area)); string(got) != string(want) {
			t.Errorf("%s: drawn as\n%s\nwant\n%s", name, got, want)
		}
	}

	// The columns stay the same on the next page of one table.
	tbl := NewTable().SetBorderCollapse(true).SetAutoColumnWidths()
	tbl.AddRow().AddCell("a long first row", font.Helvetica, 10).SetBorders(CellBorders{Left: line(40)})
	tbl.AddRow().AddCell("b", font.Helvetica, 10).SetBorders(CellBorders{})
	next := tbl.PlanLayout(LayoutArea{Width: 200, Height: 30}).Overflow.(*Table)
	if got, want := next.resolveColWidths(200)[0], tbl.resolveColWidths(200)[0]; got != want || next.edgeLeft != 20 {
		t.Errorf("next page: column %v wide, %v from the left, want %v and 20", got, next.edgeLeft, want)
	}

	// The table's own border goes around the columns and the outer borders.
	tbl = NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{60}).SetBoxBorders(CellBorders{Right: line(2)})
	tbl.AddRow().AddCell("a", font.Helvetica, 10).SetBorders(CellBorders{Left: line(40)})
	ctx := DrawContext{Stream: content.NewStream()}
	tbl.PlanLayout(area).Blocks[0].Draw(ctx, 0, 0)
	if got := string(ctx.Stream.Bytes()); !strings.Contains(got, "81 -20 m\n") {
		t.Errorf("table border drawn as\n%s\nwant it at x=81", got)
	}
}

// TestBorderCollapseFooterAfterBreak checks the border between the last row
// of a page and the footer repeated below it: it takes space on both sides,
// although the last row of the table and the footer share another border.
// Separated borders stay in the box of their own cell.
func TestBorderCollapseFooterAfterBreak(t *testing.T) {
	build := func(collapse bool, rowBottom, lastBottom, footerTop Border) *Table {
		tbl := NewTable().SetBorderCollapse(collapse).SetColumnWidths([]float64{100})
		for range 4 {
			tbl.AddRow().AddCell("row", font.Helvetica, 10).SetBorders(CellBorders{Bottom: rowBottom})
		}
		tbl.AddRow().AddCell("row", font.Helvetica, 10).SetBorders(CellBorders{Bottom: lastBottom})
		tbl.AddFooterRow().AddCell("total", font.Helvetica, 10).SetBorders(CellBorders{Top: footerTop})
		return tbl
	}
	// Rows are 20pt tall without borders.
	double, solid := DoubleBorder(8, ColorBlack), SolidBorder(8, ColorBlack)
	for _, tc := range []struct {
		name                             string
		rowBottom, lastBottom, footerTop Border
		height, rows, last, consumed     float64
		lines                            int
	}{
		{"footer border, short", Border{}, Border{}, double, 107, 3, 24, 88, 2},
		{"footer border", Border{}, Border{}, double, 108, 4, 24, 108, 2},
		{"row border, short", solid, Border{}, Border{}, 103, 2, 28, 76, 2},
		{"row border", solid, Border{}, Border{}, 104, 3, 28, 104, 3},
		{"border on the next page", Border{}, solid, Border{}, 100, 4, 20, 100, 0},
		{"separated", solid, solid, solid, 111, 2, 28, 84, 3},
	} {
		plan := build(tc.name != "separated", tc.rowBottom, tc.lastBottom, tc.footerTop).PlanLayout(LayoutArea{Width: 100, Height: tc.height})
		rows := plan.Blocks[0].Children
		if got := float64(len(rows) - 1); got != tc.rows || plan.Consumed != tc.consumed {
			t.Errorf("%s: %v rows, %v tall, want %v rows, %v tall", tc.name, got, plan.Consumed, tc.rows, tc.consumed)
		}
		if last := rows[len(rows)-2]; last.Height != tc.last {
			t.Errorf("%s: row above the footer is %v tall, want %v", tc.name, last.Height, tc.last)
		}
		if got := countOps(drawPlan(plan), "S"); got != tc.lines {
			t.Errorf("%s: %d lines drawn, want %d", tc.name, got, tc.lines)
		}
	}

	// Without a header, no row is above the footer when none fits.
	if got := build(true, solid, solid, solid).PlanLayout(LayoutArea{Width: 100, Height: 25}).Status; got != LayoutNothing {
		t.Errorf("no room for a row: status %v, want LayoutNothing", got)
	}
}

// TestBorderCollapseFooterBelowRowspan is TestBorderCollapseFooterAfterBreak
// with cells that span the rows on both sides of the border.
func TestBorderCollapseFooterBelowRowspan(t *testing.T) {
	solid := SolidBorder(8, ColorBlack)
	for _, tc := range []struct {
		name                 string
		rowBottom, footerTop CellBorders
	}{
		{"footer border", CellBorders{}, CellBorders{Top: solid}},
		{"row border", CellBorders{Bottom: solid}, CellBorders{}},
	} {
		got := map[string]float64{}
		add := func(row *Row, name string, height float64, b CellBorders) *Cell {
			return row.AddCellElement(&rtlTestColElement{width: 10, height: height,
				onDraw: func(_, y float64) { got[name] = -y }}).SetPadding(0).SetBorders(b).SetVAlign(VAlignBottom)
		}
		tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{100, 50, 50})
		row := tbl.AddRow()
		add(row, "span", 15, tc.rowBottom).SetRowspan(2)
		add(row, "a", 10, CellBorders{}).SetColspan(2)
		row = tbl.AddRow()
		add(row, "b", 10, tc.rowBottom)
		add(row, "short", 6, tc.rowBottom)
		add(tbl.AddRow(), "next page", 10, CellBorders{}).SetColspan(3)
		row = tbl.AddFooterRow()
		add(row, "footer span", 15, tc.footerTop).SetRowspan(2)
		add(row, "c", 10, tc.footerTop).SetVAlign(VAlignTop)
		add(row, "low", 6, tc.footerTop)
		add(tbl.AddFooterRow(), "d", 10, CellBorders{}).SetColspan(2)

		// The rows are 10, 14, 14 and 10pt tall.
		plan := tbl.PlanLayout(LayoutArea{Width: 200, Height: 57})
		drawPlan(plan)
		want := map[string]float64{"a": 0, "span": 5, "b": 10, "short": 14, "c": 28, "low": 32, "footer span": 33, "d": 38}
		if plan.Consumed != 48 || !maps.Equal(got, want) {
			t.Errorf("%s: %v tall, content at %v, want 48 tall, %v", tc.name, plan.Consumed, got, want)
		}
	}

	// A cell cut by the page break has no border above the footer.
	tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{100, 100})
	row := tbl.AddRow()
	row.AddCell("span", font.Helvetica, 10).SetRowspan(4).SetBorders(CellBorders{Bottom: solid})
	for i := range 4 {
		if i > 0 {
			row = tbl.AddRow()
		}
		row.AddCell("row", font.Helvetica, 10).SetBorders(CellBorders{})
	}
	tbl.AddFooterRow().AddCell("total", font.Helvetica, 10).SetColspan(2).SetBorders(CellBorders{})
	plan := tbl.PlanLayout(LayoutArea{Width: 200, Height: 80})
	if rows, lines := len(plan.Blocks[0].Children), countOps(drawPlan(plan), "S"); rows != 4 || lines != 0 {
		t.Errorf("cut cell: %d rows, %d lines drawn, want 4 rows, no lines", rows, lines)
	}
}

// TestBorderCollapseBottomEdgeFits checks that the outer half of the bottom
// border needs room only on the page that shows the last row.
func TestBorderCollapseBottomEdgeFits(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{100})
	for range 3 {
		tbl.AddRow().AddCell("row", font.Helvetica, 10).SetBorders(CellBorders{Bottom: SolidBorder(2, ColorBlack)})
	}
	// The rows are 21, 22 and 22pt tall, and 1pt of the last border is below.
	for _, tc := range []struct{ height, rows, consumed float64 }{{43, 2, 43}, {65, 2, 43}, {66, 3, 66}} {
		plan := tbl.PlanLayout(LayoutArea{Width: 100, Height: tc.height})
		if got := float64(len(plan.Blocks[0].Children)); got != tc.rows || plan.Consumed != tc.consumed {
			t.Errorf("height %v: %v rows, %v tall, want %v rows, %v tall", tc.height, got, plan.Consumed, tc.rows, tc.consumed)
		}
	}
}

// TestBorderCollapseHiddenRowsFillPage checks that the rows built for a page
// are enough to fill it when hidden borders make them shorter than their own
// borders would.
func TestBorderCollapseHiddenRowsFillPage(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{100})
	for range 40 {
		tbl.AddRow().AddCell("row", font.Helvetica, 10).
			SetBorders(CellBorders{Top: Border{Style: BorderHidden}, Bottom: SolidBorder(8, ColorBlack)})
	}
	// Rows are 20pt tall: 10 fit, and the next one shows that they are all.
	if grid, truncated := tbl.buildGridUpTo([]float64{100}, 200); !truncated || len(grid) != 11 {
		t.Errorf("built %d rows (truncated %v), want 11", len(grid), truncated)
	}
}

// TestBorderCollapseCellText checks that a cell's text is wrapped and aligned
// in the room its borders leave.
func TestBorderCollapseCellText(t *testing.T) {
	tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{60, 60})
	row := tbl.AddRow()
	row.AddCell("one two", font.Helvetica, 10).SetBorders(CellBorders{})
	row.AddCell("x", font.Helvetica, 10).SetBorders(CellBorders{Left: SolidBorder(40, ColorBlack)})
	if got := tbl.PlanLayout(LayoutArea{Width: 120, Height: 500}).Consumed; got != 32 {
		t.Errorf("row is %v tall, want 32 (two lines of 12pt and 8pt padding)", got)
	}

	// The text has the 78pt from x=24 to x=102 and the 44pt from y=10 to
	// y=54. Its baseline is 11pt below the top of a 12pt line.
	w := font.Helvetica.MeasureString("text", 10)
	for _, tc := range []struct {
		align  Align
		valign VAlign
		x, y   float64
	}{
		{AlignLeft, VAlignTop, 24, 10 + 11},
		{AlignCenter, VAlignMiddle, 24 + (78-w)/2, 26 + 11},
		{AlignRight, VAlignBottom, 102 - w, 42 + 11},
	} {
		tbl := NewTable().SetBorderCollapse(true).SetColumnWidths([]float64{100, 20})
		row := tbl.AddRow()
		row.AddCell("text", font.Helvetica, 10).SetAlign(tc.align).SetVAlign(tc.valign).
			SetBorders(CellBorders{Top: SolidBorder(6, ColorBlack), Right: SolidBorder(8, ColorBlack), Bottom: SolidBorder(10, ColorBlack), Left: SolidBorder(20, ColorBlack)})
		row.AddCellElement(&rtlTestColElement{width: 10, height: 60}).SetPadding(0).SetBorders(CellBorders{})
		stream := string(drawPlan(tbl.PlanLayout(LayoutArea{Width: 200, Height: 500})))
		var x, y float64
		for line := range strings.Lines(stream) {
			if strings.HasSuffix(line, " Td\n") {
				if _, err := fmt.Sscan(line, &x, &y); err != nil {
					t.Fatal(err)
				}
			}
		}
		if math.Abs(x-tc.x) > 0.01 || math.Abs(-y-tc.y) > 0.01 {
			t.Errorf("align %v, %v: text at (%v, %v), want (%v, %v)", tc.align, tc.valign, x, -y, tc.x, tc.y)
		}
	}
}
