// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

// TestMarginBoxUsesFallbackFont checks that margin-box text the standard
// font cannot encode is drawn with the fallback font, split by font as
// body text is, while the rest stays in the standard font.
func TestMarginBoxUsesFallbackFont(t *testing.T) {
	emb := loadSyntheticCJKEmbedded(t)
	r := NewRenderer(612, 792, Margins{Top: 72, Right: 72, Bottom: 72, Left: 72})
	r.Add(NewParagraph("Body", font.Helvetica, 12))
	r.SetMarginBoxes(map[string]MarginBox{
		"bottom-left": {Content: "Foot 中华 end", FontSize: 9, Fallback: font.NewFallback(emb)},
	})
	pages := renderBalanced(t, r)
	stream := string(pages[0].Stream.Bytes())
	if strings.Contains(stream, "(Foot ?? end)") || strings.Contains(stream, "??") {
		t.Errorf("margin box drew substitutes:\n%s", stream)
	}
	if m := hexTjRe.FindStringSubmatch(stream); m == nil || m[1] != "00010002" {
		t.Errorf("want the fallback glyphs 中华 as <00010002> Tj, got %v in:\n%s", m, stream)
	}
	if !strings.Contains(stream, "(Foot ) Tj") || !strings.Contains(stream, "( end) Tj") {
		t.Errorf("want the Latin parts in the standard font:\n%s", stream)
	}
}
