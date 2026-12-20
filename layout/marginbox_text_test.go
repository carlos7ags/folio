// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// charWidth measures every rune as 1pt.
func charWidth(s string) float64 { return float64(utf8.RuneCountInString(s)) }

func TestMarginBoxLines(t *testing.T) {
	tests := []struct {
		name             string
		text             string
		width            float64
		noWrap, ellipsis bool
		want             []string
	}{
		{"fits", "abc def", 7, false, false, []string{"abc def"}},
		{"wraps at spaces", "abc def ghi", 7, false, false, []string{"abc def", "ghi"}},
		{"breaks a long word", "abcdefghij", 4, false, false, []string{"abcd", "efgh", "ij"}},
		{"nowrap overflows", "abc def ghi", 7, true, false, []string{"abc def ghi"}},
		{"ellipsis", "abc def ghi", 7, true, true, []string{"abc..."}},
		{"ellipsis cuts a word", "abcdefghij", 6, true, true, []string{"abc..."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := marginBoxLines(tt.text, tt.width, tt.noWrap, tt.ellipsis, charWidth)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("marginBoxLines(%q, %v) = %q, want %q", tt.text, tt.width, got, tt.want)
			}
		})
	}
}

func TestMarginBoxWidths(t *testing.T) {
	tests := []struct {
		name               string
		l, c, r            float64
		hasCenter          bool
		wantL, wantC, want float64
	}{
		{"left only", 50, 0, 0, false, 100, 0, 50},
		{"sides fit", 30, 0, 40, false, 60, 0, 70},
		{"sides share", 150, 0, 50, false, 75, 0, 25},
		{"center fits", 10, 20, 30, true, 40, 40, 40},
		{"center shares", 100, 100, 0, true, 100.0 / 3, 100.0 / 3, 100.0 / 3},
		{"center alone", 0, 300, 0, true, 0, 100, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, c, r := marginBoxWidths(tt.l, tt.c, tt.r, tt.hasCenter, 100)
			if !near(l, tt.wantL) || !near(c, tt.wantC) || !near(r, tt.want) {
				t.Errorf("marginBoxWidths = %v, %v, %v; want %v, %v, %v", l, c, r, tt.wantL, tt.wantC, tt.want)
			}
		})
	}
}

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }
