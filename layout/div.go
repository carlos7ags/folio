// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import folioimage "github.com/carlos7ags/folio/image"

// ResolvableLength is a length that resolves lazily against a container
// dimension at draw time. Defined in layout (rather than imported from
// html) so the layout package stays free of html-parsing concerns; the
// html package's cssLength satisfies this interface. Used by
// BackgroundImage.Position so that plain lengths and mixed-unit calc on
// background-position can be resolved against the background box, which
// is only known at draw time. See issue #266.
type ResolvableLength interface {
	// Resolve returns the length in PDF points. Percent leaves evaluate
	// against container; em / rem leaves against fontSize. Plain length
	// leaves (px, pt, mm, in, cm) ignore both arguments.
	Resolve(container, fontSize float64) float64
}

// BackgroundImage describes a background image for a Div container.
type BackgroundImage struct {
	Image    *folioimage.Image   // the image to draw
	Size     string              // "auto", "cover", "contain"
	SizeW    float64             // explicit width (0 = auto)
	SizeH    float64             // explicit height (0 = auto)
	Position [2]ResolvableLength // x, y; resolved against the background box at draw time
	FontSize float64             // font-size in points, for em/rem resolution of Position
	Repeat   string              // "no-repeat", "repeat", "repeat-x", "repeat-y"
}

// Padding defines the padding on each side of a container.
type Padding struct {
	Top    float64
	Right  float64
	Bottom float64
	Left   float64
}

// UniformPadding creates Padding with the same value on all sides.
func UniformPadding(p float64) Padding {
	return Padding{Top: p, Right: p, Bottom: p, Left: p}
}

// BoxShadow represents a CSS box-shadow effect.
type BoxShadow struct {
	OffsetX float64 // horizontal offset (positive = right)
	OffsetY float64 // vertical offset (positive = down)
	Blur    float64 // blur radius (approximate)
	Spread  float64 // expand/contract shadow size
	Color   Color   // shadow color
}

// Div is a generic block container that holds child elements.
// It supports borders, background color, padding, and margin,
// similar to an HTML <div>. All child elements are laid out
// vertically within the container's padded area.
type Div struct {
	elements      []Element
	padding       Padding
	borders       CellBorders
	background    *Color
	spaceBefore   float64
	spaceAfter    float64
	width         float64    // explicit outer width in points (0 = auto/fill available)
	widthPct      float64    // explicit outer width as fraction 0..1 (0 = not set)
	maxWidth      float64    // maximum outer width (0 = no limit)
	minWidth      float64    // minimum outer width (0 = no minimum)
	minHeight     float64    // minimum outer height (0 = no minimum)
	maxHeight     float64    // maximum outer height (0 = no limit)
	widthUnit     *UnitValue // lazy-resolved width (overrides width/widthPct when set)
	maxWidthUnit  *UnitValue // lazy-resolved max-width
	minWidthUnit  *UnitValue // lazy-resolved min-width
	minHeightUnit *UnitValue // lazy-resolved min-height
	maxHeightUnit *UnitValue // lazy-resolved max-height
	heightUnit    *UnitValue // lazy-resolved explicit height (forces exact height)
	aspectRatio   float64    // width/height ratio (0 = not set; CSS aspect-ratio)
	hCenter       bool       // true = horizontally center within parent (margin: auto)
	hRight        bool       // true = right-align within parent (margin-left: auto)
	marginLeft    float64    // space outside the left edge (CSS margin-left)
	marginRight   float64    // space outside the right edge (CSS margin-right)
	borderRadius  [4]float64 // corner radii [TL, TR, BR, BL] (points, 0 = sharp)
	// Per-corner percentage radii (fraction 0..1; 0 = not a percentage).
	// A percentage resolves its horizontal radius against the box width and
	// its vertical radius against the box height at draw time, producing
	// elliptical corners (CSS Backgrounds & Borders L3 §5.1).
	borderRadiusPct [4]float64
	opacity         float64 // 0..1 (0 = default/opaque, meaning "not set")
	overflow        string  // "visible" (default), "hidden"
	boxShadows      []BoxShadow
	outlineWidth    float64
	outlineStyle    string
	outlineColor    Color
	outlineOffset   float64
	bgImage         *BackgroundImage
	clear           string // CSS clear: "left", "right", "both"
	structTag       string // custom structure tag for PDF/UA (empty = default "Div")

	// CSS position:relative offsets (visual only, don't affect layout flow).
	relOffsetX float64
	relOffsetY float64

	// CSS transform support.
	transforms       []TransformOp
	transformOriginX float64 // in points, relative to element top-left
	transformOriginY float64

	// keepTogether prevents the Div from splitting across pages
	// (CSS page-break-inside: avoid). If true, the renderer moves
	// the entire Div to the next page rather than splitting it.
	keepTogether bool

	// continued marks the part of a Div carried over a page break. It
	// paginates its content even when it clips (overflow: hidden), so a
	// child taller than a page cannot defer forever.
	continued bool

	// keepWithNext keeps the Div with the element after it (CSS
	// break-after: avoid, or a heading's wrapper).
	keepWithNext bool

	// shrinkToFit makes the Div size to its content (CSS fit-content)
	// when no explicit width is set, instead of filling the available
	// area width. Used for display:inline-block atomic boxes.
	shrinkToFit bool

	// Overlay children: absolutely positioned elements within this
	// containing block. They are laid out independently and placed at
	// fixed offsets (overlayX, overlayY) from the Div's top-left,
	// without affecting normal-flow layout.
	overlays []overlayChild
}

// overlayChild is an absolutely positioned child element within a Div.
type overlayChild struct {
	elem         Element
	x            float64 // offset from containing block left edge (CSS left)
	y            float64 // offset from containing block top edge (CSS top)
	width        float64 // layout width (0 = use containing block width)
	rightAligned bool    // true when positioned with CSS right
	zIndex       int     // z-index for ordering
}

// NewDiv creates an empty Div container.
func NewDiv() *Div {
	return &Div{}
}

// Children returns the child elements of the Div.
func (d *Div) Children() []Element {
	return d.elements
}

// Add appends a child element to the Div.
func (d *Div) Add(e Element) *Div {
	d.elements = append(d.elements, e)
	return d
}

// AddOverlay adds an absolutely positioned child element that will be
// rendered at (x, y) relative to the Div's content area, without
// participating in normal flow layout. This implements CSS position:absolute
// within a containing block.
func (d *Div) AddOverlay(elem Element, x, y, width float64, rightAligned bool, zIndex int) *Div {
	d.overlays = append(d.overlays, overlayChild{
		elem: elem, x: x, y: y, width: width,
		rightAligned: rightAligned, zIndex: zIndex,
	})
	return d
}

