// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"bytes"
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestKeepWithNextHoldsBeforeTable checks that a paragraph or a Div marked
// keep-with-next moves to the next page with a table whose first row does
// not fit under it, instead of ending the page.
func TestKeepWithNextHoldsBeforeTable(t *testing.T) {
	kept := map[string]func() Element{
		"paragraph": func() Element { return NewParagraph("KEPT", font.Helvetica, 10).SetKeepWithNext(true) },
		"div": func() Element {
			d := NewDiv().SetKeepWithNext(true)
			d.Add(NewParagraph("KEPT", font.Helvetica, 10))
			return d
		},
	}
	for name, build := range kept {
		t.Run(name, func(t *testing.T) {
			r := NewRenderer(300, 200, Margins{Top: 20, Bottom: 20, Left: 20, Right: 20})
			// 160pt of content area: a 132pt spacer, then the 12pt kept
			// paragraph, leaves 16pt, less than the table's 21pt first row.
			spacer := NewDiv().SetHeightUnit(Pt(132))
			r.Add(spacer)
			r.Add(build())
			tbl := NewTable()
			for range 3 {
				tbl.AddRow().AddCell("ROW", font.Helvetica, 10)
			}
			r.Add(tbl)
			pages := renderBalanced(t, r)
			if len(pages) != 2 {
				t.Fatalf("%d pages, want 2", len(pages))
			}
			if s := pages[0].Stream.Bytes(); bytes.Contains(s, []byte("(KEPT)")) {
				t.Errorf("page 1 ends with the kept element; want it on page 2 with the table")
			}
		})
	}
}
