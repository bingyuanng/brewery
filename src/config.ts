import configuredFeeds from "../feeds.json";
import { trim } from "./feeds/normalize";
import { resolveSource, type FeedSource } from "./parsers/registry";
import { feedFilename } from "./r2/files";

const requiredKeys = ["filename", "url", "title", "description", "parser"] as const;

// Only cron needs valid source definitions. Keep serving saved feeds if cron
// rejects a new configuration, but never serve filenames outside this list.
export const allowedFeedFilenames: ReadonlySet<string> = new Set(Array.isArray(configuredFeeds)
  ? configuredFeeds.map(entry => entry?.filename).filter(feedFilename)
  : []);

export function loadSources(): FeedSource[] {
  const config: unknown = configuredFeeds;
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
    return resolveSource(parser, { filename, url, title, description }, address);
  });
}
