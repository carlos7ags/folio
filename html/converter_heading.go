// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html

import (
	"strings"

	"github.com/carlos7ags/folio/layout"

	"golang.org/x/net/html"
)

// convertHeading creates a layout.Heading from an <h1>-<h6> element.
func (c *converter) convertHeading(n *html.Node, style computedStyle, level layout.HeadingLevel) []layout.Element {
	// Use collectRuns instead of collectText so that inline elements
	// like <a href="..."> are preserved as styled TextRuns with LinkURI.
	runs := c.collectRuns(n, style)
	if len(runs) == 0 {
		return nil
	}

	// Apply text-transform to each run.
	for i := range runs {
		runs[i].Text = applyTextTransform(runs[i].Text, style.TextTransform)
	}

	text := collectText(n)
	stdFont, embFont := c.resolveFontPair(style)
	var h *layout.Heading
	if embFont != nil {
		h = layout.NewHeadingEmbedded(text, level, embFont)
	} else {
		h = layout.NewHeadingWithFont(text, level, stdFont, style.FontSize)
	}
	// Replace the default run with the fully styled runs from collectRuns.
	h.SetRuns(runs)
	h.SetAlign(resolveTextAlign(style))
	// The space above a heading is its CSS margin-top, which the
	// wrapper Div below applies when the heading has a margin (UA
	// defaults included). Drop the layout package's built-in spacing so
	// it is not added on top.
	h.SetSpaceBefore(0)
	if style.BookmarkLevelSet {
		h.SetBookmarkLevel(style.BookmarkLevel)
	}
	if label := resolveBookmarkLabel(style.BookmarkLabel, n, text); label != "" {
		h.SetBookmarkLabel(label)
	}
	if style.BookmarkState == "closed" {
		h.SetBookmarkClosed(true)
	}
	if style.StringSetName != "" {
		// Resolve content() to the heading's text content.
		value := style.StringSetValue
		if strings.Contains(value, "content()") {
			value = strings.ReplaceAll(value, "content()", text)
		}
		value = strings.Trim(value, `"'`)
		h.SetStringSet(style.StringSetName, value)
	}

	// Wrap in a Div if the heading has box-model properties.
	needsWrapper := style.hasBorder() || style.hasPadding() || style.hasMargin() ||
		style.BackgroundColor != nil || style.Width != nil || style.MaxWidth != nil
	if needsWrapper {
		div := layout.NewDiv()
		div.Add(h)
		applyDivStyles(div, style, c.containerWidth)
		div.SetKeepWithNext(true)
		return []layout.Element{div}
	}

	return []layout.Element{h}
}