// SetPadding sets uniform padding on all sides.
func (d *Div) SetPadding(p float64) *Div {
	d.padding = UniformPadding(p)
	return d
}

// SetPaddingAll sets different padding for each side.
func (d *Div) SetPaddingAll(p Padding) *Div {
	d.padding = p
	return d
}

// Padding returns the Div's per-side padding.
func (d *Div) Padding() Padding { return d.padding }

// SetBorders sets the borders around the Div.
func (d *Div) SetBorders(b CellBorders) *Div {
	d.borders = b
	return d
}

// SetBorder sets the same border on all four sides.
func (d *Div) SetBorder(b Border) *Div {
	d.borders = AllBorders(b)
	return d
}

// SetBackground sets the background fill color.
func (d *Div) SetBackground(c Color) *Div {
	d.background = &c
	return d
}

// Background returns a copy of the Div's background fill color, or nil if the
// Div has no background. A copy is returned so callers cannot mutate the Div's
// internal fill through the pointer. Provided for testing.
func (d *Div) Background() *Color {
	if d.background == nil {
		return nil
	}
	c := *d.background
	return &c
}

// SetSpaceBefore sets extra vertical space before the Div.
func (d *Div) SetSpaceBefore(pts float64) *Div {
	d.spaceBefore = pts
	return d
}

// SetSpaceAfter sets extra vertical space after the Div.
func (d *Div) SetSpaceAfter(pts float64) *Div {
	d.spaceAfter = pts
	return d
}

// GetSpaceBefore returns the extra vertical space before the Div.
func (d *Div) GetSpaceBefore() float64 { return d.spaceBefore }

// GetSpaceAfter returns the extra vertical space after the Div.
func (d *Div) GetSpaceAfter() float64 { return d.spaceAfter }

// SetWidth sets an explicit outer width for the Div (in points).
// When set, the Div will use exactly this width (clamped by maxWidth).
func (d *Div) SetWidth(pts float64) *Div {
	d.width = pts
	return d
}

// SetWidthPercent sets the outer width as a fraction of the available area width.
// pct is a value between 0 and 1 (e.g. 0.5 = 50%). Resolved at layout time.
func (d *Div) SetWidthPercent(pct float64) *Div {
	d.widthPct = pct
	return d
}

// SetMaxWidth sets the maximum outer width of the Div (in points).
// The Div will not exceed this width even if more space is available.
func (d *Div) SetMaxWidth(pts float64) *Div {
	d.maxWidth = pts
	return d
}

// SetMinWidth sets the minimum outer width of the Div (in points).
func (d *Div) SetMinWidth(pts float64) *Div {
	d.minWidth = pts
	return d
}

// SetMinHeight sets the minimum outer height of the Div (in points).
func (d *Div) SetMinHeight(pts float64) *Div {
	d.minHeight = pts
	return d
}

// SetMaxHeight sets the maximum outer height of the Div (in points).
func (d *Div) SetMaxHeight(pts float64) *Div {
	d.maxHeight = pts
	return d
}

// SetWidthUnit sets the width as a UnitValue, resolved lazily at layout time.
// Use Pt(v) for absolute points or Pct(v) for percentage of available width.
func (d *Div) SetWidthUnit(u UnitValue) *Div {
	d.widthUnit = &u
	return d
}

// ClearWidthUnit removes the explicit width, allowing the element to use the
// full available width from its parent layout area.
func (d *Div) ClearWidthUnit() {
	d.widthUnit = nil
	d.widthPct = 0
	d.width = 0
}

// SetMaxWidthUnit sets the max-width as a UnitValue, resolved at layout time.
func (d *Div) SetMaxWidthUnit(u UnitValue) *Div {
	d.maxWidthUnit = &u
	return d
}

// SetMinWidthUnit sets the min-width as a UnitValue, resolved at layout time.
func (d *Div) SetMinWidthUnit(u UnitValue) *Div {
	d.minWidthUnit = &u
	return d
}

// SetMinHeightUnit sets the min-height as a UnitValue, resolved at layout time.
func (d *Div) SetMinHeightUnit(u UnitValue) *Div {
	d.minHeightUnit = &u
	return d
}

// SetHeightUnit sets an explicit height as a UnitValue, resolved at layout time.
// Forces the Div to this exact height (used for CSS height property).
func (d *Div) SetHeightUnit(u UnitValue) *Div {
	d.heightUnit = &u
	return d
}

// SetAspectRatio sets the width/height ratio for the Div (CSS aspect-ratio).
// When set and no explicit height is provided, the height is computed from
// the width: height = width / ratio. A value of 0 means no constraint.
func (d *Div) SetAspectRatio(ratio float64) *Div {
	d.aspectRatio = ratio
	return d
}

// SetMaxHeightUnit sets the max-height as a UnitValue, resolved at layout time.
func (d *Div) SetMaxHeightUnit(u UnitValue) *Div {
	d.maxHeightUnit = &u
	return d
}

// ForceHeight implements HeightSettable. Sets explicit height for cross-axis stretch.
func (d *Div) ForceHeight(u UnitValue) { d.heightUnit = &u }

// ClearHeightUnit removes the explicit height, reverting to content-based sizing.
func (d *Div) ClearHeightUnit() {
	d.heightUnit = nil
}

// HasExplicitHeight returns true if the Div has an explicit CSS height set.
func (d *Div) HasExplicitHeight() bool { return d.heightUnit != nil }

// SetClear sets the CSS clear property ("left", "right", "both").
func (d *Div) SetClear(v string) *Div { d.clear = v; return d }

// ClearValue returns the CSS clear value.
func (d *Div) ClearValue() string { return d.clear }

// SetHCenter enables horizontal centering (margin: 0 auto behavior).
func (d *Div) SetHCenter(enabled bool) *Div {
	d.hCenter = enabled
	return d
}

// SetHRight enables right-alignment (margin-left: auto behavior).
func (d *Div) SetHRight(enabled bool) *Div {
	d.hRight = enabled
	return d
}

// SetRelativeOffset sets position:relative offsets. The element is visually
// shifted by (dx, dy) without affecting layout flow.
func (d *Div) SetRelativeOffset(dx, dy float64) *Div {
	d.relOffsetX = dx
	d.relOffsetY = dy
	return d
}

// SetBorderRadius sets a uniform corner radius for all four corners (in points).
func (d *Div) SetBorderRadius(r float64) *Div {
	d.borderRadius = [4]float64{r, r, r, r}
	return d
}

// SetBorderRadiusPerCorner sets per-corner radii: top-left, top-right,
// bottom-right, bottom-left (matching CSS border-radius order).
func (d *Div) SetBorderRadiusPerCorner(tl, tr, br, bl float64) *Div {
	d.borderRadius = [4]float64{tl, tr, br, bl}
	return d
}

