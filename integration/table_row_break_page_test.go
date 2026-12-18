// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// groupedTable returns a table with a repeated header row H0 and groups of
// main rows: group g holds rows M<g*per>..M<g*per+per-1>. style is put on
// the first row of every group after the first when first is true, and on
// the last row of every group but the last otherwise.
func groupedTable(groups, per int, style string, first bool) (html string, want [][]string) {
	var b strings.Builder
	b.WriteString(`<html><body><table style="width:100%"><thead><tr><th>H0</th></tr></thead><tbody>`)
	for g := range groups {
		var rows []string
		for k := range per {
			n := g*per + k
			attr := ""
			if first && k == 0 && g > 0 || !first && k == per-1 && g < groups-1 {
				attr = fmt.Sprintf(` style="%s"`, style)
			}
			fmt.Fprintf(&b, `<tr%s><td>M%d</td></tr>`, attr, n)
			rows = append(rows, fmt.Sprintf("M%d", n))
		}
		want = append(want, rows)
	}
	b.WriteString(`</tbody></table></body></html>`)
	return b.String(), want
}

// TestIssue538RowForcedPageBreak is the reproduction of issue #538: a
// forced page break on a table row starts a new page, and the header
// repeats there.
func TestIssue538RowForcedPageBreak(t *testing.T) {
	cases := []struct {
		style string
		first bool
	}{
		{"break-before:page", true},
		{"page-break-before:always", true},
		{"break-after:page", false},
		{"page-break-after:always", false},
	}
	for _, c := range cases {
		t.Run(c.style, func(t *testing.T) {
			html, want := groupedTable(4, 3, c.style, c.first)
			pages := pageRows(t, renderA4(t, html))
			if len(pages) != len(want) {
				t.Fatalf("got %d pages, want %d: %v", len(pages), len(want), pages)
			}
			for i, rows := range pages {
				if len(rows) == 0 || rows[0] != "H0" {
					t.Errorf("page %d does not start with the header: %v", i+1, rows)
				}
				if got := bodyRows(rows); !slices.Equal(got, want[i]) {
					t.Errorf("page %d rows %v, want %v", i+1, got, want[i])
				}
			}
		})
	}
}

// TestRowForcedPageBreakOnLongGroups checks forced breaks when a group is
// longer than a page: the group continues on the next page, the next group
// still starts a fresh page, and no row is lost or repeated.
func TestRowForcedPageBreakOnLongGroups(t *testing.T) {
	html, groups := groupedTable(3, 70, "break-before:page", true)
	pages := pageRows(t, renderA4(t, html))
	var all []string
	for _, g := range groups {
		all = append(all, g...)
	}
	checkAllRowsOnce(t, pages, all)
	starts := map[string]bool{}
	for _, g := range groups[1:] {
		starts[g[0]] = true
	}
	for i, rows := range pages {
		body := bodyRows(rows)
		for k, r := range body {
			if starts[r] && k != 0 {
				t.Errorf("page %d: group start %s is row %d of the page, want the first body row", i+1, r, k+1)
			}
		}
	}
}

// TestRowForcedPageBreakFirstRowIgnored checks that a forced break on the
// first body row of a table adds no page.
func TestRowForcedPageBreakFirstRowIgnored(t *testing.T) {
	html := `<html><body><table style="width:100%"><thead><tr><th>H0</th></tr></thead><tbody>` +
		`<tr style="break-before:page"><td>M0</td></tr><tr><td>M1</td></tr></tbody></table></body></html>`
	pages := pageRows(t, renderA4(t, html))
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1: %v", len(pages), pages)
	}
}
