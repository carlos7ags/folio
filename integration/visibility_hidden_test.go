// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/reader"
)

// renderA4 renders htmlSrc to an A4 PDF, checks that every page's content
// stream is balanced, and returns the parsed document.
func renderA4(t *testing.T, htmlSrc string) *reader.PdfReader {
	t.Helper()
	doc := document.NewDocument(document.PageSizeA4)
	if err := doc.AddHTML(htmlSrc, nil); err != nil {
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

// mustPage returns page i of r.
func mustPage(t *testing.T, r *reader.PdfReader, i int) *reader.PageInfo {
	t.Helper()
	p, err := r.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// textShow is one text-showing operator (Tj, TJ, ' or ") of a content
// stream: the bytes of its string operands, concatenated, and the baseline
// y of its text line matrix.
type textShow struct {
	Text string
	Y    float64
}

// pageSpans returns the text-showing operators of page i, parsed from its
// content stream. Kerning adjustments inside a TJ array do not split the
// text of the operator.
func pageSpans(t *testing.T, r *reader.PdfReader, i int) []textShow {
	t.Helper()
	ops, err := mustPage(t, r, i).ContentOps()
	if err != nil {
		t.Fatal(err)
	}
	var out []textShow
	var y float64
	for _, op := range ops {
		switch op.Operator {
		case "BT":
			y = 0
		case "Td", "TD":
			if n := len(op.Operands); n >= 2 {
				y += op.Operands[n-1].Real
			}
		case "Tm":
			if n := len(op.Operands); n >= 6 {
				y = op.Operands[n-1].Real
			}
		case "Tj", "TJ", "'", "\"":
			var sb strings.Builder
			for _, tok := range op.Operands {
				if tok.Type == reader.TokenString || tok.Type == reader.TokenHexString {
					sb.WriteString(tok.Value)
				}
			}
			out = append(out, textShow{Text: sb.String(), Y: y})
		}
	}
	return out
}

// spansContaining returns the text-showing operators whose text contains s.
func spansContaining(spans []textShow, s string) []textShow {
	var out []textShow
	for _, sp := range spans {
		if strings.Contains(sp.Text, s) {
			out = append(out, sp)
		}
	}
	return out
}

// spanY returns the baseline y of the first text-showing operator whose
// text contains s.
func spanY(t *testing.T, spans []textShow, s string) float64 {
	t.Helper()
	found := spansContaining(spans, s)
	if len(found) == 0 {
		t.Fatalf("no text operator shows %q", s)
	}
	return found[0].Y
}

// TestVisibilityHiddenEmitsNoText checks that visibility:hidden text takes
// its space but is not shown by any text operator, and that a descendant
// with visibility:visible is shown.
func TestVisibilityHiddenEmitsNoText(t *testing.T) {
	const body = `<p class="x">HIDDENWORD <span style="visibility:visible">SHOWNWORD</span></p>` +
		`<div class="x">HIDDENBLOCK<p style="visibility:visible">SHOWNBLOCK</p></div><p>AFTERWORD</p></body></html>`
	shown := renderA4(t, `<html><body>`+body)
	hidden := renderA4(t, `<html><head><style>.x { visibility: hidden }</style></head><body>`+body)

	shownSpans := pageSpans(t, shown, 0)
	hiddenSpans := pageSpans(t, hidden, 0)
	if got := spansContaining(hiddenSpans, "HIDDENWORD"); len(got) != 0 {
		t.Errorf("hidden text is shown by %d text operator(s): %+v", len(got), got)
	}
	if got := spansContaining(hiddenSpans, "HIDDENBLOCK"); len(got) != 0 {
		t.Errorf("hidden block text is shown by %d text operator(s): %+v", len(got), got)
	}
	for _, s := range []string{"SHOWNWORD", "SHOWNBLOCK"} {
		if got := spansContaining(hiddenSpans, s); len(got) != 1 {
			t.Errorf("visibility:visible descendant %s shown %d times, want 1", s, len(got))
		} else if want := spanY(t, shownSpans, s); got[0].Y != want {
			t.Errorf("visible descendant %s at y=%.2f, want %.2f", s, got[0].Y, want)
		}
	}
	// A visible descendant must not be painted through a near-zero
	// opacity: nothing on this page sets a graphics state parameter.
	ops, err := mustPage(t, hidden, 0).ContentOps()
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Operator == "gs" {
			t.Errorf("hidden content sets a graphics state (%v gs): visible descendants would be painted through it", op.Operands)
		}
	}
	if got, want := spanY(t, hiddenSpans, "AFTERWORD"), spanY(t, shownSpans, "AFTERWORD"); got != want {
		t.Errorf("text after the hidden paragraph at y=%.2f, want %.2f (hidden content keeps its space)", got, want)
	}
}

// TestVisibilityHiddenBoxPaintsNothing checks that a hidden box paints no
// border or background but keeps its border width in layout.
func TestVisibilityHiddenBoxPaintsNothing(t *testing.T) {
	const box = `<div style="border:6pt solid #ff0000;background:#0000ff;padding:4pt">BOXWORD</div><p>AFTERWORD</p>`
	shown := renderA4(t, `<html><body>`+box+`</body></html>`)
	hidden := renderA4(t, `<html><body>`+strings.Replace(box, `<div style="`, `<div style="visibility:hidden;`, 1)+`</body></html>`)

	paths, err := mustPage(t, hidden, 0).PathOps()
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range paths {
		if op.Painted == reader.PaintNone || op.Painted == reader.PaintClip {
			continue
		}
		t.Errorf("hidden box paints a path: %+v", op)
	}
	if got := spansContaining(pageSpans(t, hidden, 0), "BOXWORD"); len(got) != 0 {
		t.Errorf("hidden box text is shown: %+v", got)
	}
	if got, want := spanY(t, pageSpans(t, hidden, 0), "AFTERWORD"), spanY(t, pageSpans(t, shown, 0), "AFTERWORD"); got != want {
		t.Errorf("text after the hidden box at y=%.2f, want %.2f (border, padding and content keep their space)", got, want)
	}
}

// TestFontSizeZeroEmitsNoText checks that text at font-size 0 is not shown
// by any text operator.
func TestFontSizeZeroEmitsNoText(t *testing.T) {
	r := renderA4(t, `<html><body><p>BEFOREWORD<span style="font-size:0">ZEROWORD</span></p><p style="font-size:0">ZEROBLOCK</p></body></html>`)
	spans := pageSpans(t, r, 0)
	for _, s := range []string{"ZEROWORD", "ZEROBLOCK"} {
		if got := spansContaining(spans, s); len(got) != 0 {
			t.Errorf("font-size:0 text %q is shown by %d text operator(s): %+v", s, len(got), got)
		}
	}
	if got := spansContaining(spans, "BEFOREWORD"); len(got) != 1 {
		t.Errorf("BEFOREWORD shown %d times, want 1", len(got))
	}
}

// TestStringSetFromHiddenElement is the running-header pattern of issue
// #534: an element exists only to feed string-set. Hidden and zero-height,
// it must leave no text in the page body while the margin box shows the
// string on every page, the first included.
func TestStringSetFromHiddenElement(t *testing.T) {
	for _, hide := range []string{"visibility: hidden", "font-size: 0", "display: none"} {
		t.Run(hide, func(t *testing.T) {
			filler := strings.Repeat("<p>body line</p>", 120)
			r := renderA4(t, `<html><head><style>
.running { string-set: doc content(); `+hide+`; height: 0; margin: 0 }
@page { @top-left { content: string(doc) } }
</style></head><body><p class="running">RUNNINGTEXT</p>`+filler+`</body></html>`)
			if r.PageCount() < 2 {
				t.Fatalf("want at least 2 pages, got %d", r.PageCount())
			}
			const topMargin = 72.0
			pageH := document.PageSizeA4.Height
			for i := range r.PageCount() {
				found := spansContaining(pageSpans(t, r, i), "RUNNINGTEXT")
				if len(found) != 1 {
					t.Errorf("page %d: RUNNINGTEXT shown %d times, want once (margin box only): %+v", i+1, len(found), found)
					continue
				}
				if found[0].Y < pageH-topMargin {
					t.Errorf("page %d: RUNNINGTEXT at y=%.2f is in the page body, want it in the top margin (y >= %.2f)", i+1, found[0].Y, pageH-topMargin)
				}
			}
		})
	}
}

// testPNG is a 34x34 flat-colour PNG.
const testPNG = `data:image/png;base64,` +
	`iVBORw0KGgoAAAANSUhEUgAAACIAAAAiCAIAAAC1JZyVAAAAKklEQVR4nO3NMQ0AAAgDsAmb/y` +
	`ALDTxcTfo30z6IRqPRaDQajUaj0WguFlw+pUwg5gZxAAAAAElFTkSuQmCC`

// drawingOps counts the operators of page 0 that put marks on the page:
// text showing, path painting and XObject or inline image painting.
func drawingOps(t *testing.T, r *reader.PdfReader) int {
	t.Helper()
	ops, err := mustPage(t, r, 0).ContentOps()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, op := range ops {
		switch op.Operator {
		case "Tj", "TJ", "'", "\"", "S", "s", "f", "F", "f*", "B", "B*", "b", "b*", "Do", "sh", "BI":
			n++
		}
	}
	return n
}

// TestVisibilityHiddenDrawsNothing checks each kind of content under
// visibility: hidden: it draws nothing while the same content, visible,
// draws something, and the text after it does not move.
func TestVisibilityHiddenDrawsNothing(t *testing.T) {
	// The element of class x is the one made hidden.
	cases := []struct{ name, html string }{
		{"image", `<img class="x" src="` + testPNG + `" width="34" height="34">`},
		{"image in hidden div", `<div class="x"><img src="` + testPNG + `" width="34" height="34"></div>`},
		{"inline image", `<p class="x">a <img src="` + testPNG + `" width="20" height="20"> b</p>`},
		{"alt text", `<img class="x" alt="ALTWORD">`},
		{"svg", `<div class="x"><svg width="20" height="20"><rect width="20" height="20" fill="red"/></svg></div>`},
		{"rule", `<hr class="x">`},
		{"unordered list", `<ul class="x"><li>LISTWORD</li></ul>`},
		{"ordered list", `<ol class="x"><li>LISTWORD</li><li>LISTWORD<ul><li>NESTED</li></ul></li></ol>`},
		{"list item", `<ul><li class="x">LISTWORD</li></ul>`},
		{"heading", `<h1 class="x">HEADWORD</h1>`},
		{"pseudo element", `<p class="x b">x</p>`},
		{"table", `<table class="x" style="border-collapse:collapse"><tr><td style="border:1pt solid;background:#eee">CELLWORD</td></tr></table>`},
		{"preformatted", `<pre class="x">PREWORD</pre>`},
		{"underline and highlight", `<p><span class="x" style="text-decoration:underline;background:yellow;text-shadow:1pt 1pt red">MARKWORD</span></p>`},
		{"link", `<p><a class="x" href="https://example.com">LINKWORD</a></p>`},
	}
	const css = `<style>.b::before { content: "BEFOREWORD" }</style>`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hiddenHTML := tc.html
			shown := renderA4(t, `<html><head>`+css+`</head><body>`+tc.html+`<p>AFTERWORD</p></body></html>`)
			hidden := renderA4(t, `<html><head>`+css+`<style>.x { visibility: hidden }</style></head><body>`+hiddenHTML+`<p>AFTERWORD</p></body></html>`)
			// AFTERWORD itself is the one drawing operator left.
			if n := drawingOps(t, shown); n <= 1 {
				t.Fatalf("the visible control draws %d operators", n)
			}
			if n := drawingOps(t, hidden); n != 1 {
				t.Errorf("hidden %s: %d drawing operators, want 1 (AFTERWORD)", tc.name, n)
			}
			if got, want := spanY(t, pageSpans(t, hidden, 0), "AFTERWORD"), spanY(t, pageSpans(t, shown, 0), "AFTERWORD"); got != want {
				t.Errorf("AFTERWORD at y=%.2f, want %.2f: hidden content keeps its space", got, want)
			}
			if annots := mustPage(t, hidden, 0).Dict().Get("Annots"); annots != nil {
				t.Errorf("hidden content carries annotations: %v", annots)
			}
		})
	}
}
