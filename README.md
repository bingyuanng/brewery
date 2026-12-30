# Brewery

Brewery generates RSS feeds from public websites.

## How to import

After deployment and the first successful refresh, open the Worker’s `workers.dev` URL to see the list of feeds. Copy an RSS URL into your reader, or download `/feeds.opml` from the Worker and use your reader’s **Import OPML** option.

## Cloudflare publisher

The [TypeScript Worker](cloudflare/) runs at the top of every hour (UTC). It bundles the root `feeds.json`, streams Thinking Machines HTML through Workers' `HTMLRewriter`, and reads YouTube's long-form Atom feed for any configured YouTube channel. It fetches at most three article descriptions at a time; descriptions are not cached between runs.

The cron generates every RSS file before writing to the private `brewery` R2 bucket. It updates the catalog manifest last. A source or generation failure leaves the previous files in place. R2 writes are atomic per object, not as a group, so a write failure can leave mixed versions until the next successful run.

The same Worker serves the saved feeds on its `workers.dev` address. It builds `/feeds.opml` and the feed index (`/` or `/README.md`) using the hostname of the request, so there is no public base URL to configure. A request never regenerates a feed. [Workers Caching](https://developers.cloudflare.com/workers/cache/) caches successful responses for five minutes; cache hits can be served without invoking the Worker.

### Where the code lives

Start at [`cloudflare/src/index.ts`](cloudflare/src/index.ts). A single Worker has two entry points:

- **`scheduled` publishes feeds.** [`publish.ts`](cloudflare/src/publish.ts) reads the validated [`feeds.json`](feeds.json) configuration through [`config.ts`](cloudflare/src/config.ts), fetches each source via [`http-client.ts`](cloudflare/src/http-client.ts), and calls the selected parser. It renders the results using [`feeds/format.ts`](cloudflare/src/feeds/format.ts) before passing the completed files to the [R2 uploader](cloudflare/src/r2/uploader.ts).
- **`fetch` serves feeds.** [`cdn/serve.ts`](cloudflare/src/cdn/serve.ts) reads the published files and manifest from R2. It never calls a parser or fetches an upstream website.

| To change… | Open… |
| --- | --- |
| How Thinking Machines HTML becomes posts | [`parsers/thinking-machines.ts`](cloudflare/src/parsers/thinking-machines.ts) |
| How YouTube Atom becomes posts | [`parsers/youtube.ts`](cloudflare/src/parsers/youtube.ts) |
| Which parser name a feed can select | [`parsers/registry.ts`](cloudflare/src/parsers/registry.ts), which also defines `FeedSource` |
| Shared feed and post fields | [`feeds/types.ts`](cloudflare/src/feeds/types.ts) |
| What gets uploaded and in what order | [`r2/uploader.ts`](cloudflare/src/r2/uploader.ts); storage keys are in [`r2/files.ts`](cloudflare/src/r2/files.ts) |
| Cache duration and ETag matching | [`cdn/cache.ts`](cloudflare/src/cdn/cache.ts) |
| Whether Cloudflare's edge cache is enabled | `cache.enabled` in [`cloudflare/wrangler.jsonc`](cloudflare/wrangler.jsonc), alongside the cron schedule and R2 binding |

There is no separate CDN Worker or application-managed cache. Cloudflare stores the cached responses; `cdn/cache.ts` defines the headers and conditional request policy.

### Verify locally

From the repository root, with Node.js 22.19 or later:

```sh
cd cloudflare
npm ci
npm run typecheck
npm test
npm run build     # Wrangler deploy --dry-run; does not deploy
```

The tests dispatch the scheduled handler and HTTP requests in local `workerd`, with fixture-backed upstreams and local R2. They check RSS output against reference XML, request-derived catalog links, private bucket access, and preservation of existing objects on generation failures. The Thinking Machines adapter preserves escaped dot segments in the RSS links and GUIDs; Workers `fetch` may still normalize them when fetching article descriptions.

For an optional local run against the real upstreams, use `npx wrangler dev --local` from `cloudflare/` and call `http://localhost:8787/cdn-cgi/local/scheduled?format=json`. Once the outcome is `ok`, open `http://localhost:8787/feeds.opml` to check the catalog. This writes only to local R2.

### Deploy

1. Use the existing private R2 bucket named `brewery`, as set in [`cloudflare/wrangler.jsonc`](cloudflare/wrangler.jsonc). Leave **Public Development URL** disabled. No custom domain, `PUBLIC_BASE_URL`, or GitHub token is needed.
2. In `cloudflare/`, run `npx wrangler login` if needed, then `npx wrangler deploy`. Use the `workers.dev` address Wrangler prints. If the account has never set up a `workers.dev` subdomain, Cloudflare will ask you to choose one during setup. For Workers Builds, keep the repository root as the build root and use `cd cloudflare && npm ci` as the build command and `cd cloudflare && npx wrangler deploy` as the deploy command.
3. Check Cron Events and Workers Logs after the first live refresh. Fetch `/thinking-machines-blog.xml` and `/feeds.opml` from the Worker and check that the OPML links use its address. Repeat a GET and check `CF-Cache-Status` to verify edge caching. The [Workers Free CPU limit for cron](https://developers.cloudflare.com/workers/platform/limits/#cpu-time) is **10 ms per invocation**. Network wait does not count; local tests don’t establish production CPU usage.
