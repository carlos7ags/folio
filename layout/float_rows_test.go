// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"slices"
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestFloatRows lays out floats that do not fit in one row, on pages of
// 200 x 250, directly in the body and inside a Div. Every box must be drawn
// once, at the given page and position.
func TestFloatRows(t *testing.T) {
	var draws []spyDraw
	n := 0
	box := func(w, h float64) Element {
		n++
		return &drawSpy{id: n, width: w, height: h, draws: &draws}
	}
	// block cannot be laid out narrower than w; fixed never splits or shrinks.
	block := func(w, h float64) *Div { return NewDiv().SetWidth(w).Add(box(w, h)) }
	fixed := func(w, h float64) *Div { return block(w, h).SetHeightUnit(Pt(h)) }
	left := func(elems ...Element) []Element {
		for i, e := range elems {
			elems[i] = NewFloat(FloatLeft, e).SetMargin(0)
		}
		return elems
	}
	boxes := func(count int, w, h float64) []Element {
		var elems []Element
		for range count {
			elems = append(elems, box(w, h))
		}
		return left(elems...)
	}

	type pos struct {
		page int
		x, y float64
	}
	tests := []struct {
		name  string
		only  string // "body", "div" or "clipping div"; the first two when empty
		build func() []Element
		want  []pos // in creation order
	}{
		{
			name: "margin counts",
			build: func() []Element {
				return left(block(90, 40).SetHorizontalMargins(0, 20), block(90, 40).SetHorizontalMargins(0, 20))
			},
			want: []pos{{0, 0, 0}, {0, 0, 40}},
		},
		{
			name: "table counts with its columns",
			build: func() []Element {
				logo := box(100, 40)
				table := NewTable().SetColumnWidths([]float64{50, 55})
				row := table.AddRow()
				row.AddCellElement(box(10, 20)).SetPadding(0)
				row.AddCellElement(box(10, 20)).SetPadding(0)
				return left(logo, table)
			},
			want: []pos{{0, 0, 0}, {0, 0.5, 40.5}, {0, 50.5, 40.5}},
		},
		{
			name: "opposite sides wider than half the page",
			build: func() []Element {
				return []Element{
					NewFloat(FloatLeft, NewDiv().SetWidthUnit(Pct(60)).Add(box(10, 20))),
					NewFloat(FloatRight, NewDiv().SetWidthPercent(0.6).Add(box(10, 20))),
				}
			},
			want: []pos{{0, 0, 0}, {0, 80, 20}},
		},
		{
			name: "block and float beside the last row",
			build: func() []Element {
				return append(append(boxes(5, 100, 40), block(60, 20)), boxes(1, 50, 10)...)
			},
			want: []pos{{0, 0, 0}, {0, 100, 0}, {0, 0, 40}, {0, 100, 40}, {0, 0, 80}, {0, 100, 80}, {0, 100, 100}},
		},
		{
			name:  "block below the last row",
			build: func() []Element { return append(boxes(3, 100, 40), block(250, 20)) },
			want:  []pos{{0, 0, 0}, {0, 100, 0}, {0, 0, 40}, {0, 0, 80}},
		},
		{
			name:  "block clear of a wider row further down",
			build: func() []Element { return append(left(box(40, 40), box(180, 40)), block(20, 60)) },
			want:  []pos{{0, 0, 0}, {0, 0, 40}, {0, 180, 0}},
		},
		{
			name: "block beside a float taller than the one before it",
			build: func() []Element {
				return append(left(box(50, 20), box(50, 80)), block(60, 20), block(60, 20))
			},
			want: []pos{{0, 0, 0}, {0, 50, 0}, {0, 100, 0}, {0, 100, 20}},
		},
		{
			name:  "rows continue on the next page",
			build: func() []Element { return boxes(6, 100, 100) },
			want:  []pos{{0, 0, 0}, {0, 100, 0}, {0, 0, 100}, {0, 100, 100}, {1, 0, 0}, {1, 100, 0}},
		},
		{
			name:  "rows continue on the next page",
			only:  "clipping div",
			build: func() []Element { return boxes(6, 100, 100) },
			want:  []pos{{0, 0, 0}, {0, 100, 0}, {0, 0, 100}, {0, 100, 100}, {1, 0, 0}, {1, 100, 0}},
		},
		{
			name: "rows that fill the page but for rounding",
			build: func() []Element {
				var rows []Element
				for range 8 {
					rows = append(rows, block(200, 250.0/7))
				}
				return left(rows...)
			},
			want: []pos{{0, 0, 0}, {0, 0, 35.71}, {0, 0, 71.43}, {0, 0, 107.14}, {0, 0, 142.86}, {0, 0, 178.57}, {0, 0, 214.29}, {1, 0, 0}},
		},
		{
			name: "rows beside a float that runs off the page",
			build: func() []Element {
				return append(append(left(fixed(100, 300)), block(60, 10)), boxes(3, 100, 100)...)
			},
			want: []pos{{0, 0, 0}, {0, 100, 0}, {0, 100, 10}, {0, 100, 110}, {1, 0, 0}},
		},
		{
			name: "row that moves leaves the rest of a split float",
			only: "div",
			build: func() []Element {
				tall := NewDiv().SetWidth(100).Add(box(100, 100)).Add(box(100, 100)).Add(box(100, 100))
				return append(append(left(tall), boxes(2, 100, 100)...), block(150, 100))
			},
			want: []pos{{0, 0, 0}, {0, 0, 100}, {1, 0, 0}, {0, 100, 0}, {1, 100, 0}, {1, 0, 100}},
		},
		{
			name:  "only the last row moves with the block after it",
			build: func() []Element { return append(boxes(4, 100, 100), block(150, 100)) },
			want:  []pos{{0, 0, 0}, {0, 100, 0}, {1, 0, 0}, {1, 100, 0}, {1, 0, 100}},
		},
		{
			name:  "only the last row moves with a block of fixed height",
			only:  "div",
			build: func() []Element { return append(boxes(4, 100, 100), fixed(150, 100)) },
			want:  []pos{{0, 0, 0}, {0, 100, 0}, {1, 0, 0}, {1, 100, 0}, {1, 0, 100}},
		},
		{
			name: "heading stays with the row under it",
			only: "body",
			build: func() []Element {
				above := []Element{box(10, 10), block(150, 10).SetKeepWithNext(true)}
				return append(append(above, boxes(4, 100, 100)...), block(150, 100))
			},
			want: []pos{{0, 0, 0}, {0, 0, 10}, {0, 0, 20}, {0, 100, 20}, {1, 0, 0}, {1, 100, 0}, {1, 0, 100}},
		},
		{
			name: "heading beside an earlier float moves with the row under it",
			only: "body",
			build: func() []Element {
				above := append(boxes(1, 150, 200), block(40, 10).SetKeepWithNext(true))
				return append(append(above, boxes(1, 100, 30)...), block(150, 100))
			},
			want: []pos{{0, 0, 0}, {1, 0, 0}, {1, 0, 10}, {1, 0, 40}},
		},
		{
			name: "float between two headings moves with them",
			only: "body",
			build: func() []Element {
				elems := []Element{box(10, 100), block(10, 10).SetKeepWithNext(true)}
				elems = append(elems, boxes(1, 80, 20)...)
				return append(elems, block(10, 10).SetKeepWithNext(true), block(150, 180))
			},
			want: []pos{{0, 0, 0}, {1, 0, 0}, {1, 0, 10}, {1, 80, 10}, {1, 0, 30}},
		},
		{
			name: "row that runs off the page moves with the next one",
			build: func() []Element {
				return append([]Element{box(10, 200)}, left(fixed(200, 100), fixed(200, 100))...)
			},
			want: []pos{{0, 0, 0}, {1, 0, 0}, {1, 0, 100}},
		},
		{
			name: "and takes the heading above it along",
			only: "body",
			build: func() []Element {
				above := []Element{box(10, 200), block(150, 10).SetKeepWithNext(true)}
				return append(above, left(fixed(200, 100), fixed(200, 100))...)
			},
			want: []pos{{0, 0, 0}, {1, 0, 0}, {1, 0, 10}, {1, 0, 110}},
		},
		{
			name:  "row taller than a page",
			build: func() []Element { return left(fixed(200, 300), fixed(200, 40)) },
			want:  []pos{{0, 0, 0}, {1, 0, 0}},
		},
	}
	for _, tt := range tests {
		for _, in := range []string{"body", "div", "clipping div"} {
			if tt.only != in && (tt.only != "" || in == "clipping div") {
				continue
			}
			t.Run(tt.name+" in "+in, func(t *testing.T) {
				draws, n = nil, 0
				r := NewRenderer(200, 250, Margins{})
				elems := tt.build()
				if in != "body" {
					d := NewDiv()
					if in == "clipping div" {
						d.SetOverflow("hidden")
					}
					for _, e := range elems {
						d.Add(e)
					}
					elems = []Element{d}
				}
				for _, e := range elems {
					r.Add(e)
				}
				renderBalanced(t, r)
				slices.SortStableFunc(draws, func(a, b spyDraw) int { return a.id - b.id })
				var got []pos
				for _, d := range draws {
					got = append(got, pos{d.page, d.x, math.Round((250-d.topY)*100) / 100})
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got  %v\nwant %v", got, tt.want)
				}
			})
		}
	}
}

