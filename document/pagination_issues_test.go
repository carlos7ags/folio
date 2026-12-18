// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
	"github.com/carlos7ags/folio/reader"
)

const pagMargin = 72

func newPaginationDoc() *document.Document {
	d := document.NewDocument(document.PageSizeA4)
	d.SetMargins(layout.Margins{Top: pagMargin, Right: pagMargin, Bottom: pagMargin, Left: pagMargin})
	return d
}

func numberedWords(prefix string, n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("%s%d", prefix, i+1)
	}
	return strings.Join(w, " ")
}

// pageSpans returns the text spans of page i.
func pageSpans(t *testing.T, r *reader.PdfReader, i int) []reader.TextSpan {
	t.Helper()
	p, err := r.Page(i)
	if err != nil {
		t.Fatalf("Page(%d): %v", i, err)
	}
	assertBalancedPage(t, r, i)
	spans, err := p.TextSpans()
	if err != nil {
		t.Fatalf("TextSpans(%d): %v", i, err)
	}
	return spans
}

// pageLines returns, for each page, the first three characters of each
// text line's text, top line first — enough to name the paragraph a line
// belongs to when every word starts with its paragraph id.
func pageLines(t *testing.T, r *reader.PdfReader) [][]string {
	t.Helper()
	pages := make([][]string, r.PageCount())
	for i := range pages {
		lines := map[float64]string{}
		for _, s := range pageSpans(t, r, i) {
			if len(s.Text) >= 3 {
				lines[math.Round(s.Y)] = s.Text[:3]
			}
		}
		ys := make([]float64, 0, len(lines))
		for y := range lines {
			ys = append(ys, y)
		}
		sort.Sort(sort.Reverse(sort.Float64Slice(ys)))
		for _, y := range ys {
			pages[i] = append(pages[i], lines[y])
		}
	}
	return pages
}

// TestIssue478FirstLineStaysAboveBottomMargin reproduces issue #478: a
// paragraph starting with less than a line's room left on the page must
// move to the next page instead of placing its first line inside the
// bottom margin.
func TestIssue478FirstLineStaysAboveBottomMargin(t *testing.T) {
	d := newPaginationDoc()
	n := 0
	for i := range 40 {
		var w []string
		for range 30 + (i*37)%90 {
			n++
			w = append(w, fmt.Sprintf("w%04d", n))
		}
		d.Add(layout.NewParagraph(strings.Join(w, " "), font.Helvetica, 10).SetSpaceAfter(6))
	}
	r := writeAndParse(t, d)
	for i := range r.PageCount() {
		low := math.Inf(1)
		for _, s := range pageSpans(t, r, i) {
			if strings.HasPrefix(s.Text, "w") {
				low = math.Min(low, s.Y)
			}
		}
		if low < pagMargin {
			t.Errorf("page %d: lowest baseline %.1f is inside the %dpt bottom margin", i+1, low, pagMargin)
		}
	}
}

// TestIssue479OrphansWidows reproduces issue #479: SetOrphans and SetWidows
// must bound how a paragraph splits across pages.
func TestIssue479OrphansWidows(t *testing.T) {
	for _, lead := range []int{0, 40} {
		t.Run(fmt.Sprintf("lead%d", lead), func(t *testing.T) {
			d := newPaginationDoc()
			if lead > 0 {
				d.Add(layout.NewParagraph(strings.TrimSpace(strings.Repeat("lead ", lead)), font.Helvetica, 10))
			}
			for i := range 40 {
				var w []string
				for j := range 30 + (i*37)%90 {
					w = append(w, fmt.Sprintf("p%02d.%d", i+1, j+1))
				}
				d.Add(layout.NewParagraph(strings.Join(w, " "), font.Helvetica, 10).SetOrphans(2).SetWidows(2))
			}
			pages := pageLines(t, writeAndParse(t, d))
			splits := 0
			for i := 0; i+1 < len(pages); i++ {
				cur, next := pages[i], pages[i+1]
				if len(cur) == 0 || len(next) == 0 {
					continue
				}
				id := cur[len(cur)-1]
				if !strings.HasPrefix(id, "p") || next[0] != id {
					continue // the break falls between paragraphs
				}
				splits++
				foot, head := 0, 0
				for j := len(cur) - 1; j >= 0 && cur[j] == id; j-- {
					foot++
				}
				for j := 0; j < len(next) && next[j] == id; j++ {
					head++
				}
				if foot < 2 {
					t.Errorf("pages %d-%d: paragraph %s leaves %d line(s) at the foot, want >= 2 (orphans)", i+1, i+2, id, foot)
				}
				if head < 2 {
					t.Errorf("pages %d-%d: paragraph %s carries %d line(s) to the head, want >= 2 (widows)", i+1, i+2, id, head)
				}
			}
			if splits == 0 {
				t.Fatal("no paragraph split across a page; the test exercises nothing")
			}
		})
	}
}

