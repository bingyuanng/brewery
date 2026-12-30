// Package htmlutil provides helpers shared by HTML parsers.
package htmlutil

import (
	"bytes"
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

// Description extracts the page's description or Open Graph fallback from HTML metadata.
func Description(body []byte) string {
	z := html.NewTokenizer(bytes.NewReader(body))
	var description, openGraph string
scan:
	for typ := z.Next(); typ != html.ErrorToken; typ = z.Next() {
		if typ != html.StartTagToken && typ != html.EndTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		switch {
		case token.Data == "head" && typ != html.StartTagToken, token.Data == "body" && typ != html.EndTagToken:
			break scan
		case token.Data == "meta" && typ != html.EndTagToken:
			kind := Attr(token, "name")
			if kind == "" {
				kind = Attr(token, "property")
			}
			switch strings.ToLower(kind) {
			case "description":
				if description == "" {
					description = strings.Join(Fields(Attr(token, "content")), " ")
				}
			case "og:description":
				if openGraph == "" {
					openGraph = strings.Join(Fields(Attr(token, "content")), " ")
				}
			}
		}
	}
	if description == "" {
		description = openGraph
	}
	return description
}
