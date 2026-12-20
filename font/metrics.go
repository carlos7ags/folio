// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"sync"
	"unicode/utf8"

	"github.com/carlos7ags/folio/unicode/grapheme"
)

// breakBufPool recycles the grapheme-boundary scratch slices used by the
// MeasureString methods, which run concurrently on shared faces.
var breakBufPool = sync.Pool{
	New: func() any {
		b := make([]int, 0, 32)
		return &b
	},
}

// TextMeasurer measures the width of text for layout purposes.
type TextMeasurer interface {
	// MeasureString returns the width of the given text in PDF points
	// at the specified font size.
	MeasureString(text string, fontSize float64) float64
}

// Ascent returns the typographic ascent for the standard font, scaled to
// the given font size in points. Values are from the PDF spec (Appendix D).
func (f *Standard) Ascent(fontSize float64) float64 {
	a := standardAscent[f.name]
	if a == 0 {
		a = 718 // Helvetica default
	}
	return float64(a) / 1000 * fontSize
}

// Descent returns the typographic descent for the standard font, scaled to
// the given font size in points. The value is positive (distance below baseline).
func (f *Standard) Descent(fontSize float64) float64 {
	d := standardDescent[f.name]
	if d == 0 {
		d = 207 // Helvetica default
	}
	return float64(d) / 1000 * fontSize
}

// Standard font ascent/descent values from the PDF spec (Appendix D).
// Ascent is the distance above the baseline, descent is the distance below
// (stored as positive values here).
var standardAscent = map[string]int{
	"Helvetica":             718,
	"Helvetica-Bold":        718,
	"Helvetica-Oblique":     718,
	"Helvetica-BoldOblique": 718,
	"Times-Roman":           683,
	"Times-Bold":            683,
	"Times-Italic":          683,
	"Times-BoldItalic":      683,
	"Courier":               629,
	"Courier-Bold":          626,
	"Courier-Oblique":       629,
	"Courier-BoldOblique":   626,
	"Symbol":                673,
	"ZapfDingbats":          677,
}

var standardDescent = map[string]int{
	"Helvetica":             207,
	"Helvetica-Bold":        207,
	"Helvetica-Oblique":     207,
	"Helvetica-BoldOblique": 207,
	"Times-Roman":           217,
	"Times-Bold":            217,
	"Times-Italic":          217,
	"Times-BoldItalic":      217,
	"Courier":               157,
	"Courier-Bold":          142,
	"Courier-Oblique":       157,
	"Courier-BoldOblique":   142,
	"Symbol":                216,
	"ZapfDingbats":          143,
}

// MeasureString implements TextMeasurer for standard fonts. The returned
// width is in PDF points and accounts for any kerning pairs the font
// supplies via Kern(), so wrapping widths agree with the advances that
// drawWordStandard emits via TJ adjustments.
//
// Cluster awareness: the advance is summed over extended grapheme
// clusters (UAX #29 §3.1.1), not per rune. Within a cluster the base
// rune contributes its full advance. Subsequent runes contribute zero
// unless they are SpacingMark (Devanagari-style vowel signs that take
// horizontal space); Extend (combining accents such as U+0301) and
// ZWJ contribute no advance, matching how they draw at zero offset on
// top of the base glyph. Kerning is applied between cluster
// boundaries, never between a base and its marks.
//
// Uses the hardcoded width tables from the PDF spec (Appendix D) and
// the AFM-derived kern pairs in standardKernPairs.
func (f *Standard) MeasureString(text string, fontSize float64) float64 {
	widths := standardWidths[f.name]
	if widths == nil {
		// Fallback: assume 600 units per char (Courier-like). Fallback fonts
		// have no kern data, so this path ignores kerning. Fallback fonts
		// also don't care about cluster composition — every byte counts as
		// one fixed-width cell.
		return float64(len(text)) * 600.0 / 1000.0 * fontSize
	}

	sym := f.symbolic()
	lookupWidth := func(r rune) float64 {
		if f.isDroppedIgnorable(r) {
			return 0
		}
		if sym != nil {
			// Symbolic fonts measure the glyph Encode selects.
			return float64(sym.runeWidth(r))
		}
		if !CanEncodeWinAnsiRune(r) {
			// Encode draws '?' for a character WinAnsi lacks.
			r = '?'
		}
		w, ok := widths[r]
		if !ok {
			w = widths[0] // .notdef / default width
			if w == 0 {
				w = 500 // reasonable default
			}
		}
		return float64(w)
	}

	var total float64
	var prevTail rune // last contributing rune of the previous cluster, for kerning
	havePrev := false

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		// First rune is the cluster base — always contributes advance.
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if havePrev {
			total += f.Kern(prevTail, baseRune)
		}
		total += lookupWidth(baseRune)
		tail := baseRune
		// Walk the remaining runes in the cluster. SpacingMarks take
		// advance (GB9a codepoints like Devanagari vowel signs). Extend
		// and ZWJ do not: they render at zero offset on the base.
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				total += lookupWidth(r)
				tail = r
			}
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)

	// Widths and kern values are in units of 1/1000 of text space.
	return total / 1000.0 * fontSize
}

