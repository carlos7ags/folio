// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/core"
	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/reader"
)

// firstPageContent returns the processed content of the first page of r.
func firstPageContent(t *testing.T, r *reader.PdfReader) (*reader.ContentProcessor, []reader.TextSpan, string) {
	t.Helper()
	page, err := r.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	content, err := page.ContentStream()
	if err != nil {
		t.Fatal(err)
	}
	processor := reader.NewContentProcessor(nil)
	spans := processor.Process(reader.ParseContentStream(content))
	if err := processor.Err(); err != nil {
		t.Fatal(err)
	}
	return processor, spans, string(content)
}

func spanX(t *testing.T, r *reader.PdfReader, text string) float64 {
	t.Helper()
	_, spans, _ := firstPageContent(t, r)
	for _, span := range spans {
		if strings.Contains(span.Text, text) {
			return span.X
		}
	}
	t.Fatalf("no %q in page content", text)
	return 0
}

// TestIssue497HorizontalMargins: margin-left on body, div and p moves the
// text right by their sum, and margin-right narrows the line.
func TestIssue497HorizontalMargins(t *testing.T) {
	const html = `<html><body><div><p>Margin marker</p></div></body></html>`
	_, control := htmlRoundtrip(t, html, document.PageSizeA4)
	styled := strings.Replace(html, "<html>", `<html><head><style>
body { margin-left: 24pt }
div { margin-left: 12pt }
p { margin-left: 6pt }
</style></head>`, 1)
	_, rendered := htmlRoundtrip(t, styled, document.PageSizeA4)
	delta := spanX(t, rendered, "Margin") - spanX(t, control, "Margin")
	if math.Abs(delta-42) > 0.01 {
		t.Errorf("first text moved %.2f pt horizontally, want 42 pt", delta)
	}

	// A right margin moves right-aligned text left by its width.
	const right = `<html><body><div STYLE><p style="text-align:right">Margin marker</p></div></body></html>`
	_, plain := htmlRoundtrip(t, strings.Replace(right, " STYLE", "", 1), document.PageSizeA4)
	_, inset := htmlRoundtrip(t, strings.Replace(right, "STYLE", `style="margin-right:30pt"`, 1), document.PageSizeA4)
	if delta := spanX(t, plain, "Margin") - spanX(t, inset, "Margin"); math.Abs(delta-30) > 0.01 {
		t.Errorf("right-aligned text moved %.2f pt left, want 30 pt", delta)
	}
}

// TestIssue498RasterIntrinsicSize: an unsized block image draws at its
// intrinsic size, one image pixel per CSS pixel, and still shrinks to a
// narrower container.
func TestIssue498RasterIntrinsicSize(t *testing.T) {
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewGray(image.Rect(0, 0, 160, 80))); err != nil {
		t.Fatal(err)
	}
	src := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageData.Bytes())
	for _, tc := range []struct {
		name, html string
		w, h       float64
	}{
		{"intrinsic", `<img style="display:block" src="` + src + `">`, 120, 60},
		{"narrow container", `<div style="width:60pt"><img style="display:block" src="` + src + `"></div>`, 60, 30},
		{"explicit width", `<img style="display:block;width:240pt" src="` + src + `">`, 240, 120},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rendered := htmlRoundtrip(t, `<html><body>`+tc.html+`</body></html>`, document.PageSizeA4)
			processor, _, _ := firstPageContent(t, rendered)
			images := processor.Images()
			if len(images) != 1 {
				t.Fatalf("PDF image placements = %d, want 1", len(images))
			}
			if img := images[0]; math.Abs(img.Width-tc.w) > 0.01 || math.Abs(img.Height-tc.h) > 0.01 {
				t.Errorf("image drew at %.2f x %.2f pt, want %.0f x %.0f pt", img.Width, img.Height, tc.w, tc.h)
			}
		})
	}
}

// TestIssue500InlineAnchorTargets: the id of an inline element, and of an
// empty anchor, is a named destination on the page of the block holding it.
func TestIssue500InlineAnchorTargets(t *testing.T) {
	const html = `<html><body>
<p><a href="#block">Block link</a> <a href="#empty">Empty anchor link</a>
<a href="#inline">Inline text link</a> <a href="#loose">Loose link</a></p>
<h2 id="block" style="page-break-before:always">Block heading</h2>
<p><a id="empty"></a><br>Text after empty anchor.</p>
<p>Before <span id="inline">inline text</span> after.</p>
<div>Loose <b id="loose">text</b> in a div<p>and a paragraph</p></div>
</body></html>`
	_, rendered := htmlRoundtrip(t, html, document.PageSizeA4)
	if rendered.PageCount() != 2 {
		t.Fatalf("page count = %d, want 2", rendered.PageCount())
	}
	target, err := rendered.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	var tops []float64
	for _, name := range []string{"block", "empty", "inline", "loose"} {
		dest := resolveNamedDest(t, rendered, name)
		destPage, err := rendered.ResolveObject(dest.At(0))
		if err != nil {
			t.Fatal(err)
		}
		if destPage != target.Dict() {
			t.Errorf("destination %q does not point to page 2", name)
		}
		top, ok := dest.At(3).(*core.PdfNumber)
		if !ok {
			t.Fatalf("destination %q = %v, want /XYZ left top zoom", name, dest)
		}
		tops = append(tops, top.FloatValue())
	}
	// Each target lies below the one before it.
	for i := 1; i < len(tops); i++ {
		if tops[i] >= tops[i-1] {
			t.Errorf("destination tops %v are not in document order", tops)
			break
		}
	}
}

