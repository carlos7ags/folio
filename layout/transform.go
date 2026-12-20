// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "math"

// TransformOp represents a single CSS transform function.
type TransformOp struct {
	Type   string     // "rotate", "scale", "translate", "skew", "skewX", "skewY"
	Values [2]float64 // up to 2 parameters (e.g. scaleX, scaleY)
}

// ComputeTransformMatrix combines the transform operations and returns the
// 2D affine matrix [a b c d e f]. As in CSS, each operation works in the
// coordinate system set up by the ones before it, so the last operation is
// applied to a point first.
//
// The PDF transformation matrix maps to:
//
//	| a  b  0 |
//	| c  d  0 |
//	| e  f  1 |
func ComputeTransformMatrix(ops []TransformOp) (a, b, c, d, e, f float64) {
	// Start with identity matrix.
	a, b, c, d, e, f = 1, 0, 0, 1, 0, 0

	for _, op := range ops {
		var oa, ob, oc, od, oe, of float64
		switch op.Type {
		case "rotate":
			rad := op.Values[0] * math.Pi / 180
			cos := math.Cos(rad)
			sin := math.Sin(rad)
			oa, ob, oc, od, oe, of = cos, sin, -sin, cos, 0, 0
		case "scale":
			sx := op.Values[0]
			sy := op.Values[1]
			oa, ob, oc, od, oe, of = sx, 0, 0, sy, 0, 0
		case "translate":
			tx := op.Values[0]
			ty := op.Values[1]
			oa, ob, oc, od, oe, of = 1, 0, 0, 1, tx, ty
		case "skew":
			oa, ob, oc, od, oe, of = 1, math.Tan(op.Values[1]*math.Pi/180), math.Tan(op.Values[0]*math.Pi/180), 1, 0, 0
		case "skewX":
			rad := op.Values[0] * math.Pi / 180
			oa, ob, oc, od, oe, of = 1, 0, math.Tan(rad), 1, 0, 0
		case "skewY":
			rad := op.Values[0] * math.Pi / 180
			oa, ob, oc, od, oe, of = 1, math.Tan(rad), 0, 1, 0, 0
		default:
			continue
		}
		// PDF matrices act on row vectors (p' = p x M), so the operation
		// applied first stands on the left: result = op * current.
		na := oa*a + ob*c
		nb := oa*b + ob*d
		nc := oc*a + od*c
		nd := oc*b + od*d
		ne := oe*a + of*c + e
		nf := oe*b + of*d + f
		a, b, c, d, e, f = na, nb, nc, nd, ne, nf
	}
	return
}
