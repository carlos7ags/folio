// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"

	"github.com/carlos7ags/folio/font"
)

// HeadingLevel represents H1 through H6.
type HeadingLevel int

const (
	H1 HeadingLevel = iota + 1
	H2
	H3
	H4
	H5
	H6
)

// headingSizes maps heading level to default font size in points.
var headingSizes = [7]float64{
	0,    // unused (index 0)
	28,   // H1
	24,   // H2
	20,   // H3
	16,   // H4
	13.3, // H5
	10.7, // H6
}

// Heading is a block-level text element with a preset size based on its level.
// It renders as a bold paragraph with spacing proportional to its level.
type Heading struct {
	para           *Paragraph
	level          HeadingLevel
	bookmarkLevel  int               // CSS bookmark-level override (0 = use level, -1 = none/skip)
	bookmarkLabel  string            // CSS bookmark-label override (empty = use text)
	bookmarkClosed bool              // CSS bookmark-state: closed (collapsed in viewer)
	stringSets     map[string]string // CSS string-set values to capture
	continuation   bool              // true for the overflow half of a split heading
	spaceBefore    float64           // space above the heading when spaceBeforeSet (see SetSpaceBefore)
	spaceBeforeSet bool              // true once SetSpaceBefore replaced the built-in default
}

// NewHeading creates a heading using a standard font.
// Uses HelveticaBold by default. The font size is determined by the heading level.
func NewHeading(text string, level HeadingLevel) *Heading {
	size := headingSize(level)
	return &Heading{
		para:  NewParagraph(text, font.HelveticaBold, size),
		level: level,
	}
}

// NewHeadingWithFont creates a heading with a specific standard font.
func NewHeadingWithFont(text string, level HeadingLevel, f *font.Standard, fontSize float64) *Heading {
	return &Heading{
		para:  NewStyledParagraph(NewRun(text, f, fontSize)),
		level: level,
	}
}

// NewHeadingEmbedded creates a heading using an embedded font.
func NewHeadingEmbedded(text string, level HeadingLevel, ef *font.EmbeddedFont) *Heading {
	size := headingSize(level)
	return &Heading{
		para:  NewParagraphEmbedded(text, ef, size),
		level: level,
	}
}

// SetRuns replaces the heading's paragraph runs with the given styled
// runs. The runs argument is not mutated: NFC normalization is performed
// on a fresh copy so callers retain ownership of their input slice.
func (h *Heading) SetRuns(runs []TextRun) *Heading {
	h.para.runs = normalizeRuns(runs)
	h.para.invalidateMeasureCache()
	return h
}

// SetAlign sets the horizontal alignment.
func (h *Heading) SetAlign(a Align) *Heading {
	h.para.SetAlign(a)
	return h
}

// SetBookmarkLevel overrides the auto-detected heading level for bookmark
// generation. Level 0 means use the default heading level. This corresponds
// to the CSS bookmark-level property.
func (h *Heading) SetBookmarkLevel(level int) *Heading {
	h.bookmarkLevel = level
	return h
}

// SetBookmarkLabel overrides the heading text used in the bookmark tree.
// Empty string means use the heading's text content.
//
// The label is NFC-normalized for consistency with other layout-boundary
// inputs. Bookmark labels are PDF metadata, not flowed text, but
// normalizing here keeps the API uniform.
func (h *Heading) SetBookmarkLabel(label string) *Heading {
	h.bookmarkLabel = normalizeText(label)
	return h
}

// SetBookmarkClosed marks the heading's outline subtree as collapsed by
// default in PDF viewers. Corresponds to the CSS bookmark-state: closed
// property.
func (h *Heading) SetBookmarkClosed(closed bool) *Heading {
	h.bookmarkClosed = closed
	return h
}

