// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

// invisible lays out its inner element and draws none of it.
type invisible struct {
	inner Element
}

// measurableInvisible is invisible for a Measurable inner element.
type measurableInvisible struct {
	invisible
}

// NewInvisible returns an element that takes the space of inner and draws
// nothing of it: no content, links or structure tags (CSS visibility:
// hidden on a box none of whose descendants can be visible, such as an
// image). Anchors, bookmarks and string-set values of inner are kept.
func NewInvisible(inner Element) Element {
	v := invisible{inner: inner}
	if _, ok := inner.(Measurable); ok {
		return &measurableInvisible{invisible: v}
	}
	return &v
}

// PlanLayout implements Element.
func (v *invisible) PlanLayout(area LayoutArea) LayoutPlan {
	plan := v.inner.PlanLayout(area)
	plan.Blocks = undrawn(plan.Blocks)
	if plan.Overflow != nil {
		plan.Overflow = NewInvisible(plan.Overflow)
	}
	return plan
}

func (v *invisible) unwrap() Element { return v.inner }

// MinWidth implements Measurable.
func (v *measurableInvisible) MinWidth() float64 {
	return v.inner.(Measurable).MinWidth()
}

// MaxWidth implements Measurable.
func (v *measurableInvisible) MaxWidth() float64 {
	return v.inner.(Measurable).MaxWidth()
}

// undrawn returns a copy of blocks, and of their descendants, that draws
// nothing.
func undrawn(blocks []PlacedBlock) []PlacedBlock {
	if len(blocks) == 0 {
		return blocks
	}
	out := make([]PlacedBlock, len(blocks))
	for i, b := range blocks {
		b.Draw, b.PostDraw = nil, nil
		b.Links = nil
		b.Tag, b.AltText = "", ""
		b.Children = undrawn(b.Children)
		out[i] = b
	}
	return out
}
