package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

type source struct {
	filename, url, title, description, parser string
}

type post struct {
	title, url string
	published  time.Time
}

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

var listingParsers = map[string]func([]byte, string) ([]post, error){
	"thinking-machines": parseThinkingMachines,
}

var filenamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*\.xml$`)
var escapeDescription = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' })
}

func loadConfig(path string) ([]source, error) {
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
		s := source{
			filename: entry["filename"], url: entry["url"], title: entry["title"],
			description: entry["description"], parser: entry["parser"],
		}
		if len(entry) != 5 || strings.TrimSpace(s.filename) == "" || strings.TrimSpace(s.url) == "" ||
			strings.TrimSpace(s.title) == "" || strings.TrimSpace(s.description) == "" || strings.TrimSpace(s.parser) == "" {
			return nil, fmt.Errorf("source %d must provide filename, url, title, description, and parser", i+1)
		}
		if !filenamePattern.MatchString(s.filename) || seen[s.filename] {
			return nil, fmt.Errorf("invalid or duplicate filename: %s", s.filename)
		}
		parsed, err := url.Parse(s.url)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("source %d must use an HTTP(S) URL without credentials", i+1)
		}
		if listingParsers[s.parser] == nil {
			return nil, fmt.Errorf("unknown parser for %s: %s", s.filename, s.parser)
		}
		seen[s.filename] = true
		sources = append(sources, s)
	}
	return sources, nil
}

func attr(token html.Token, key string) string {
	// HTMLParser converts attributes to a dict, keeping the last duplicate.
	for i := len(token.Attr) - 1; i >= 0; i-- {
		if token.Attr[i].Key == key {
			return token.Attr[i].Val
		}
	}
	return ""
}

func hasClass(token html.Token, name string) bool {
	for _, class := range fields(attr(token, "class")) {
		if class == name {
			return true
		}
	}
	return false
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

func parseThinkingMachines(body []byte, address string) ([]post, error) {
	listing, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimRight(listing.EscapedPath(), "/") + "/"
	z := html.NewTokenizer(bytes.NewReader(body))
	var posts []post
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
			case token.Data == "a" && hasClass(token, "post-item-link"):
				if link := postLink(listing, prefix, attr(token, "href")); link != "" {
					addressInCard, dateText, inTitle = link, "", false
					title.Reset()
				}
			case addressInCard != "" && token.Data == "h2" && hasClass(token, "post-title"):
				inTitle = true
			case addressInCard != "" && token.Data == "time":
				dateText = attr(token, "datetime")
			}
		}
		if typ != html.StartTagToken {
			switch {
			case token.Data == "h2":
				inTitle = false
			case token.Data == "a" && addressInCard != "":
				name := strings.Join(fields(title.String()), " ")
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
					posts = append(posts, post{name, addressInCard, published})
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
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].published.After(posts[j].published) })
	return posts, nil
}

func parseDescription(body []byte) string {
	z := html.NewTokenizer(bytes.NewReader(body))
	var description, openGraph string
scan:
	for typ := z.Next(); typ != html.ErrorToken; typ = z.Next() {
		if typ != html.StartTagToken && typ != html.EndTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		switch {
		case token.Data == "head" && typ != html.StartTagToken, token.Data == "body" && typ != html.EndTagToken:
			break scan
		case token.Data == "meta" && typ != html.EndTagToken:
			kind := attr(token, "name")
			if kind == "" {
				kind = attr(token, "property")
			}
			switch strings.ToLower(kind) {
			case "description":
				if description == "" {
					description = strings.Join(fields(attr(token, "content")), " ")
				}
			case "og:description":
				if openGraph == "" {
					openGraph = strings.Join(fields(attr(token, "content")), " ")
				}
			}
		}
	}
	if description == "" {
		description = openGraph
	}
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

func fetchHTML(client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Brewery RSS feed generator")
	req.Header.Set("Accept", "text/html")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: %s", address, resp.Status)
	}
	var reader io.Reader = resp.Body
	_, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if encoding := strings.ToLower(params["charset"]); encoding != "" && encoding != "utf-8" && encoding != "utf8" {
		reader, err = charset.NewReaderLabel(encoding, reader)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", address, err)
		}
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	if !utf8.Valid(body) {
		return nil, fmt.Errorf("%s: invalid UTF-8", address)
	}
	return body, nil
}

func run(config, output string) error {
	sources, err := loadConfig(config)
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
		posts, err := listingParsers[s.parser](body, s.url)
		if err != nil {
			return err
		}
		feed := rss{Version: "2.0", Channel: channel{Title: s.title, Link: s.url, Description: s.description}}
		for _, p := range posts {
			body, err := fetchHTML(client, p.url)
			if err != nil {
				return err
			}
			feed.Channel.Items = append(feed.Channel.Items, item{
				Title: p.title, Link: p.url, GUID: guid{"true", p.url},
				Description: escapeDescription.Replace(parseDescription(body)),
				PubDate:     p.published.Format("Mon, 02 Jan 2006 15:04:05 GMT"),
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

func main() {
	config := flag.String("config", "feeds.json", "feed config JSON")
	output := flag.String("output-dir", "", "output directory")
	flag.Parse()
	if *output == "" {
		fmt.Fprintln(os.Stderr, "--output-dir is required")
		os.Exit(2)
	}
	if err := run(*config, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
