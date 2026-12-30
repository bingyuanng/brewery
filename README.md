# Brewery

Brewery generates RSS feeds from public websites.

## How to import

### Manual import

Copy a URL from the **RSS** column and paste it into your reader’s **Add feed** or **Subscribe** field.

| Title | Original source | RSS |
| --- | --- | --- |
| Connectionism (Thinking Machines Lab) | [Blog](https://thinkingmachines.ai/blog/) | [RSS XML](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/thinking-machines-blog.xml) |

Browse all published XML files on the [`feeds` branch](https://github.com/bingyuanng/brewery/tree/feeds).

### OPML import

To add all feeds at once, download [`feeds.opml`](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/feeds.opml) and select it using your reader’s **Import OPML** option.

## How it works

1. Brewery reads `feeds.json` and fetches each source using its configured adapter.
2. The adapter extracts entries from HTML or Atom XML. Brewery sorts them newest first and writes one RSS XML file per source.
3. The [publish workflow](.github/workflows/feeds.yml) runs every two hours and commits changed files to the `feeds` branch. It also refreshes the feed index and OPML file.

## Run locally

Use Go 1.26 or later:

```sh
go run . --output-dir ./out
go test ./...
```

The command writes XML files to `./out`. Use `--config path/to/feeds.json` to select another feed list. `--parallel-feeds` defaults to `4`; set it to `1` for sequential builds.
