// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"testing"

	"github.com/carlos7ags/folio/font"
)

// keptTable returns a table of n one-line rows in which every row after the
// first is kept with the row before it.
func keptTable(n int) *Table {
	tbl := NewTable()
	for i := range n {
		r := tbl.AddRow()
		r.AddCell("row", font.Helvetica, 10)
		r.SetKeepWithPrevious(i > 0)
	}
	return tbl
}

// TestTableKeptRowsMoveWhenTheyCannotStartHere checks that rows kept
// together, which do not fit in the space left but would fit on a fresh
// page, move the table rather than split, and that at the top of a page,
// where moving gains no room, they are split instead of overflowing.
func TestTableKeptRowsMoveWhenTheyCannotStartHere(t *testing.T) {
	tbl := keptTable(4)
	rowH := tbl.PlanLayout(LayoutArea{Width: 300, Height: 1e9}).Consumed / 4
	area := LayoutArea{Width: 300, Height: rowH * 2.5}

	if got := tbl.PlanLayout(area).Status; got != LayoutNothing {
		t.Errorf("mid-page: status %v, want LayoutNothing (the kept rows move to the next page)", got)
	}
	area.AtFragmentTop = true
	plan := tbl.PlanLayout(area)
	if plan.Status != LayoutPartial {
		t.Fatalf("top of page: status %v, want LayoutPartial", plan.Status)
	}
	if plan.Consumed > area.Height {
		t.Errorf("top of page: consumed %.2f of %.2f", plan.Consumed, area.Height)
	}
	if n := len(plan.Blocks[0].Children); n != 2 {
		t.Errorf("top of page: %d rows placed, want 2", n)
	}
}

// TestTableKeepWithNextJoinsRows checks SetKeepWithNext: the row and the
// one after it move together.
func TestTableKeepWithNextJoinsRows(t *testing.T) {
	tbl := NewTable()
	for i := range 3 {
		r := tbl.AddRow()
		r.AddCell("row", font.Helvetica, 10)
		r.SetKeepWithNext(i == 1)
	}
	rowH := tbl.PlanLayout(LayoutArea{Width: 300, Height: 1e9}).Consumed / 3
	plan := tbl.PlanLayout(LayoutArea{Width: 300, Height: rowH * 2.5})
	if plan.Status != LayoutPartial {
		t.Fatalf("status %v, want LayoutPartial", plan.Status)
	}
	if n := len(plan.Blocks[0].Children); n != 1 {
		t.Errorf("%d rows placed, want 1 (rows 2 and 3 move together)", n)
	}
}

// TestInvisibleDrawsNothing checks that NewInvisible keeps the size of its
// element and the blocks it places draw nothing.
func TestInvisibleDrawsNothing(t *testing.T) {
	p := NewParagraph("hidden words", font.Helvetica, 12)
	area := LayoutArea{Width: 300, Height: 500}
	want := p.PlanLayout(area)
	got := NewInvisible(p).PlanLayout(area)
	if got.Consumed != want.Consumed || len(got.Blocks) != len(want.Blocks) {
		t.Fatalf("invisible plan %+v, want the size of %+v", got, want)
	}
	var check func([]PlacedBlock)
	check = func(bs []PlacedBlock) {
		for _, b := range bs {
			if b.Draw != nil || b.PostDraw != nil || len(b.Links) > 0 || b.Tag != "" {
				t.Errorf("block draws: %+v", b)
			}
			check(b.Children)
		}
	}
	check(got.Blocks)
	if _, ok := NewInvisible(p).(Measurable); !ok {
		t.Error("an invisible paragraph is not Measurable")
	}
}
