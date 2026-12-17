// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package font

// IsDefaultIgnorable reports whether r has the Unicode property
// Default_Ignorable_Code_Point (DerivedCoreProperties.txt): format
// controls such as U+200B ZERO WIDTH SPACE, U+200D ZERO WIDTH JOINER,
// U+FEFF ZERO WIDTH NO-BREAK SPACE, bidi controls and variation
// selectors. Such characters are not drawn and have no advance: the
// standard fonts measure them as zero width and leave them out of
// [Standard.Encode], and embedded fonts leave them out of
// [EmbeddedFont.EncodeString] and its measurements.
//
// Three groups with the property are excluded because they are drawn
// today: U+00AD SOFT HYPHEN, which WinAnsiEncoding encodes, and the
// Hangul fillers (U+115F, U+1160, U+3164, U+FFA0), which take part in
// jamo sequences that fonts compose into syllables.
func IsDefaultIgnorable(r rune) bool {
	switch {
	case r < 0x034F:
		return false
	case r == 0x034F, r == 0x061C:
		return true
	case r == 0x17B4, r == 0x17B5:
		return true
	case r >= 0x180B && r <= 0x180F:
		return true
	case r >= 0x200B && r <= 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2060 && r <= 0x206F:
		return true
	case r >= 0xFE00 && r <= 0xFE0F:
		return true
	case r == 0xFEFF:
		return true
	case r >= 0xFFF0 && r <= 0xFFF8:
		return true
	case r >= 0x1BCA0 && r <= 0x1BCA3:
		return true
	case r >= 0x1D173 && r <= 0x1D17A:
		return true
	case r >= 0xE0000 && r <= 0xE0FFF:
		return true
	}
	return false
}