// MeasureStringPrefixes returns cumulative widths at every rune boundary of
// text: element i is the width of the prefix holding the first i runes,
// bit-identical to MeasureString(prefix, fontSize) for that prefix. One walk
// computes all len(runes)+1 entries. Grapheme segmentation is prefix-stable,
// so recording the running total at each rune boundary reproduces the exact
// additions, in the same order, that an independent prefix measurement
// performs.
func (f *Standard) MeasureStringPrefixes(text string, fontSize float64) []float64 {
	runeCount := utf8.RuneCountInString(text)
	prefixes := make([]float64, runeCount+1)

	widths := standardWidths[f.name]
	if widths == nil {
		// Fallback mirrors MeasureString's single-expression byte-length
		// formula: each entry is computed fresh from the byte offset, not
		// accumulated, so the bit pattern matches an independent measure.
		idx := 0
		byteLen := 0
		for _, r := range text {
			byteLen += utf8.RuneLen(r)
			idx++
			prefixes[idx] = float64(byteLen) * 600.0 / 1000.0 * fontSize
		}
		return prefixes
	}

	sym := f.symbolic()
	lookupWidth := func(r rune) float64 {
		if f.isDroppedIgnorable(r) {
			return 0
		}
		if sym != nil {
			// Symbolic fonts measure the glyph Encode selects.
			return float64(sym.runeWidth(r))
		}
		if !CanEncodeWinAnsiRune(r) {
			// Encode draws '?' for a character WinAnsi lacks.
			r = '?'
		}
		w, ok := widths[r]
		if !ok {
			w = widths[0] // .notdef / default width
			if w == 0 {
				w = 500 // reasonable default
			}
		}
		return float64(w)
	}

	var total float64
	var prevTail rune
	havePrev := false
	idx := 0

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if havePrev {
			total += f.Kern(prevTail, baseRune)
		}
		total += lookupWidth(baseRune)
		idx++
		prefixes[idx] = total / 1000.0 * fontSize
		tail := baseRune
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				total += lookupWidth(r)
				tail = r
			}
			idx++
			prefixes[idx] = total / 1000.0 * fontSize
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)

	return prefixes
}

// PrefixFit scans text accumulating cumulative rune-boundary widths (each
// bit-identical to MeasureString of that prefix) and returns the byte length,
// rune count, and width of the longest leading run that fits maxWidth under
// the first-overflow rule used by word chunking: runes are added while the
// width including the next rune stays within maxWidth, always keeping at least
// one rune. The scan stops at the first overflow, so it is O(fit length), not
// O(len(text)).
func (f *Standard) PrefixFit(text string, fontSize, maxWidth float64) (byteLen, runeLen int, width float64) {
	widths := standardWidths[f.name]
	if widths == nil {
		// Fallback width is a single expression on the prefix byte length
		// (see MeasureString) and is non-decreasing, so the same
		// first-overflow scan applies over rune boundaries. The expression
		// must match MeasureString's left-to-right form exactly for the
		// returned width to be bit-identical.
		for i := 0; i < len(text); {
			_, size := utf8.DecodeRuneInString(text[i:])
			nb := byteLen + size
			w := float64(nb) * 600.0 / 1000.0 * fontSize
			if runeLen >= 1 && w > maxWidth {
				return byteLen, runeLen, width
			}
			byteLen, runeLen, width = nb, runeLen+1, w
			i += size
		}
		return byteLen, runeLen, width
	}

	sym := f.symbolic()
	lookupWidth := func(r rune) float64 {
		if f.isDroppedIgnorable(r) {
			return 0
		}
		if sym != nil {
			// Symbolic fonts measure the glyph Encode selects.
			return float64(sym.runeWidth(r))
		}
		if !CanEncodeWinAnsiRune(r) {
			// Encode draws '?' for a character WinAnsi lacks.
			r = '?'
		}
		w, ok := widths[r]
		if !ok {
			w = widths[0] // .notdef / default width
			if w == 0 {
				w = 500 // reasonable default
			}
		}
		return float64(w)
	}

	var total float64
	var prevTail rune
	havePrev := false
	pos := 0

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
outer:
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if havePrev {
			total += f.Kern(prevTail, baseRune)
		}
		total += lookupWidth(baseRune)
		pos += baseSize
		w := total / 1000.0 * fontSize
		if runeLen >= 1 && w > maxWidth {
			break outer
		}
		byteLen, runeLen, width = pos, runeLen+1, w
		tail := baseRune
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				total += lookupWidth(r)
				tail = r
			}
			pos += size
			w := total / 1000.0 * fontSize
			if w > maxWidth {
				break outer
			}
			byteLen, runeLen, width = pos, runeLen+1, w
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)

	return byteLen, runeLen, width
}

