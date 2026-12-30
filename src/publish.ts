import { validateSources } from "./config";
import { rss } from "./feeds/format";
import { fetchUpstream } from "./http-client";
import type { FeedSource } from "./parsers/registry";
import { uploadFeeds, type RenderedFeed } from "./r2/uploader";

const articleConcurrency = 3;

async function buildFeed({ feed, address, accept, parse, parseDescription }: FeedSource): Promise<RenderedFeed> {
  const posts = await parse(await fetchUpstream(address, accept), address);
  posts.sort((a, b) => b.published.getTime() - a.published.getTime() ||
    (b.submillisecond ?? 0) - (a.submillisecond ?? 0));

  if (parseDescription) {
    const missingDescriptions = posts.filter(post => post.description === undefined);
    for (let i = 0; i < missingDescriptions.length; i += articleConcurrency) {
      const batch = await Promise.allSettled(missingDescriptions.slice(i, i + articleConcurrency).map(async post => {
        post.description = await parseDescription(await fetchUpstream(post.url, "text/html"));
      }));
      const failed = batch.find(result => result.status === "rejected");
      if (failed) throw failed.reason;
    }
  }
  return { filename: feed.filename, body: rss(feed, posts) };
}

export async function publish(bucket: R2Bucket, config?: unknown): Promise<void> {
  const sources = validateSources(config);
  const outputs: RenderedFeed[] = [];
  // Process one listing at a time to keep the article-fetch cap global.
  for (const source of sources) {
    try {
      outputs.push(await buildFeed(source));
    } catch (error) {
      throw new Error("failed to generate " + source.feed.filename + ": " + error, { cause: error });
    }
  }
  // Don't start uploading until every feed has been generated.
  await uploadFeeds(bucket, outputs);
  console.log("Published " + outputs.length + " feeds to R2");
}
