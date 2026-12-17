// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

// rowToken matches the one-word row labels these tests put in their first
// cell: M (main), D (detail), H (header) followed by a number.
var rowToken = regexp.MustCompile(`^[MDHT]\d+$`)

// pageRows returns, for each page of r, the row labels on it from top to
// bottom.
func pageRows(t *testing.T, r *reader.PdfReader) [][]string {
	t.Helper()
	var pages [][]string
	for i := range r.PageCount() {
		spans := pageSpans(t, r, i)
		sort.SliceStable(spans, func(a, b int) bool { return spans[a].Y > spans[b].Y })
		var rows []string
		for _, sp := range spans {
			if rowToken.MatchString(sp.Text) {
				rows = append(rows, sp.Text)
			}
		}
		pages = append(pages, rows)
	}
	return pages
}

// bodyRows drops the repeated header labels from a page's rows.
func bodyRows(rows []string) []string {
	return slices.DeleteFunc(slices.Clone(rows), func(s string) bool { return strings.HasPrefix(s, "H") })
}

// checkAllRowsOnce fails unless the body rows over all pages are exactly
// want, in order: none dropped, duplicated or reordered.
func checkAllRowsOnce(t *testing.T, pages [][]string, want []string) {
	t.Helper()
	var got []string
	for _, p := range pages {
		got = append(got, bodyRows(p)...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows over all pages:\n got %v\nwant %v", got, want)
	}
}

// TestIssue536RowBreakBeforeAvoid is the reproduction of issue #536: a
// detail row with break-before: avoid never starts a page.
func TestIssue536RowBreakBeforeAvoid(t *testing.T) {
	for _, prop := range []string{"break-before:avoid", "page-break-before:avoid"} {
		t.Run(prop, func(t *testing.T) {
			var b strings.Builder
			var want []string
			b.WriteString(`<html><body><table style="width:100%">`)
			for i := range 60 {
				fmt.Fprintf(&b, `<tr><td>M%d<br>line<br>line<br>line<br>line<br>line</td></tr><tr style="%s"><td>D%d</td></tr>`, i, prop, i)
				want = append(want, fmt.Sprintf("M%d", i), fmt.Sprintf("D%d", i))
			}
			b.WriteString(`</table></body></html>`)
			pages := pageRows(t, renderA4(t, b.String()))
			if len(pages) < 2 {
				t.Fatalf("want several pages, got %d", len(pages))
			}
			for i, rows := range pages[1:] {
				if len(rows) > 0 && strings.HasPrefix(rows[0], "D") {
					t.Errorf("page %d starts with %s, whose row has %s", i+2, rows[0], prop)
				}
			}
			checkAllRowsOnce(t, pages, want)
		})
	}
}

// TestRowBreakAfterAvoid checks break-after: avoid on the main row: it
// never ends a page.
func TestRowBreakAfterAvoid(t *testing.T) {
	for _, prop := range []string{"break-after:avoid", "page-break-after:avoid"} {
		t.Run(prop, func(t *testing.T) {
			var b strings.Builder
			var want []string
			b.WriteString(`<html><body><table style="width:100%">`)
			for i := range 60 {
				fmt.Fprintf(&b, `<tr style="%s"><td>M%d<br>line<br>line<br>line<br>line<br>line</td></tr><tr><td>D%d</td></tr>`, prop, i, i)
				want = append(want, fmt.Sprintf("M%d", i), fmt.Sprintf("D%d", i))
			}
			b.WriteString(`</table></body></html>`)
			pages := pageRows(t, renderA4(t, b.String()))
			for i, rows := range pages {
				if len(rows) > 0 && strings.HasPrefix(rows[len(rows)-1], "M") {
					t.Errorf("page %d ends with %s, whose row has %s", i+1, rows[len(rows)-1], prop)
				}
			}
			checkAllRowsOnce(t, pages, want)
		})
	}
}

// TestRowBreakAvoidSweep sweeps row heights and group sizes, with and
// without a repeated header: no row with break-before: avoid starts a
// page fragment of the body, no row with break-after: avoid ends one,
// every row is laid out once, and the header still repeats on every page.
func TestRowBreakAvoidSweep(t *testing.T) {
	for _, header := range []bool{false, true} {
		for lines := 0; lines <= 9; lines += 3 {
			for group := 1; group <= 4; group++ {
				for _, mode := range []string{"before", "after"} {
					name := fmt.Sprintf("header=%v/lines=%d/group=%d/%s", header, lines, group, mode)
					t.Run(name, func(t *testing.T) {
						var b strings.Builder
						var want []string
						avoidBefore := map[string]bool{}
						avoidAfter := map[string]bool{}
						b.WriteString(`<html><body><table style="width:100%">`)
						if header {
							b.WriteString(`<thead><tr><th>H0</th></tr></thead>`)
						}
						b.WriteString(`<tbody>`)
						n := 0
						for g := 0; n < 140; g++ {
							// A group: a leader row then group-1 rows kept with
							// it, alternating with ungrouped rows.
							for k := range group {
								label := fmt.Sprintf("M%d", n)
								if k > 0 {
									label = fmt.Sprintf("D%d", n)
								}
								style := ""
								switch {
								case mode == "before" && k > 0:
									style = "break-before:avoid"
									avoidBefore[label] = true
								case mode == "after" && k < group-1:
									style = "break-after:avoid"
									avoidAfter[label] = true
								}
								fmt.Fprintf(&b, `<tr style="%s"><td>%s%s</td></tr>`, style, label, strings.Repeat("<br>line", (lines+g)%(lines+1)))
								want = append(want, label)
								n++
							}
						}
						b.WriteString(`</tbody></table></body></html>`)
						r := renderA4(t, b.String())
						pages := pageRows(t, r)
						if len(pages) < 2 {
							t.Fatalf("want several pages, got %d", len(pages))
						}
						for i, rows := range pages {
							if header && (len(rows) == 0 || rows[0] != "H0") {
								t.Errorf("page %d does not start with the header: %v", i+1, rows)
							}
							body := bodyRows(rows)
							if len(body) == 0 {
								t.Errorf("page %d has no body row", i+1)
								continue
							}
							if i > 0 && avoidBefore[body[0]] {
								t.Errorf("page %d starts with %s, which has break-before: avoid", i+1, body[0])
							}
							if i < len(pages)-1 && avoidAfter[body[len(body)-1]] {
								t.Errorf("page %d ends with %s, which has break-after: avoid", i+1, body[len(body)-1])
							}
						}
						checkAllRowsOnce(t, pages, want)
					})
				}
			}
		}
	}
}

// TestRowBreakAvoidGroupTallerThanPage checks a chain of break-before:
// avoid rows taller than a page: it breaks as it would without the
// property, and every row is laid out exactly once.
func TestRowBreakAvoidGroupTallerThanPage(t *testing.T) {
	var b strings.Builder
	var want []string
	b.WriteString(`<html><body><p>intro</p><table style="width:100%"><thead><tr><th>H0</th></tr></thead>`)
	for i := range 200 {
		style := "break-before:avoid"
		label := fmt.Sprintf("D%d", i)
		if i%100 == 0 {
			style, label = "", fmt.Sprintf("M%d", i)
		}
		fmt.Fprintf(&b, `<tr style="%s"><td>%s</td></tr>`, style, label)
		want = append(want, label)
	}
	b.WriteString(`</table></body></html>`)
	r := renderA4(t, b.String())
	pages := pageRows(t, r)
	checkAllRowsOnce(t, pages, want)
	const pageH, margin = 841.89, 72.0
	for i := range r.PageCount() {
		for _, sp := range pageSpans(t, r, i) {
			if rowToken.MatchString(sp.Text) && (sp.Y < margin-1 || sp.Y > pageH-margin) {
				t.Errorf("page %d: row %s at y=%.2f is outside the page body", i+1, sp.Text, sp.Y)
			}
		}
	}
}

// TestBlockBreakBeforeAvoid checks break-before: avoid on an ordinary
// block: it does not start a page while the block before it ends the
// previous one, at the top level and nested in a div.
func TestBlockBreakBeforeAvoid(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		for _, prop := range []string{"break-before:avoid", "page-break-before:avoid"} {
			t.Run(fmt.Sprintf("nested=%v/%s", wrap, prop), func(t *testing.T) {
				for fill := 15; fill <= 60; fill++ {
					body := strings.Repeat("<p>filler line</p>", fill) +
						`<p>LEADWORD</p><table style="` + prop + `"><tr><td>T1</td></tr><tr><td>T2</td></tr></table>`
					if wrap {
						body = `<div style="padding-left:1pt">` + body + `</div>`
					}
					r := renderA4(t, `<html><body>`+body+`</body></html>`)
					lead, t1 := -1, -1
					for i := range r.PageCount() {
						spans := pageSpans(t, r, i)
						if len(spansContaining(spans, "LEADWORD")) > 0 {
							lead = i
						}
						if len(spansContaining(spans, "T1")) > 0 {
							t1 = i
						}
					}
					if lead != t1 {
						t.Errorf("fill=%d: LEADWORD on page %d, table on page %d", fill, lead+1, t1+1)
					}
				}
			})
		}
	}
}

// TestNestedBlockBreakAfterAvoid checks break-after: avoid on a block
// nested in a div: the block does not end a page when the table after it
// starts the next one.
func TestNestedBlockBreakAfterAvoid(t *testing.T) {
	for _, prop := range []string{"break-after:avoid", "page-break-after:avoid"} {
		t.Run(prop, func(t *testing.T) {
			for fill := 15; fill <= 60; fill++ {
				body := `<div style="padding-left:1pt">` + strings.Repeat("<p>filler line</p>", fill) +
					`<p style="` + prop + `">LEADWORD</p><table><tr><td>T1</td></tr><tr><td>T2</td></tr></table></div>`
				r := renderA4(t, `<html><body>`+body+`</body></html>`)
				lead, t1 := -1, -1
				for i := range r.PageCount() {
					spans := pageSpans(t, r, i)
					if len(spansContaining(spans, "LEADWORD")) > 0 {
						lead = i
					}
					if len(spansContaining(spans, "T1")) > 0 {
						t1 = i
					}
				}
				if lead != t1 {
					t.Errorf("fill=%d: LEADWORD on page %d, table on page %d", fill, lead+1, t1+1)
				}
			}
		})
	}
}