// TestIssue507RGBAAlpha: the alpha of rgba() reaches the page as a fill
// opacity, for text and for a background.
func TestIssue507RGBAAlpha(t *testing.T) {
	for name, html := range map[string]string{
		"color":      `<p style="font-size:32pt; color: rgba(255, 0, 0, 0.2)">Text</p>`,
		"background": `<p style="font-size:32pt; background: rgba(255, 0, 0, 0.2)">Background</p>`,
		"div":        `<div style="height:20pt; background-color: rgba(255, 0, 0, 0.2)"></div>`,
		"hex":        `<div style="height:20pt; background-color: #ff000033"></div>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, rendered := htmlRoundtrip(t, `<html><body>`+html+`</body></html>`, document.PageSizeA4)
			_, _, content := firstPageContent(t, rendered)
			if !strings.Contains(content, " gs\n") {
				t.Fatalf("no graphics state set for the translucent colour:\n%s", content)
			}
			page, _ := rendered.Page(0)
			resources, err := rendered.ResolveObject(page.Dict().Get("Resources"))
			if err != nil {
				t.Fatal(err)
			}
			states, err := rendered.ResolveObject(resources.(*core.PdfDictionary).Get("ExtGState"))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, v := range states.(*core.PdfDictionary).All() {
				gs, err := rendered.ResolveObject(v)
				if err != nil {
					t.Fatal(err)
				}
				if ca, ok := gs.(*core.PdfDictionary).Get("ca").(*core.PdfNumber); ok && math.Abs(ca.FloatValue()-0.2) < 0.001 {
					found = true
				}
			}
			if !found {
				t.Error("no ExtGState with fill opacity 0.2")
			}
		})
	}

	// An opaque colour sets no graphics state.
	_, rendered := htmlRoundtrip(t, `<html><body><p style="color: rgba(255, 0, 0, 1); background: rgb(0,0,255)">Text</p></body></html>`, document.PageSizeA4)
	if _, _, content := firstPageContent(t, rendered); strings.Contains(content, " gs\n") {
		t.Error("an opaque colour set a graphics state")
	}
}

// strokes counts the stroked paths in a content stream.
func strokes(content string) int {
	n := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "S" {
			n++
		}
	}
	return n
}

// TestIssue526TableBoxBorder: a CSS border on <table> is drawn around the
// table, side by side, and not on its cells.
func TestIssue526TableBoxBorder(t *testing.T) {
	const cells = `<tr><td>A1</td><td>B1</td></tr><tr><td>A2</td><td>B2</td></tr>`
	for _, tc := range []struct {
		name, style string
		attrs       string
		want        int
	}{
		{"top and bottom", "width:100%; border-spacing:0; border-top:0.5pt solid #000; border-bottom:0.5pt solid #000", "", 2},
		{"all sides", "border:1pt solid #000", "", 4},
		{"no border", "", "", 0},
		// The border attribute still gives every cell a border.
		{"border attribute", "", ` border="1"`, 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rendered := htmlRoundtrip(t, `<html><body><table`+tc.attrs+` style="`+tc.style+`">`+cells+`</table></body></html>`, document.PageSizeA4)
			_, _, content := firstPageContent(t, rendered)
			if got := strokes(content); got != tc.want {
				t.Errorf("stroked lines = %d, want %d:\n%s", got, tc.want, content)
			}
		})
	}

	// The border hugs a table narrower than the page, and takes space:
	// the first cell's text starts inside the left border.
	_, plain := htmlRoundtrip(t, `<html><body><table>`+cells+`</table></body></html>`, document.PageSizeA4)
	_, boxed := htmlRoundtrip(t, `<html><body><table style="border-left:10pt solid #000">`+cells+`</table></body></html>`, document.PageSizeA4)
	if delta := spanX(t, boxed, "A1") - spanX(t, plain, "A1"); math.Abs(delta-10) > 0.01 {
		t.Errorf("text moved %.2f pt right of a 10pt left border, want 10 pt", delta)
	}
}
