package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/bingyuanng/brewery/internal/adapters"
)

var listingAdapters = map[string]adapters.Listing{
	"thinking-machines": adapters.ThinkingMachines{},
	"youtube":           adapters.YouTube{},
}

func main() {
	config := flag.String("config", "feeds.json", "feed config JSON")
	output := flag.String("output-dir", "", "output directory")
	parallelFeeds := flag.Int("parallel-feeds", 4, "maximum number of feeds to build concurrently")
	flag.Parse()
	if *output == "" {
		fmt.Fprintln(os.Stderr, "--output-dir is required")
		os.Exit(2)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	err := run(*config, *output, listingAdapters, client, *parallelFeeds)
	client.CloseIdleConnections()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