// TestFloatRowsInFixedHeightBox: a box with a definite height keeps the rows
// that do not fit in it.
func TestFloatRowsInFixedHeightBox(t *testing.T) {
	d := NewDiv().SetHeightUnit(Pt(50))
	for range 3 {
		d.Add(NewFloat(FloatLeft, &atomicElement{width: 100, height: 40}).SetMargin(0))
	}
	plan := d.PlanLayout(LayoutArea{Width: 200, Height: 60})
	if plan.Status != LayoutFull {
		t.Fatalf("expected LayoutFull, got status %d", plan.Status)
	}
	if got := countFloatBlocks(plan.Blocks); got != 3 {
		t.Errorf("placed %d floats, want 3", got)
	}
}

// TestNestedFloatRowsAreLaidOutOnce: laying out a float again for the row it
// goes in would double the work at every level.
func TestNestedFloatRowsAreLaidOutOnce(t *testing.T) {
	inner := &endlessElement{}
	var elem Element = inner
	for range 16 {
		elem = NewDiv().SetWidthPercent(0.9).
			Add(NewFloat(FloatLeft, NewDiv().SetWidthPercent(0.9).Add(&atomicElement{width: 10, height: 10}))).
			Add(NewFloat(FloatLeft, elem))
	}
	elem.PlanLayout(LayoutArea{Width: 2000, Height: 200})
	if inner.plans != 1 {
		t.Errorf("innermost element laid out %d times, want 1", inner.plans)
	}
}

