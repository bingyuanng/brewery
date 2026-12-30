package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bingyuanng/brewery/internal/adapters"
	"github.com/bingyuanng/brewery/internal/htmlutil"
	"github.com/bingyuanng/brewery/internal/httpfetch"
)

type rss struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Channel channel  `xml:"channel"`
}

type channel struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Items       []item `xml:"item"`
}

type item struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        guid   `xml:"guid"`
	Description string `xml:"description,omitempty"`
	PubDate     string `xml:"pubDate"`
}

type guid struct {
	Permalink string `xml:"isPermaLink,attr"`
	Value     string `xml:",chardata"`
}

var escapeDescription = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func run(config, output string, registry map[string]adapters.Listing, client *http.Client, parallelFeeds int) error {
	if parallelFeeds < 1 {
		return fmt.Errorf("--parallel-feeds must be at least 1")
	}
	sources, err := loadConfig(config, registry)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		return err
	}
	slots := make(chan struct{}, min(parallelFeeds, len(sources)))
	errs := make([]error, len(sources))
	var jobs sync.WaitGroup
	for i, s := range sources {
		slots <- struct{}{}
		jobs.Go(func() {
			defer func() { <-slots }()
			if err := buildFeed(client, s, output); err != nil {
				errs[i] = fmt.Errorf("%s: %w", s.filename, err)
			}
		})
	}
	jobs.Wait()
	return errors.Join(errs...)
}

func buildFeed(client *http.Client, s source, output string) error {
	address, accept, err := s.adapter.ListingRequest(s.url)
	if err != nil {
		return err
	}
	body, err := httpfetch.Get(client, address, accept)
	if err != nil {
		return err
	}
	posts, err := s.adapter.ParseListing(body, address)
	if err != nil {
		return err
	}
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].Published.After(posts[j].Published) })
	feed := rss{Version: "2.0", Channel: channel{Title: s.title, Link: s.url, Description: s.description}}
	for _, p := range posts {
		var description string
		if p.Description != nil {
			description = *p.Description
		} else {
			body, err := httpfetch.Get(client, p.URL, "text/html")
			if err != nil {
				return err
			}
			description = htmlutil.Description(body)
		}
		feed.Channel.Items = append(feed.Channel.Items, item{
			Title: p.Title, Link: p.URL, GUID: guid{"true", p.URL},
			Description: escapeDescription.Replace(descriptionPreview(description)),
			PubDate:     p.Published.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"),
		})
	}
	data, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(output, s.filename)
	if err := os.WriteFile(path, append([]byte(xml.Header), data...), 0644); err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d posts)\n", path, len(posts))
	return nil
}

func descriptionPreview(description string) string {
	description = strings.Join(strings.Fields(description), " ")
	if utf8.RuneCountInString(description) <= 280 {
		return description
	}
	words := strings.Split(description, " ")
	n, width := 0, 0
	for _, word := range words {
		extra := utf8.RuneCountInString(word)
		if n != 0 {
			extra++
		}
		if width+extra > 279 {
			break
		}
		width += extra
		n++
	}
	return strings.Join(words[:n], " ") + "…"
}
