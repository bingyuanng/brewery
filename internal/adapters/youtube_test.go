package adapters

import (
	"strings"
	"testing"
	"time"
)

const youtubeTestChannel = "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q"

func TestYouTubeListingRequest(t *testing.T) {
	const want = "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFsXVk37bltHxD1rDPwtNM8Q"
	address, accept, err := (YouTube{}).ListingRequest(youtubeTestChannel + "/?ref=test")
	if err != nil || address != want || accept != "application/atom+xml" {
		t.Fatalf("got (%q, %q, %v), want (%q, application/atom+xml, nil)", address, accept, err, want)
	}

	for _, address := range []string{
		"https://www.youtube.com/@example",
		"https://www.youtube.com/channel/UCtoo-short",
		"https://example.com/channel/UCsXVk37bltHxD1rDPwtNM8Q",
	} {
		if _, _, err := (YouTube{}).ListingRequest(address); err == nil {
			t.Errorf("accepted unsupported channel URL %q", address)
		}
	}
}

func TestYouTubeParseListing(t *testing.T) {
	const atom = `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:yt="http://www.youtube.com/xml/schemas/2015" xmlns:media="http://search.yahoo.com/mrss/">
  <entry>
    <yt:videoId>AbCdEf12345</yt:videoId><title>One &amp; two</title>
    <published>2025-10-27T01:00:00+01:00</published>
    <updated>2025-10-28T00:00:00Z</updated>
    <media:group><media:description>A &amp; B</media:description></media:group>
  </entry>
  <entry>
    <yt:videoId>XyZaBc67890</yt:videoId><title>No description</title>
    <published>2025-10-26T00:00:00Z</published>
  </entry>
</feed>`
	adapter := YouTube{}
	address, _, err := adapter.ListingRequest(youtubeTestChannel)
	if err != nil {
		t.Fatal(err)
	}
	posts, err := adapter.ParseListing([]byte(atom), address)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 {
		t.Fatalf("got %d posts, want 2", len(posts))
	}
	post := posts[0]
	if post.Title != "One & two" || post.URL != "https://www.youtube.com/watch?v=AbCdEf12345" ||
		!post.Published.Equal(time.Date(2025, 10, 27, 0, 0, 0, 0, time.UTC)) ||
		post.Description == nil || *post.Description != "A & B" {
		t.Fatalf("unexpected first post: %+v", post)
	}
	if description := posts[1].Description; description == nil || *description != "" {
		t.Fatalf("expected an explicitly empty description, got %v", description)
	}

	invalid := strings.Replace(atom, "<yt:videoId>AbCdEf12345</yt:videoId>", "", 1)
	if _, err := adapter.ParseListing([]byte(invalid), address); err == nil {
		t.Fatal("accepted an entry without a video ID")
	}
}
