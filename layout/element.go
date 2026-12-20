// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "github.com/carlos7ags/folio/font"

// Align specifies horizontal text alignment.
type Align int

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
	AlignJustify
)

// Direction specifies the base text direction for bidi (bidirectional)
// layout. It controls how the Unicode Bidirectional Algorithm (UAX #9)
// resolves the paragraph embedding level and, consequently, how words
// are visually ordered on each line and which alignment default applies.
//
// DirectionAuto (the zero value) auto-detects from the first strong
// directional character in the text — Hebrew/Arabic characters produce
// RTL, Latin/CJK characters produce LTR, and text with no strong
// characters falls back to LTR.
//
// DirectionLTR and DirectionRTL set the fallback direction when the
// text contains no strong directional characters. When strong characters
// ARE present, the first strong character still determines the resolved
// direction (per UAX #9 rules P2/P3). This matches CSS `direction`
// behavior for the common case of pure-script paragraphs. Forcing a
// base level override on mixed-script text (CSS `unicode-bidi:
// bidi-override`) is not yet supported.
type Direction int

const (
	DirectionAuto Direction = iota // detect from first strong character (default)
	DirectionLTR                   // left-to-right fallback
	DirectionRTL                   // right-to-left fallback
)

// ColorSpace identifies the color space of a Color value.
type ColorSpace int

const (
	ColorSpaceRGB  ColorSpace = iota // DeviceRGB (default)
	ColorSpaceCMYK                   // DeviceCMYK
)

// Color represents a color value. The zero value is RGB black.
// Use RGB(), CMYK(), Gray(), or Hex() constructors to create colors.
type Color struct {
	R, G, B    float64    // RGB components (0-1), used when Space == ColorSpaceRGB
	C, M, Y, K float64    // CMYK components (0-1), used when Space == ColorSpaceCMYK
	Space      ColorSpace // color space (default: RGB)
	// Alpha is the opacity of a translucent colour, strictly between 0
	// and 1. Zero (the default) and 1 both mean opaque. Text and
	// background fills honour it; strokes are drawn opaque.
	Alpha float64
}

// Common color constants.
var (
	ColorBlack     = Color{R: 0, G: 0, B: 0}
	ColorWhite     = Color{R: 1, G: 1, B: 1}
	ColorRed       = Color{R: 1, G: 0, B: 0}
	ColorGreen     = Color{R: 0, G: 0.5, B: 0}
	ColorBlue      = Color{R: 0, G: 0, B: 1}
	ColorYellow    = Color{R: 1, G: 1, B: 0}
	ColorCyan      = Color{R: 0, G: 1, B: 1}
	ColorMagenta   = Color{R: 1, G: 0, B: 1}
	ColorGray      = Color{R: 0.5, G: 0.5, B: 0.5}
	ColorLightGray = Color{R: 0.75, G: 0.75, B: 0.75}
	ColorDarkGray  = Color{R: 0.25, G: 0.25, B: 0.25}
	ColorOrange    = Color{R: 1, G: 0.647, B: 0}
	ColorNavy      = Color{R: 0, G: 0, B: 0.5}
	ColorMaroon    = Color{R: 0.5, G: 0, B: 0}
	ColorPurple    = Color{R: 0.5, G: 0, B: 0.5}
	ColorTeal      = Color{R: 0, G: 0.5, B: 0.5}
)

// RGB creates a Color from values in [0, 1].
func RGB(r, g, b float64) Color {
	return Color{R: r, G: g, B: b}
}

// CMYK creates a DeviceCMYK color from values in [0, 1].
func CMYK(c, m, y, k float64) Color {
	return Color{C: c, M: m, Y: y, K: k, Space: ColorSpaceCMYK}
}

// Gray creates a grayscale Color from a single value in [0, 1]
// where 0 is black and 1 is white.
func Gray(v float64) Color {
	return Color{R: v, G: v, B: v}
}

// Hex creates a Color from a hex string like "#FF8800" or "FF8800".
func Hex(hex string) Color {
	if len(hex) > 0 && hex[0] == '#' {
		hex = hex[1:]
	}
	if len(hex) != 6 {
		return ColorBlack
	}
	r := hexByte(hex[0:2])
	g := hexByte(hex[2:4])
	b := hexByte(hex[4:6])
	return Color{R: float64(r) / 255, G: float64(g) / 255, B: float64(b) / 255}
}

