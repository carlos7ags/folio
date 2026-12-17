// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html

import (
	"testing"

	"github.com/carlos7ags/folio/internal/pdftest"
	"github.com/carlos7ags/folio/layout"
)

// renderBalanced renders r and fails the test unless every page's content
// stream restores each graphics state it saves.
func renderBalanced(tb testing.TB, r *layout.Renderer) []layout.PageResult {
	tb.Helper()
	pages := r.Render()
	for i, p := range pages {
		if err := pdftest.CheckGraphicsStateBalance(p.Stream.Bytes()); err != nil {
			tb.Errorf("page %d content stream: %v", i, err)
		}
	}
	return pages
}
