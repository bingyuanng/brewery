import type { Feed, Post } from "../feeds/types";
import { articleDescription, thinkingPosts } from "./thinking-machines";
import { youtubeAddress, youtubePosts } from "./youtube";

export interface FeedSource {
  feed: Feed;
  address: string;
  accept: string;
  parse(body: ReadableStream<Uint8Array>, address: string): Promise<Post[]>;
  parseDescription?(body: ReadableStream<Uint8Array>): Promise<string>;
}

export function resolveSource(parser: string, feed: Feed, address: URL): FeedSource {
  switch (parser) {
    case "thinking-machines":
      // Use the original URL so escaped dot segments survive in published links.
      return { feed, address: feed.url, accept: "text/html", parse: thinkingPosts, parseDescription: articleDescription };
    case "youtube":
      return { feed, address: youtubeAddress(address), accept: "application/atom+xml", parse: youtubePosts };
    default:
      throw new Error("unknown parser for " + feed.filename + ": " + parser);
  }
}
