// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/html"
	"github.com/carlos7ags/folio/reader"
)

// renderHTMLOn renders src on pages of size ps and parses the result.
func renderHTMLOn(t *testing.T, ps document.PageSize, src string) *reader.PdfReader {
	t.Helper()
	doc := document.NewDocument(ps)
	if err := doc.AddHTML(src, &html.Options{PageWidth: ps.Width, PageHeight: ps.Height}); err != nil {
		t.Fatal(err)
	}
	data, err := doc.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	r, err := reader.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	assertBalancedPages(t, r)
	return r
}

// pageWithText returns the index of the first page whose text contains s,
// or -1.
func pageWithText(t *testing.T, r *reader.PdfReader, s string) int {
	t.Helper()
	for i := range r.PageCount() {
		if strings.Contains(pageText(t, r, i), s) {
			return i
		}
	}
	return -1
}

// strokes returns the stroked line segments of page i as (x1, y1, x2, y2,
// line width, stroke color).
type strokeSeg struct {
	x1, y1, x2, y2, width float64
	color                 [3]float64
}

func pageStrokes(t *testing.T, r *reader.PdfReader, i int) []strokeSeg {
	t.Helper()
	p, err := r.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := p.PathOps()
	if err != nil {
		t.Fatal(err)
	}
	var segs []strokeSeg
	var cur [2]float64
	for _, op := range ops {
		switch op.Type {
		case reader.PathMove:
			cur = op.Points[0]
		case reader.PathLine:
			if op.Painted == reader.PaintStroke || op.Painted == reader.PaintFillStroke {
				end := op.Points[len(op.Points)-1]
				segs = append(segs, strokeSeg{cur[0], cur[1], end[0], end[1], op.LineWidth, op.StrokeColor})
			}
			cur = op.Points[len(op.Points)-1]
		}
	}
	return segs
}

// TestHTMLTableCellBorderTakesSpace checks that a cell's bottom border is
// part of the cell box, so the next row starts below it, and that a double
// border draws two lines of a third of its width inside that space (#523).
// Under border-collapse half of the width goes to each row.
func TestHTMLTableCellBorderTakesSpace(t *testing.T) {
	for _, model := range []string{"separate", "collapse"} {
		t.Run(model, func(t *testing.T) { testTableCellBorderTakesSpace(t, model) })
	}
}

func testTableCellBorderTakesSpace(t *testing.T, model string) {
	render := func(border string) *reader.PdfReader {
		return renderHTMLOn(t, document.PageSizeLetter, `<table style="width:100%;border-spacing:0;border-collapse:`+model+`">`+
			`<tr><td style="border-bottom:`+border+`">first row</td></tr>`+
			`<tr><td>second row</td></tr></table>`)
	}
	gap := func(r *reader.PdfReader) (first, second reader.TextSpan) {
		spans := pageSpans(t, r, 0)
		return spanNamed(t, spans, "first"), spanNamed(t, spans, "second")
	}
	f0, s0 := gap(render("none"))
	base := f0.Y - s0.Y
	for _, style := range []string{"solid", "double"} {
		r := render("8pt " + style + " #000")
		f, s := gap(r)
		if got := f.Y - s.Y; math.Abs(got-(base+8)) > 0.5 {
			t.Errorf("%s: rows %.1fpt apart, want %.1f (8pt border between them)", style, got, base+8)
		}
		var lines []strokeSeg
		for _, sg := range pageStrokes(t, r, 0) {
			if sg.y1 == sg.y2 && sg.width > 0.5 {
				lines = append(lines, sg)
			}
		}
		want := 1
		lw := 8.0
		if style == "double" {
			want, lw = 2, 8.0/3
		}
		if len(lines) != want {
			t.Fatalf("%s: %d horizontal border lines, want %d: %+v", style, len(lines), want, lines)
		}
		for _, l := range lines {
			if math.Abs(l.width-lw) > 0.05 {
				t.Errorf("%s: border line %.2fpt wide, want %.2f", style, l.width, lw)
			}
			top, bottom := l.y1+l.width/2, l.y1-l.width/2
			// "first" baseline sits above its descenders; "second"'s
			// cap height is about 0.72em above its baseline.
			if bottom < s.Y+12*0.72 || top > f.Y-12*0.25 {
				t.Errorf("%s: border line y=[%.2f, %.2f] paints over the text (first baseline %.2f, second baseline %.2f)", style, bottom, top, f.Y, s.Y)
			}
		}
		if style == "double" && len(lines) == 2 {
			if d := math.Abs(lines[0].y1 - lines[1].y1); math.Abs(d-2*8.0/3) > 0.05 {
				t.Errorf("double: lines %.2fpt apart, want %.2f", d, 2*8.0/3)
			}
		}
	}
}