// SetStringSet attaches a CSS string-set value to this heading.
// When the heading is placed during layout, the string value is captured
// and made available to margin boxes via the string() function.
func (h *Heading) SetStringSet(name, value string) *Heading {
	if h.stringSets == nil {
		h.stringSets = make(map[string]string)
	}
	h.stringSets[name] = value
	return h
}

// SetSpaceBefore sets the space reserved above the heading, in points,
// replacing the built-in default of half the level's nominal font size
// (14pt for H1, 12pt for H2, ...). Pass 0 when the vertical spacing is
// supplied by an enclosing container instead, as the HTML converter
// does for CSS margin-top. Negative values are treated as 0, matching
// Paragraph, which applies its space before only when positive.
func (h *Heading) SetSpaceBefore(pts float64) *Heading {
	h.spaceBefore = max(pts, 0)
	h.spaceBeforeSet = true
	return h
}

// spaceAbove returns the space reserved above the heading's first line.
// Continuation headings get none: the spacing belongs to the original
// heading on the starting page, not to the wrapped lines that follow.
func (h *Heading) spaceAbove() float64 {
	if h.continuation {
		return 0
	}
	if h.spaceBeforeSet {
		return h.spaceBefore
	}
	return headingSize(h.level) * 0.5
}

// Layout implements Element. Returns the heading lines with spacing.
func (h *Heading) Layout(maxWidth float64) []Line {
	lines := h.para.Layout(maxWidth)
	if len(lines) == 0 {
		return nil
	}

	// Add spacing above the heading (half the level's font size by
	// default, none for a continuation; see spaceAbove).
	lines[0].SpaceBefore += h.spaceAbove()

	// Keep the last heading line with the next element (don't orphan headings).
	lines[len(lines)-1].KeepWithNext = true

	// Set structure tag hint for tagged PDF.
	hintTag := headingTag(h.level)
	for i := range lines {
		lines[i].HintTag = hintTag
	}

	return lines
}

// headingSize returns the default font size in points for the given heading level.
func headingSize(level HeadingLevel) float64 {
	if level >= H1 && level <= H6 {
		return headingSizes[level]
	}
	return headingSizes[H1]
}

// headingTag returns the PDF structure tag for a heading level.
func headingTag(level HeadingLevel) string {
	tags := [7]string{"", "H1", "H2", "H3", "H4", "H5", "H6"}
	if level >= H1 && level <= H6 {
		return tags[level]
	}
	return "H1"
}

// text returns the heading's plain text content.
func (h *Heading) text() string {
	var parts []string
	for _, run := range h.para.runs {
		if run.Text != "" {
			parts = append(parts, run.Text)
		}
	}
	return strings.Join(parts, " ")
}

// KeepWithNext reports that the heading must not end a page on its own:
// when the element after it cannot start on the same page, the renderer
// moves the heading with it (CSS break-after: avoid, which browsers apply
// to headings by default). A continuation heading (the wrapped tail of a
// split heading) makes no such claim.
func (h *Heading) KeepWithNext() bool { return !h.continuation }

// MinWidth implements Measurable by delegating to the inner Paragraph.
func (h *Heading) MinWidth() float64 { return h.para.MinWidth() }

// MaxWidth implements Measurable by delegating to the inner Paragraph.
func (h *Heading) MaxWidth() float64 { return h.para.MaxWidth() }

