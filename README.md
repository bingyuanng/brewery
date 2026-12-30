# Brewery

Brewery turns public web pages into RSS feeds. The **Publish RSS feeds** workflow runs every two hours and currently scrapes only [Connectionism, the Thinking Machines Lab blog](https://thinkingmachines.ai/blog/).

## Published feeds

| Source | File on the `feeds` branch | Subscribe |
| --- | --- | --- |
| Connectionism | [`thinking-machines-blog.xml`](https://github.com/bingyuanng/brewery/blob/feeds/thinking-machines-blog.xml) | [RSS XML](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/thinking-machines-blog.xml) |

The workflow commits changed XML files to the root of the [`feeds` branch](https://github.com/bingyuanng/brewery/tree/feeds). It does not upload GitHub Actions artifacts. To refresh the feeds manually, go to **Actions → Publish RSS feeds → Run workflow** and select the default branch.

## Feed list and configuration

[`feeds.json`](feeds.json) lists every configured feed and its output `filename`. The workflow generates a [feed index](https://github.com/bingyuanng/brewery/blob/feeds/README.md) at `README.md` on the `feeds` branch, with a subscription URL for every published XML file. To subscribe to all of them at once, download [`feeds.opml`](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/feeds.opml) and import it into your RSS reader.

To add a feed, add an entry with `url`, `filename`, `title`, `description`, and `parser`. The `thinking-machines` parser reads Connectionism. The `youtube` parser is available but not currently configured. It takes a `/channel/UC…` URL, not an `/@handle` URL, and uses YouTube’s undocumented long-form uploads playlist to exclude Shorts and Community posts. It needs no API key.

## Run locally

With Go 1.26 or later:

```sh
go run . --output-dir ./out
go test ./...
```

The current config writes `./out/thinking-machines-blog.xml`. Use `--config` to load a different feed list or `--parallel-feeds N` to change the concurrency limit (default: `4`).
