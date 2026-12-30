package adapters

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/bingyuanng/brewery/internal/htmlutil"
	"golang.org/x/net/html"
)

// ThinkingMachines parses the Thinking Machines Lab blog listing.
type ThinkingMachines struct{}

func (ThinkingMachines) ListingRequest(address string) (string, string, error) {
	return htmlListingRequest(address)
}

func postLink(listing *url.URL, prefix, href string) string {
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	resolved := listing.ResolveReference(ref)
	if resolved.Scheme != listing.Scheme || resolved.Host != listing.Host || resolved.User != nil {
		return ""
	}
	path := resolved.EscapedPath()
	if !strings.HasPrefix(path, prefix) || path == prefix {
		return ""
	}
	resolved.RawQuery, resolved.Fragment, resolved.RawFragment = "", "", ""
	resolved.ForceQuery = false
	return resolved.String()
}

func (ThinkingMachines) ParseListing(body []byte, address string) ([]Post, error) {
	listing, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimRight(listing.EscapedPath(), "/") + "/"
	z := html.NewTokenizer(bytes.NewReader(body))
	var posts []Post
	seen := make(map[string]bool)
	var addressInCard, dateText string
	var title strings.Builder
	inTitle := false
	for typ := z.Next(); typ != html.ErrorToken; typ = z.Next() {
		if typ == html.TextToken && inTitle {
			title.Write(z.Text())
			continue
		}
		if typ != html.StartTagToken && typ != html.EndTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		if typ != html.EndTagToken {
			switch {
			case token.Data == "a" && htmlutil.HasClass(token, "post-item-link"):
				if link := postLink(listing, prefix, htmlutil.Attr(token, "href")); link != "" {
					addressInCard, dateText, inTitle = link, "", false
					title.Reset()
				}
			case addressInCard != "" && token.Data == "h2" && htmlutil.HasClass(token, "post-title"):
				inTitle = true
			case addressInCard != "" && token.Data == "time":
				dateText = htmlutil.Attr(token, "datetime")
			}
		}
		if typ != html.StartTagToken {
			switch {
			case token.Data == "h2":
				inTitle = false
			case token.Data == "a" && addressInCard != "":
				name := strings.Join(htmlutil.Fields(title.String()), " ")
				if name == "" {
					return nil, fmt.Errorf("missing post title for %s", addressInCard)
				}
				published, err := time.Parse("2006-01-02", dateText)
				if err != nil {
					published, err = time.Parse("20060102", dateText)
				}
				if err != nil || published.Year() == 0 {
					return nil, fmt.Errorf("invalid post date %q for %s", dateText, addressInCard)
				}
				if !seen[addressInCard] {
					posts = append(posts, Post{Title: name, URL: addressInCard, Published: published})
					seen[addressInCard] = true
				}
				addressInCard, inTitle = "", false
			}
		}
	}
	if err := z.Err(); err != io.EOF {
		return nil, err
	}
	if len(posts) == 0 {
		return nil, fmt.Errorf("no posts found at %s", address)
	}
	return posts, nil
}