// lineGapper is implemented by faces that expose a recommended extra
// line-spacing metric (currently only [sfntFace], via its hhea/OS-2
// line-gap fields). Faces that don't implement it (e.g. test doubles)
// are treated as having a zero line-gap by [EmbeddedFont.NormalLineHeight].
type lineGapper interface {
	LineGap() int
}

// NormalLineHeight computes CSS `line-height: normal` for this font at
// fontSize, derived from the font's own vertical metrics
// (ascent + descent + line-gap, scaled by UnitsPerEm) rather than a flat
// multiplier. This matches how browsers resolve `normal` — fonts that
// declare a large line-gap (common for many text faces) get proportionally
// more leading than fonts that don't.
func (ef *EmbeddedFont) NormalLineHeight(fontSize float64) float64 {
	face := ef.face
	upem := face.UnitsPerEm()
	if upem == 0 {
		return fontSize * 1.2
	}
	var lineGap int
	if lg, ok := face.(lineGapper); ok {
		lineGap = lg.LineGap()
	}
	units := face.Ascent() - face.Descent() + lineGap
	if units <= 0 {
		// Zeroed or corrupt vertical metrics would stack every line.
		return fontSize * 1.2
	}
	return float64(units) / float64(upem) * fontSize
}

// MeasureString implements TextMeasurer for embedded fonts. The returned
// width is in PDF points and accounts for any kerning pairs the font
// supplies via its kern table, so wrapping widths agree with the
// advances that drawWordEmbedded emits via TJ adjustments.
//
// Cluster awareness: the advance is summed over extended grapheme
// clusters (UAX #29 §3.1.1), not per glyph. Within a cluster the base
// glyph contributes its full advance. Subsequent codepoints contribute
// zero unless they are SpacingMark (Devanagari-style vowel signs that
// take horizontal space); Extend (combining accents such as U+0301)
// and ZWJ contribute no advance, matching how GPOS mark-attachment
// positions them as zero-width glyphs over the base. Kerning is
// applied between cluster boundaries, never between a base and its
// marks.
func (ef *EmbeddedFont) MeasureString(text string, fontSize float64) float64 {
	face := ef.face
	upem := face.UnitsPerEm()
	if upem == 0 {
		return 0
	}

	var total float64
	var prevTail uint16
	havePrev := false

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if IsDefaultIgnorable(baseRune) {
			havePrev = false
			continue
		}
		baseGID := face.GlyphIndex(baseRune)
		if havePrev {
			total += float64(face.Kern(prevTail, baseGID))
		}
		total += float64(face.GlyphAdvance(baseGID))
		tail := baseGID
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				gid := face.GlyphIndex(r)
				total += float64(face.GlyphAdvance(gid))
				tail = gid
			}
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)
	return total / float64(upem) * fontSize
}

// MeasureStringPrefixes returns cumulative widths at every rune boundary of
// text, bit-identical to MeasureString(prefix, fontSize) for each prefix.
// See Standard.MeasureStringPrefixes for the prefix-stability argument.
func (ef *EmbeddedFont) MeasureStringPrefixes(text string, fontSize float64) []float64 {
	runeCount := utf8.RuneCountInString(text)
	prefixes := make([]float64, runeCount+1)

	face := ef.face
	upem := face.UnitsPerEm()
	if upem == 0 {
		// MeasureString returns 0 for every input in this case.
		return prefixes
	}

	var total float64
	var prevTail uint16
	havePrev := false
	idx := 0

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if IsDefaultIgnorable(baseRune) {
			for range cluster {
				idx++
				prefixes[idx] = total / float64(upem) * fontSize
			}
			havePrev = false
			continue
		}
		baseGID := face.GlyphIndex(baseRune)
		if havePrev {
			total += float64(face.Kern(prevTail, baseGID))
		}
		total += float64(face.GlyphAdvance(baseGID))
		idx++
		prefixes[idx] = total / float64(upem) * fontSize
		tail := baseGID
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				gid := face.GlyphIndex(r)
				total += float64(face.GlyphAdvance(gid))
				tail = gid
			}
			idx++
			prefixes[idx] = total / float64(upem) * fontSize
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)

	return prefixes
}

