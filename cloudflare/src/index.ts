import configuredFeeds from "../../feeds.json";
import { rss, trim, type Feed, type Post } from "./format";
import { upstream } from "./http";
import { articleDescription, thinkingPosts } from "./thinking-machines";
import { cacheControl, feedContentType, feedFilename, feedKey, manifestKey, serve } from "./serve";
import { youtubeAddress, youtubePosts } from "./youtube";

type Env = { FEEDS: R2Bucket };
type Source = Feed & {
  address: string;
  accept: string;
  parse: (body: ReadableStream<Uint8Array>, address: string) => Promise<Post[]>;
};
type Output = { name: string; body: string };

const requiredKeys = ["filename", "url", "title", "description", "parser"] as const;
const allowed = new Set(Array.isArray(configuredFeeds)
  ? configuredFeeds.map(entry => entry?.filename).filter(feedFilename)
  : []);
const articleConcurrency = 3;

function validateSources(config: unknown): Source[] {
  if (!Array.isArray(config) || config.length === 0) throw new Error("config must be a non-empty list of sources");
  const seen = new Set<string>();
  return config.map((entry: unknown, index) => {
    const label = "source " + (index + 1);
    if (!entry || typeof entry !== "object" || Array.isArray(entry)) throw new Error(label + " must be an object");
    const values = entry as Record<string, unknown>;
    for (const key of Object.keys(values)) {
      if (!requiredKeys.some(required => required === key)) throw new Error(label + ": unknown key " + key);
    }
    for (const key of requiredKeys) {
      if (typeof values[key] !== "string" || !trim(values[key])) throw new Error(label + " must provide " + key);
    }
    const { filename, url, title, description, parser } = values as Record<typeof requiredKeys[number], string>;
    if (!feedFilename(filename) || seen.has(filename)) {
      throw new Error("invalid or duplicate filename: " + filename);
    }
    seen.add(filename);
    const address = new URL(url);
    if (!/^https?:\/\/[^/?#\s]+/i.test(url) || (address.protocol !== "http:" && address.protocol !== "https:") ||
        address.username || address.password) throw new Error(label + " must use an HTTP(S) URL without credentials");
    const info = { filename, url, title, description };
    switch (parser) {
      case "thinking-machines": return { ...info, address: url, accept: "text/html", parse: thinkingPosts };
      case "youtube": return { ...info, address: youtubeAddress(address), accept: "application/atom+xml", parse: youtubePosts };
      default: throw new Error("unknown parser for " + filename + ": " + parser);
    }
  });
}

async function buildFeed(source: Source): Promise<Output> {
  const posts = await source.parse(await upstream(source.address, source.accept), source.address);
  posts.sort((a, b) => b.published.getTime() - a.published.getTime() ||
    (b.submillisecond ?? 0) - (a.submillisecond ?? 0));

  const missingDescriptions = posts.filter(post => post.description === undefined);
  for (let i = 0; i < missingDescriptions.length; i += articleConcurrency) {
    const batch = await Promise.allSettled(missingDescriptions.slice(i, i + articleConcurrency).map(async post => {
      post.description = await articleDescription(await upstream(post.url, "text/html"));
    }));
    const failed = batch.find(result => result.status === "rejected");
    if (failed) throw failed.reason;
  }
  return { name: source.filename, body: rss(source, posts) };
}

export async function publish(env: Env, config: unknown = configuredFeeds): Promise<void> {
  const sources = validateSources(config);
  const outputs: Output[] = [];
  // Process one listing at a time to keep the article-fetch cap global.
  for (const source of sources) {
    try {
      outputs.push(await buildFeed(source));
    } catch (error) {
      throw new Error("failed to generate " + source.filename + ": " + error, { cause: error });
    }
  }
  // Generate every feed before writing. Publish the catalog manifest last;
  // a write failure may still leave a mix of old and new RSS files.
  for (const { name, body } of outputs) {
    try {
      await env.FEEDS.put(feedKey(name), body, { httpMetadata: { contentType: feedContentType, cacheControl } });
    } catch (error) {
      throw new Error("failed to publish " + name + ": " + error, { cause: error });
    }
  }
  await env.FEEDS.put(manifestKey, JSON.stringify(outputs.map(({ name }) => name)));
  console.log("Published " + outputs.length + " feeds to R2");
}

export default {
  fetch(request, env) {
    return serve(request, env.FEEDS, allowed);
  },
  async scheduled(_event, env) {
    await publish(env);
  },
} satisfies ExportedHandler<Env>;
