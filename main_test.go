package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bingyuanng/brewery/internal/adapters"
)

func TestGenerateFeeds(t *testing.T) {
	card := func(path, title, date string) string {
		return fmt.Sprintf(`<a class="post-item-link" href="%s"><h2 class="post-title">%s</h2><time datetime="%s"></time></a>`, path, title, date)
	}
	mux := http.NewServeMux()
	for _, path := range []string{"/blog/", "/news/"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, card("older/", "Older post", "2025-09-10"),
				card("newer/?ref=listing", "News &amp; <em>Research</em>", "2025-10-27"),
				card("newer/#intro", "Duplicate", "2025-10-27"))
		})
		mux.HandleFunc(path+"newer/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=windows-1252")
			fmt.Fprint(w, "<head><meta name=\"description\" content=\"Caf\xe9 &amp; &lt;research&gt;\"></head>")
		})
		mux.HandleFunc(path+"older/", func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `<body>No description</body>`)
		})
	}
	server := httptest.NewServer(mux)
	defer server.Close()

	entries := []map[string]string{
		configEntry("blog.xml", server.URL+"/blog/", "Blog"),
		configEntry("news.xml", server.URL+"/news/", "News"),
	}
	config := writeConfig(t, entries)
	output := t.TempDir()
	if err := run(config, output, listingAdapters); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(output, entry["filename"]))
		if err != nil {
			t.Fatal(err)
		}
		var feed rss
		if err := xml.Unmarshal(data, &feed); err != nil {
			t.Fatal(err)
		}
		ch := feed.Channel
		if feed.Version != "2.0" || ch.Title != entry["title"] || ch.Link != entry["url"] || ch.Description != entry["description"] || len(ch.Items) != 2 {
			t.Fatalf("unexpected feed: %+v", feed)
		}
		latest := ch.Items[0]
		if latest.Title != "News & Research" || latest.Link != ch.Link+"newer/" || latest.GUID.Value != latest.Link || latest.GUID.Permalink != "true" || latest.PubDate != "Mon, 27 Oct 2025 00:00:00 GMT" || latest.Description != "Café &amp; &lt;research&gt;" {
			t.Fatalf("unexpected latest item: %+v", latest)
		}
		if older := ch.Items[1]; older.Title != "Older post" || older.Description != "" {
			t.Fatalf("unexpected older item: %+v", older)
		}
	}
}

type testListingAdapter struct{}

func (testListingAdapter) ParseListing(body []byte, address string) ([]adapters.Post, error) {
	var article struct {
		XMLName xml.Name  `xml:"article"`
		Title   string    `xml:",chardata"`
		Date    time.Time `xml:"datetime,attr"`
	}
	if err := xml.Unmarshal(body, &article); err != nil {
		return nil, err
	}
	return []adapters.Post{{Title: article.Title, URL: address + "release/", Published: article.Date}}, nil
}

func TestGenerateFeedWithDifferentAdapter(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/updates/{$}", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<article datetime="2025-10-27T01:00:00+01:00">Release notes</article>`)
	})
	mux.HandleFunc("/updates/release/{$}", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<head><meta name="description" content="What changed"></head>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	entry := configEntry("updates.xml", server.URL+"/updates/", "Updates")
	entry["parser"] = "test-listing"
	output := t.TempDir()
	if err := run(writeConfig(t, []map[string]string{entry}), output, map[string]adapters.Listing{
		"test-listing": testListingAdapter{},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, "updates.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var feed rss
	if err := xml.Unmarshal(data, &feed); err != nil {
		t.Fatal(err)
	}
	items := feed.Channel.Items
	if len(items) != 1 || items[0].Title != "Release notes" || items[0].Link != entry["url"]+"release/" ||
		items[0].Description != "What changed" || items[0].PubDate != "Mon, 27 Oct 2025 00:00:00 GMT" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseDescription(t *testing.T) {
	long := strings.Repeat("Research notes. ", 80)
	cases := []struct{ name, html, want string }{
		{"standard metadata wins", `<head><meta property="og:description" content="Fallback"><meta name="description" content=" A &amp;  B "></head>`, "A & B"},
		{"body metadata ignored", `<body><meta name="description" content="Ignore"></body>`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseDescription([]byte(tc.html)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	preview := parseDescription([]byte(`<meta property="og:description" content="` + long + `">`))
	prefix, truncated := strings.CutSuffix(preview, "…")
	if !truncated || prefix == "" || !strings.HasPrefix(long, prefix) || utf8.RuneCountInString(preview) > 280 {
		t.Fatalf("unexpected truncated preview: %q", preview)
	}
}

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