// hexByte parses a two-character hexadecimal string into a byte.
func hexByte(s string) byte {
	var v byte
	for _, c := range []byte(s) {
		v <<= 4
		switch {
		case c >= '0' && c <= '9':
			v |= c - '0'
		case c >= 'a' && c <= 'f':
			v |= c - 'a' + 10
		case c >= 'A' && c <= 'F':
			v |= c - 'A' + 10
		}
	}
	return v
}

// TextRun is a styled span of text within a paragraph.
// A paragraph is composed of one or more runs, each with its own
// font, size, and color. Runs flow together: the text of consecutive
// runs is concatenated and word-wrapped as a unit.
//
// When InlineElement is set, this run represents an inline element
// (image, SVG, or any display:inline-block element) rather than text.
// The element flows within the paragraph like a word, participating in
// word-wrapping and line-height calculations. Text, Font, and other
// text-specific fields are ignored for inline element runs.
type TextRun struct {
	Text            string
	Font            *font.Standard
	Embedded        *font.EmbeddedFont
	FontSize        float64
	Color           Color
	Decoration      TextDecoration
	DecorationColor *Color  // if non-nil, decoration uses this color instead of text Color
	DecorationStyle string  // "solid" (default), "dashed", "dotted", "double", "wavy"
	LetterSpacing   float64 // extra space between characters (points, from CSS letter-spacing)
	WordSpacing     float64 // extra space between words (points, from CSS word-spacing)
	BaselineShift   float64 // vertical offset in points (positive = up for super, negative = down for sub)
	LinkURI         string  // if non-empty, this run is part of a hyperlink
	// LinkDest is a named destination inside this document (the fragment
	// of an <a href="#id">, without the '#'). It is mutually exclusive
	// with LinkURI: a bare fragment is not a URI, and emitting it as a
	// /URI action produces a link that resolves to nothing in a viewer.
	LinkDest        string
	TextShadow      *TextShadow // if non-nil, draws a shadow behind the text
	BackgroundColor *Color      // if non-nil, a highlight rectangle is drawn behind the text
	// NoWrap marks this run as coming from a CSS white-space:nowrap context
	// (which is an inherited property, so it can be set on an inline element
	// rather than the block). The converter uses it to decide whether a
	// whole paragraph should be laid out nowrap; see Paragraph.SetNoWrap.
	NoWrap bool
	// InlineElement holds a layout element (e.g. ImageElement, SVGElement,
	// Div) that should flow inline within the paragraph. When set, text
	// fields are ignored and the element is measured and rendered as an
	// inline-block word during paragraph layout.
	InlineElement Element

	// Hidden marks text that takes its space in layout and draws nothing:
	// no text-showing operator, decoration, highlight or shadow (CSS
	// visibility: hidden). An InlineElement is not affected.
	Hidden bool

	// IsLineBreak marks this run as a forced line break (from <br>).
	// When set, Text, Font, and other text fields are ignored. The run
	// is consumed by splitRunsAtBr to split a paragraph at the break
	// point. This field replaces the previous magic-string convention
	// of TextRun{Text: "\n"} with nil Font.
	IsLineBreak bool
}

// NewRun creates a TextRun with a standard font.
func NewRun(text string, f *font.Standard, fontSize float64) TextRun {
	return TextRun{Text: normalizeText(text), Font: f, FontSize: fontSize}
}

// NewRunEmbedded creates a TextRun with an embedded font.
func NewRunEmbedded(text string, ef *font.EmbeddedFont, fontSize float64) TextRun {
	return TextRun{Text: normalizeText(text), Embedded: ef, FontSize: fontSize}
}

// RunInline creates a TextRun that represents an inline element.
// The element will be measured and rendered as an inline-block word
// during paragraph layout, flowing with surrounding text.
func RunInline(el Element) TextRun {
	return TextRun{InlineElement: el}
}

// WithColor returns a copy of the run with the given color.
func (r TextRun) WithColor(c Color) TextRun {
	r.Color = c
	return r
}

