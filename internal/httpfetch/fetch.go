// Package httpfetch retrieves text responses for Brewery's feed generator.
package httpfetch

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

// Get retrieves a URL with the given Accept header and returns its body as UTF-8.
func Get(client *http.Client, address, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Brewery RSS feed generator")
	req.Header.Set("Accept", accept)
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
