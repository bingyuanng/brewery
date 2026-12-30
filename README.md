# Brewery

Brewery generates RSS feeds from public websites with Python and GitHub Actions. The generated files live on the [`feeds` branch](https://github.com/bingyuanng/brewery/tree/feeds) and are served directly from `raw.githubusercontent.com`. There is no separate web service.

## Import the feeds

Copy the [Thinking Machines Lab RSS URL](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/thinking-machines-blog.xml) into your feed reader, or download [feeds.opml](https://raw.githubusercontent.com/bingyuanng/brewery/feeds/feeds.opml) and use your reader’s **Import OPML** option. The `feeds` branch lists all published URLs.

If you previously subscribed to the Cloudflare `workers.dev` URL, switch the subscription to the GitHub URL above.

## Add a source

Edit [`feeds.json`](feeds.json). Each source needs a unique `filename` (lowercase letters, digits, `_` or `-`, ending in `.xml`), `url`, `title`, `description`, and `parser`:

- `thinking-machines`: use the Thinking Machines Lab blog listing. The generator fetches post descriptions with at most three simultaneous article requests across the entire run.
- `youtube`: use a `https://www.youtube.com/channel/UC…` URL, not an `@handle` URL. The generator uses the channel’s long-form Atom feed.

Run the offline tests with Python 3.9 or newer; no packages need installing:

```sh
python3 -m unittest discover -s test -v
```

To preview generated files locally against the real upstreams, use a fresh directory. This does not publish anything:

```sh
output=$(mktemp -d)
python3 scripts/generate_feeds.py --output-dir "$output"
ls "$output"
```

## Refresh and publish

[Publish RSS feeds](.github/workflows/feeds.yml) runs on pushes to `main`, at minute 23 of every hour (UTC), and via **Actions → Publish RSS feeds → Run workflow** on the default branch. The first push to `main` with the workflow starts a refresh. GitHub’s scheduled runs can be delayed or dropped, and GitHub may disable the schedule after 60 days of inactivity in a public repository. Run it manually if a feed is stale.

The workflow generates every configured feed and both catalogs before changing the `feeds` branch. A fetch or parse failure leaves the last published files in place. A successful run removes stale managed RSS files and makes one commit only if the published files changed. It uses the workflow’s built-in token with `contents: write` and does not force-push.

For a fork or a different repository, enable Actions and make sure the public `feeds` branch exists and permits fast-forward updates by Actions. If the default branch is not `main`, update the workflow’s push filter. After a successful run, replace `bingyuanng/brewery` in the raw URLs above with your `OWNER/REPO`. The generated catalogs already use the repository running the workflow.