// PlanLayout implements Element by delegating to the inner Paragraph
// and overriding the structure tag. When the heading wraps across a
// page break, the overflow is wrapped in a continuation Heading so
// the remaining lines on the next page keep their H1-H6 structure tag
// (see the continuation field).
func (h *Heading) PlanLayout(area LayoutArea) LayoutPlan {
	// Reserve the "space above" (half the level's font size unless
	// overridden by SetSpaceBefore) up front so the inner Paragraph
	// packs into the available height minus the spacing. Without this
	// reservation, a heading that exactly fills the remaining area
	// would report Consumed = area.Height + spacing and over-advance
	// the renderer's curY by spacing after the heading — a bug that
	// was previously masked by the multi-line overlap fixed in #132
	// and is now exposed.
	//
	// Continuation headings get no space above (see spaceAbove).
	spacing := h.spaceAbove()

	// Note: the Consumed <= area.Height bound is only tight for
	// multi-line headings. For a single-line heading whose line height
	// exceeds area.Height - spacing, Paragraph.PlanLayout's `i > 0`
	// escape hatch (see the split loop in paragraph.go) still places
	// the line, so Consumed can exceed area.Height by the overshoot.
	// That's a pre-existing degenerate case not addressed by this fix.
	innerArea := area
	innerArea.Height -= spacing
	if innerArea.Height <= 0 {
		return LayoutPlan{Status: LayoutNothing}
	}

	plan := h.para.PlanLayout(innerArea)
	if plan.Status == LayoutNothing {
		return plan
	}

	// Override structure tags from P to H1-H6. The tag must be applied
	// to every block (including continuation headings) so the tagged
	// PDF structure tree remains correct when a heading wraps across
	// pages. HeadingText and stringSets, on the other hand, are only
	// attached to the first block of the *original* heading — they
	// drive auto-bookmarks and the CSS string() capture, both of which
	// must fire exactly once per heading regardless of how many page
	// breaks the heading spans.
	//
	// bookmark-level retags the heading (h3 with bookmark-level: 1
	// becomes H1 in tagged-PDF output) but bookmark-level: none leaves
	// the natural tag in place — the element is still semantically a
	// heading; it's only excluded from the outline.
	effectiveLevel := h.level
	if h.bookmarkLevel > 0 && h.bookmarkLevel <= 6 {
		effectiveLevel = HeadingLevel(h.bookmarkLevel)
	}
	tag := headingTag(effectiveLevel)
	for i := range plan.Blocks {
		plan.Blocks[i].Tag = tag
	}
	if !h.continuation && len(plan.Blocks) > 0 {
		headingText := h.text()
		if h.bookmarkLabel != "" {
			headingText = h.bookmarkLabel
		}
		plan.Blocks[0].HeadingText = headingText
		plan.Blocks[0].BookmarkLevel = h.bookmarkLevel
		plan.Blocks[0].BookmarkClosed = h.bookmarkClosed
		if len(h.stringSets) > 0 {
			plan.Blocks[0].StringSets = h.stringSets
		}
	}

	// Shift every block down by the reserved spacing. This must apply
	// to all blocks, not just the first — a heading that wraps to
	// multiple lines produces one PlacedBlock per line, and shifting
	// only Blocks[0] would push line 0 down into line 1's space,
	// causing the wrapped lines to overprint each other (#132).
	// At a page top, render_plans normalizes the leading offset away
	// uniformly so the heading still snaps flush to the top margin.
	if spacing > 0 && len(plan.Blocks) > 0 {
		for i := range plan.Blocks {
			plan.Blocks[i].Y += spacing
		}
		plan.Consumed += spacing
	}

	// If the inner paragraph split, wrap its overflow Paragraph in a
	// continuation Heading so the remaining lines on the next page
	// keep the H1-H6 tag. The continuation intentionally inherits
	// level / bookmarkLevel / bookmarkLabel (so the tag override still
	// resolves correctly) but NOT stringSets: those are captured once
	// on the starting page. HeadingText is suppressed on continuation
	// blocks by the !h.continuation guard above, so no duplicate
	// bookmark is emitted on the continuation page.
	if plan.Status == LayoutPartial {
		if overflowPara, ok := plan.Overflow.(*Paragraph); ok {
			plan.Overflow = &Heading{
				para:           overflowPara,
				level:          h.level,
				bookmarkLevel:  h.bookmarkLevel,
				bookmarkLabel:  h.bookmarkLabel,
				bookmarkClosed: h.bookmarkClosed,
				continuation:   true,
			}
		}
	}

	return plan
}
