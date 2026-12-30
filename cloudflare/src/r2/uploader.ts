import { publicCacheControl } from "../cdn/cache";
import { feedContentType, feedKey, manifestKey } from "./files";

export interface RenderedFeed {
  filename: string;
  body: string;
}

export async function uploadFeeds(bucket: R2Bucket, feeds: readonly RenderedFeed[]): Promise<void> {
  // Write the manifest only after all feed files have been uploaded.
  // R2 writes are atomic per object, not as a group.
  for (const { filename, body } of feeds) {
    try {
      await bucket.put(feedKey(filename), body, {
        httpMetadata: { contentType: feedContentType, cacheControl: publicCacheControl },
      });
    } catch (error) {
      throw new Error("failed to publish " + filename + ": " + error, { cause: error });
    }
  }
  await bucket.put(manifestKey, JSON.stringify(feeds.map(({ filename }) => filename)));
}
