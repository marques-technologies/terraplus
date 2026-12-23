// Package text prepares text from providers, files and the network for the terminal.
package text

import (
	"strings"
	"unicode"
)

// NoDescription stands for a field that the schema does not describe.
const NoDescription = "(no description in the schema)"

// Clean drops control characters, so outside text cannot drive the terminal.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// Describe returns a description in one line, or says that there is none.
func Describe(s string) string {
	if s = strings.Join(strings.Fields(Clean(s)), " "); s == "" {
		return NoDescription
	}
	return s
}
