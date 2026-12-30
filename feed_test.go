package main

import (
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
	if err := run(config, output, listingAdapters, server.Client(), 1); err != nil {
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

func (testListingAdapter) ListingRequest(address string) (string, string, error) {
	return address + "listing.xml", "application/xml", nil
}

func (testListingAdapter) ParseListing(body []byte, address string) ([]adapters.Post, error) {
	var article struct {
		XMLName     xml.Name  `xml:"article"`
		Title       string    `xml:"title"`
		Description *string   `xml:"description"`
		Date        time.Time `xml:"datetime,attr"`
	}
	if err := xml.Unmarshal(body, &article); err != nil {
		return nil, err
	}
	return []adapters.Post{{
		Title: article.Title, URL: strings.TrimSuffix(address, "listing.xml") + "release/",
		Published: article.Date, Description: article.Description,
	}}, nil
}

func TestGenerateFeedFromListingMetadata(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/updates/listing.xml", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/xml" {
			http.Error(w, "expected application/xml", http.StatusNotAcceptable)
			return
		}
		fmt.Fprint(w, `<article datetime="2025-10-27T01:00:00+01:00"><title>Release notes</title><description>What changed</description></article>`)
	})
	// The item URL has no handler: generation can only succeed without fetching it.
	server := httptest.NewServer(mux)
	defer server.Close()

	entry := configEntry("updates.xml", server.URL+"/updates/", "Updates")
	entry["parser"] = "test-listing"
	output := t.TempDir()
	if err := run(writeConfig(t, []map[string]string{entry}), output, map[string]adapters.Listing{
		"test-listing": testListingAdapter{},
	}, server.Client(), 1); err != nil {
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
	if feed.Channel.Link != entry["url"] || len(items) != 1 || items[0].Title != "Release notes" || items[0].Link != entry["url"]+"release/" ||
		items[0].Description != "What changed" || items[0].PubDate != "Mon, 27 Oct 2025 00:00:00 GMT" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestDescriptionPreview(t *testing.T) {
	long := strings.Repeat("Research notes. ", 80)
	preview := descriptionPreview(long)
	prefix, truncated := strings.CutSuffix(preview, "…")
	if !truncated || prefix == "" || !strings.HasPrefix(long, prefix) || utf8.RuneCountInString(preview) > 280 {
		t.Fatalf("unexpected truncated preview: %q", preview)
	}
}

func TestRunBuildsFeedsConcurrently(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	mux := http.NewServeMux()
	for _, path := range []string{"/broken/", "/working/"} {
		mux.HandleFunc(path+"{$}", func(w http.ResponseWriter, r *http.Request) {
			started <- r.URL.Path
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			if path == "/broken/" {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `<a class="post-item-link" href="post/"><h2 class="post-title">Post</h2><time datetime="2025-10-27"></time></a>`)
		})
	}
	mux.HandleFunc("/working/post/{$}", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<head><meta name="description" content="Post description"></head>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	config := writeConfig(t, []map[string]string{
		configEntry("broken.xml", server.URL+"/broken/", "Broken"),
		configEntry("working.xml", server.URL+"/working/", "Working"),
	})
	output := t.TempDir()
	done := make(chan error, 1)
	go func() { done <- run(config, output, listingAdapters, client, 2) }()

	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	seen := make(map[string]bool)
	for range 2 {
		select {
		case path := <-started:
			seen[path] = true
		case <-deadline.C:
			close(release)
			<-done
			t.Fatalf("expected both listings to start before either finished; started %v", seen)
		}
	}
	close(release)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("got %v, want an error for the unavailable feed", err)
	}
	if data, err := os.ReadFile(filepath.Join(output, "working.xml")); err != nil || !strings.Contains(string(data), "Post description") {
		t.Fatalf("successful feed not written: %s (%v)", data, err)
	}
}
