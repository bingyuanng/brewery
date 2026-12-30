import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import { convertV4MiniflareOptions, CorePaths, Log, LogLevel, Miniflare } from "miniflare";

const root = new URL("../", import.meta.url);
const fixture = name => readFile(new URL(`fixtures/${name}`, import.meta.url), "utf8");
const configured = JSON.parse(await readFile(new URL("feeds.json", root), "utf8"));
const wrangler = JSON.parse((await readFile(new URL("wrangler.jsonc", root), "utf8")).replace(/^\s*\/\/.*$/gm, ""));
const publicBase = "https://brewery-publisher.example.workers.dev";
const manifestKey = "brewery/catalog.json";
const feedKey = filename => `brewery/feeds/${filename}`;
const blog = "https://thinkingmachines.ai/blog/";
const blogKey = "thinking-machines-blog.xml";
const atomURL = "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFsXVk37bltHxD1rDPwtNM8Q";
const youtube = {
  filename: "youtube.xml",
  url: "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q/?ref=source&second=yes",
  title: `Fixture 'channel' & "notes"`,
  description: "YouTube uploads",
  parser: "youtube",
};

async function worker(t, { config } = {}) {
  const { outputFiles: [script] } = await build({
    entryPoints: [fileURLToPath(new URL(wrangler.main, root))],
    bundle: true,
    write: false,
    format: "esm",
    plugins: config === undefined ? [] : [{
      name: "test-feeds-config",
      setup(build) {
        build.onResolve({ filter: /\/feeds\.json$/ }, () => ({ path: "fixtures", namespace: "test" }));
        build.onLoad({ filter: /.*/, namespace: "test" }, () => ({ contents: JSON.stringify(config), loader: "json" }));
      },
    }],
  });
  const routes = new Map(await Promise.all([
    [blog, "listing.html"], [blog + "newer/", "newer.html"], [blog + "same-day/", "same-day.html"],
    [blog + "older/", "older.html"], [blog + "empty/", "empty.html"], [atomURL, "youtube.atom"],
    ...["case%7Ctest/", "existing/", "after-up/", "tab-frag/"].map(path => [blog + path, "empty.html"]),
  ].map(async ([url, file]) => [url, await fixture(file)])));
  const overrides = new Map();
  const requests = [];
  let activeArticles = 0;
  let peakArticles = 0;
  const mf = new Miniflare(convertV4MiniflareOptions({
    name: wrangler.name,
    modules: true,
    script: script.text,
    compatibilityDate: wrangler.compatibility_date,
    compatibilityFlags: wrangler.compatibility_flags,
    unsafeTriggerHandlers: true,
    r2Buckets: { FEEDS: wrangler.r2_buckets[0].bucket_name },
    log: new Log(LogLevel.NONE),
    async outboundService(request) {
      const { url } = request;
      requests.push([url, request.headers.get("Accept")]);
      if (!routes.has(url)) return new Response("Unexpected request", { status: 404 });
      if (url.startsWith(blog) && url !== blog) {
        activeArticles++;
        peakArticles = Math.max(peakArticles, activeArticles);
        await new Promise(resolve => setTimeout(resolve, 40));
        activeArticles--;
      }
      const response = overrides.get(url) ?? routes.get(url);
      if (typeof response === "number") return new Response("Source unavailable", { status: response });
      if (url === blog + "newer/") {
        return new Response(Buffer.from(response, "latin1"), { headers: { "Content-Type": "text/html; charset=windows-1252" } });
      }
      const headers = { "Content-Type": url === atomURL ? "application/atom+xml" : "text/html; charset=utf-8" };
      if (url === blog && typeof response === "string") {
        // Deliberately split inside text and tags, rather than hand a DOM or a
        // pre-tokenized fixture to the scraper.
        const bytes = Buffer.from(response);
        let offset = 0;
        return new Response(new ReadableStream({
          pull(controller) {
            if (offset >= bytes.length) {
              controller.close();
              return;
            }
            controller.enqueue(bytes.subarray(offset, offset + 29));
            offset += 29;
          },
        }), { headers });
      }
      return new Response(response, { headers });
    },
  }));
  t.after(() => mf.dispose());
  const bucket = await mf.getR2Bucket("FEEDS", wrangler.name);
  return {
    bucket, overrides, requests, peakArticles: () => peakArticles,
    read(path, options = {}, origin = publicBase) {
      const headers = new Headers(options.headers);
      headers.set("MF-Route-Override", wrangler.name);
      return mf.dispatchFetch(origin + path, { ...options, headers });
    },
    async cron() {
      const query = new URLSearchParams({ format: "json", cron: wrangler.triggers.crons[0] });
      const response = await mf.dispatchFetch(`http://localhost${CorePaths.SCHEDULED}?${query}`, {
        headers: { "MF-Route-Override": wrangler.name },
      });
      return response.json();
    },
  };
}

