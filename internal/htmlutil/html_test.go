package htmlutil

import (
	"strings"
	"testing"
)

func TestDescription(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Research notes. ", 80))
	cases := []struct{ name, html, want string }{
		{"standard metadata wins", `<head><meta property="og:description" content="Fallback"><meta name="description" content=" A &amp;  B "></head>`, "A & B"},
		{"Open Graph fallback is not truncated", `<head><meta property="og:description" content="` + long + `"></head>`, long},
		{"body metadata ignored", `<body><meta name="description" content="Ignore"></body>`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Description([]byte(tc.html)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
