// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"

	"github.com/carlos7ags/folio/unicode/grapheme"
)

// marginBoxEllipsis ends a margin-box line cut by text-overflow: ellipsis.
const marginBoxEllipsis = "..."

// marginBoxLineHeight is the distance between the baselines of a wrapped
// margin box's lines, as a multiple of its font size.
const marginBoxLineHeight = 1.2

// marginBoxWidths returns the widths available to the left, center and
// right margin boxes of one page edge, given the widths their text takes
// on one line (zero for an absent box) and the width of the page's content
// area. A center box stays centered on the content area, so it and the
// wider side box share the width in proportion to what they ask for when
// they do not all fit; without a center box the two side boxes share it.
func marginBoxWidths(left, center, right float64, hasCenter bool, contentWidth float64) (wl, wc, wr float64) {
	if hasCenter {
		side := max(left, right)
		if center+2*side <= contentWidth || center+side == 0 {
			wc = contentWidth - 2*side
			if side == 0 {
				wc = contentWidth
			}
		} else {
			wc = contentWidth * center / (center + 2*side)
		}
		wl = (contentWidth - min(wc, center)) / 2
		return wl, wc, wl
	}
	switch {
	case left+right <= contentWidth:
		return contentWidth - right, 0, contentWidth - left
	default:
		return contentWidth * left / (left + right), 0, contentWidth * right / (left + right)
	}
}

// marginBoxLines lays out a margin box's text in width: one line when it
// fits; otherwise cut to one line ending in an ellipsis when ellipsis is
// set, kept on one line when noWrap is set, or wrapped at spaces, with a
// word wider than the box broken between grapheme clusters.
func marginBoxLines(text string, width float64, noWrap, ellipsis bool, measure func(string) float64) []string {
	if measure(text) <= width {
		return []string{text}
	}
	if ellipsis {
		return []string{cutWithEllipsis(text, width, measure)}
	}
	if noWrap {
		return []string{text}
	}
	var lines []string
	cur := ""
	for _, w := range strings.Fields(text) {
		if cur != "" {
			if cand := cur + " " + w; measure(cand) <= width {
				cur = cand
				continue
			}
			lines = append(lines, cur)
		}
		pieces := breakToWidth(w, width, measure)
		lines = append(lines, pieces[:len(pieces)-1]...)
		cur = pieces[len(pieces)-1]
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// breakToWidth splits word into pieces no wider than width, breaking
// between grapheme clusters; a piece holds at least one cluster.
func breakToWidth(word string, width float64, measure func(string) float64) []string {
	var pieces []string
	for measure(word) > width {
		cut := grapheme.NextBreak(word, 0)
		for cut < len(word) {
			next := grapheme.NextBreak(word, cut)
			if measure(word[:next]) > width {
				break
			}
			cut = next
		}
		if cut >= len(word) {
			break
		}
		pieces = append(pieces, word[:cut])
		word = word[cut:]
	}
	return append(pieces, word)
}

// cutWithEllipsis returns the longest prefix of text, cut between grapheme
// clusters, that fits in width followed by an ellipsis.
func cutWithEllipsis(text string, width float64, measure func(string) float64) string {
	avail := width - measure(marginBoxEllipsis)
	cut := 0
	for cut < len(text) {
		next := grapheme.NextBreak(text, cut)
		if measure(text[:next]) > avail {
			break
		}
		cut = next
	}
	return strings.TrimRight(text[:cut], " ") + marginBoxEllipsis
}