async function snapshot(bucket) {
  const { objects } = await bucket.list();
  return Object.fromEntries(await Promise.all(objects.map(async ({ key }) => {
    const object = await bucket.get(key);
    return [key, { version: object.version, body: await object.text(), ...object.httpMetadata }];
  })));
}

test("the production cron handler publishes the configured blog byte-for-byte like Go", async t => {
  const { bucket, cron, peakArticles, requests } = await worker(t);
  assert.equal((await cron()).outcome, "ok");
  assert.equal(wrangler.workers_dev, true);
  assert.equal(wrangler.cache.enabled, true);
  assert.equal(wrangler.r2_buckets[0].bucket_name, "brewery");
  assert.equal(wrangler.preview_urls, false);
  assert.deepEqual(wrangler.triggers.crons, ["0 * * * *"]);
  const files = await snapshot(bucket);
  assert.deepEqual(Object.keys(files).sort(), [manifestKey, feedKey(blogKey)]);
  assert.deepEqual(JSON.parse(files[manifestKey].body), [blogKey]);
  // The go-*.xml fixtures come from the unchanged Go generator run against
  // these same upstream fixtures with a local http.RoundTripper.
  assert.equal(files[feedKey(blogKey)].body, await fixture(`go-${blogKey}`));
  assert.equal(files[feedKey(blogKey)].contentType, "application/rss+xml; charset=utf-8");
  assert.equal(files[feedKey(blogKey)].cacheControl, "public, max-age=300");
  assert.equal(peakArticles(), 3);
  assert.deepEqual(requests.map(([url]) => url).sort(), [blog, ...["newer/", "same-day/", "older/", "empty/"].map(path => blog + path)].sort());
  assert(requests.every(([, accept]) => accept === "text/html"));
});

test("blog URLs keep Go escaping in RSS links and GUIDs", async t => {
  const { bucket, cron, overrides, requests } = await worker(t);
  overrides.set(blog, [
    ["/blog/case|test/", "Pipe"],
    ["%2e%2e/blog/existing/", "Escaped dots"],
    ["bad%path/", "Malformed escape"],
    ["/blog/../..//blog/after-up/", "Parent segments"],
    ["/blog/tab-frag/#&#9;x", "Tab in fragment"],
  ].map(([href, title]) => `<a class="post-item-link" href="${href}"><h2 class="post-title">${title}</h2><time datetime="2025-09-10"></time></a>`).join("\n"));

  assert.equal((await cron()).outcome, "ok");
  const { body } = (await snapshot(bucket))[feedKey(blogKey)];
  const paths = ["case%7Ctest/", "%2e%2e/blog/existing/", "after-up/", "tab-frag/"];
  const expected = paths.map(path => blog + path);
  assert.deepEqual([...body.matchAll(/<item>\s*<title>.*?<\/title>\s*<link>(.*?)<\/link>\s*<guid isPermaLink="true">(.*?)<\/guid>/gs)]
    .map(([, link, guid]) => [link, guid]), expected.map(url => [url, url]));
  // Fetch uses WHATWG URLs and normalizes escaped dot segments on the wire.
  assert.deepEqual(requests.map(([url]) => url).sort(), [blog, ...expected.map(url => new URL(url).href)].sort());
});

