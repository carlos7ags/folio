// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package pdftest

import "testing"

func TestCheckGraphicsStateBalance(t *testing.T) {
	tests := []struct {
		name   string
		stream string
		ok     bool
	}{
		{"empty", "", true},
		{"balanced", "q 1 0 0 1 0 0 cm q 0 0 10 10 re W n Q Q", true},
		{"unclosed clip", "q 0 0 10 10 re W n BT /F1 12 Tf (x) Tj ET", false},
		{"restore first", "Q q", false},
		{"q inside string", "BT (q q \\) q) Tj ET", true},
		{"Q inside hex and name", "q <51> Tj /Q Do Q", true},
		{"nested string", "q (a (Q) b) Tj Q", true},
		{"inline image data", "q BI /W 1 /H 1 ID Q\x00q EI Q", true},
		{"comment", "q % Q\nQ", true},
		{"dict operand", "q /Span <</ActualText (Q)>> BDC EMC Q", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckGraphicsStateBalance([]byte(tt.stream))
			if (err == nil) != tt.ok {
				t.Errorf("CheckGraphicsStateBalance(%q) = %v, want ok=%v", tt.stream, err, tt.ok)
			}
		})
	}
}
