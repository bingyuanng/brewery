package adapters

import "testing"

func TestMissingPostsFails(t *testing.T) {
	if _, err := (ThinkingMachines{}).ParseListing([]byte(`<a href="/blog/">Blog</a>`), "https://example.com/blog/"); err == nil {
		t.Fatal("empty feed should fail")
	}
}
