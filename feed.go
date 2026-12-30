package main

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bingyuanng/brewery/internal/adapters"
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

func run(config, output string, registry map[string]adapters.Listing) error {
	sources, err := loadConfig(config, registry)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	defer client.CloseIdleConnections()
	for _, s := range sources {
		body, err := fetchHTML(client, s.url)
		if err != nil {
			return err
		}
		posts, err := s.adapter.ParseListing(body, s.url)
		if err != nil {
			return err
		}
		sort.SliceStable(posts, func(i, j int) bool { return posts[i].Published.After(posts[j].Published) })
		feed := rss{Version: "2.0", Channel: channel{Title: s.title, Link: s.url, Description: s.description}}
		for _, p := range posts {
			body, err := fetchHTML(client, p.URL)
			if err != nil {
				return err
			}
			feed.Channel.Items = append(feed.Channel.Items, item{
				Title: p.Title, Link: p.URL, GUID: guid{"true", p.URL},
				Description: escapeDescription.Replace(parseDescription(body)),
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
	}
	return nil
}
