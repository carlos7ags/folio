// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

// TestHTMLOverflowHiddenCellRestoresClip checks that the clip of an
// overflow:hidden table cell ends with the cell, so the cells, rows and
// content after it are drawn (#530).
func TestHTMLOverflowHiddenCellRestoresClip(t *testing.T) {
	src := `<style>td.cut{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}table{width:200pt;table-layout:fixed;border-collapse:collapse}</style>` +
		`<table><tr><td class="cut" style="width:60pt">A very long name that must be cut with an ellipsis</td><td>1,000.00</td></tr>` +
		`<tr><td class="cut" style="width:60pt">Short</td><td>2,000.00</td></tr></table><p>AFTER TABLE</p>`
	r := renderHTML(t, src, nil)
	assertBalancedPages(t, r)
	if text := pageText(t, r, 0); !strings.Contains(text, "AFTER TABLE") {
		t.Errorf("page text = %q, want the paragraph after the table", text)
	}
}

// TestHTMLPercentWidthTableKeepsColumns checks that a width:100% table
// whose header and body cells carry percentage widths keeps every column
// at its percentage of the table, with each cell's text inside its
// column, when a body cell holds a token wider than its column (#531).
func TestHTMLPercentWidthTableKeepsColumns(t *testing.T) {
	ws := []float64{24, 9, 7, 12, 6, 11, 11, 11, 9}
	row := func(tag string, cells ...string) string {
		var b strings.Builder
		b.WriteString("<tr>")
		for i, c := range cells {
			fmt.Fprintf(&b, `<%s style="width:%g%%">%s</%s>`, tag, ws[i], c, tag)
		}
		return b.String() + "</tr>"
	}
	src := `<style>table{width:100%;border-spacing:0}th,td{font-size:7pt;padding:6px 4px;text-align:left}</style>` +
		`<table><thead>` + row("th", "Related document", "Series", "Currency", "Rate", "No.", "Previous", "Paid", "Remaining", "Tax object") +
		`</thead><tbody>` + row("td", "11111111-AAAA-BBBB-CCCC-111111111111", "", "MXN", "1", "1", "1000.00", "400.00", "600.00", "01 - Not subject to tax.") +
		`</tbody></table>`
	r := renderHTML(t, src, nil)
	assertBalancedPages(t, r)

	const tableW = letterContentRight - 72
	edges := []float64{72}
	for _, w := range ws {
		edges = append(edges, edges[len(edges)-1]+w/100*tableW)
	}
	spans := pageSpans(t, r, 0)
	for i, head := range []string{"Related", "Series", "Currency", "Rate", "No.", "Previous", "Paid", "Remaining", "Tax"} {
		if got, want := spanNamed(t, spans, head).X, edges[i]+3; math.Abs(got-want) > 0.5 {
			t.Errorf("header %q at x=%.1f, want %.1f (column %d of a %.0fpt table)", head, got, want, i, float64(tableW))
		}
	}
	if !slices.ContainsFunc(spans, func(s reader.TextSpan) bool { return s.Text == "1000.00" }) {
		t.Errorf("no span 1000.00 in %+v", spans)
	}
	for _, s := range spans {
		if strings.TrimSpace(s.Text) == "" {
			continue
		}
		col := -1
		for i := range ws {
			if s.X >= edges[i]-0.01 && s.X < edges[i+1] {
				col = i
			}
		}
		if col < 0 {
			t.Errorf("span %q at x=%.1f is outside the table [%.1f, %.1f]", s.Text, s.X, edges[0], edges[len(edges)-1])
			continue
		}
		if right := s.X + s.Width; right > edges[col+1]+0.5 {
			t.Errorf("span %q in column %d ends at x=%.1f, past the column's right edge %.1f", s.Text, col, right, edges[col+1])
		}
	}
}
