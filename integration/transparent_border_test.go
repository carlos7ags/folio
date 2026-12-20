// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"strings"
	"testing"
)

// paintOps counts the path-painting operators (stroke and fill) of page i.
func paintOps(t *testing.T, html string) int {
	t.Helper()
	ops, err := mustPage(t, renderA4(t, html), 0).ContentOps()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, op := range ops {
		switch op.Operator {
		case "S", "s", "f", "F", "f*", "B", "B*", "b", "b*":
			n++
		}
	}
	return n
}

// TestTransparentColorPaintsNothing checks every place a border-like colour
// is consumed: with a transparent colour (the keyword or zero alpha) the
// line paints nothing, and where the line takes space in layout (borders)
// the text after it sits where it would under an opaque line.
func TestTransparentColorPaintsNothing(t *testing.T) {
	cases := []struct {
		name string
		html string // COLOR is replaced by the colour under test
		// takesSpace: the line's width is part of layout.
		takesSpace bool
	}{
		{"div border", `<div style="border-top:3pt solid COLOR">TEXTWORD</div>`, true},
		{"div border-color", `<div style="border:3pt solid;border-color:COLOR">TEXTWORD</div>`, true},
		{"div rounded border", `<div style="border:3pt solid COLOR;border-radius:6pt">TEXTWORD</div>`, true},
		{"div dashed border", `<div style="border-left:3pt dashed COLOR;border-top:3pt dashed COLOR">TEXTWORD</div>`, true},
		{"separate cell border", `<table style="border-collapse:separate"><tr><td style="border-top:3pt solid COLOR">TEXTWORD</td></tr></table>`, true},
		{"collapsed cell border", `<table style="border-collapse:collapse"><tr><td style="border-top:3pt solid COLOR">TEXTWORD</td></tr></table>`, true},
		{"rounded cell border", `<table><tr><td style="border:3pt solid COLOR;border-radius:4pt">TEXTWORD</td></tr></table>`, true},
		{"outline", `<div style="outline:2pt solid COLOR">TEXTWORD</div>`, false},
		{"outline-color", `<div style="outline:2pt solid;outline-color:COLOR">TEXTWORD</div>`, false},
		{"text-decoration-color", `<p style="text-decoration:underline;text-decoration-color:COLOR">TEXTWORD</p>`, false},
		{"column-rule", `<div style="column-count:2;column-rule:1pt solid COLOR"><p>TEXTWORD</p><p>more</p><p>more</p></div>`, false},
		{"column-rule-color", `<div style="column-count:2;column-rule:1pt solid;column-rule-color:COLOR"><p>TEXTWORD</p><p>more</p><p>more</p></div>`, false},
	}
	for _, tc := range cases {
		for _, color := range []string{"transparent", "rgba(0, 0, 0, 0)", "rgb(255 0 0 / 0%)"} {
			t.Run(tc.name+"/"+color, func(t *testing.T) {
				opaque := `<html><body>` + strings.ReplaceAll(tc.html, "COLOR", "#000") + `<p>AFTERWORD</p></body></html>`
				clear := `<html><body>` + strings.ReplaceAll(tc.html, "COLOR", color) + `<p>AFTERWORD</p></body></html>`
				if n := paintOps(t, opaque); n == 0 {
					t.Fatalf("the opaque control paints nothing")
				}
				if n := paintOps(t, clear); n != 0 {
					t.Errorf("transparent %s: %d stroke/fill operators, want 0", tc.name, n)
				}
				if !tc.takesSpace {
					return
				}
				for _, word := range []string{"TEXTWORD", "AFTERWORD"} {
					got := spanY(t, pageSpans(t, renderA4(t, clear), 0), word)
					want := spanY(t, pageSpans(t, renderA4(t, opaque), 0), word)
					if got != want {
						t.Errorf("%s at y=%.2f, want %.2f: a transparent border keeps its width", word, got, want)
					}
				}
			})
		}
	}
}

// TestIssue535TransparentCellBorder is the reproduction of issue #535: of
// two cells, only the one with an opaque top border paints a line, and
// both cells' text shares a baseline.
func TestIssue535TransparentCellBorder(t *testing.T) {
	html := `<html><body><table style="width:100%;border-collapse:separate"><tr>
<td style="border-top:3pt solid transparent">LABEL</td>
<td style="border-top:3pt solid #000">FIGURE</td>
</tr></table></body></html>`
	r := renderA4(t, html)
	paths, err := mustPage(t, r, 0).PathOps()
	if err != nil {
		t.Fatal(err)
	}
	spans := pageSpans(t, r, 0)
	if spanY(t, spans, "LABEL") != spanY(t, spans, "FIGURE") {
		t.Errorf("LABEL and FIGURE baselines differ: %.2f vs %.2f", spanY(t, spans, "LABEL"), spanY(t, spans, "FIGURE"))
	}
	ops, err := mustPage(t, r, 0).ContentOps()
	if err != nil {
		t.Fatal(err)
	}
	strokes := 0
	for _, op := range ops {
		if op.Operator == "S" {
			strokes++
		}
	}
	if strokes != 1 {
		t.Errorf("%d strokes, want 1 (the opaque border only)", strokes)
	}
	// The one stroke is the right cell's: it starts at or right of the
	// page's horizontal centre.
	for _, p := range paths {
		if p.Painted != 0 && len(p.Points) > 0 && p.Points[0][0] < 595.28/2-20 {
			t.Errorf("a path is painted over the left cell: %+v", p)
		}
	}
}
