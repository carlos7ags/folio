// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package svg

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/content"
)

func TestNestedSVGViewport(t *testing.T) {
	tests := []struct {
		name, attrs, clip, matrix string
	}{
		{"square", `width="50" height="50" viewBox="0 0 10 10"`, "0 0 50 50", "5 0 0 5 0 0"},
		{"slice", `x="7" y="11" width="50" height="30" viewBox="0 0 10 10" preserveAspectRatio="xMinYMax slice"`, "7 11 50 30", "5 0 0 5 7 -9"},
		{"none", `x="10%" width="25%" viewBox="1 2 10 10" preserveAspectRatio="none"`, "20 0 50 200", "5 0 0 20 15 -40"},
		{"no viewBox", `x="4" y="9" width="20" height="30"`, "4 9 20 30", "1 0 0 1 4 9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(`<svg viewBox="0 0 200 200">
				<svg ` + tt.attrs + `><rect width="10" height="10" fill="red"/></svg>
				<rect width="3" height="4" fill="blue"/>
			</svg>`)
			if err != nil {
				t.Fatal(err)
			}
			stream := content.NewStream()
			doc.Draw(stream, 0, 0, 200, 200)
			out := string(stream.Bytes())
			want := "q\n" + tt.clip + " re\nW\nn\n" + tt.matrix + " cm\n"
			if !strings.Contains(out, want) {
				t.Errorf("want nested viewport %q, got:\n%s", want, out)
			}
			_, tail, ok := strings.Cut(out, "0 0 10 10 re")
			before, _, sibling := strings.Cut(tail, "0 0 3 4 re")
			if !ok || !sibling || !strings.Contains(before, "\nQ\n") {
				t.Errorf("nested viewport must be restored before the sibling:\n%s", out)
			}
		})
	}
}
