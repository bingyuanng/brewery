// Package adapters defines listing parsers for the sites Brewery supports.
package adapters

import "time"

// Post is an article extracted from a listing page.
type Post struct {
	Title     string
	URL       string
	Published time.Time
}

// Listing parses listing HTML and returns posts with absolute article URLs.
type Listing interface {
	ParseListing(body []byte, address string) ([]Post, error)
}
