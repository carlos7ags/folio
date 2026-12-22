// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "math"

// floatContext tracks floats placed within a single block container's content
// coordinate space (Y increases downward, origin at the content-box top-left).
// It records each float's vertical extent [top, bottom], so queries can be
// answered at any Y. This lets a Div lay out in-flow children beside its own
// floats and grow to enclose them (a pragmatic display:flow-root model). The
// body flow in render_plans.go measures the extents from its current position
// instead, and asks at Y 0.
type floatContext struct {
	floats []placedFloat
}

// floatTolerance absorbs rounding in widths and heights that add up exactly,
// such as three columns of 33.333% or two floats of the same height.
const floatTolerance = 0.01

// placedFloat is one float occupying [top, bottom] on a given side.
type placedFloat struct {
	side    FloatSide
	edge    float64 // how far it reaches into the container from its side
	boxEdge float64 // the same without the gaps between floats and text
	cssEdge float64 // the same with floats as narrow as CSS makes them
	top     float64
	bottom  float64
}

// rowTop returns the first Y, from atY down, where a float fits beside the
// floats already placed (CSS 2.1 section 9.5.1). A float never starts above an
// earlier one. Beside a float on its side it has to stay in the container, and
// beside one on the other side it must not run into it. A float drawn wider than
// CSS makes it counts with its CSS width, but the next one on its side starts
// after the drawn box, so none follows a box as wide as the line.
func (fc *floatContext) rowTop(fi *floatBlockInfo, containerWidth, atY float64) float64 {
	y := atY
	if n := len(fc.floats); n > 0 {
		y = max(y, fc.floats[n-1].top)
	}
	other := FloatLeft
	if fi.side == FloatLeft {
		other = FloatRight
	}
	limit := containerWidth + floatTolerance
	for {
		same, opposite := fc.reach(fi.side, y), fc.reach(other, y)
		if (same.boxEdge == 0 || same.boxEdge < containerWidth-floatTolerance && same.boxEdge+fi.cssWidth <= limit) &&
			(opposite.cssEdge == 0 || same.cssEdge+fi.cssWidth+opposite.cssEdge <= limit) {
			return y
		}
		next := math.Inf(1)
		for _, f := range fc.floats {
			if f.bottom > y {
				next = min(next, f.bottom)
			}
		}
		y = next
	}
}

// findRow returns the Y of the first row with room beside the other floats for
// a float planned in the area at atY. The plan becomes LayoutNothing when the
// float is taller than the area below that Y: it moves whole to the next page.
// Laying it out again for the height that is left would double the work at
// every level of nested floats.
func (fc *floatContext) findRow(plan LayoutPlan, area LayoutArea, atY float64) (LayoutPlan, float64) {
	if plan.Status == LayoutNothing {
		return plan, atY
	}
	fi := plan.Blocks[0].floatInfo
	top := fc.rowTop(fi, area.Width, atY)
	if top > atY && fi.height > area.Height+atY-top+floatTolerance {
		plan = LayoutPlan{Status: LayoutNothing}
	}
	return plan, top
}

// place registers a float starting at atY and returns the horizontal shift
// needed so same-side floats stack instead of overlap (left floats accumulate
// from the left, right floats from the right).
func (fc *floatContext) place(fi *floatBlockInfo, atY float64) float64 {
	beside := fc.reach(fi.side, atY)
	fc.floats = append(fc.floats, placedFloat{
		side:    fi.side,
		edge:    beside.edge + fi.floatWidth,
		boxEdge: beside.boxEdge + fi.boxWidth,
		cssEdge: beside.cssEdge + fi.cssWidth,
		top:     atY,
		bottom:  atY + fi.height,
	})
	return beside.edge
}

// reach returns the float that reaches furthest from the given side, among
// those that end below atY.
func (fc *floatContext) reach(side FloatSide, atY float64) (furthest placedFloat) {
	for _, f := range fc.floats {
		if f.side == side && f.bottom > atY+floatTolerance && f.edge > furthest.edge {
			furthest = f
		}
	}
	return furthest
}

// available returns the width remaining for in-flow content that starts at
// atY, plus how far the LEFT floats reach as leftOffset. A row of floats
// further down counts too, as the content may extend down to it. When no
// float ends below atY it returns (containerWidth, 0).
func (fc *floatContext) available(containerWidth, atY float64) (width, leftOffset float64) {
	off := fc.reach(FloatLeft, atY).edge
	w := containerWidth - off - fc.reach(FloatRight, atY).edge
	if w < 0 {
		w = 0
	}
	// Clamp leftOffset so it never pushes content past the container's right
	// edge when left floats are wider than the container.
	if off > containerWidth {
		off = containerWidth
	}
	return w, off
}

// clear returns the Y below the matching floats still active at atY for a CSS
// clear value ("left", "right", "both"); the max bottom of those floats, or
// atY when none match.
func (fc *floatContext) clear(value string, atY float64) float64 {
	newY := atY
	for _, f := range fc.floats {
		if f.bottom <= atY {
			continue
		}
		match := value == "both" ||
			(value == "left" && f.side == FloatLeft) ||
			(value == "right" && f.side == FloatRight)
		if match && f.bottom > newY {
			newY = f.bottom
		}
	}
	return newY
}

// dropBelowAll returns the Y below ALL floats active at atY (max bottom), or
// atY when none are active. Floats in a row further down are not active yet.
func (fc *floatContext) dropBelowAll(atY float64) float64 {
	newY := atY
	for _, f := range fc.floats {
		if f.top > atY || f.bottom <= atY {
			continue
		}
		if f.bottom > newY {
			newY = f.bottom
		}
	}
	return newY
}

// blockTop returns the Y, from atY down, of an in-flow block. Where the block
// cannot be made narrow enough to fit beside the floats it goes below all of
// them, also past a gap beside the taller ones. There it may fit beside the next
// row.
func (fc *floatContext) blockTop(elem Element, containerWidth, atY float64) float64 {
	minWidth := 0.0
	if m, ok := elem.(Measurable); ok {
		minWidth = m.MinWidth()
	}
	minWidth = max(minWidth, tableMinWidth(elem))
	y := atY
	for {
		width, _ := fc.available(containerWidth, y)
		next := fc.dropBelowAll(y)
		if minWidth <= width+0.01 || next <= y {
			return y
		}
		y = next
	}
}

// tableMinWidth returns the width that the tables in elem need. MinWidth leaves
// them out.
func tableMinWidth(elem Element) float64 {
	switch e := baseElement(elem).(type) {
	case *Table:
		return e.minContentWidth()
	case *Div:
		w := 0.0
		for _, child := range e.elements {
			w = max(w, tableMinWidth(child))
		}
		return w + e.padding.Left + e.padding.Right + e.marginLeft + e.marginRight
	}
	return 0
}

// lowestBottom returns the maximum bottom across ALL placed floats, or 0 when
// empty. Used to grow the container to enclose its floats.
func (fc *floatContext) lowestBottom() float64 {
	low := 0.0
	for _, f := range fc.floats {
		if f.bottom > low {
			low = f.bottom
		}
	}
	return low
}