// TestHTMLFlexShrinkKeepsMargins checks that shrinking flex items keep
// their horizontal margins (#524).
func TestHTMLFlexShrinkKeepsMargins(t *testing.T) {
	item := `<div style="width:150pt;margin:0 4pt;border-top:1pt solid #000">x</div>`
	r := renderHTMLOn(t, document.PageSizeLetter, `<div style="display:flex;width:556pt">`+strings.Repeat(item, 4)+`</div>`)
	var xs []float64
	for _, s := range pageSpans(t, r, 0) {
		if s.Text == "x" {
			xs = append(xs, s.X)
		}
	}
	if len(xs) != 4 {
		t.Fatalf("found %d items, want 4", len(xs))
	}
	for i, x := range xs {
		if want := 72 + 4 + float64(i)*(131+8); math.Abs(x-want) > 0.5 {
			t.Errorf("item %d at x=%.1f, want %.1f", i, x, want)
		}
	}
	var rules []strokeSeg
	for _, sg := range pageStrokes(t, r, 0) {
		if sg.y1 == sg.y2 {
			rules = append(rules, sg)
		}
	}
	if len(rules) != 4 {
		t.Fatalf("%d top borders, want 4: %+v", len(rules), rules)
	}
	for i, sg := range rules {
		left, right := min(sg.x1, sg.x2), max(sg.x1, sg.x2)
		wantL := 72 + 4 + float64(i)*(131+8)
		if math.Abs(left-wantL) > 0.5 || math.Abs(right-(wantL+131)) > 0.5 {
			t.Errorf("border %d spans x=[%.1f, %.1f], want [%.1f, %.1f]", i, left, right, wantL, wantL+131)
		}
	}
}

// TestHTMLPreservedSpaces checks that white-space: pre / pre-wrap and
// no-break spaces keep consecutive spaces (#525).
func TestHTMLPreservedSpaces(t *testing.T) {
	const adv = 7.2 // Courier 12pt
	cases := []struct {
		name, src string
		cols      int // columns from the line start to B
	}{
		{"normal", `<p style="font-family:Courier;font-size:12pt">A  B|</p>`, 2},
		{"prewrap", `<p style="font-family:Courier;font-size:12pt;white-space:pre-wrap">A  B|</p>`, 3},
		{"pre", `<p style="font-family:Courier;font-size:12pt;white-space:pre">A  B|</p>`, 3},
		{"nbsp", "<p style=\"font-family:Courier;font-size:12pt\">A\u00a0\u00a0B|</p>", 3},
		{"entity", `<p style="font-family:Courier;font-size:12pt">A&nbsp;&nbsp;B|</p>`, 3},
		{"nbsp around space", "<p style=\"font-family:Courier;font-size:12pt\">A\u00a0 \u00a0B|</p>", 4},
		{"pre indent", "<pre style=\"font-size:12pt\">A\n    B|</pre>", 4},
		{"pre single indent", "<pre style=\"font-size:12pt\">A\n B|</pre>", 1},
		{"pre-wrap indent", "<p style=\"font-family:Courier;font-size:12pt;white-space:pre-wrap\">A\n  B|</p>", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := renderHTMLOn(t, document.PageSizeLetter, tc.src)
			spans := pageSpans(t, r, 0)
			ax, bx := math.NaN(), math.NaN()
			for _, s := range spans {
				if strings.HasPrefix(s.Text, "A") {
					ax = s.X
				}
				if i := strings.Index(s.Text, "B|"); i >= 0 {
					bx = s.X + adv*float64(len([]rune(s.Text[:i])))
				}
			}
			if want := ax + adv*float64(tc.cols); math.Abs(bx-want) > 0.1 {
				t.Errorf("B at x=%.1f, want %.1f (%d columns)", bx, want, tc.cols)
			}
		})
	}
}

