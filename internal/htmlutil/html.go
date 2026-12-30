// Package htmlutil provides helpers shared by HTML parsers.
package htmlutil

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Fields splits text on Unicode whitespace and the ASCII information separators.
func Fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' })
}

// Attr returns the last value for the named attribute, or an empty string.
func Attr(token html.Token, key string) string {
	for i := len(token.Attr) - 1; i >= 0; i-- {
		if token.Attr[i].Key == key {
			return token.Attr[i].Val
		}
	}
	return ""
}

// HasClass reports whether the token contains the given CSS class.
func HasClass(token html.Token, name string) bool {
	for _, class := range Fields(Attr(token, "class")) {
		if class == name {
			return true
		}
	}
	return false
}