// TestIssue480HeadingKeptWithNext reproduces issue #480: a heading at the
// foot of a page moves to the next page with the element after it when
// that element cannot start on the same page.
func TestIssue480HeadingKeptWithNext(t *testing.T) {
	cases := []struct {
		name   string
		before int
		next   func() layout.Element
	}{
		{"keep-together div", 920, func() layout.Element {
			return layout.NewDiv().SetKeepTogether(true).
				Add(layout.NewParagraph(numberedWords("b", 100), font.Helvetica, 10))
		}},
		{"paragraph", 1000, func() layout.Element {
			return layout.NewParagraph(numberedWords("b", 100), font.Helvetica, 10)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newPaginationDoc()
			d.Add(layout.NewParagraph(numberedWords("a", tc.before), font.Helvetica, 10))
			d.Add(layout.NewHeading("Next section", layout.H2))
			d.Add(tc.next())
			r := writeAndParse(t, d)
			heading, start := 0, 0
			for i := range r.PageCount() {
				for _, s := range pageSpans(t, r, i) {
					if s.Text == "section" && heading == 0 {
						heading = i + 1
					}
					if s.Text == "b1" && start == 0 {
						start = i + 1
					}
				}
			}
			if heading == 0 || start == 0 {
				t.Fatalf("heading on page %d, next element on page %d: text not found", heading, start)
			}
			if heading != start {
				t.Errorf("heading on page %d but the element after it starts on page %d", heading, start)
			}
			if heading < 2 {
				t.Errorf("heading on page %d; the scenario expects it pushed to page 2", heading)
			}
		})
	}
}

// gridLines writes n lines, each a word naming its item and its line, so a
// test can tell which line of which item is missing.
func gridLines(id string, n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("%sL%02d", id, i)
	}
	return strings.Join(w, "\n")
}

// gridWordsOnPage returns every word drawn on a page between its margins,
// and fails for any drawn outside them: below the bottom margin, or below
// the page itself, where a reader never sees it.
func gridWordsOnPage(t *testing.T, r *reader.PdfReader) map[string]int {
	t.Helper()
	top := document.PageSizeA4.Height - pagMargin
	seen := map[string]int{}
	for i := range r.PageCount() {
		for _, s := range pageSpans(t, r, i) {
			if s.Y < pagMargin-0.5 || s.Y > top+0.5 {
				t.Errorf("page %d: %q drawn at baseline %.1f, outside the margins [%d, %.0f]", i+1, s.Text, s.Y, pagMargin, top)
				continue
			}
			for _, w := range strings.Fields(s.Text) {
				seen[w]++
			}
		}
	}
	return seen
}

func wantGridWords(t *testing.T, seen map[string]int, words []string) {
	t.Helper()
	missing := 0
	for _, w := range words {
		if seen[w] != 1 {
			if missing < 5 {
				t.Errorf("%q drawn %d times on the pages, want once", w, seen[w])
			}
			missing++
		}
	}
	if missing > 0 {
		t.Errorf("%d of %d words not drawn once", missing, len(words))
	}
}

func twoColumnGrid() *layout.Grid {
	g := layout.NewGrid()
	g.SetTemplateColumns([]layout.GridTrack{
		{Type: layout.GridTrackPx, Value: 72},
		{Type: layout.GridTrackFr, Value: 1},
	})
	return g
}

// TestIssue511GridFirstRowMovesToTheNextPage: a grid whose first row does not
// fit in the room left on a page moves to the next page, as a paragraph
// does. It was placed anyway, below the bottom of the page, and every
// element after it was placed below that, drawn on no page.
func TestIssue511GridFirstRowMovesToTheNextPage(t *testing.T) {
	var words []string
	for i := range 20 {
		words = append(words, fmt.Sprintf("g%02d", i))
		for j := range 10 {
			words = append(words, fmt.Sprintf("g%02dL%02d", i, j))
		}
	}
	t.Run("layout", func(t *testing.T) {
		d := newPaginationDoc()
		for i := range 20 {
			id := fmt.Sprintf("g%02d", i)
			g := twoColumnGrid()
			g.AddChild(layout.NewParagraph(id, font.Helvetica, 10))
			g.AddChild(layout.NewParagraph(gridLines(id, 10), font.Helvetica, 10))
			d.Add(g)
		}
		wantGridWords(t, gridWordsOnPage(t, writeAndParse(t, d)), words)
	})
	t.Run("html", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("<html><body>")
		for i := range 20 {
			id := fmt.Sprintf("g%02d", i)
			fmt.Fprintf(&b, `<div style="display:grid;grid-template-columns:72px 1fr"><span>%s</span><div style="white-space:pre-line">%s</div></div>`, id, gridLines(id, 10))
		}
		b.WriteString("</body></html>")
		d := newPaginationDoc()
		if err := d.AddHTML(b.String(), nil); err != nil {
			t.Fatal(err)
		}
		wantGridWords(t, gridWordsOnPage(t, writeAndParse(t, d)), words)
	})
}