// SetBorderRadiusPercent sets per-corner percentage radii as fractions
// (0..1), indexed [TL, TR, BR, BL]; 0 means the corner is not a percentage.
// A percentage corner resolves rx against the box width and ry against the
// box height at draw time, yielding elliptical corners (e.g. 0.5 on a square
// box draws a circle; on a rectangle it draws a pill). It composes with
// SetBorderRadius / SetBorderRadiusPerCorner: a corner with a non-zero
// percentage overrides the absolute radius for that corner.
func (d *Div) SetBorderRadiusPercent(pct [4]float64) *Div {
	d.borderRadiusPct = pct
	return d
}

// BorderRadiusPercent returns the per-corner percentage radii as fractions
// (0..1), indexed [TL, TR, BR, BL]. A zero entry means the corner is driven
// by an absolute radius (or is sharp). Exposed for introspection and tests.
func (d *Div) BorderRadiusPercent() [4]float64 {
	return d.borderRadiusPct
}

// BorderRadii returns the per-corner radii in CSS order
// (top-left, top-right, bottom-right, bottom-left), in points. A value of 0
// means the corner is sharp. Provided for testing.
func (d *Div) BorderRadii() [4]float64 { return d.borderRadius }

// hasRadius returns true if any corner has a non-zero radius, whether
// absolute or percentage.
func (d *Div) hasRadius() bool {
	return d.borderRadius[0] > 0 || d.borderRadius[1] > 0 || d.borderRadius[2] > 0 || d.borderRadius[3] > 0 ||
		d.borderRadiusPct[0] > 0 || d.borderRadiusPct[1] > 0 || d.borderRadiusPct[2] > 0 || d.borderRadiusPct[3] > 0
}

// resolvedRadii returns the per-corner horizontal (rx) and vertical (ry)
// radii in points for a box of the given width and height. A percentage
// corner resolves rx = pct*w and ry = pct*h (elliptical); an absolute
// corner has rx == ry. Indexed [TL, TR, BR, BL].
func (d *Div) resolvedRadii(w, h float64) (rx, ry [4]float64) {
	for i := 0; i < 4; i++ {
		if d.borderRadiusPct[i] > 0 {
			rx[i] = d.borderRadiusPct[i] * w
			ry[i] = d.borderRadiusPct[i] * h
		} else {
			rx[i] = d.borderRadius[i]
			ry[i] = d.borderRadius[i]
		}
	}
	return rx, ry
}

// SetOpacity sets the opacity for the entire Div (0 = transparent, 1 = opaque).
func (d *Div) SetOpacity(o float64) *Div {
	d.opacity = o
	return d
}

// SetOverflow sets the overflow behavior ("visible" or "hidden").
// "hidden" clips child content to the Div's bounds.
func (d *Div) SetOverflow(v string) *Div {
	d.overflow = v
	return d
}

// SetKeepTogether prevents the Div from splitting across pages
// (CSS page-break-inside: avoid). If the Div doesn't fit on the
// current page, it moves to the next page instead of splitting.
func (d *Div) SetKeepTogether(v bool) *Div {
	d.keepTogether = v
	return d
}

// KeepTogether reports whether the Div should avoid splitting across pages.
func (d *Div) KeepTogether() bool {
	return d.keepTogether
}

// SetKeepWithNext keeps the Div on the same page as the element after it
// (CSS break-after: avoid): when that element cannot start on the page,
// the Div's last fragment moves to the next page with it.
func (d *Div) SetKeepWithNext(v bool) *Div {
	d.keepWithNext = v
	return d
}

// KeepWithNext reports whether the Div is kept with the element after it.
func (d *Div) KeepWithNext() bool {
	return d.keepWithNext
}

// SetShrinkToFit enables shrink-to-fit (CSS fit-content) sizing. When enabled
// and no explicit width is set, the Div sizes to its content's max-content
// width (clamped to the available area) instead of filling the area width.
func (d *Div) SetShrinkToFit(v bool) *Div {
	d.shrinkToFit = v
	return d
}

// SetTag sets a custom PDF structure tag for accessibility (PDF/UA).
// Common tags: "Sect", "Art", "BlockQuote", "Caption", "Part".
// If empty, the default "Div" tag is used.
func (d *Div) SetTag(tag string) *Div {
	d.structTag = tag
	return d
}

// resolveTag returns the structure tag for this Div.
func (d *Div) resolveTag() string {
	if d.structTag != "" {
		return d.structTag
	}
	return "Div"
}

// SetBoxShadow sets a single box-shadow effect on the Div, replacing any
// previously set shadows. For multiple shadows, use AddBoxShadow.
func (d *Div) SetBoxShadow(shadow BoxShadow) *Div {
	d.boxShadows = []BoxShadow{shadow}
	return d
}

// AddBoxShadow appends a box-shadow effect. Multiple shadows are drawn
// in reverse order (last added is drawn first, appearing behind earlier ones),
// matching CSS stacking behavior.
func (d *Div) AddBoxShadow(shadow BoxShadow) *Div {
	d.boxShadows = append(d.boxShadows, shadow)
	return d
}

// SetOutline sets an outline around the Div (drawn outside the border edge).
func (d *Div) SetOutline(width float64, style string, color Color, offset float64) *Div {
	d.outlineWidth = width
	d.outlineStyle = style
	d.outlineColor = color
	d.outlineOffset = offset
	return d
}

// SetBackgroundImage sets a background image for the Div container.
func (d *Div) SetBackgroundImage(img *BackgroundImage) *Div {
	d.bgImage = img
	return d
}

// SetTransform sets the CSS transform operations for this Div.
func (d *Div) SetTransform(ops []TransformOp) *Div {
	d.transforms = ops
	return d
}

// SetTransformOrigin sets the transform origin point relative to the
// element's top-left corner (in points).
func (d *Div) SetTransformOrigin(x, y float64) *Div {
	d.transformOriginX = x
	d.transformOriginY = y
	return d
}

// Layout returns a single synthetic line representing the Div. It delegates
// to PlanLayout to compute dimensions.
func (d *Div) Layout(maxWidth float64) []Line {
	effectiveWidth := maxWidth
	if d.maxWidth > 0 && effectiveWidth > d.maxWidth {
		effectiveWidth = d.maxWidth
	}
	if d.minWidth > 0 && effectiveWidth < d.minWidth {
		effectiveWidth = d.minWidth
	}
	plan := d.PlanLayout(LayoutArea{Width: effectiveWidth, Height: 1e9})
	innerWidth := effectiveWidth - d.padding.Left - d.padding.Right
	totalHeight := plan.Consumed - d.spaceBefore - d.spaceAfter
	contentHeight := totalHeight - d.padding.Top - d.padding.Bottom

	return []Line{{
		Height:      totalHeight,
		IsLast:      true,
		SpaceBefore: d.spaceBefore,
		SpaceAfterV: d.spaceAfter,
		divRef: &divLayoutRef{
			div:           d,
			contentHeight: contentHeight,
			totalHeight:   totalHeight,
			innerWidth:    innerWidth,
			outerWidth:    effectiveWidth,
		},
	}}
}

