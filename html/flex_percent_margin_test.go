// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html_test

import (
	"math"
	"testing"

	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/reader"
)

// TestFlexPercentMarginsUseContentWidth pins that a flex item's percentage
// margins resolve against the container's width, not the page's. Resolved
// against the page they were too wide on any page with margins, and two
// 48% columns with a 2% margin each, which fill the row exactly, wrapped.
func TestFlexPercentMarginsUseContentWidth(t *testing.T) {
	_, r := htmlRoundtrip(t, `<html><head><style>
		body { margin: 0; }
		.row { display: flex; flex-wrap: wrap; }
		.col { width: 48%; }
	</style></head><body><div class="row">
		<div class="col" style="margin-right: 2%">LEFT</div>
		<div class="col" style="margin-left: 2%">RIGHT</div>
	</div></body></html>`, document.PageSizeLetter)

	page, err := r.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	spans, err := page.TextSpans()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]reader.TextSpan{}
	for _, s := range spans {
		found[s.Text] = s
	}
	left, right := found["LEFT"], found["RIGHT"]
	if left.Text == "" || right.Text == "" {
		t.Fatalf("columns not found in %v", spans)
	}
	if math.Abs(left.Y-right.Y) > 0.01 {
		t.Errorf("columns are on different lines: y=%.2f and y=%.2f", left.Y, right.Y)
	}
	// 48% + 2% + 2% of the content width: Letter less two 72pt margins.
	want := 0.52 * (612 - 2*72)
	if got := right.X - left.X; math.Abs(got-want) > 0.01 {
		t.Errorf("second column starts %.2fpt after the first, want %.2f", got, want)
	}
}
