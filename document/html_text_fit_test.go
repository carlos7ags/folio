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
	"golang.org/x/image/font/gofont/goregular"
)

// letterContentRight is the right edge of the content box of a Letter
// page with the default one-inch margins.
const letterContentRight = 612 - 72

// renderHTML renders src on Letter pages and parses the result.
func renderHTML(t *testing.T, src string, opts *html.Options) *reader.PdfReader {
	t.Helper()
	doc := document.NewDocument(document.PageSizeLetter)
	if err := doc.AddHTML(src, opts); err != nil {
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

// spanNamed returns the first span whose text is text, or starts with it
// when kerning splits the word into several spans.
func spanNamed(t *testing.T, spans []reader.TextSpan, text string) reader.TextSpan {
	t.Helper()
	for _, s := range spans {
		if s.Text == text {
			return s
		}
	}
	for _, s := range spans {
		if s.Text != "" && strings.HasPrefix(text, s.Text) {
			return s
		}
	}
	t.Fatalf("no span %q in %+v", text, spans)
	return reader.TextSpan{}
}

// TestHTMLTableLongTokenStaysOnPage checks that a table whose first
// column holds a word wider than the page stays inside the page, with
// and without word-break.
func TestHTMLTableLongTokenStaysOnPage(t *testing.T) {
	long := strings.Repeat("ABCDEFGHIJ", 18)
	for _, rule := range []string{"", "td{word-break:break-all}", "td{word-break:break-word}"} {
		t.Run(rule, func(t *testing.T) {
			r := renderHTML(t, `<style>`+rule+`</style><table style="width:100%">
<thead><tr><th>Description</th><th>Qty</th><th>Amount</th></tr></thead>
<tbody><tr><td>`+long+`</td><td>2</td><td>$1,234.00</td></tr></tbody></table>`, nil)
			spans := pageSpans(t, r, 0)
			for _, name := range []string{"Qty", "Amount", "2"} {
				s := spanNamed(t, spans, name)
				if right := s.X + font.Helvetica.MeasureString(s.Text, 12); right > letterContentRight+0.5 {
					t.Errorf("%q ends at x=%.1f, past the content edge %d", name, right, letterContentRight)
				}
			}
			lines := map[float64]bool{}
			for _, s := range spans {
				if s.X > letterContentRight {
					t.Errorf("span %q starts at x=%.1f, past the page content", s.Text, s.X)
				}
				if s.Text != "" && strings.Contains(long, s.Text) {
					lines[math.Round(s.Y)] = true
				}
			}
			if len(lines) < 2 {
				t.Errorf("long word on %d lines, want it wrapped", len(lines))
			}
		})
	}
}

// TestHTMLBodyAbsoluteOnFirstPage checks that a body-level
// position:absolute element is drawn on the first page of a multi-page
// document, and position:fixed on every page.
func TestHTMLBodyAbsoluteOnFirstPage(t *testing.T) {
	var rows strings.Builder
	for i := range 120 {
		fmt.Fprintf(&rows, "<p>Line %d</p>", i)
	}
	r := renderHTML(t, `<div style="position:absolute;top:200px;left:100px">VOID</div>`+rows.String(), nil)
	if r.PageCount() < 2 {
		t.Fatalf("%d pages, want several", r.PageCount())
	}
	if !strings.Contains(pageText(t, r, 0), "VOID") {
		t.Error("VOID not on the first page")
	}
	if last := r.PageCount() - 1; strings.Contains(pageText(t, r, last), "VOID") {
		t.Error("VOID drawn on the last page")
	}
	void := spanNamed(t, pageSpans(t, r, 0), "VOID")
	if !strings.HasPrefix("VOID", void.Text) {
		t.Fatalf("no VOID span")
	}
	if math.Abs(void.X-75) > 0.01 {
		t.Errorf("VOID at x=%.2f, want 75 (100px)", void.X)
	}

	r = renderHTML(t, `<div style="position:fixed;top:0;left:0">DRAFT</div>`+rows.String(), nil)
	for i := range r.PageCount() {
		if !strings.Contains(pageText(t, r, i), "DRAFT") {
			t.Errorf("position:fixed not on page %d", i+1)
		}
	}
}

// TestHTMLFlexAmountNotBroken checks that the last item of a narrow
// space-between flex row keeps its amount on one line.
func TestHTMLFlexAmountNotBroken(t *testing.T) {
	r := renderHTML(t, `<div style="width:220px">
<div style="display:flex;justify-content:space-between;font-weight:bold;font-size:10pt">
<span>Total refund (includes rounding)</span><span>$100.00</span>
</div></div>`, nil)
	spans := pageSpans(t, r, 0)
	amount := spanNamed(t, spans, "$100.00")
	if right := amount.X + font.HelveticaBold.MeasureString("$100.00", 10); right > 72+165+0.5 {
		t.Errorf("amount ends at x=%.1f, past the 220px box", right)
	}
	for _, s := range spans {
		if s.Text == "$100.0" || s.Text == "0" {
			t.Errorf("amount broken: span %q", s.Text)
		}
	}
}

// TestHTMLEllipsisCutsLongWord checks that text-overflow: ellipsis cuts a
// single word wider than its box, in a div and in a table cell, and that
// overflow:hidden on a table cell clips its content.
func TestHTMLEllipsisCutsLongWord(t *testing.T) {
	long := strings.Repeat("ABCDEFGHIJ", 18)
	const props = "overflow:hidden;white-space:nowrap;text-overflow:ellipsis"
	r := renderHTML(t, `<div style="width:150px;`+props+`">`+long+`</div>`, nil)
	text := pageText(t, r, 0)
	if !strings.Contains(text, "...") || strings.Contains(text, long) {
		t.Errorf("div text = %q, want the word cut before ...", text)
	}
	dots := spanNamed(t, pageSpans(t, r, 0), "...")
	if right := dots.X + font.Helvetica.MeasureString("...", 12); right > 72+112.5+0.5 {
		t.Errorf("ellipsis ends at x=%.1f, past the 150px box", right)
	}

	r = renderHTML(t, `<table style="width:100%"><tr><td style="width:30%;`+props+`">`+long+`</td><td>next</td></tr></table>`, nil)
	spans := pageSpans(t, r, 0)
	dots = spanNamed(t, spans, "...")
	next := spanNamed(t, spans, "next")
	if right := dots.X + font.Helvetica.MeasureString("...", 12); right > next.X {
		t.Errorf("cell ellipsis ends at x=%.1f, over the next cell at %.1f", right, next.X)
	}

	r = renderHTML(t, `<table style="width:100%"><tr><td style="width:30%;overflow:hidden;white-space:nowrap">`+long+`</td><td>next</td></tr></table>`, nil)
	p, err := r.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := p.PathOps()
	if err != nil {
		t.Fatal(err)
	}
	next = spanNamed(t, pageSpans(t, r, 0), "next")
	clipped := false
	for _, op := range paths {
		if op.Painted == reader.PaintClip && op.Type == reader.PathRect && len(op.Points) == 2 {
			if right := op.Points[0][0] + op.Points[1][0]; right <= next.X {
				clipped = true
			}
		}
	}
	if !clipped {
		t.Errorf("no clip rectangle ending before the next cell at x=%.1f: %+v", next.X, paths)
	}
}

// TestHTMLFallbackFontText checks the fallback font paths end to end:
// margin boxes, decomposed accents, default-ignorable characters, and the
// spacing around '?' substitutes when no fallback font is used.
func TestHTMLFallbackFontText(t *testing.T) {
	face, err := font.ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	withFallback := &html.Options{FallbackFonts: []font.Face{face}, NoSystemFonts: true}
	noFallback := &html.Options{NoSystemFonts: true}

	r := renderHTML(t, `<style>@page { @bottom-left { content: "Foot μ Москва" } }</style><p>Body μ Москва</p>`, withFallback)
	if text := pageText(t, r, 0); !strings.Contains(text, "Foot μ Москва") || strings.Contains(text, "?") {
		t.Errorf("text = %q, want the footer in full and no substitutes", text)
	}

	r = renderHTML(t, "<p>Jose\u0301 Pen\u0303a</p>", withFallback)
	fonts := map[string]bool{}
	for _, s := range pageSpans(t, r, 0) {
		fonts[s.Font] = true
	}
	if text := pageText(t, r, 0); !strings.Contains(text, "José Peña") || len(fonts) != 1 {
		t.Errorf("text = %q in %d fonts, want José Peña in one font", text, len(fonts))
	}

	for _, opts := range []*html.Options{withFallback, noFallback} {
		r = renderHTML(t, "<p>A\u200bB\ufeffC\u2060D</p>", opts)
		spans := pageSpans(t, r, 0)
		joined := ""
		for _, s := range spans {
			joined += s.Text
		}
		if joined != "ABCD" {
			t.Errorf("drawn text = %q, want ABCD", joined)
		}
		b := spanNamed(t, spans, "BCD")
		if want := spans[0].X + font.Helvetica.MeasureString("A", 12); math.Abs(b.X-want) > 0.01 {
			t.Errorf("B at x=%.2f, want %.2f: no space at the zero width space", b.X, want)
		}
	}

	r = renderHTML(t, `<p>a μ Ω ≥ b</p>`, noFallback)
	spans := pageSpans(t, r, 0)
	if len(spans) != 5 {
		t.Fatalf("got %d spans %+v, want 5", len(spans), spans)
	}
	step := font.Helvetica.MeasureString("? ", 12)
	for i := 1; i < 4; i++ {
		if gap := spans[i+1].X - spans[i].X; math.Abs(gap-step) > 0.01 {
			t.Errorf("span %d to %d advances %.2f, want %.2f (? and a space)", i, i+1, gap, step)
		}
	}
}

// TestHTMLNoSystemFontsSameOutput checks that with NoSystemFonts and no
// configured fallback the output does not depend on the host's fonts:
// only the standard font is used.
func TestHTMLNoSystemFontsSameOutput(t *testing.T) {
	r := renderHTML(t, `<p>50 μg</p>`, &html.Options{NoSystemFonts: true})
	fonts := map[string]bool{}
	for _, s := range pageSpans(t, r, 0) {
		fonts[s.Font] = true
	}
	if text := pageText(t, r, 0); len(fonts) != 1 || !strings.Contains(text, "?") || strings.Contains(text, "μ") {
		t.Errorf("text %q in %d fonts, want μ drawn as ? in the standard font only", text, len(fonts))
	}
}

// TestHTMLZeroHeightBlockNoPageBreak checks that a zero-height block with
// text in it does not push the content after it to a new page.
func TestHTMLZeroHeightBlockNoPageBreak(t *testing.T) {
	var rows strings.Builder
	for i := range 10 {
		fmt.Fprintf(&rows, "<p>Line %d</p>", i)
	}
	r := renderHTML(t, `<div style="visibility:hidden;font-size:0.1pt;line-height:0;height:0;margin:0">hidden</div>`+rows.String(), nil)
	if r.PageCount() != 1 {
		t.Errorf("%d pages, want 1", r.PageCount())
	}
}

func BenchmarkHTMLLongTable(b *testing.B) {
	for _, rows := range []int{2000, 8000} {
		var src strings.Builder
		src.WriteString(`<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody>`)
		for i := range rows {
			fmt.Fprintf(&src, `<tr><td>row %d</td><td>x</td></tr>`, i)
		}
		src.WriteString(`</tbody></table>`)
		b.Run(fmt.Sprint(rows), func(b *testing.B) {
			for b.Loop() {
				doc := document.NewDocument(document.PageSizeLetter)
				if err := doc.AddHTML(src.String(), &html.Options{MaxElements: 50000}); err != nil {
					b.Fatal(err)
				}
				if _, err := doc.ToBytes(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