// MinWidth implements Measurable. Returns padding + max child MinWidth,
// or the div's own explicit width if set.
func (d *Div) MinWidth() float64 {
	return d.minWidthBox() + d.marginLeft + d.marginRight
}

// minWidthBox is MinWidth without the horizontal margins.
func (d *Div) minWidthBox() float64 {
	// Only absolute values are intrinsic. UnitPercent and UnitCalc both
	// depend on available width and contribute 0 here.
	if d.widthUnit != nil && d.widthUnit.Unit == UnitPoint {
		return d.widthUnit.Value
	}
	if d.width > 0 {
		return d.width
	}
	if d.minWidth > 0 {
		return d.minWidth
	}
	maxW := 0.0
	for _, elem := range d.elements {
		if m, ok := elem.(Measurable); ok {
			if w := m.MinWidth(); w > maxW {
				maxW = w
			}
		}
	}
	return maxW + d.padding.Left + d.padding.Right
}

// MaxWidth implements Measurable. Returns padding + max child MaxWidth,
// or the div's own explicit width if set.
func (d *Div) MaxWidth() float64 {
	return d.maxWidthBox() + d.marginLeft + d.marginRight
}

// maxWidthBox is MaxWidth without the horizontal margins.
func (d *Div) maxWidthBox() float64 {
	// Mirrors MinWidth: UnitPercent and UnitCalc are non-intrinsic.
	if d.widthUnit != nil && d.widthUnit.Unit == UnitPoint {
		return d.widthUnit.Value
	}
	if d.width > 0 {
		return d.width
	}
	maxW, row := 0.0, 0.0
	for _, elem := range d.elements {
		if m, ok := elem.(Measurable); ok {
			w := m.MaxWidth()
			if _, isFloat := elem.(*Float); isFloat {
				// Floats that follow each other share a row.
				row += w
				w = row
			} else {
				row = 0
			}
			if w > maxW {
				maxW = w
			}
		}
	}
	return maxW + d.padding.Left + d.padding.Right
}

// SetHorizontalMargins sets the space outside the left and right edges of
// the box (CSS margin-left and margin-right), in points. The box is laid
// out in the width that remains and moved right by the left margin. A
// negative margin widens the box past that edge.
func (d *Div) SetHorizontalMargins(left, right float64) *Div {
	d.marginLeft = left
	d.marginRight = right
	return d
}

// planWithMargins lays the box out in the area narrowed by its horizontal
// margins and shifts the result past the left one. The margins carry over
// to the part that continues on the next page.
func (d *Div) planWithMargins(area LayoutArea) LayoutPlan {
	inner := *d
	inner.marginLeft, inner.marginRight = 0, 0
	narrowed := area
	narrowed.Width = max(0, area.Width-d.marginLeft-d.marginRight)
	plan := inner.PlanLayout(narrowed)
	for i := range plan.Blocks {
		plan.Blocks[i].X += d.marginLeft
	}
	if ov, ok := plan.Overflow.(*Div); ok {
		ov.marginLeft, ov.marginRight = d.marginLeft, d.marginRight
	}
	return plan
}

