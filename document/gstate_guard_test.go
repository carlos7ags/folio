// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"testing"

	"github.com/carlos7ags/folio/internal/pdftest"
	"github.com/carlos7ags/folio/reader"
)

// assertBalancedPages fails the test unless every page's content stream
// restores each graphics state it saves.
func assertBalancedPages(t *testing.T, r *reader.PdfReader) {
	t.Helper()
	for i := range r.PageCount() {
		assertBalancedPage(t, r, i)
	}
}

// assertBalancedPage is assertBalancedPages for page i alone.
func assertBalancedPage(t *testing.T, r *reader.PdfReader, i int) {
	t.Helper()
	p, err := r.Page(i)
	if err != nil {
		t.Fatalf("Page(%d): %v", i, err)
	}
	data, err := p.ContentStream()
	if err != nil {
		t.Fatalf("ContentStream(%d): %v", i, err)
	}
	if err := pdftest.CheckGraphicsStateBalance(data); err != nil {
		t.Errorf("page %d content stream: %v", i, err)
	}
}
