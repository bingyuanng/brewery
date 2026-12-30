package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/bingyuanng/brewery/internal/adapters"
)

type source struct {
	filename, url, title, description string
	adapter                           adapters.Listing
}

var filenamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*\.xml$`)

func loadConfig(path string, registry map[string]adapters.Listing) ([]source, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []map[string]string
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("config must be a non-empty list of sources")
	}
	sources := make([]source, 0, len(entries))
	seen := make(map[string]bool)
	for i, entry := range entries {
		parser := entry["parser"]
		s := source{
			filename: entry["filename"], url: entry["url"], title: entry["title"],
			description: entry["description"],
		}
		if len(entry) != 5 || strings.TrimSpace(s.filename) == "" || strings.TrimSpace(s.url) == "" ||
			strings.TrimSpace(s.title) == "" || strings.TrimSpace(s.description) == "" || strings.TrimSpace(parser) == "" {
			return nil, fmt.Errorf("source %d must provide filename, url, title, description, and parser", i+1)
		}
		if !filenamePattern.MatchString(s.filename) || seen[s.filename] {
			return nil, fmt.Errorf("invalid or duplicate filename: %s", s.filename)
		}
		parsed, err := url.Parse(s.url)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("source %d must use an HTTP(S) URL without credentials", i+1)
		}
		s.adapter = registry[parser]
		if s.adapter == nil {
			return nil, fmt.Errorf("unknown parser for %s: %s", s.filename, parser)
		}
		seen[s.filename] = true
		sources = append(sources, s)
	}
	return sources, nil
}
