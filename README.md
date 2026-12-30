# Brewery

Brewery turns public web pages into RSS feeds. GitHub Actions rebuilds the XML files every two hours and commits changes to the `feeds` branch. No GitHub Pages setup is needed.

| Source | Feed path |
| --- | --- |
| [Connectionism, the Thinking Machines Lab blog](https://thinkingmachines.ai/blog/) | `thinking-machines-blog.xml` |

Push the workflow to the default branch of a public GitHub repo, then select **Actions → Publish RSS feeds → Run workflow**. The first successful run creates the `feeds` branch. The workflow token needs permission to write contents to that branch.

Subscribe to `https://raw.githubusercontent.com/<owner>/brewery/feeds/thinking-machines-blog.xml`, replacing `<owner>` with your GitHub username or organization.

Edit [`feeds.json`](feeds.json) to manage sources. Each entry specifies the source URL, output filename, feed title and description, and parser. The generator builds one XML file per entry.

- `thinking-machines` reads the Thinking Machines Lab blog.
- `youtube` reads a channel's long-form uploads from YouTube's native Atom feed. It excludes Shorts and Community posts without RSSHub or an API key.

For YouTube, use a `/channel/UC…` URL with the channel ID, not an `/@handle` URL. For example, add this entry to the configuration array:

```json
{
  "filename": "kurzgesagt.xml",
  "url": "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q",
  "title": "Kurzgesagt",
  "description": "Long-form video uploads from Kurzgesagt.",
  "parser": "youtube"
}
```

The adapter replaces the channel ID's `UC` prefix with `UULF` to request YouTube's long-form uploads playlist. This playlist convention is undocumented and may change.

To add another site, implement [`adapters.Listing`](internal/adapters/listing.go) in `internal/adapters/`, register it in [`main.go`](main.go), and use its name as the `parser` in `feeds.json`. If the configured URL already points to an HTML listing, call `htmlListingRequest` from the adapter’s `ListingRequest` method.

To generate and test locally from the repo root with Go 1.26 or later:

```sh
go run . --output-dir "$(mktemp -d)"
go test ./...
```

By default, Brewery builds up to four feeds at once. Set `--parallel-feeds N` to change the limit, or use `--parallel-feeds 1` to build feeds sequentially.