// PlanLayout implements Element. A Div splits its children across pages.
func (d *Div) PlanLayout(area LayoutArea) LayoutPlan {
	if d.marginLeft != 0 || d.marginRight != 0 {
		return d.planWithMargins(area)
	}
	effectiveWidth := area.Width

	// Resolve width: prefer UnitValue (lazy), fall back to legacy fields.
	if d.widthUnit != nil {
		effectiveWidth = d.widthUnit.Resolve(area.Width)
	} else if d.widthPct > 0 {
		effectiveWidth = area.Width * d.widthPct
	} else if d.width > 0 {
		effectiveWidth = d.width
	} else if d.shrinkToFit {
		// CSS fit-content: size to the content's max-content width, but
		// never exceed the available area. MaxWidth() already includes
		// horizontal padding, so it yields an outer width consistent with
		// effectiveWidth. Explicit min/max-width clamping below still runs.
		fitContent := d.maxWidthBox()
		// Circular-dependency fallback: MaxWidth() deliberately treats
		// percentage/calc-width children as non-intrinsic (they depend on
		// the very width we are trying to compute), so it returns only this
		// box's own horizontal padding when there is no intrinsic content
		// width. Shrinking to that would collapse the box to an invisible
		// sliver. When the fit-content width is no wider than our own
		// horizontal padding, fall back to filling the available area.
		if fitContent <= d.padding.Left+d.padding.Right {
			fitContent = area.Width
		} else if fitContent > area.Width {
			fitContent = area.Width
		}
		effectiveWidth = fitContent
	}

	// Resolve max-width.
	maxW := d.maxWidth
	if d.maxWidthUnit != nil {
		maxW = d.maxWidthUnit.Resolve(area.Width)
	}
	if maxW > 0 && effectiveWidth > maxW {
		effectiveWidth = maxW
	}

	// Resolve min-width.
	minW := d.minWidth
	if d.minWidthUnit != nil {
		minW = d.minWidthUnit.Resolve(area.Width)
	}
	if minW > 0 && effectiveWidth < minW {
		effectiveWidth = minW
	}
	innerWidth := effectiveWidth - d.padding.Left - d.padding.Right
	if innerWidth < 0 {
		innerWidth = 0
	}
	// Subtract this box's own outer spacing (CSS margin-top/bottom, tracked as
	// spaceBefore/spaceAfter) from the room given to children: content is
	// offset down by spaceBefore and the reported Consumed includes both, so
	// leaving them in innerHeight lets children fill the whole area and the
	// spacing then pushes the total past the height this box was given —
	// overflowing the page's bottom margin when fragmenting. Mirrors the flex
	// container, which already subtracts them.
	innerHeight := area.Height - d.padding.Top - d.padding.Bottom - d.spaceBefore - d.spaceAfter
	if innerHeight < 0 {
		innerHeight = 0
	}

	// Padding (and margins) alone fill a whole fresh page, so the at-top
	// force-placing below would take one child per page — and every
	// continuation fragment, which repeats the padding, would do the same.
	// Fragmenting gains nothing here: place the whole box in one go,
	// overflowing the page, as an unsplittable box at the page top is. The
	// unbounded re-plan has positive inner height, so this cannot recurse.
	if innerHeight <= 0 && area.AtFragmentTop && area.Height < 1e9 &&
		d.heightUnit == nil && d.aspectRatio == 0 &&
		d.maxHeightUnit == nil && d.maxHeight == 0 && (d.overflow != "hidden" || d.continued) {
		return d.PlanLayout(LayoutArea{Width: area.Width, Height: 1e9})
	}

	// If the div has an explicit height, use it to constrain children
	// so that percentage heights resolve against the container, not the
	// remaining page height.
	if d.heightUnit != nil {
		resolvedH := d.heightUnit.Resolve(area.Height)
		innerHeight = resolvedH - d.padding.Top - d.padding.Bottom
		if innerHeight < 0 {
			innerHeight = 0
		}
	}

	// Detect floats among the children up front. The float-free path (the
	// vast majority of containers) MUST behave exactly as before, so every
	// float-aware operation below is gated behind hasFloat. (The zero-progress
	// guard after the loop is shared, but in the float-free path
	// fittedInFlow == 0 holds exactly when fittedBlocks is empty, so its extra
	// condition is a no-op there.)
	hasFloat := false
	for _, e := range d.elements {
		if _, ok := e.(*Float); ok {
			hasFloat = true
			break
		}
	}

	// Lay out children within the inner area.
	var fittedBlocks []PlacedBlock
	var overflowElements []Element
	curY := d.padding.Top
	remaining := innerHeight

	// fc tracks floats placed inside this container (content coordinates,
	// origin at content-box top-left). Only used when hasFloat is true.
	var fc floatContext

	allFit := true
	overflowStartIdx := -1
	fittedInFlow := 0 // in-flow children fully placed on this page

	// Float-aware deferral bookkeeping (hasFloat only). mark snapshots the
	// layout state after the last in-flow placement; pendingFloats are the
	// floats placed since then, i.e. at the current position with no in-flow
	// content beside them yet.
	type flowMark struct {
		blocks, floats, tails int
		curY, remaining       float64
	}
	mark := flowMark{curY: curY, remaining: remaining}
	var pendingFloats []Element
	// floatTails are the unplaced remainders of floats split at the page
	// bottom. They lead the overflow container so each continues as a float
	// at the top of the next page.
	var floatTails []Element

	// deferWith moves elem (and everything after it) to the overflow
	// container. Floats placed since the last in-flow placement are un-placed
	// and move with it: a float belongs beside the content that follows it,
	// so an icon floated at the start of a block must not be left alone at a
	// page bottom while that block's content starts the next page. (Strict CSS
	// fragmentation would leave a fitting float on the earlier page; keeping
	// it with its content is what a reader expects and what the browser shows
	// for a float at the start of a block that moves.) A rolled-back float
	// that had split drops its tail too, since the whole float moves.
	// curY/remaining are restored to the last in-flow placement either way,
	// undoing any clear/drop-below advance made for the deferred child.
	deferWith := func(idx int, elem Element) {
		if len(pendingFloats) > 0 {
			fittedBlocks = fittedBlocks[:mark.blocks]
			fc.floats = fc.floats[:mark.floats]
			floatTails = floatTails[:mark.tails]
			overflowElements = append(overflowElements, pendingFloats...)
			pendingFloats = nil
		}
		curY, remaining = mark.curY, mark.remaining
		allFit = false
		overflowStartIdx = idx
		overflowElements = append(overflowElements, elem)
	}

	// paginateOverflow is true when this container is an auto-height flowing
	// box whose overflowing in-flow content should continue on the next page.
	// A box with a definite/limited height (or aspect-ratio) or one that clips
	// with overflow:hidden is meant to contain or clip its content, not
	// fragment it, so the fit guard below stays off for those.
	autoHeight := d.heightUnit == nil && d.aspectRatio == 0 &&
		d.maxHeightUnit == nil && d.maxHeight == 0
	paginateOverflow := autoHeight && (d.overflow != "hidden" || d.continued)

	// definiteFits is true when the box has a definite height and the
	// whole box fits in the area.
	definiteFits := d.heightUnit != nil &&
		d.heightUnit.Resolve(area.Height)+d.spaceBefore+d.spaceAfter <= area.Height

	// atTop reports whether this container sits at the top of its
	// fragmentainer with no in-flow child placed yet, so deferring the
	// current child to the next page gains it no room. Floats placed beside
	// it do not change that: deferring would carry them along. At the top,
	// content that does not fit is placed here instead of deferred —
	// otherwise the container would return LayoutNothing and the renderer
	// could only force-place it whole at unbounded height, drawing every
	// sibling after the oversized child off the bottom of the page.
	// A complete row of floats does count as progress: it stays on this page.
	atTop := func() bool { return area.AtFragmentTop && fittedInFlow == 0 && mark.blocks == 0 }

	// keep snapshots the state before the first of the latest run of
	// placed in-flow children that each keep with the child after them
	// (break-after: avoid, a heading). When the child after the run cannot
	// start here, the run moves with it to the overflow, as the renderer
	// does for top-level elements; a run that starts at the top of the
	// page stays, as moving it would gain it no room.
	type keepMark struct {
		idx, blocks, inFlow int
		curY, remaining     float64
		active              bool
	}
	var keep keepMark
	// deferKept moves the child at idx, and the kept run before it, to the
	// overflow. It reports false, changing nothing, when there is no run
	// to move.
	deferKept := func(idx int, elem Element) bool {
		if !keep.active || (keep.inFlow == 0 && area.AtFragmentTop) {
			return false
		}
		fittedBlocks = fittedBlocks[:keep.blocks]
		curY, remaining = keep.curY, keep.remaining
		fittedInFlow = keep.inFlow
		allFit = false
		overflowStartIdx = idx
		overflowElements = append(append(overflowElements, d.elements[keep.idx:idx]...), elem)
		return true
	}

	for idx, elem := range d.elements {
		// Float child: place it beside same-side floats (stacking shift),
		// register its extent, and consume no in-flow height.
		if hasFloat {
			if _, isFloat := elem.(*Float); isFloat {
				plan := elem.PlanLayout(LayoutArea{Width: innerWidth, Height: remaining})
				if plan.Status != LayoutFull && !paginateOverflow {
					// A definite-height or clipping box contains its content
					// instead of fragmenting it: place the float whole and let
					// it overflow (or be clipped by) the box, as a browser does.
					plan = elem.PlanLayout(LayoutArea{Width: innerWidth, Height: 1e9})
				} else if plan.Status == LayoutNothing && atTop() {
					// An unsplittable float taller than a whole page: the next
					// page has no more room, so place it here (overflowing)
					// rather than defer it forever.
					plan = elem.PlanLayout(LayoutArea{Width: innerWidth, Height: 1e9})
				}
				// A box that only clips has no height to clip at: its rows
				// continue on the next page too.
				room := remaining
				if !autoHeight {
					room = 1e9
				}
				plan, top := fc.findRow(plan, LayoutArea{Width: innerWidth, Height: room}, curY)
				if n := len(fc.floats); n > 0 && top > fc.floats[n-1].top {
					// The float starts a new row. The rows above are complete
					// and stay on this page if it moves to the next one, unless
					// they run off the page and have room to gain there.
					above := floatContext{fc.floats[mark.floats:]}
					if above.lowestBottom() <= curY+remaining+floatTolerance || atTop() {
						mark = flowMark{len(fittedBlocks), n, len(floatTails), curY, remaining}
						pendingFloats = nil
					}
				}
				if plan.Status == LayoutNothing {
					// The float does not fit in the space left. Skipping it
					// here dropped it outright: it was neither placed nor
					// carried to the overflow, so it was drawn on no page.
					// Defer it (with what follows) to the next page instead.
					deferWith(idx, elem)
					break
				}
				for bi := range plan.Blocks {
					block := plan.Blocks[bi]
					if block.floatInfo == nil {
						continue
					}
					fi := block.floatInfo
					shift := fc.place(fi, top)
					if fi.side == FloatLeft {
						block.X += d.padding.Left + shift
					} else {
						block.X -= shift
						block.X += d.padding.Left
					}
					block.Y += top
					fittedBlocks = append(fittedBlocks, block)
				}
				pendingFloats = append(pendingFloats, elem)
				if plan.Status == LayoutPartial && plan.Overflow != nil {
					// Split at the page bottom: the placed part stays, and
					// the rest continues on the next page. Ignoring the
					// overflow lost the tail whenever the content beside the
					// float fitted on this page.
					floatTails = append(floatTails, plan.Overflow)
				}
				continue
			}
		}

		// In-flow child.
		if hasFloat {
			// CSS clear: advance past matching active floats first.
			if cl, ok := baseElement(elem).(Clearable); ok {
				cv := cl.ClearValue()
				if cv == "left" || cv == "right" || cv == "both" {
					if ny := fc.clear(cv, curY); ny > curY {
						remaining -= ny - curY
						curY = ny
					}
				}
			}

			avail, leftOff := fc.available(innerWidth, curY)

			// A block whose minimum width exceeds the space beside the floats
			// cannot sit there: drop it below them, row by row.
			if ny := fc.blockTop(elem, innerWidth, curY); ny > curY {
				remaining -= ny - curY
				curY = ny
				avail, leftOff = fc.available(innerWidth, curY)
			}

			plan := elem.PlanLayout(LayoutArea{Width: avail, Height: remaining, AtFragmentTop: atTop()})
			if plan.Status == LayoutNothing && paginateOverflow && atTop() {
				// Nothing fits even at the top of a page: force-place this
				// child (keeping the floats beside it) and paginate what
				// follows, rather than relocate the whole container.
				plan = elem.PlanLayout(LayoutArea{Width: avail, Height: 1e9})
			}
			xOff := d.padding.Left + leftOff
			switch plan.Status {
			case LayoutFull:
				// An unsplittable child taller than the space left moves to
				// the next page, as in the float-free path below. A placed
				// float counts as progress mid-page — deferWith carries it to
				// the next page with this child — but not at the top of a
				// page, where deferring gains no room: there the oversized
				// child is placed (overflowing) and the siblings after it
				// paginate normally.
				if paginateOverflow && plan.Consumed > remaining+0.01 && (fittedInFlow > 0 || mark.blocks > 0 || (len(fittedBlocks) > 0 && !area.AtFragmentTop)) {
					deferWith(idx, elem)
					break
				}
				for _, block := range plan.Blocks {
					block.X += xOff
					block.Y += curY
					fittedBlocks = append(fittedBlocks, block)
				}
				curY += plan.Consumed
				remaining -= plan.Consumed
				fittedInFlow++
				mark = flowMark{len(fittedBlocks), len(fc.floats), len(floatTails), curY, remaining}
				pendingFloats = nil

			case LayoutPartial:
				for _, block := range plan.Blocks {
					block.X += xOff
					block.Y += curY
					fittedBlocks = append(fittedBlocks, block)
				}
				// Advance past the fitted portion so the container's reported
				// height (contentBottom = curY) includes it. Omitting this made
				// the Div report Consumed ≈ 0 while having placed a full page of
				// fragmented content, so the renderer packed the next block on
				// top and content spilled past the page's bottom margin.
				curY += plan.Consumed
				remaining -= plan.Consumed
				allFit = false
				overflowStartIdx = idx
				fittedInFlow++
				if plan.Overflow != nil {
					overflowElements = append(overflowElements, plan.Overflow)
				}

			case LayoutNothing:
				deferWith(idx, elem)
			}

			if !allFit {
				break
			}
			continue
		}

		before := keepMark{idx: idx, blocks: len(fittedBlocks), inFlow: fittedInFlow, curY: curY, remaining: remaining, active: true}
		plan := elem.PlanLayout(LayoutArea{Width: innerWidth, Height: remaining, AtFragmentTop: atTop()})
		if plan.Status == LayoutNothing && paginateOverflow && atTop() {
			// Nothing fits even at the top of a page: force-place this child
			// and paginate its siblings, rather than relocate (and then
			// force-place) the whole container with everything after it.
			plan = elem.PlanLayout(LayoutArea{Width: innerWidth, Height: 1e9})
		} else if plan.Status != LayoutFull && definiteFits {
			// A box with a definite height that fits the space it was given
			// contains its content: content taller than the box overflows
			// it (or is clipped by it), as in a browser, instead of
			// carrying the rest of the box to the next page.
			plan = elem.PlanLayout(LayoutArea{Width: innerWidth, Height: 1e9})
		}

		switch plan.Status {
		case LayoutFull:
			// An unsplittable child that reports LayoutFull but is taller than
			// the space left must move to the next page rather than overflow
			// the box and be silently clipped. Guarded on having already
			// placed a child so a single child taller than a whole page is
			// still drawn (clipping) instead of looping forever — mirrors the
			// flex column split guard.
			if paginateOverflow && plan.Consumed > remaining+0.01 && fittedInFlow > 0 {
				if deferKept(idx, elem) {
					break
				}
				allFit = false
				overflowStartIdx = idx
				overflowElements = append(overflowElements, elem)
				break
			}
			for _, block := range plan.Blocks {
				block.X += d.padding.Left
				block.Y += curY
				fittedBlocks = append(fittedBlocks, block)
			}
			curY += plan.Consumed
			remaining -= plan.Consumed
			fittedInFlow++
			if kn, ok := baseElement(elem).(interface{ KeepWithNext() bool }); !ok || !kn.KeepWithNext() {
				keep = keepMark{}
			} else if !keep.active {
				keep = before
			}

		case LayoutPartial:
			// A child that wants to stay together (CSS break-inside: avoid) must
			// not be fragmented mid-container: defer the whole child to overflow
			// so it restarts intact on the next page, rather than splitting it
			// here. Guarded on having already placed a child (fittedInFlow > 0),
			// so the deferred child arrives first in the overflow container next
			// page and — if it is taller than a whole page — fragments there
			// instead of looping. Scoped to the auto-height fragmenting path;
			// a definite/clipping box keeps its contain semantics. Mirrors the
			// renderer's top-level keep-together handling (render_plans.go) for
			// the case where the box is nested inside another container.
			// The assert goes through baseElement so the decorators this
			// package already applies do not mask it: an element carrying an
			// HTML id is wrapped in an anchor marker (anchor.go) and one
			// carrying bookmark-level in a bookmark anchor (bookmark.go), and
			// neither reproduces KeepTogether. Asserting on elem directly
			// silently fragmented any keep-together block with an id — its
			// leading content stranded in the page's bottom margin while the
			// rest moved on. Mirrors render_plans.go's KeepTogether check.
			if paginateOverflow && fittedInFlow > 0 {
				if kt, ok := baseElement(elem).(interface{ KeepTogether() bool }); ok && kt.KeepTogether() {
					if deferKept(idx, elem) {
						break
					}
					allFit = false
					overflowStartIdx = idx
					overflowElements = append(overflowElements, elem)
					break
				}
			}
			for _, block := range plan.Blocks {
				block.X += d.padding.Left
				block.Y += curY
				fittedBlocks = append(fittedBlocks, block)
			}
			// Advance past the fitted portion so the container's reported
			// height (contentBottom = curY) includes it. Omitting this made
			// the Div report Consumed ≈ 0 while having placed a full page of
			// fragmented content, so the renderer packed the next block on top
			// and content spilled past the page's bottom margin.
			curY += plan.Consumed
			remaining -= plan.Consumed
			allFit = false
			overflowStartIdx = idx
			fittedInFlow++
			if plan.Overflow != nil {
				overflowElements = append(overflowElements, plan.Overflow)
			}

		case LayoutNothing:
			if deferKept(idx, elem) {
				break
			}
			allFit = false
			overflowStartIdx = idx
			overflowElements = append(overflowElements, elem)
		}

		if !allFit {
			break
		}
	}

	// Zero-progress guard: if a child deferred (didn't fit even its first
	// unit) and nothing at all was placed in-flow, report LayoutNothing
	// rather than a partial with no content. A zero-progress partial makes
	// the renderer append nothing, start a new page, and re-plan the same
	// overflow — looping forever for content taller than a whole page (e.g.
	// a Div wrapping a table whose first row group exceeds the page).
	// LayoutNothing instead lets the renderer relocate to a fresh page and,
	// at page top, force-place it (Height ≈ ∞). Mirrors the flex column's
	// fittedCount == 0 handling. Scoped to the auto-height fragmenting path
	// (paginateOverflow); a definite/clipping box keeps its contain semantics.
	// A placed float counts as progress (len(fittedBlocks) > 0), but floats
	// that deferWith un-placed do not: a container whose leading floats moved
	// with its first in-flow child placed nothing and relocates whole. At the
	// top of a page (area.AtFragmentTop) the first in-flow child is placed or
	// force-placed above instead, so this only remains for content that
	// produced nothing even at unbounded height.
	if paginateOverflow && !allFit && fittedInFlow == 0 && len(fittedBlocks) == 0 {
		return LayoutPlan{Status: LayoutNothing}
	}

	// Add remaining un-laid-out siblings to overflow.
	if overflowStartIdx >= 0 && overflowStartIdx+1 < len(d.elements) {
		overflowElements = append(overflowElements, d.elements[overflowStartIdx+1:]...)
	}

	// Tails of split floats lead the overflow so each resumes as a float at
	// the top of the next fragment, beside the content that follows it.
	if len(floatTails) > 0 {
		overflowElements = append(append([]Element(nil), floatTails...), overflowElements...)
		allFit = false
	}

	// Grow the container to enclose its floats (display:flow-root model): the
	// reported height includes the floats so following siblings sit below the
	// container and overflow:hidden clips to the grown box.
	contentBottom := curY
	if hasFloat {
		if b := fc.lowestBottom(); b > contentBottom {
			contentBottom = b
		}
	}

	totalH := contentBottom + d.padding.Bottom

	// Apply explicit height if set (CSS height property).
	if d.heightUnit != nil {
		totalH = d.heightUnit.Resolve(area.Height)
	} else if d.aspectRatio > 0 {
		// CSS aspect-ratio: derive height from width when no explicit height.
		totalH = effectiveWidth / d.aspectRatio
	}

	// Apply min-height / max-height constraints (prefer UnitValue).
	mh := d.minHeight
	if d.minHeightUnit != nil {
		mh = d.minHeightUnit.Resolve(area.Height)
	}
	if mh > 0 && totalH < mh {
		totalH = mh
	}
	xh := d.maxHeight
	if d.maxHeightUnit != nil {
		xh = d.maxHeightUnit.Resolve(area.Height)
	}
	if xh > 0 && totalH > xh {
		totalH = xh
	}

	// Wrap fitted content in a container block with background + borders.
	capturedDiv := d
	capturedTotalH := totalH
	capturedOuterW := effectiveWidth
	// A box broken across pages draws its bottom border under its last
	// fragment only (box-decoration-break: slice); the continuation drops
	// the top border below.
	capturedBorders := d.borders
	if !allFit {
		capturedBorders.Bottom = Border{}
	}

	// Horizontal alignment via auto margins.
	xPos := d.relOffsetX
	if d.hCenter && effectiveWidth < area.Width {
		xPos += (area.Width - effectiveWidth) / 2
	} else if d.hRight && effectiveWidth < area.Width {
		xPos += area.Width - effectiveWidth
	}

	containerBlock := PlacedBlock{
		X: xPos, Y: d.spaceBefore + d.relOffsetY, Width: effectiveWidth, Height: totalH,
		Tag: d.resolveTag(),
		Draw: func(ctx DrawContext, absX, absTopY float64) {
			bottomY := absTopY - capturedTotalH
			hasR := capturedDiv.hasRadius()
			// Resolve per-corner rx/ry against the final box size: percentage
			// corners become elliptical (rx=pct*w, ry=pct*h), absolute corners
			// stay circular (rx==ry).
			rx, ry := capturedDiv.resolvedRadii(capturedOuterW, capturedTotalH)
			if !allFit {
				// The bottom edge is cut straight where the box breaks.
				rx[2], rx[3], ry[2], ry[3] = 0, 0, 0, 0
			}

			// Apply CSS transform if set.
			if len(capturedDiv.transforms) > 0 {
				ctx.Stream.SaveState()
				// Transform-origin: translate to origin, apply transform, translate back.
				// Origin is relative to element top-left; convert to PDF coords.
				ox := absX + capturedDiv.transformOriginX
				oy := absTopY - capturedDiv.transformOriginY
				// 1. Translate to origin.
				ctx.Stream.ConcatMatrix(1, 0, 0, 1, ox, oy)
				// 2. Apply combined transform matrix.
				a, b, c, d, e, f := ComputeTransformMatrix(capturedDiv.transforms)
				ctx.Stream.ConcatMatrix(a, b, c, d, e, f)
				// 3. Translate back.
				ctx.Stream.ConcatMatrix(1, 0, 0, 1, -ox, -oy)
			}

			// Apply opacity via ExtGState if set.
			if capturedDiv.opacity > 0 && capturedDiv.opacity < 1 {
				gsName := registerOpacity(ctx.Page, capturedDiv.opacity)
				ctx.Stream.SaveState()
				ctx.Stream.SetExtGState(gsName)
			}

			// Draw box-shadows before background/content (reverse order = CSS stacking).
			for i := len(capturedDiv.boxShadows) - 1; i >= 0; i-- {
				drawBoxShadow(ctx, &capturedDiv.boxShadows[i], absX, bottomY, capturedOuterW, capturedTotalH)
			}

			// overflow:hidden — set clipping path.
			if capturedDiv.overflow == "hidden" {
				ctx.Stream.SaveState()
				if hasR {
					ctx.Stream.RoundedRectPerCornerXY(absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
				} else {
					ctx.Stream.Rectangle(absX, bottomY, capturedOuterW, capturedTotalH)
				}
				ctx.Stream.ClipNonZero()
				ctx.Stream.EndPath()
			}

			if capturedDiv.background != nil {
				ctx.Stream.SaveState()
				setFillColorAlpha(ctx, *capturedDiv.background)
				if hasR {
					ctx.Stream.RoundedRectPerCornerXY(absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
				} else {
					ctx.Stream.Rectangle(absX, bottomY, capturedOuterW, capturedTotalH)
				}
				ctx.Stream.Fill()
				ctx.Stream.RestoreState()
			}

			// Draw background image after background color, before borders.
			// The bgimage rounded clip is single-radius (rx[0]); elliptical /
			// per-corner clipping for background images is a separate
			// enhancement and is not expanded here.
			if capturedDiv.bgImage != nil && capturedDiv.bgImage.Image != nil {
				drawBackgroundImage(ctx, capturedDiv.bgImage, absX, bottomY, capturedOuterW, capturedTotalH, rx[0])
			}

			if hasR {
				drawRoundedBorders(ctx.Stream, capturedBorders, absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
			} else {
				drawCellBorders(ctx.Stream, capturedBorders, absX, bottomY, capturedOuterW, capturedTotalH)
			}

			// Draw outline after borders.
			if capturedDiv.outlineWidth > 0 {
				drawOutline(ctx, capturedDiv.outlineWidth, capturedDiv.outlineStyle, capturedDiv.outlineColor, capturedDiv.outlineOffset, absX, bottomY, capturedOuterW, capturedTotalH)
			}
		},
		PostDraw: func(ctx DrawContext, absX, absTopY float64) {
			// Restore clipping state.
			if capturedDiv.overflow == "hidden" {
				ctx.Stream.RestoreState()
			}
			// Restore opacity state.
			if capturedDiv.opacity > 0 && capturedDiv.opacity < 1 {
				ctx.Stream.RestoreState()
			}
			// Restore transform state.
			if len(capturedDiv.transforms) > 0 {
				ctx.Stream.RestoreState()
			}
		},
		Children: fittedBlocks,
	}

	// Lay out overlay children (position:absolute within this containing block).
	// Overlays are positioned at fixed offsets and don't affect normal flow.
	for _, ov := range d.overlays {
		ovWidth := ov.width
		if ovWidth <= 0 {
			ovWidth = innerWidth
		}
		ovPlan := ov.elem.PlanLayout(LayoutArea{Width: ovWidth, Height: totalH})
		if ovPlan.Status == LayoutNothing {
			// An overlay is out of the flow and never carried to another
			// page: one that does not fit the box it is positioned in is
			// drawn overflowing it, as an overflowing float is, rather
			// than not at all.
			ovPlan = ov.elem.PlanLayout(LayoutArea{Width: ovWidth, Height: 1e9})
		}
		for _, block := range ovPlan.Blocks {
			if ov.rightAligned {
				// CSS right: position from the right edge of the containing block.
				elemWidth := block.Width
				if elemWidth <= 0 {
					elemWidth = ovWidth
				}
				block.X += effectiveWidth - ov.x - elemWidth
			} else {
				block.X += d.padding.Left + ov.x
			}
			block.Y += d.padding.Top + ov.y
			containerBlock.Children = append(containerBlock.Children, block)
		}
	}

	consumed := d.spaceBefore + totalH + d.spaceAfter
	blocks := []PlacedBlock{containerBlock}

	if allFit {
		return LayoutPlan{Status: LayoutFull, Consumed: consumed, Blocks: blocks}
	}

	// Create overflow Div with remaining children.
	// It starts as a copy, so it keeps every property of the box (width,
	// alignment, opacity, clipping, radii, transform, structure tag); only
	// what belongs to the first fragment or to the box as a whole is reset.
	continuation := *d
	overflowDiv := &continuation
	overflowDiv.elements = overflowElements
	overflowDiv.continued = true
	overflowDiv.overlays = nil // placed once, on the first fragment
	overflowDiv.spaceBefore = 0
	overflowDiv.clear = ""
	overflowDiv.keepTogether = false
	// The first fragment already took the box's definite, minimum and
	// maximum height; the rest is as tall as the content left.
	overflowDiv.heightUnit = nil
	overflowDiv.aspectRatio = 0
	overflowDiv.minHeight, overflowDiv.minHeightUnit = 0, nil
	overflowDiv.maxHeight, overflowDiv.maxHeightUnit = 0, nil
	// The edge at the break is cut straight: no top border, square corners.
	overflowDiv.borderRadius[0], overflowDiv.borderRadius[1] = 0, 0
	overflowDiv.borderRadiusPct[0], overflowDiv.borderRadiusPct[1] = 0, 0
	overflowDiv.borders.Top = Border{}
	return LayoutPlan{
		Status: LayoutPartial, Consumed: consumed, Blocks: blocks, Overflow: overflowDiv,
	}
}

// divLayoutRef carries Div-specific rendering data on a Line.
type divLayoutRef struct {
	div           *Div
	contentHeight float64
	totalHeight   float64
	innerWidth    float64
	outerWidth    float64
}
