package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/bingyuanng/brewery/internal/adapters"
)

type feedConfig struct {
	Filename    string `json:"filename"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Parser      string `json:"parser"`
}

type source struct {
	filename, url, title, description string
	adapter                           adapters.Listing
}

var filenamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*\.xml$`)

func loadConfig(path string, registry map[string]adapters.Listing) ([]source, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var entries []feedConfig
	if err := decoder.Decode(&entries); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("config must contain a single JSON value")
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("config must be a non-empty list of sources")
	}
	sources := make([]source, 0, len(entries))
	seen := make(map[string]bool)
	for i, entry := range entries {
		s := source{
			filename: entry.Filename, url: entry.URL, title: entry.Title,
			description: entry.Description,
		}
		if strings.TrimSpace(s.filename) == "" || strings.TrimSpace(s.url) == "" ||
			strings.TrimSpace(s.title) == "" || strings.TrimSpace(s.description) == "" || strings.TrimSpace(entry.Parser) == "" {
			return nil, fmt.Errorf("source %d must provide filename, url, title, description, and parser", i+1)
		}
		if !filenamePattern.MatchString(s.filename) || seen[s.filename] {
			return nil, fmt.Errorf("invalid or duplicate filename: %s", s.filename)
		}
		parsed, err := url.Parse(s.url)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("source %d must use an HTTP(S) URL without credentials", i+1)
		}
		s.adapter = registry[entry.Parser]
		if s.adapter == nil {
			return nil, fmt.Errorf("unknown parser for %s: %s", s.filename, entry.Parser)
		}
		seen[s.filename] = true
		sources = append(sources, s)
	}
	return sources, nil
}
