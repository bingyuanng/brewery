package main

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/bingyuanng/brewery/internal/htmlutil"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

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
			kind := htmlutil.Attr(token, "name")
			if kind == "" {
				kind = htmlutil.Attr(token, "property")
			}
			switch strings.ToLower(kind) {
			case "description":
				if description == "" {
					description = strings.Join(htmlutil.Fields(htmlutil.Attr(token, "content")), " ")
				}
			case "og:description":
				if openGraph == "" {
					openGraph = strings.Join(htmlutil.Fields(htmlutil.Attr(token, "content")), " ")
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