// TestHTMLBorderOnOuterFragmentsOnly checks that a block broken across
// pages draws its top border above its first fragment only and its bottom
// border below its last fragment only, also when the block is nested in a
// section that breaks with it (#527).
func TestHTMLBorderOnOuterFragmentsOnly(t *testing.T) {
	block := func(side string) string {
		return `<div style="border-` + side + `:2px solid red;font-size:12pt">` + strings.Repeat("palabra ", 200) + `</div>`
	}
	cases := []struct {
		name, side, src string
	}{
		{"plain top", "top", `<div style="height:560pt">filler</div>` + block("top")},
		{"plain bottom", "bottom", `<div style="height:560pt">filler</div>` + block("bottom")},
		{"section top", "top", `<div style="height:540pt">filler</div><div style="margin-top:8pt;padding:4pt"><h3>Complement</h3><div>` + block("top") + `</div></div>`},
		{"section bottom", "bottom", `<div style="height:540pt">filler</div><div style="margin-top:8pt;padding:4pt"><h3>Complement</h3><div>` + block("bottom") + `</div></div>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := renderHTMLOn(t, document.PageSizeLetter, tc.src)
			first := pageWithText(t, r, "palabra")
			if first < 0 || first == r.PageCount()-1 {
				t.Fatalf("block starts on page %d of %d, want it to break", first, r.PageCount())
			}
			want := first
			if tc.side == "bottom" {
				want = r.PageCount() - 1
			}
			for i := range r.PageCount() {
				red := 0
				for _, sg := range pageStrokes(t, r, i) {
					if sg.color == [3]float64{1, 0, 0} {
						red++
					}
				}
				if w := map[bool]int{true: 1, false: 0}[i == want]; red != w {
					t.Errorf("page %d: %d red %s rules, want %d (block on pages %d-%d)", i, red, tc.side, w, first, r.PageCount()-1)
				}
			}
		})
	}
}

// TestHTMLBreakAfterAvoidKeepsWithTable checks that an element with
// break-after: avoid (or page-break-after: avoid) moves to the next page
// with the table after it (#528).
func TestHTMLBreakAfterAvoidKeepsWithTable(t *testing.T) {
	rows := strings.Repeat(`<tr><td>row</td><td>1.00</td></tr>`, 30)
	for _, prop := range []string{"break-after:avoid", "page-break-after:avoid"} {
		src := `<div style="height:620pt">filler</div>` +
			`<p style="font-weight:bold;` + prop + `">SECTION HEADING</p>` +
			`<table style="width:100%"><thead><tr><th>A</th><th>B</th></tr></thead><tbody>` + rows + `</tbody></table>`
		r := renderHTMLOn(t, document.PageSizeLetter, src)
		if h, row := pageWithText(t, r, "SECTION HEADING"), pageWithText(t, r, "row"); h != row {
			t.Errorf("%s: heading on page %d, first row on page %d", prop, h, row)
		}
	}
}

// TestHTMLHeadingNotStrandedBeforeTable sweeps the distance from a
// heading to the page foot and checks that the heading never ends a page
// whose next page starts with the table after it (#529, #528).
func TestHTMLHeadingNotStrandedBeforeTable(t *testing.T) {
	headings := []string{
		"<h3>Heading</h3>",
		`<p style="break-after:avoid">Heading</p>`,
		`<div style="page-break-after:avoid"><b>Heading</b></div>`,
	}
	for _, heading := range headings {
		var stranded []int
		for n := 40; n <= 110; n++ {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "<p>Filler %d</p>", i)
			}
			b.WriteString(heading)
			b.WriteString("<table>")
			for i := range 30 {
				fmt.Fprintf(&b, "<tr><td>Row %d</td></tr>", i)
			}
			b.WriteString("</table>")
			r := renderHTMLOn(t, document.PageSizeA4, b.String())
			if pageWithText(t, r, "Heading") != pageWithText(t, r, "Row 0") {
				stranded = append(stranded, n)
			}
		}
		if len(stranded) > 0 {
			t.Errorf("%s stranded at N = %v", heading, stranded)
		}
	}
}

// TestHTMLMarginBoxConfined checks that @page margin-box text stays
// between the page margins: it wraps by default, and is cut with an
// ellipsis on one line under white-space: nowrap; overflow: hidden;
// text-overflow: ellipsis (#533).
func TestHTMLMarginBoxConfined(t *testing.T) {
	hdr := strings.Repeat("Alpha Beta Gamma Delta Epsilon Zeta Eta Theta - ", 3) + "Folio 0001"
	body := strings.Repeat("<p>Body line</p>", 60)
	for _, box := range []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"} {
		for _, mode := range []string{"wrap", "ellipsis"} {
			t.Run(box+"/"+mode, func(t *testing.T) {
				decl := `content:"` + hdr + `";font-size:7.5pt`
				if mode == "ellipsis" {
					decl += ";white-space:nowrap;overflow:hidden;text-overflow:ellipsis"
				}
				r := renderHTMLOn(t, document.PageSizeLetter, `<style>@page{@`+box+`{`+decl+`}}</style>`+body)
				if r.PageCount() < 2 {
					t.Fatalf("%d pages", r.PageCount())
				}
				lines := map[float64]bool{}
				var text strings.Builder
				for _, s := range pageSpans(t, r, 1) {
					if s.Y > 72 && s.Y < 792-72 {
						continue
					}
					lines[math.Round(s.Y)] = true
					text.WriteString(s.Text)
					if right := s.X + font.Helvetica.MeasureString(s.Text, 7.5); s.X < 72-0.5 || right > letterContentRight+0.5 {
						t.Errorf("margin-box span %q spans x=[%.1f, %.1f], outside [72, %d]", s.Text, s.X, right, letterContentRight)
					}
				}
				switch mode {
				case "wrap":
					if len(lines) < 2 {
						t.Errorf("margin box drawn on %d line(s), want it wrapped", len(lines))
					}
					if !strings.Contains(text.String(), "0001") {
						t.Errorf("wrapped margin box lost its end: %q", text.String())
					}
				case "ellipsis":
					if len(lines) != 1 {
						t.Errorf("margin box drawn on %d lines, want 1", len(lines))
					}
					if s := strings.TrimSpace(text.String()); !strings.HasSuffix(s, "...") && !strings.HasSuffix(s, "\u2026") {
						t.Errorf("margin box text %q does not end with an ellipsis", s)
					}
				}
			})
		}
	}
}

// TestHTMLMarginBoxesShareEdge checks that long left, center and right
// margin boxes on one page edge wrap inside their share of it without
// overlapping each other (#533).
func TestHTMLMarginBoxesShareEdge(t *testing.T) {
	long := strings.Repeat("Alpha Beta Gamma Delta ", 6)
	css := `@page{@top-left{content:"L ` + long + `";font-size:7.5pt}` +
		`@top-center{content:"C ` + long + `";font-size:7.5pt}` +
		`@top-right{content:"R ` + long + `";font-size:7.5pt}}`
	r := renderHTMLOn(t, document.PageSizeLetter, `<style>`+css+`</style><p>Body</p>`)
	type seg struct{ x0, x1 float64 }
	byLine := map[float64][]seg{}
	for _, s := range pageSpans(t, r, 0) {
		if s.Y < 792-72 {
			continue
		}
		right := s.X + font.Helvetica.MeasureString(s.Text, 7.5)
		if s.X < 72-0.5 || right > letterContentRight+0.5 {
			t.Errorf("span %q spans x=[%.1f, %.1f], outside the page margins", s.Text, s.X, right)
		}
		y := math.Round(s.Y)
		for _, o := range byLine[y] {
			if s.X < o.x1-0.5 && o.x0 < right-0.5 {
				t.Errorf("span %q x=[%.1f, %.1f] overlaps another margin box at [%.1f, %.1f]", s.Text, s.X, right, o.x0, o.x1)
			}
		}
		byLine[y] = append(byLine[y], seg{s.X, right})
	}
	if len(byLine) < 2 {
		t.Errorf("margin boxes drawn on %d line(s), want them wrapped", len(byLine))
	}
}