test("mixed feeds retain Go YouTube output and catalog links; generation failures do not write to R2", async t => {
  // Deliberately configure the feeds out of catalog order.
  const { bucket, cron, read, requests, overrides } = await worker(t, { config: [youtube, ...configured] });
  assert.equal((await cron()).outcome, "ok");
  assert.deepEqual(requests[0], [atomURL, "application/atom+xml"]);
  assert.deepEqual(requests.filter(([url]) => url.includes("youtube.com")), [[atomURL, "application/atom+xml"]]);
  const before = await snapshot(bucket);
  assert.equal(before[feedKey("youtube.xml")].body, await fixture("go-youtube.xml"));
  for (const [path, contentType] of [
    ["/feeds.opml", "text/x-opml; charset=utf-8"],
    ["/README.md", "text/markdown; charset=utf-8"],
  ]) {
    const head = await read(path, { method: "HEAD" });
    assert.equal(head.status, 200);
    assert.equal(head.headers.get("Content-Type"), contentType);
    assert.equal(head.headers.get("Cache-Control"), "public, max-age=300");
    assert.equal(await head.text(), "");
  }

  const opml = await read("/feeds.opml");
  assert.equal(opml.status, 200);
  assert.equal(opml.headers.get("Content-Type"), "text/x-opml; charset=utf-8");
  assert.equal(opml.headers.get("Cache-Control"), "public, max-age=300");
  assert.equal(await opml.text(), [
    '<?xml version="1.0" encoding="UTF-8"?>', '<opml version="2.0">',
    "  <head><title>Brewery RSS feeds</title></head>", "  <body>",
    `    <outline type="rss" text="thinking-machines-blog" xmlUrl="${publicBase}/${blogKey}" />`,
    `    <outline type="rss" text="youtube" xmlUrl="${publicBase}/youtube.xml" />`,
    "  </body>", "</opml>", "",
  ].join("\n"));
  const index = await read("/README.md");
  assert.equal(index.headers.get("Content-Type"), "text/markdown; charset=utf-8");
  assert.equal(await index.text(), [
    "# Published RSS feeds", "", `[Download OPML to import all feeds](${publicBase}/feeds.opml)`, "",
    `- [${blogKey}](${publicBase}/${blogKey})`, `- [youtube.xml](${publicBase}/youtube.xml)`, "",
  ].join("\n"));

  // The first source would change if writes started before the later source finished.
  overrides.set(atomURL, (await fixture("youtube.atom")).replace("No description", "Changed title"));
  for (const [url, response] of [
    [blog + "same-day/", 503],
    [blog, (await fixture("listing.html")).replace("20250910", "2025-02-29")],
    [blog, "<main>No matching cards</main>"],
    [blog, Buffer.concat([Buffer.from(await fixture("listing.html")), Buffer.from([0xff])])],
  ]) {
    overrides.set(url, response);
    assert.notEqual((await cron()).outcome, "ok");
    assert.deepEqual(await snapshot(bucket), before);
    overrides.delete(url);
  }
  const atom = await fixture("youtube.atom");
  for (const invalidAtom of [
    atom.replace("<y:videoId>XyZaBc67890</y:videoId>", ""),
    atom.replace("</a:feed>", ""),
    atom.replace("http://www.w3.org/2005/Atom", "https://wrong-namespace.example.test"),
  ]) {
    overrides.set(atomURL, invalidAtom);
    assert.notEqual((await cron()).outcome, "ok");
    assert.deepEqual(await snapshot(bucket), before);
  }
});

test("an invalid later source is rejected before fetching or writing any feed", async t => {
  const { bucket, cron, read, requests } = await worker(t, {
    config: [...configured, { ...youtube, url: "https://www.youtube.com/@not-a-channel" }],
  });
  await bucket.put(feedKey(blogKey), "previously published");
  const before = await snapshot(bucket);
  assert.notEqual((await cron()).outcome, "ok");
  assert.deepEqual(await snapshot(bucket), before);
  const published = await read("/" + blogKey);
  assert.equal(published.status, 200);
  assert.equal(await published.text(), "previously published");
  assert.deepEqual(requests, []);
});

test("the public worker serves only published feed routes without fetching upstreams", async t => {
  const { bucket, cron, read, requests } = await worker(t);
  await bucket.put("secret.txt", "not a feed");
  await bucket.put(feedKey("unconfigured.xml"), "not public");
  const unpublishedCatalog = await read("/feeds.opml");
  assert.equal(unpublishedCatalog.status, 503);
  assert.equal(unpublishedCatalog.headers.get("Cache-Control"), "no-store");
  assert.equal((await read("/" + blogKey)).status, 404);
  assert.deepEqual(requests, []);
  assert.equal((await cron()).outcome, "ok");
  const before = await snapshot(bucket);
  requests.length = 0;

  const feed = await read("/" + blogKey);
  assert.equal(feed.status, 200);
  assert.equal(feed.headers.get("Content-Type"), "application/rss+xml; charset=utf-8");
  assert.equal(feed.headers.get("Cache-Control"), "public, max-age=300");
  const etag = feed.headers.get("ETag");
  assert.ok(etag);
  assert.equal(await feed.text(), await fixture(`go-${blogKey}`));
  const head = await read("/" + blogKey, { method: "HEAD" });
  assert.equal(head.status, 200);
  assert.equal(head.headers.get("ETag"), etag);
  assert.equal(await head.text(), "");
  const unchanged = await read("/" + blogKey, { headers: { "If-None-Match": `W/${etag}` } });
  assert.equal(unchanged.status, 304);
  assert.equal(unchanged.headers.get("Cache-Control"), "public, max-age=300");
  assert.equal(await unchanged.text(), "");

  for (const path of ["/secret.txt", "/unconfigured.xml", "/brewery/catalog.json", "/brewery/feeds/" + blogKey]) {
    const hidden = await read(path);
    assert.equal(hidden.status, 404);
    assert.equal(hidden.headers.get("Cache-Control"), "no-store");
  }
  const post = await read("/" + blogKey, { method: "POST" });
  assert.equal(post.status, 405);
  assert.equal(post.headers.get("Allow"), "GET, HEAD");
  assert.equal(post.headers.get("Cache-Control"), "no-store");

  const otherOrigin = "https://brewery-publisher.alt.workers.dev";
  assert.match(await (await read("/feeds.opml", {}, otherOrigin)).text(), new RegExp(`xmlUrl="${otherOrigin}/${blogKey}"`));
  assert.match(await (await read("/")).text(), /# Published RSS feeds/);
  assert.deepEqual(requests, []);
  assert.deepEqual(await snapshot(bucket), before);
});