// TestNestedFlexRowsAreLaidOutOnce: an item that continues on the next page is
// not laid out again to stretch it, which would double the work at every level.
func TestNestedFlexRowsAreLaidOutOnce(t *testing.T) {
	inner := &endlessElement{height: 10}
	var elem Element = inner
	for i := range 6 {
		elem = NewFlex().
			Add(NewDiv().SetHeightUnit(Pt(float64(20 + 10*i)))).
			Add(NewDiv().Add(elem))
	}
	elem.PlanLayout(LayoutArea{Width: 2000, Height: 200})
	if inner.plans != 1 {
		t.Errorf("innermost element laid out %d times, want 1", inner.plans)
	}
}

// endlessElement never ends and counts its layouts. It takes the height it is
// given, or height at a time.
type endlessElement struct {
	height float64
	plans  int
}

func (e *endlessElement) PlanLayout(area LayoutArea) LayoutPlan {
	e.plans++
	h := area.Height
	if e.height > 0 {
		h = e.height
	}
	return LayoutPlan{
		Status:   LayoutPartial,
		Consumed: h,
		Blocks:   []PlacedBlock{{Width: 10, Height: h}},
		Overflow: e,
	}
}

// TestFloatRowsAtPageTopLeaveRoomForText: text that does not fit under the rows
// goes to the next page with the last one, also when nothing is above them. A
// paragraph at the top of a page places a line whatever the room.
func TestFloatRowsAtPageTopLeaveRoomForText(t *testing.T) {
	d := NewDiv()
	for range 4 {
		d.Add(NewFloat(FloatLeft, &atomicElement{width: 100, height: 100}).SetMargin(0))
	}
	d.Add(NewParagraph("text that takes more than one line in a box as narrow as this one", font.Helvetica, 12))
	plan := d.PlanLayout(LayoutArea{Width: 200, Height: 205, AtFragmentTop: true})
	if got := countFloatBlocks(plan.Blocks); got != 2 {
		t.Errorf("placed %d floats, want 2", got)
	}
	if rest, ok := plan.Overflow.(*Div); !ok || len(rest.Children()) != 3 {
		t.Errorf("overflow = %v, want a Div with two floats and the text", plan.Overflow)
	}
}

// TestDivMaxWidthOfFloats: floats that follow each other are laid out in one
// row, so a box sized by its content has to be wide enough for all of them.
func TestDivMaxWidthOfFloats(t *testing.T) {
	col := func() Element { return NewFloat(FloatLeft, NewDiv().SetWidth(60)).SetMargin(8) }
	d := NewDiv().Add(col()).Add(col()).Add(NewDiv().SetWidth(50)).Add(col())
	if got := d.MaxWidth(); got != 136 {
		t.Errorf("MaxWidth = %.1f, want 136 (two floats and their gaps)", got)
	}
}
