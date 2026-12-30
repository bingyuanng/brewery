// Package adapters defines listing parsers for the sites Brewery supports.
package adapters

import "time"

// Post is an item extracted from a listing.
type Post struct {
	Title       string
	URL         string
	Published   time.Time
	Description *string // nil if the generator should read the item page
}

// Listing defines what to fetch for a source and how to parse the response.
// Implementations must be safe to use for multiple feeds concurrently.
type Listing interface {
	ListingRequest(address string) (fetchURL, accept string, err error)
	ParseListing(body []byte, address string) ([]Post, error)
}

// htmlListingRequest uses the configured URL unchanged and requests HTML.
func htmlListingRequest(address string) (string, string, error) {
	return address, "text/html", nil
}
