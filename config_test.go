package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidConfig(t *testing.T) {
	valid := configEntry("feed.xml", "https://example.com/blog/", "Example")
	unknown := configEntry("feed.xml", valid["url"], valid["title"])
	unknown["parser"] = "unknown"
	for _, entries := range [][]map[string]string{
		{valid, valid},
		{configEntry("../feed.xml", valid["url"], valid["title"])},
		{unknown},
	} {
		if _, err := loadConfig(writeConfig(t, entries), listingAdapters); err == nil {
			t.Errorf("invalid config accepted: %v", entries)
		}
	}
}

func TestConfigJSONValidation(t *testing.T) {
	const valid = `[{"filename":"feed.xml","url":"https://example.com/","title":"Example","description":"Updates","parser":"thinking-machines"}]`
	for _, tc := range []struct{ name, input, want string }{
		{"unknown field", strings.Replace(valid, `"parser":`, `"extra":"value","parser":`, 1), `unknown field "extra"`},
		{"missing field", strings.Replace(valid, `"title":"Example",`, "", 1), "must provide"},
		{"non-string field", strings.Replace(valid, `"Example"`, `123`, 1), "cannot unmarshal number"},
		{"trailing value", valid + ` []`, "single JSON value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "feeds.json")
			if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := loadConfig(path, listingAdapters)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func configEntry(filename, url, title string) map[string]string {
	return map[string]string{"filename": filename, "url": url, "title": title, "description": "Research notes", "parser": "thinking-machines"}
}

func writeConfig(t *testing.T, entries []map[string]string) string {
	t.Helper()
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "feeds.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
