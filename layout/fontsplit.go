// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/unicode/grapheme"
)

// SplitTextByFont splits text into runs drawn by a standard font and a
// chain of fallback fonts. A grapheme cluster that std can encode stays
// in std; any other cluster goes to the first face in fb that has a
// glyph for each of its characters, or to the first face when none has.
// A cluster made only of default-ignorable characters (see
// [font.IsDefaultIgnorable]) joins the run around it instead of
// starting one. The text is normalized to NFC first, so a letter and a
// combining mark that compose to a character std encodes stay in std.
//
// Adjacent clusters that resolve to the same font share a run. Only
// Text, Font and Embedded are set on the returned runs. With fb nil,
// or when std encodes the whole text, a single std run is returned.
func SplitTextByFont(text string, std *font.Standard, fb *font.Fallback) []TextRun {
	text = normalizeText(text)
	if fb == nil || std.CanEncode(text) {
		return []TextRun{{Text: text, Font: std}}
	}
	run := func(s string, emb *font.EmbeddedFont) TextRun {
		if emb != nil {
			return TextRun{Text: s, Embedded: emb}
		}
		return TextRun{Text: s, Font: std}
	}
	var runs []TextRun
	var cur *font.EmbeddedFont
	decided := false
	start := 0
	breaks := grapheme.Breaks(text)
	for i := 0; i+1 < len(breaks); i++ {
		cluster := text[breaks[i]:breaks[i+1]]
		if ignorableOnly(cluster) {
			continue
		}
		var want *font.EmbeddedFont
		if !std.CanEncode(cluster) {
			want = coveringFace(fb, cluster)
		}
		if !decided {
			cur, decided = want, true
			continue
		}
		if want != cur {
			runs = append(runs, run(text[start:breaks[i]], cur))
			start, cur = breaks[i], want
		}
	}
	return append(runs, run(text[start:], cur))
}

// coveringFace returns the first face in fb with a glyph for every
// character of s that is not default-ignorable, or the first face.
func coveringFace(fb *font.Fallback, s string) *font.EmbeddedFont {
	faces := fb.Faces()
	for _, ef := range faces {
		covered := true
		for _, r := range s {
			if !font.IsDefaultIgnorable(r) && ef.Face().GlyphIndex(r) == 0 {
				covered = false
				break
			}
		}
		if covered {
			return ef
		}
	}
	return faces[0]
}

// ignorableOnly reports whether every character of s is default-ignorable.
func ignorableOnly(s string) bool {
	for _, r := range s {
		if !font.IsDefaultIgnorable(r) {
			return false
		}
	}
	return s != ""
}
