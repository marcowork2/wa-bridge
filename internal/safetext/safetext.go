// Package safetext makes text from other people safe to print and to use in
// file names. Everybody who has your number can choose what arrives here.
package safetext

import (
	"strings"
	"unicode"
)

// Line returns s on one line without control characters.
func Line(s string) string {
	return strings.Join(strings.Fields(clean(s)), " ")
}

// Block returns s without control characters. Lines after the first are
// indented, so that a message cannot imitate the start of another message.
func Block(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	return strings.Join(lines, "\n    ")
}

// FileName returns s as one path element: letters, digits, space, '-' and '_'.
// It returns fallback when nothing is left.
func FileName(s, fallback string) string {
	const maxRunes = 60
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == maxRunes {
			break
		}
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
		n++
	}
	if out := strings.Join(strings.Fields(b.String()), " "); out != "" {
		return out
	}
	return fallback
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t', r == '\n', r == '\u2028', r == '\u2029':
			return ' '
		case unicode.IsControl(r), isBidi(r), r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
}

// isBidi reports characters that change the direction of the text around them.
func isBidi(r rune) bool {
	return r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}