// PrefixFit is the embedded-font counterpart of Standard.PrefixFit: it
// returns the byte length, rune count, and width of the longest leading run of
// text that fits maxWidth under the first-overflow rule, scanning only as far
// as the break point.
func (ef *EmbeddedFont) PrefixFit(text string, fontSize, maxWidth float64) (byteLen, runeLen int, width float64) {
	face := ef.face
	upem := face.UnitsPerEm()
	if upem == 0 {
		// MeasureString returns 0 for every prefix; nothing overflows, so
		// the whole text fits as one run.
		return len(text), utf8.RuneCountInString(text), 0
	}

	var total float64
	var prevTail uint16
	havePrev := false
	pos := 0

	buf := breakBufPool.Get().(*[]int)
	breaks := grapheme.AppendBreaks((*buf)[:0], text)
outer:
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		baseRune, baseSize := utf8.DecodeRuneInString(cluster)
		if IsDefaultIgnorable(baseRune) {
			pos += len(cluster)
			byteLen, runeLen, width = pos, runeLen+utf8.RuneCountInString(cluster), total/float64(upem)*fontSize
			havePrev = false
			continue
		}
		baseGID := face.GlyphIndex(baseRune)
		if havePrev {
			total += float64(face.Kern(prevTail, baseGID))
		}
		total += float64(face.GlyphAdvance(baseGID))
		pos += baseSize
		w := total / float64(upem) * fontSize
		if runeLen >= 1 && w > maxWidth {
			break outer
		}
		byteLen, runeLen, width = pos, runeLen+1, w
		tail := baseGID
		for off := baseSize; off < len(cluster); {
			r, size := utf8.DecodeRuneInString(cluster[off:])
			if grapheme.PropertyOf(r) == grapheme.PropSpacingMark {
				gid := face.GlyphIndex(r)
				total += float64(face.GlyphAdvance(gid))
				tail = gid
			}
			pos += size
			w := total / float64(upem) * fontSize
			if w > maxWidth {
				break outer
			}
			byteLen, runeLen, width = pos, runeLen+1, w
			off += size
		}
		prevTail = tail
		havePrev = true
	}
	*buf = breaks
	breakBufPool.Put(buf)

	return byteLen, runeLen, width
}

// Kern returns the kerning adjustment between two characters in thousandths
// of a unit of text space. Standard PDF fonts have limited kerning data;
// this returns common kern pairs for Helvetica and Times families.
// Negative values mean the glyphs should be closer together.
func (f *Standard) Kern(left, right rune) float64 {
	pairs := standardKernPairs[f.name]
	if pairs == nil {
		return 0
	}
	key := kernKey{left, right}
	return float64(pairs[key])
}

// kernKey identifies a pair of characters for kern lookup.
type kernKey struct {
	left, right rune
}

// standardKernPairs provides common kerning pairs for standard fonts.
// Values are in 1/1000 of text space unit (negative = tighter).
// These are the most impactful pairs from the AFM (Adobe Font Metrics) files.
var standardKernPairs = map[string]map[kernKey]int{
	"Helvetica":             helveticaKernPairs,
	"Helvetica-Bold":        helveticaBoldKernPairs,
	"Helvetica-Oblique":     helveticaKernPairs,
	"Helvetica-BoldOblique": helveticaBoldKernPairs,
	"Times-Roman":           timesRomanKernPairs,
	"Times-Bold":            timesBoldKernPairs,
	"Times-Italic":          timesItalicKernPairs,
	"Times-BoldItalic":      timesBoldItalicKernPairs,
}

// standardWidths maps font name → (rune → width in 1/1000 units).
// Generated from Adobe AFM files — see cmd/gen-metrics.
// Kern pair data is in metrics_data.go (also generated).
var standardWidths = map[string]map[rune]int{
	"Helvetica":             helveticaWidths,
	"Helvetica-Bold":        helveticaBoldWidths,
	"Helvetica-Oblique":     helveticaWidths, // same metrics as Helvetica
	"Helvetica-BoldOblique": helveticaBoldWidths,
	"Times-Roman":           timesRomanWidths,
	"Times-Bold":            timesBoldWidths,
	"Times-Italic":          timesItalicWidths,
	"Times-BoldItalic":      timesBoldItalicWidths,
	"Courier":               courierWidths,
	"Courier-Bold":          courierWidths, // Courier is monospaced
	"Courier-Oblique":       courierWidths,
	"Courier-BoldOblique":   courierWidths,
	"Symbol":                symbolWidths,
	"ZapfDingbats":          zapfDingbatsWidths,
}