// TestIssue511GridItemSpanningAPageBreak: a page breaks a grid only between
// rows no item spans across. An item spanning the rows on both sides of a
// break was in neither the rows placed nor the rows carried over, and was
// drawn on no page.
func TestIssue511GridItemSpanningAPageBreak(t *testing.T) {
	d := newPaginationDoc()
	g := twoColumnGrid()
	var words []string
	for i := range 30 {
		id := fmt.Sprintf("s%02d", i)
		g.AddChild(layout.NewParagraph(id, font.Helvetica, 10))
		g.SetPlacement(3*i, layout.GridPlacement{ColStart: 1, ColEnd: 2, RowStart: 2*i + 1, RowEnd: 2*i + 3})
		words = append(words, id)
		for half := range 2 {
			rid := fmt.Sprintf("r%02d%c", i, 'a'+half)
			g.AddChild(layout.NewParagraph(gridLines(rid, 3), font.Helvetica, 10))
			g.SetPlacement(3*i+1+half, layout.GridPlacement{ColStart: 2, ColEnd: 3, RowStart: 2*i + 1 + half, RowEnd: 2*i + 2 + half})
			for j := range 3 {
				words = append(words, fmt.Sprintf("%sL%02d", rid, j))
			}
		}
	}
	d.Add(g)
	wantGridWords(t, gridWordsOnPage(t, writeAndParse(t, d)), words)
}

// TestIssue511GridRowsAfterOneTallerThanAPage: at the top of a page a first
// row taller than the page is placed, as nothing could be gained by moving
// it, and the rows after it go on to the next pages. They were placed with
// it, below the bottom of the page.
func TestIssue511GridRowsAfterOneTallerThanAPage(t *testing.T) {
	d := newPaginationDoc()
	g := twoColumnGrid()
	g.AddChild(layout.NewParagraph("tall", font.Helvetica, 10))
	g.AddChild(layout.NewParagraph(gridLines("tall", 70), font.Helvetica, 10))
	var words []string
	for i := range 20 {
		id := fmt.Sprintf("t%02d", i)
		g.AddChild(layout.NewParagraph(id, font.Helvetica, 10))
		g.AddChild(layout.NewParagraph(gridLines(id, 3), font.Helvetica, 10))
		words = append(words, id)
		for j := range 3 {
			words = append(words, fmt.Sprintf("%sL%02d", id, j))
		}
	}
	d.Add(g)
	r := writeAndParse(t, d)
	seen := map[string]int{}
	for i := range r.PageCount() {
		for _, s := range pageSpans(t, r, i) {
			if s.Y >= pagMargin-0.5 {
				for _, w := range strings.Fields(s.Text) {
					seen[w]++
				}
			}
		}
	}
	// The tall row itself overflows its page; only the rows after it are
	// held to the margins.
	wantGridWords(t, seen, words)
}

