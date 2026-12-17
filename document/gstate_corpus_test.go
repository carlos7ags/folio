// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStressExamplesBalanceGraphicsState renders the HTML stress-test
// examples and checks that every page restores each graphics state it
// saves.
func TestStressExamplesBalanceGraphicsState(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "examples", "stress-tests", "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no stress-test examples found")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			renderHTML(t, string(src), nil)
		})
	}
}
