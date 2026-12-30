# Brewery

Brewery turns public web pages into RSS feeds. GitHub Actions rebuilds the XML files every two hours and commits changes to the `feeds` branch. No GitHub Pages setup is needed.

| Source | Feed path |
| --- | --- |
| [Connectionism, the Thinking Machines Lab blog](https://thinkingmachines.ai/blog/) | `thinking-machines-blog.xml` |

Push the workflow to the default branch of a public GitHub repo, then select **Actions → Publish RSS feeds → Run workflow**. The first successful run creates the `feeds` branch. The workflow token needs permission to write contents to that branch.

Subscribe to `https://raw.githubusercontent.com/<owner>/brewery/feeds/thinking-machines-blog.xml`, replacing `<owner>` with your GitHub username or organization.

Edit [`feeds.json`](feeds.json) to manage sources. Each entry specifies the listing URL, output filename, feed title and description, and parser. The generator builds one XML file per entry. The only built-in adapter is `thinking-machines`, which reads the Thinking Machines Lab blog markup. To add a site with different markup, implement [`adapters.Listing`](internal/adapters/listing.go) in `internal/adapters/` to extract post titles, absolute URLs, and publication times, register the adapter in [`main.go`](main.go), and use its name as the `parser` in `feeds.json`. The generator handles fetching pages, extracting descriptions from HTML metadata, and writing RSS.

To generate and test locally from the repo root with Go 1.26 or later:

```sh
go run . --output-dir "$(mktemp -d)"
go test ./...
```