// TestIssue511GridSizedByItsContainerIsDrawn: a grid whose height is set - by
// itself, by a flex line stretching it, by a flex column growing it - or
// that is placed out of the flow is drawn, with everything beside it,
// wherever it is on the page: one whose height does not fit the room left
// moves to the next page, and one sized by its container, which plans it at
// the height it gives it, is placed where it is.
func TestIssue511GridSizedByItsContainerIsDrawn(t *testing.T) {
	grid := func(id string, n int) string {
		return fmt.Sprintf(`<div style="display:grid;width:200px;margin-top:10px"><div style="white-space:pre-line">%s</div></div>`, gridLines(id, n))
	}
	words := func(ids map[string]int) []string {
		var w []string
		for id, n := range ids {
			if n == 0 {
				w = append(w, id) // a word of its own, not lines
			}
			for j := range n {
				w = append(w, fmt.Sprintf("%sL%02d", id, j))
			}
		}
		return w
	}
	for _, tc := range []struct {
		name, body string
		ids        map[string]int
	}{
		{
			name: "stretched by a flex line",
			body: `<div style="display:flex"><div style="white-space:pre-line">` + gridLines("side", 10) + `</div>` + grid("g99", 2) + `</div>`,
			ids:  map[string]int{"side": 10, "g99": 2},
		},
		{
			name: "grown by a flex column",
			body: `<div style="display:flex;flex-direction:column;height:300px"><p>top</p>` + strings.Replace(grid("g99", 3), "display:grid;", "display:grid;flex-grow:1;", 1) + `</div>`,
			ids:  map[string]int{"g99": 3},
		},
		{
			name: "given a height of its own",
			body: `<div style="white-space:pre-line">` + gridLines("lead", 40) + `</div><div style="display:grid;height:150px"><span>g97</span></div><div style="display:grid;height:150px"><span>g98</span></div><div style="display:grid;height:150px"><span>g99</span></div>`,
			ids:  map[string]int{"g97": 0, "g98": 0, "g99": 0},
		},
		{
			name: "positioned in a box shorter than it",
			body: `<div style="position:relative;height:5px"><div style="position:absolute;top:0;left:0;display:grid;width:200px"><div style="white-space:pre-line">` + gridLines("g99", 5) + `</div></div></div>`,
			ids:  map[string]int{"g99": 5},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, lead := range []int{0, 500} {
				d := newPaginationDoc()
				html := "<html><body>"
				if lead > 0 {
					html += "<p>" + strings.Repeat("lead ", lead) + "</p>"
				}
				if err := d.AddHTML(html+tc.body+"</body></html>", nil); err != nil {
					t.Fatal(err)
				}
				wantGridWords(t, gridWordsOnPage(t, writeAndParse(t, d)), words(tc.ids))
			}
		})
	}
}

// TestIssue511GridAtThePageTopTooTallForIt: at the top of a page, where moving
// a grid gains nothing, it is broken only between rows no item spans across,
// and a grid with no such boundary is placed whole at its whole height, so
// that what follows goes below it.
func TestIssue511GridAtThePageTopTooTallForIt(t *testing.T) {
	t.Run("an item spanning the first rows", func(t *testing.T) {
		d := newPaginationDoc()
		g := twoColumnGrid()
		g.AddChild(layout.NewParagraph("s00", font.Helvetica, 10))
		g.SetPlacement(0, layout.GridPlacement{ColStart: 1, ColEnd: 2, RowStart: 1, RowEnd: 3})
		g.AddChild(layout.NewParagraph(gridLines("r00a", 40), font.Helvetica, 10))
		g.SetPlacement(1, layout.GridPlacement{ColStart: 2, ColEnd: 3, RowStart: 1, RowEnd: 2})
		g.AddChild(layout.NewParagraph(gridLines("r00b", 30), font.Helvetica, 10))
		g.SetPlacement(2, layout.GridPlacement{ColStart: 2, ColEnd: 3, RowStart: 2, RowEnd: 3})
		words := []string{"s00"}
		for i := range 10 {
			id := fmt.Sprintf("t%02d", i)
			g.AddChild(layout.NewParagraph(id, font.Helvetica, 10))
			words = append(words, id)
		}
		d.Add(g)
		r := writeAndParse(t, d)
		seen := map[string]int{}
		for i := range r.PageCount() {
			for _, s := range pageSpans(t, r, i) {
				if s.Y >= pagMargin-0.5 {
					for _, w := range strings.Fields(s.Text) {
						seen[w]++
					}
				}
			}
		}
		// The first two rows overflow their page; the item spanning them
		// and the rows after them are drawn.
		wantGridWords(t, seen, words)
	})
	t.Run("an item spanning every row", func(t *testing.T) {
		d := newPaginationDoc()
		g := twoColumnGrid()
		g.AddChild(layout.NewParagraph("s00", font.Helvetica, 10))
		g.SetPlacement(0, layout.GridPlacement{ColStart: 1, ColEnd: 2, RowStart: 1, RowEnd: 31})
		for i := range 30 {
			g.AddChild(layout.NewParagraph(gridLines(fmt.Sprintf("r%02d", i), 3), font.Helvetica, 10))
			g.SetPlacement(1+i, layout.GridPlacement{ColStart: 2, ColEnd: 3, RowStart: i + 1, RowEnd: i + 2})
		}
		d.Add(g)
		d.Add(layout.NewParagraph("after", font.Helvetica, 10))
		r := writeAndParse(t, d)
		for _, s := range pageSpans(t, r, 0) {
			if strings.Contains(s.Text, "after") {
				t.Errorf("the paragraph after the grid is drawn on the grid's page, at %.1f: the grid took only part of its height", s.Y)
			}
		}
		found := false
		for i := 1; i < r.PageCount(); i++ {
			for _, s := range pageSpans(t, r, i) {
				found = found || strings.Contains(s.Text, "after")
			}
		}
		if !found {
			t.Error("the paragraph after the grid is drawn on no later page")
		}
	})
}
