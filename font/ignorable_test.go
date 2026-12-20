// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"bytes"
	"math"
	"os"
	"testing"
)

func TestIsDefaultIgnorable(t *testing.T) {
	tests := []struct {
		r    rune
		want bool
	}{
		{'A', false},
		{' ', false},
		{'\u00AD', false}, // soft hyphen: WinAnsi encodes it
		{'\u034F', true},
		{'\u200B', true},
		{'\u200C', true},
		{'\u200D', true},
		{'\u202E', true},
		{'\u2060', true},
		{'\u2066', true},
		{'\uFE0F', true},
		{'\uFEFF', true},
		{'\u3164', false}, // Hangul filler
		{0xE0001, true},
		{'μ', false},
	}
	for _, tt := range tests {
		if got := IsDefaultIgnorable(tt.r); got != tt.want {
			t.Errorf("IsDefaultIgnorable(%U) = %v, want %v", tt.r, got, tt.want)
		}
	}
}

// TestStandardDropsDefaultIgnorable checks that a standard font neither
// draws nor measures default-ignorable characters, and does not report
// them as needing a fallback font.
func TestStandardDropsDefaultIgnorable(t *testing.T) {
	text := "A\u200BB\uFEFFC\u2060D\u200DE"
	if !Helvetica.CanEncode(text) {
		t.Errorf("CanEncode(%q) = false, want true", text)
	}
	if got := Helvetica.Encode(text); got != "ABCDE" {
		t.Errorf("Encode(%q) = %q, want %q", text, got, "ABCDE")
	}
	if got, want := Helvetica.MeasureString(text, 12), Helvetica.MeasureString("ABCDE", 12); got != want {
		t.Errorf("MeasureString(%q) = %v, want %v (as ABCDE)", text, got, want)
	}
	prefixes := Helvetica.MeasureStringPrefixes(text, 12)
	if last := prefixes[len(prefixes)-1]; last != Helvetica.MeasureString(text, 12) {
		t.Errorf("last prefix width %v != MeasureString %v", last, Helvetica.MeasureString(text, 12))
	}
	if got := Symbol.Encode("a\u200Bb"); got != "ab" {
		t.Errorf("Symbol.Encode = %q, want %q", got, "ab")
	}
	// A soft hyphen is in WinAnsi and is still encoded.
	if got := Helvetica.Encode("a\u00ADb"); got != "a\xADb" {
		t.Errorf("Encode with soft hyphen = %q", got)
	}
}

// TestStandardMeasuresSubstituteAsQuestionMark checks that a character
// outside WinAnsi is measured as the '?' Encode draws for it, so the
// space after it is not overprinted.
func TestStandardMeasuresSubstituteAsQuestionMark(t *testing.T) {
	if Helvetica.Encode("μ") != "?" {
		t.Fatalf("Encode(μ) = %q, want ?", Helvetica.Encode("μ"))
	}
	got := Helvetica.MeasureString("a μ Ω ≥ b", 12)
	want := Helvetica.MeasureString("a ? ? ? b", 12)
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("MeasureString = %v, want %v (as drawn with ?)", got, want)
	}
}

// TestEmbeddedDropsDefaultIgnorable checks that an embedded font neither
// emits glyphs for default-ignorable characters nor measures them.
func TestEmbeddedDropsDefaultIgnorable(t *testing.T) {
	data, err := os.ReadFile("testdata/synthetic_cjk.ttf")
	if err != nil {
		t.Fatal(err)
	}
	face, err := ParseTTF(data)
	if err != nil {
		t.Fatal(err)
	}
	ef := NewEmbeddedFont(face)
	text := "中\u200B华\uFEFF人"
	if got, want := ef.EncodeString(text), ef.EncodeString("中华人"); !bytes.Equal(got, want) {
		t.Errorf("EncodeString(%q) = %x, want %x", text, got, want)
	}
	if got, want := ef.MeasureString(text, 10), ef.MeasureString("中华人", 10); got != want {
		t.Errorf("MeasureString(%q) = %v, want %v", text, got, want)
	}
	prefixes := ef.MeasureStringPrefixes(text, 10)
	if last := prefixes[len(prefixes)-1]; last != ef.MeasureString(text, 10) {
		t.Errorf("last prefix width %v != MeasureString %v", last, ef.MeasureString(text, 10))
	}
	if bl, rl, w := ef.PrefixFit(text, 10, 1e9); bl != len(text) || rl != 5 || w != ef.MeasureString(text, 10) {
		t.Errorf("PrefixFit = (%d, %d, %v), want (%d, 5, %v)", bl, rl, w, len(text), ef.MeasureString(text, 10))
	}
}