// WithUnderline returns a copy of the run with underline decoration.
func (r TextRun) WithUnderline() TextRun {
	r.Decoration |= DecorationUnderline
	return r
}

// WithStrikethrough returns a copy of the run with strikethrough decoration.
func (r TextRun) WithStrikethrough() TextRun {
	r.Decoration |= DecorationStrikethrough
	return r
}

// WithDecoration returns a copy of the run with the given decoration flags.
func (r TextRun) WithDecoration(d TextDecoration) TextRun {
	r.Decoration |= d
	return r
}

// WithLinkURI returns a copy of the run marked as a hyperlink.
// Words from this run will produce a clickable annotation in the PDF.
func (r TextRun) WithLinkURI(uri string) TextRun {
	r.LinkURI = uri
	return r
}

// WithLinkDest returns a copy of the run marked as a link to a named
// destination within this document. Words from this run produce a
// clickable annotation that navigates to destName.
func (r TextRun) WithLinkDest(destName string) TextRun {
	r.LinkDest = destName
	return r
}

// WithBackgroundColor returns a copy of the run with a highlight background.
// A filled rectangle of the given color is drawn behind the text.
func (r TextRun) WithBackgroundColor(c Color) TextRun {
	r.BackgroundColor = &c
	return r
}

// Element is anything the layout engine can render into a page.
// It computes a height-aware layout plan within a given area,
// supporting content splitting across pages via overflow.
type Element interface {
	// PlanLayout computes the layout within the given area.
	// The implementation must not mutate the receiver.
	// If the element doesn't fit entirely, it returns LayoutPartial
	// with Overflow set to a new element containing the remainder.
	PlanLayout(area LayoutArea) LayoutPlan
}

// VAlign specifies vertical alignment within a container (e.g. table cell).
type VAlign int

const (
	VAlignTop VAlign = iota // default
	VAlignMiddle
	VAlignBottom
)

// TextShadow represents a CSS text-shadow effect.
type TextShadow struct {
	OffsetX float64 // horizontal offset (positive = right)
	OffsetY float64 // vertical offset (positive = down in CSS, converted to PDF up)
	Blur    float64 // blur radius (approximated via opacity)
	Color   Color   // shadow color
}

// TextDecoration is a bitset of CSS text-decoration-line values.
// Multiple decorations can apply to the same run simultaneously
// (`text-decoration: underline overline`).
type TextDecoration int

const (
	DecorationNone          TextDecoration = 0
	DecorationUnderline     TextDecoration = 1 << 0
	DecorationStrikethrough TextDecoration = 1 << 1
	DecorationOverline      TextDecoration = 1 << 2
)

// Line is a single horizontal line produced by layout.
// It carries enough information for the renderer to emit PDF operators.
type Line struct {
	Words        []Word              // the words on this line (nil for table rows)
	Width        float64             // actual content width (sum of word widths + spaces)
	Height       float64             // line height (fontSize * leading)
	SpaceW       float64             // default space width (used for single-font lines)
	Align        Align               // alignment for this line
	IsLast       bool                // true if this is the last line of a paragraph (justify→left)
	tableRow     *tableRowRef        // non-nil if this line is a table row
	imageRef     *imageLayoutRef     // non-nil if this line is an image
	listRef      *listLayoutRef      // non-nil if this line is a list item
	columnsRef   *columnsLayoutRef   // non-nil if this line is a columns row
	divRef       *divLayoutRef       // non-nil if this line is a div container
	separatorRef *separatorLayoutRef // non-nil if this line is a horizontal rule
	linkRef      *linkLayoutRef      // non-nil if this line is a clickable link

	// logicalWords holds a paragraph line's words in logical (reading)
	// order before bidi reordering; Words is the visual order. Nil when
	// the line did not come from Paragraph.Layout.
	logicalWords []Word

	// Box model fields.
	SpaceBefore  float64 // extra vertical space before this line (points)
	SpaceAfterV  float64 // extra vertical space after this line (points)
	Background   *Color  // if non-nil, fill rect behind this line
	KeepWithNext bool    // don't page-break between this line and the next
	areaBreak    bool    // if true, force a new page before subsequent content

	// Tagged PDF fields.
	StructTag string // if non-empty, wrap content in BDC/EMC with this tag
	MCID      int    // marked content ID (-1 = unassigned; set by document layer)
	Tagged    bool   // whether this line should emit marked content operators
	HintTag   string // element-provided tag override (e.g. "H1" for headings)
}

