package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bingyuanng/brewery/internal/adapters"
)

var listingAdapters = map[string]adapters.Listing{
	"thinking-machines": adapters.ThinkingMachines{},
}

func main() {
	config := flag.String("config", "feeds.json", "feed config JSON")
	output := flag.String("output-dir", "", "output directory")
	flag.Parse()
	if *output == "" {
		fmt.Fprintln(os.Stderr, "--output-dir is required")
		os.Exit(2)
	}
	if err := run(*config, *output, listingAdapters); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
