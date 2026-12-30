package adapters

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// YouTube reads a channel's long-form uploads from YouTube's native Atom feed.
type YouTube struct{}

var (
	youtubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	youtubeVideoID   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

func (YouTube) ListingRequest(address string) (string, string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", "", err
	}
	id, isChannel := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/channel/")
	switch strings.ToLower(u.Host) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		if isChannel && youtubeChannelID.MatchString(id) {
			return "https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + id[2:], "application/atom+xml", nil
		}
	}
	return "", "", fmt.Errorf("YouTube source must use a youtube.com/channel/UC… URL")
}

func (YouTube) ParseListing(body []byte, address string) ([]Post, error) {
	var feed struct {
		XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
		Entries []struct {
			VideoID   string    `xml:"http://www.youtube.com/xml/schemas/2015 videoId"`
			Title     string    `xml:"http://www.w3.org/2005/Atom title"`
			Published time.Time `xml:"http://www.w3.org/2005/Atom published"`
			Media     struct {
				Description string `xml:"http://search.yahoo.com/mrss/ description"`
			} `xml:"http://search.yahoo.com/mrss/ group"`
		} `xml:"http://www.w3.org/2005/Atom entry"`
	}
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	posts := make([]Post, 0, len(feed.Entries))
	for i, e := range feed.Entries {
		title := strings.TrimSpace(e.Title)
		if !youtubeVideoID.MatchString(e.VideoID) || title == "" || e.Published.IsZero() {
			return nil, fmt.Errorf("%s: invalid YouTube feed entry %d", address, i+1)
		}
		posts = append(posts, Post{
			Title: title, URL: "https://www.youtube.com/watch?v=" + e.VideoID,
			Published: e.Published, Description: &e.Media.Description,
		})
	}
	return posts, nil
}