// Word is a measured chunk of text (no spaces).
type Word struct {
	Text  string
	Width float64
	// Font info needed by the renderer to emit Tf/Tj operators.
	Font            *font.Standard
	Embedded        *font.EmbeddedFont
	FontSize        float64
	Color           Color
	Decoration      TextDecoration
	DecorationColor *Color // if non-nil, decoration uses this color
	DecorationStyle string // "solid", "dashed", "dotted", "double", "wavy"
	// SpaceAfter is the width of a space character in this word's font/size.
	// Used to compute the gap to the next word when fonts differ.
	SpaceAfter    float64
	LetterSpacing float64 // extra inter-character space (Tc operator)
	WordSpacing   float64 // extra inter-word space added to SpaceAfter
	BaselineShift float64 // vertical offset (positive = up, negative = down)

	TextShadow *TextShadow // if non-nil, draws a shadow behind the text

	// LineBreak forces a new line before this word during word-wrapping.
	// Used to honor explicit \n characters in paragraph text.
	LineBreak bool

	// HyphenatedBoundary marks this word as one half of a hyphenated word
	// pair produced by hyphenateWord. Set on both the prefix (with trailing
	// hyphen) and suffix. When cloneWithWords encounters two consecutive
	// words that both carry HyphenatedBoundary, it recombines them back to
	// the original unhyphenated word. Not propagated to TextRun.
	HyphenatedBoundary bool

	// OriginalText holds the pre-shaping Unicode text for this word when a
	// shaper (currently ShapeArabic) substituted glyph-form codepoints. The
	// renderer wraps such words in an ISO 32000-2 §14.9.4 /Span /ActualText
	// marked-content sequence so that copy/paste and accessibility tools
	// recover the original codepoints rather than the shaped Presentation
	// Forms-B substitutions. Empty when no shaping happened. Words split by
	// breakLongWords lose this field on subsequent chunks because there is
	// no per-chunk slice of the original text.
	OriginalText string

	// LinkURI is the hyperlink target for this word. If non-empty, the
	// renderer creates a link annotation covering this word's area.
	LinkURI string

	// LinkDest is the named destination inside this document that this
	// word links to. Mutually exclusive with LinkURI; carries the
	// fragment of an <a href="#id"> so the renderer can emit a /Dest
	// instead of a /URI action that would navigate nowhere.
	LinkDest string

	// BackgroundColor, if non-nil, draws a filled highlight rectangle
	// behind this word before rendering the text.
	BackgroundColor *Color

	// Hidden words take their width in the line and draw nothing (see
	// TextRun.Hidden).
	Hidden bool

	// InlineBlock fields: when set, this Word represents an inline-block
	// element (e.g., a Div) that flows within a paragraph like a "big word".
	InlineBlock  Element // the layout element to render instead of text
	InlineWidth  float64 // pre-measured width of the inline block
	InlineHeight float64 // pre-measured height of the inline block

	// GIDs carries a shaper-produced glyph ID stream for complex scripts
	// whose output cannot be represented as Unicode codepoints. The
	// Devanagari shaper (layout/indic.go) emits GIDs here after running
	// the OpenType Indic shaping pipeline; the draw path emits these
	// GIDs as an Identity-H hex string via Tj instead of walking Text.
	//
	// When GIDs is non-nil, Text still holds the post-reordering logical
	// text (used for copy/paste fallbacks), and OriginalText holds the
	// pre-shaping Unicode for ActualText marked-content recovery. Most
	// words leave this field nil; only Devanagari (and future Indic)
	// words set it, so the existing rune-based path is undisturbed.
	GIDs []uint16

	// logicalText is set by resolveLineBidi when it rewrote Text into
	// visual (painting) order: it holds Text as it was before, in logical
	// order. visualRTL reports that Text is exactly logicalText reversed
	// by grapheme cluster with brackets mirrored (a uniformly RTL word),
	// so passes that need logical order — kashida insertion — can undo
	// and redo the transform. Both are zero for words bidi left alone.
	logicalText string
	visualRTL   bool
}
