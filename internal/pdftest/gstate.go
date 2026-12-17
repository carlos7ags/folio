// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

// Package pdftest holds checks on generated PDF content that tests across
// the module share. It depends on nothing else in the module, so the
// layout package's own tests can use it.
package pdftest

import (
	"fmt"
)

// CheckGraphicsStateBalance reports an error unless every q operator in
// the content stream is matched by a later Q and no Q comes before its q.
// An unmatched q leaves a clip or transform in force over everything
// drawn after it, which text extraction cannot see.
func CheckGraphicsStateBalance(stream []byte) error {
	depth := 0
	saves := 0
	for op := range operators(stream) {
		switch op {
		case "q":
			depth++
			saves++
		case "Q":
			depth--
			if depth < 0 {
				return fmt.Errorf("restore (Q) with no open save after %d saves", saves)
			}
		}
	}
	if depth != 0 {
		return fmt.Errorf("%d of %d q operators have no matching Q", depth, saves)
	}
	return nil
}

// operators yields the operators of a content stream, skipping operands:
// strings, hex strings, names, numbers, arrays, dictionaries and inline
// image data.
func operators(s []byte) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		i := 0
		for i < len(s) {
			c := s[i]
			switch {
			case isSpace(c):
				i++
			case c == '%':
				for i < len(s) && s[i] != '\n' && s[i] != '\r' {
					i++
				}
			case c == '(':
				i = skipString(s, i)
			case c == '<' && i+1 < len(s) && s[i+1] == '<', c == '>' && i+1 < len(s) && s[i+1] == '>':
				i += 2
			case c == '<':
				for i < len(s) && s[i] != '>' {
					i++
				}
				i++
			case c == '[' || c == ']' || c == '{' || c == '}':
				i++
			case c == '/':
				i++
				for i < len(s) && !isSpace(s[i]) && !isDelim(s[i]) {
					i++
				}
			default:
				start := i
				for i < len(s) && !isSpace(s[i]) && !isDelim(s[i]) {
					i++
				}
				if i == start {
					i++
					continue
				}
				tok := string(s[start:i])
				if isNumber(tok) || tok == "true" || tok == "false" || tok == "null" {
					continue
				}
				if tok == "ID" {
					i = skipInlineImage(s, i)
				}
				if !yield(tok) {
					return
				}
			}
		}
	}
}

// skipString returns the index after the literal string opening at i,
// honouring nested parentheses and backslash escapes.
func skipString(s []byte, i int) int {
	depth := 0
	for i < len(s) {
		switch s[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}

// skipInlineImage returns the index after the EI that ends the inline
// image data starting after the ID operator at i.
func skipInlineImage(s []byte, i int) int {
	for j := i + 1; j+1 < len(s); j++ {
		if s[j] == 'E' && s[j+1] == 'I' && isSpace(s[j-1]) && (j+2 == len(s) || isSpace(s[j+2])) {
			return j + 2
		}
	}
	return len(s)
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func isNumber(tok string) bool {
	for i := 0; i < len(tok); i++ {
		c := tok[i]
		if (c < '0' || c > '9') && c != '.' && c != '-' && c != '+' {
			return false
		}
	}
	return true
}
